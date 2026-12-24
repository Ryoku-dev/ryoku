package agentdesktop

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	wm "ryoku-wm"
)

type fakeSink struct {
	mu     sync.Mutex
	frames [][]eisEvent
	closed bool
}

func (f *fakeSink) regions() ([]eisRegion, error) {
	return []eisRegion{{0, 0, 1280, 800, 1, "DP-1"}, {1280, 0, 1920, 1080, 1.5, "HDMI-A-1"}}, nil
}
func (f *fakeSink) keymap() string { return "xkb_keymap { test };" }
func (f *fakeSink) apply(events []eisEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.frames = append(f.frames, events)
	return nil
}
func (f *fakeSink) close() { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

// eiClient is just enough of a libei sender to drive the server.
type eiClient struct {
	t    *testing.T
	conn *net.UnixConn
	fds  []int
}

type eiMessage struct {
	object uint64
	opcode uint32
	body   []byte
}

func socketPair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "pair")
		c, err := net.FileConn(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		return c.(*net.UnixConn)
	}
	return conn(fds[0]), conn(fds[1])
}

func (c *eiClient) send(object uint64, opcode uint32, args ...any) {
	body := []byte{}
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			body = binary.NativeEndian.AppendUint32(body, v)
		case uint64:
			body = binary.NativeEndian.AppendUint64(body, v)
		case float32:
			body = binary.NativeEndian.AppendUint32(body, math.Float32bits(v))
		case string:
			body = binary.NativeEndian.AppendUint32(body, uint32(len(v)+1))
			body = append(body, v...)
			body = append(body, 0)
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
		}
	}
	msg := binary.NativeEndian.AppendUint64(nil, object)
	msg = binary.NativeEndian.AppendUint32(msg, uint32(16+len(body)))
	msg = binary.NativeEndian.AppendUint32(msg, opcode)
	if _, err := c.conn.Write(append(msg, body...)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *eiClient) read() eiMessage {
	_ = c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	header := make([]byte, 16)
	oob := make([]byte, unix.CmsgSpace(4))
	n, oobn, _, _, err := c.conn.ReadMsgUnix(header, oob)
	if err == nil && n < 16 {
		_, err = io.ReadFull(c.conn, header[n:])
	}
	if err != nil {
		c.t.Fatalf("reading an event: %v", err)
	}
	if oobn > 0 {
		msgs, _ := unix.ParseSocketControlMessage(oob[:oobn])
		for _, m := range msgs {
			fds, _ := unix.ParseUnixRights(&m)
			c.fds = append(c.fds, fds...)
		}
	}
	body := make([]byte, binary.NativeEndian.Uint32(header[8:])-16)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		c.t.Fatal(err)
	}
	return eiMessage{binary.NativeEndian.Uint64(header), binary.NativeEndian.Uint32(header[12:]), body}
}

// until reads events until one matches, returning everything read.
func (c *eiClient) until(object uint64, opcode uint32) []eiMessage {
	var seen []eiMessage
	for range 64 {
		m := c.read()
		seen = append(seen, m)
		if m.object == object && m.opcode == opcode {
			return seen
		}
	}
	c.t.Fatalf("no event %d on object %d", opcode, object)
	return nil
}

func newID(body []byte, offset int) uint64 { return binary.NativeEndian.Uint64(body[offset:]) }

func TestEISHandshakeDeviceAndInput(t *testing.T) {
	server, client := socketPair(t)
	sink := &fakeSink{}
	done := make(chan error, 1)
	eis := newEISServer(server, sink, func() error { return nil })
	go func() { done <- eis.serve() }()
	c := &eiClient{t: t, conn: client}
	defer client.Close()

	if m := c.read(); m.object != 0 || m.opcode != 0 {
		t.Fatalf("first event %+v, want ei_handshake.handshake_version", m)
	}
	c.send(0, 0, uint32(1))
	c.send(0, 2, uint32(2)) // sender
	c.send(0, 3, "test")
	for name, version := range eisVersions {
		c.send(0, 4, name, version)
	}
	c.send(0, 1) // finish
	seen := c.until(0, 2)
	connection := newID(seen[len(seen)-1].body, 4)
	// v3 device, and no ready is ever sent, as reis does
	seat := newID(c.until(connection, 1)[0].body, 0)
	caps := map[string]uint64{}
	for _, m := range c.until(seat, 3) {
		if m.object == seat && m.opcode == 2 {
			mask := binary.NativeEndian.Uint64(m.body)
			name, _ := wlString(m.body[8:])
			caps[name] = mask
		}
	}
	if len(caps) != len(eisCaps) {
		t.Fatalf("capabilities %v, want all of %d", caps, len(eisCaps))
	}
	c.send(seat, 1, caps["ei_pointer_absolute"]|caps["ei_button"]|caps["ei_keyboard"])

	device := newID(c.until(seat, 4)[0].body, 0)
	ifaces := map[string]uint64{}
	regions := 0
	// No ready is ever sent: resumed must follow done regardless.
	for _, m := range c.until(device, 7) {
		switch {
		case m.object == device && m.opcode == 4:
			regions++
		case m.object == device && m.opcode == 5:
			name, _ := wlString(m.body[8:])
			ifaces[name] = newID(m.body, 0)
		}
	}
	if regions != 2 || len(ifaces) != 3 || len(c.fds) != 1 {
		t.Fatalf("regions %d, interfaces %v, keymap fds %d", regions, ifaces, len(c.fds))
	}
	keymap := make([]byte, 64)
	n, _ := unix.Pread(c.fds[0], keymap, 0)
	if string(keymap[:n]) != "xkb_keymap { test };\x00" {
		t.Fatalf("keymap %q", keymap[:n])
	}

	c.send(device, 1, uint32(0), uint32(1)) // start_emulating
	c.send(ifaces["ei_pointer_absolute"], 1, float32(1500), float32(300))
	c.send(ifaces["ei_button"], 1, uint32(btnLeft), uint32(1))
	c.send(device, 3, uint32(0), uint64(1)) // frame
	c.send(ifaces["ei_keyboard"], 1, uint32(30), uint32(1))
	c.send(device, 3, uint32(0), uint64(2))
	c.send(0xdead, 1) // a request on a stale object is answered, not fatal
	m := c.until(connection, 2)
	if got := newID(m[len(m)-1].body, 4); got != 0xdead {
		t.Fatalf("invalid_object for %x", got)
	}
	c.send(connection, 1) // disconnect
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if eis.name != "test" || eis.frames != 2 {
		t.Fatalf("the log would name %q with %d frames", eis.name, eis.frames)
	}
	if !sink.closed || len(sink.frames) != 2 {
		t.Fatalf("sink closed %v, frames %v", sink.closed, sink.frames)
	}
	first := sink.frames[0]
	if first[0].kind != eisAbsolute || first[0].x != 1500 || first[0].y != 300 ||
		first[1].kind != eisButton || first[1].code != btnLeft || first[1].state != 1 {
		t.Fatalf("first frame %+v", first)
	}
	if k := sink.frames[1][0]; k.kind != eisKey || k.code != 30 || k.state != 1 {
		t.Fatalf("second frame %+v", sink.frames[1])
	}
}

// handshake runs a sender handshake to the connection and returns its id.
func handshake(c *eiClient) uint64 {
	c.read()
	c.send(0, 2, uint32(2))
	for name, version := range eisVersions {
		c.send(0, 4, name, version)
	}
	c.send(0, 1)
	seen := c.until(0, 2)
	return newID(seen[len(seen)-1].body, 4)
}

func TestEISRefusesWhenComputerUseIsOff(t *testing.T) {
	server, client := socketPair(t)
	done := make(chan error, 1)
	go func() {
		done <- newEISServer(server, &fakeSink{}, func() error { return errComputerOff }).serve()
	}()
	c := &eiClient{t: t, conn: client}
	defer client.Close()
	connection := handshake(c)
	m := c.read()
	if m.object != connection || m.opcode != 0 {
		t.Fatalf("got %+v, want ei_connection.disconnected", m)
	}
	explanation, _ := wlString(m.body[8:])
	if explanation != errComputerOff.Error() {
		t.Fatalf("explanation %q", explanation)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestEISPausesWhileTheOwnerHasControl(t *testing.T) {
	var mu sync.Mutex
	blocked := errStopped
	server, client := socketPair(t)
	sink := &fakeSink{}
	go func() {
		_ = newEISServer(server, sink, func() error { mu.Lock(); defer mu.Unlock(); return blocked }).serve()
	}()
	c := &eiClient{t: t, conn: client}
	defer client.Close()
	connection := handshake(c)
	seat := newID(c.until(connection, 1)[0].body, 0)
	c.until(seat, 3)
	c.send(seat, 1, uint64(8)) // ei_button
	device := newID(c.until(seat, 4)[0].body, 0)
	var button uint64
	for _, m := range c.until(device, 7) {
		if m.object == device && m.opcode == 5 {
			button = newID(m.body, 0)
		}
	}
	c.send(button, 1, uint32(btnLeft), uint32(1))
	c.send(device, 3, uint32(0), uint64(1))
	c.until(device, 8) // paused
	mu.Lock()
	blocked = nil
	mu.Unlock()
	c.until(device, 7) // resumed once the owner lets go
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.frames) != 0 {
		t.Fatalf("a stopped frame reached the desktop: %+v", sink.frames)
	}
}

func TestClientLeftIsNotAnError(t *testing.T) {
	for _, err := range []error{io.EOF, net.ErrClosed, unix.EPIPE, unix.ECONNRESET} {
		if !clientLeft(errors.Join(errors.New("write"), err)) {
			t.Fatalf("%v should read as the client leaving", err)
		}
	}
	if clientLeft(errors.New("libei: malformed message")) {
		t.Fatal("a protocol error is not a client leaving")
	}
}

// xdg-desktop-portal-hyprland sizes a scaled screen's stream in pixels and
// OMP aims with that size, so a lone scaled Hyprland output gets a pixel
// region; anything else keeps logical points.
func TestEISRegionsMatchTheHyprlandPortal(t *testing.T) {
	laptop := []wm.Output{{Name: "eDP-1", Width: 308, Height: 384, Scale: 2}}
	regions, px := eisRegionsFor(true, laptop, layoutBox(laptop))
	if px != 2 || len(regions) != 1 || regions[0] != (eisRegion{0, 0, 616, 768, 1, "eDP-1"}) {
		t.Fatalf("hyprland at scale 2: %+v, %v", regions, px)
	}
	if regions, px = eisRegionsFor(false, laptop, layoutBox(laptop)); px != 1 || regions[0].w != 308 {
		t.Fatalf("logical streams keep logical points: %+v, %v", regions, px)
	}
	two := []wm.Output{laptop[0], {Name: "DP-1", X: 308, Width: 1920, Height: 1080, Scale: 1}}
	if regions, px = eisRegionsFor(true, two, layoutBox(two)); px != 1 || len(regions) != 2 || regions[1].x != 308 {
		t.Fatalf("two outputs keep logical points: %+v, %v", regions, px)
	}
}

type seatRequest struct {
	object, opcode uint32
	body           []byte
}

// fakeSeat is a compositor that takes a virtual keyboard and keeps what was asked of it.
func fakeSeat(t *testing.T) func() []seatRequest {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	ln, err := net.Listen("unix", dir+"/wayland-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var seen []seatRequest
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		event := func(object, opcode uint32, body []byte) {
			head := binary.NativeEndian.AppendUint32(nil, object)
			head = binary.NativeEndian.AppendUint32(head, uint32(8+len(body))<<16|opcode)
			_, _ = conn.Write(append(head, body...))
		}
		global := func(name uint32, iface string) []byte {
			b := binary.NativeEndian.AppendUint32(nil, name)
			b = binary.NativeEndian.AppendUint32(b, uint32(len(iface)+1))
			b = append(b, iface...)
			b = append(b, make([]byte, 4-len(iface)%4)...)
			return binary.NativeEndian.AppendUint32(b, 1)
		}
		header := make([]byte, 8)
		for {
			if _, err := io.ReadFull(conn, header); err != nil {
				return
			}
			object := binary.NativeEndian.Uint32(header)
			word := binary.NativeEndian.Uint32(header[4:])
			body := make([]byte, word>>16-8)
			if _, err := io.ReadFull(conn, body); err != nil {
				return
			}
			mu.Lock()
			seen = append(seen, seatRequest{object, word & 0xffff, body})
			mu.Unlock()
			switch {
			case object == wlDisplayID && word&0xffff == 1:
				registry := binary.NativeEndian.Uint32(body)
				event(registry, 0, global(1, "wl_seat"))
				event(registry, 0, global(2, "zwp_virtual_keyboard_manager_v1"))
			case object == wlDisplayID && word&0xffff == 0:
				event(binary.NativeEndian.Uint32(body), 0, []byte{0, 0, 0, 0})
			}
		}
	}()
	return func() []seatRequest {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// A compositor can drop keys that reach a new virtual keyboard before it has
// taken the keymap: on Umbriel 1.1.0 `ryoku agent eis` typed nothing. The
// keyboard must not be handed out until a roundtrip has followed the keymap.
func TestVirtualKeyboardWaitsForItsKeymap(t *testing.T) {
	requests := fakeSeat(t)
	c, keyboard, err := openVirtualKeyboard(modifierKeymap)
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	seen := requests()
	at := -1
	for i, r := range seen {
		if r.object == keyboard && r.opcode == 0 {
			at = i
		}
	}
	if at < 0 || at+1 >= len(seen) || seen[at+1].object != wlDisplayID || seen[at+1].opcode != 0 {
		t.Fatalf("no roundtrip after the keymap: %v", seen)
	}
}

// ctrl+shift+p was pressed though the owner had stopped the agent a moment before.
func TestAShiftedLetterStopsWithTheAgent(t *testing.T) {
	allowedBox(t)
	for _, stopped := range []bool{false, true} {
		requests := fakeSeat(t)
		ctx, cancel := context.WithCancel(context.Background())
		if stopped {
			cancel()
		}
		err := pressShifted(ctx, []string{"ctrl", "shift"}, "p", 1)
		cancel()
		if (err != nil) != stopped {
			t.Fatalf("stopped %v: %v", stopped, err)
		}
		var keys []uint32
		var mods []uint32
		for _, r := range requests() {
			if len(r.body) == 12 && r.opcode == 1 && r.object != wlDisplayID {
				keys = append(keys, binary.NativeEndian.Uint32(r.body[4:])*10+binary.NativeEndian.Uint32(r.body[8:]))
			}
			if len(r.body) == 16 && r.opcode == 2 {
				mods = append(mods, binary.NativeEndian.Uint32(r.body))
			}
		}
		want := []uint32{251, 250}
		if stopped {
			want = nil
		}
		if !slices.Equal(keys, want) || !slices.Equal(mods, []uint32{5, 0}) {
			t.Errorf("stopped %v: keys %v, want %v, modifiers %v", stopped, keys, want, mods)
		}
	}
}
