package agentdesktop

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
	wm "ryoku-wm"
)

// An EIS server: the libei protocol that GNOME and KDE use to hand input to
// remote desktops and agents. None of Ryoku's compositors has a RemoteDesktop
// portal, so agents with their own computer use (OMP or any libei client)
// had no way to click or type. They reach this through LIBEI_SOCKET, and every
// frame they send passes the same gate as ryoku agent's own tools.

const (
	eisServerIDs  = uint64(0xff00000000000000)
	eisMaxMessage = 64 * 1024
	eisSocketName = "ryoku-eis-0"
)

// The highest version of each interface this server speaks.
var eisVersions = map[string]uint32{
	"ei_handshake": 1, "ei_connection": 1, "ei_callback": 1, "ei_pingpong": 1,
	"ei_seat": 2, "ei_device": 3, "ei_pointer": 1, "ei_pointer_absolute": 1,
	"ei_scroll": 1, "ei_button": 1, "ei_keyboard": 1, "ei_text": 1,
}

// The seat's capabilities, each a device interface and its bit.
var eisCaps = []struct {
	iface string
	bit   uint64
}{
	{"ei_pointer", 1}, {"ei_pointer_absolute", 2}, {"ei_scroll", 4},
	{"ei_button", 8}, {"ei_keyboard", 16}, {"ei_text", 32},
}

type eisKind int

const (
	eisAbsolute eisKind = iota
	eisRelative
	eisButton
	eisScroll
	eisDiscrete
	eisScrollStop
	eisKey
	eisText
)

// eisEvent is one client request waiting for its frame.
type eisEvent struct {
	kind  eisKind
	x, y  float64
	code  uint32
	state uint32
	text  string
}

// eisRegion is one output in the coordinates absolute motion uses: the
// layout's top left corner is 0,0, because regions cannot be negative.
type eisRegion struct {
	x, y, w, h int
	scale      float64
	output     string // the portal's mapping_id for the same screen
}

// eisSink turns a frame of client events into real input.
type eisSink interface {
	regions() ([]eisRegion, error)
	keymap() string
	apply(events []eisEvent) error
	close()
}

type eisServer struct {
	conn    *net.UnixConn
	reader  *bufio.Reader
	sink    eisSink
	blocked func() error

	write   sync.Mutex
	next    uint64
	serial  atomic.Uint32
	objects map[uint64]string
	version map[string]uint32
	sender  bool

	connection uint64
	seat       uint64
	device     uint64
	pending    []eisEvent

	paused bool // guarded by write
	done   chan struct{}

	// what the client calls itself, and the input frames it delivered: one
	// log line per client tells the owner which agent drove the desktop
	name   string
	frames int
}

func newEISServer(conn *net.UnixConn, sink eisSink, blocked func() error) *eisServer {
	return &eisServer{
		conn: conn, reader: bufio.NewReader(conn), sink: sink, blocked: blocked,
		next: eisServerIDs, objects: map[uint64]string{0: "ei_handshake"},
		version: map[string]uint32{}, done: make(chan struct{}),
	}
}

var errEISClosed = errors.New("the client disconnected")

// serve runs one client until it leaves. The client's input is released
// whatever happens, so a crash never leaves a button or key held down.
func (s *eisServer) serve() error {
	defer close(s.done)
	defer s.sink.close()
	if err := s.event(0, 0, uint32(1)); err != nil {
		return err
	}
	header := make([]byte, 16)
	for {
		if _, err := io.ReadFull(s.reader, header); err != nil {
			if clientLeft(err) {
				return nil
			}
			return err
		}
		object := binary.NativeEndian.Uint64(header)
		size := binary.NativeEndian.Uint32(header[8:])
		opcode := binary.NativeEndian.Uint32(header[12:])
		if size < 16 || size > eisMaxMessage {
			return errors.New("libei: malformed message")
		}
		body := make([]byte, size-16)
		if _, err := io.ReadFull(s.reader, body); err != nil {
			return err
		}
		err := s.request(object, opcode, &eisArgs{body: body})
		if errors.Is(err, errEISClosed) || clientLeft(err) {
			return nil
		}
		if err != nil {
			s.disconnect(3, err.Error())
			return err
		}
	}
}

// clientLeft is a client hanging up, often mid-way through releasing its
// devices: an ending, not an error.
func clientLeft(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, unix.EPIPE) || errors.Is(err, unix.ECONNRESET)
}

func (s *eisServer) newID() uint64 {
	id := s.next
	s.next++
	return id
}

func (s *eisServer) nextSerial() uint32 { return s.serial.Add(1) }

// event sends one event; an fd argument travels beside the bytes.
func (s *eisServer) event(object uint64, opcode uint32, args ...any) error {
	body := []byte{}
	fd := -1
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			body = binary.NativeEndian.AppendUint32(body, v)
		case int32:
			body = binary.NativeEndian.AppendUint32(body, uint32(v))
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
		case eisFD:
			fd = int(v)
		default:
			return fmt.Errorf("libei: unsupported argument %T", arg)
		}
	}
	frame := binary.NativeEndian.AppendUint64(nil, object)
	frame = binary.NativeEndian.AppendUint32(frame, uint32(16+len(body)))
	frame = binary.NativeEndian.AppendUint32(frame, opcode)
	frame = append(frame, body...)
	s.write.Lock()
	defer s.write.Unlock()
	var err error
	if fd >= 0 {
		_, _, err = s.conn.WriteMsgUnix(frame, unix.UnixRights(fd), nil)
	} else {
		_, err = s.conn.Write(frame)
	}
	return err
}

type eisFD int

func (s *eisServer) disconnect(reason uint32, explanation string) {
	if s.connection != 0 {
		_ = s.event(s.connection, 0, s.serial.Load(), reason, explanation)
	}
}

type eisArgs struct {
	body []byte
	err  error
}

func (a *eisArgs) take(n int) []byte {
	if a.err != nil || len(a.body) < n {
		a.err = errors.New("libei: message too short")
		return make([]byte, n)
	}
	b := a.body[:n]
	a.body = a.body[n:]
	return b
}

func (a *eisArgs) u32() uint32  { return binary.NativeEndian.Uint32(a.take(4)) }
func (a *eisArgs) i32() int32   { return int32(a.u32()) }
func (a *eisArgs) u64() uint64  { return binary.NativeEndian.Uint64(a.take(8)) }
func (a *eisArgs) f32() float64 { return float64(math.Float32frombits(a.u32())) }

func (a *eisArgs) str() string {
	n := int(a.u32())
	if n == 0 {
		return ""
	}
	b := a.take((n + 3) &^ 3)
	return string(b[:n-1])
}

func (s *eisServer) request(object uint64, opcode uint32, a *eisArgs) error {
	iface, ok := s.objects[object]
	if !ok {
		// A request on something already destroyed is a race, not an error.
		if s.connection != 0 {
			return s.event(s.connection, 2, s.serial.Load(), object)
		}
		return fmt.Errorf("libei: unknown object %d", object)
	}
	var err error
	switch iface {
	case "ei_handshake":
		err = s.handshake(opcode, a)
	case "ei_connection":
		switch opcode {
		case 0: // sync
			callback, _ := a.u64(), a.u32()
			if a.err == nil {
				err = s.event(callback, 0, uint64(0))
			}
		case 1:
			return errEISClosed
		}
	case "ei_seat":
		if opcode == 1 || opcode == 2 { // bind, request_device
			caps := a.u64()
			if a.err == nil {
				err = s.bind(caps)
			}
		}
	case "ei_device":
		err = s.deviceRequest(object, opcode, a)
	case "ei_pingpong":
	default:
		err = s.inputRequest(object, iface, opcode, a)
	}
	if a.err != nil {
		return a.err
	}
	return err
}

func (s *eisServer) handshake(opcode uint32, a *eisArgs) error {
	switch opcode {
	case 0: // handshake_version: this server stays at 1
		a.u32()
	case 2:
		s.sender = a.u32() == 2
	case 3:
		s.name = a.str()
	case 4:
		name, version := a.str(), a.u32()
		if ours, ok := eisVersions[name]; ok && version > 0 {
			s.version[name] = min(version, ours)
		}
	case 1:
		return s.finish()
	}
	return nil
}

// finish answers the handshake: the connection, then one seat and its
// capabilities, or a refusal the client can show its user.
func (s *eisServer) finish() error {
	if s.version["ei_connection"] == 0 || s.version["ei_seat"] == 0 || s.version["ei_device"] == 0 {
		return errors.New("libei: the client must speak ei_connection, ei_seat and ei_device")
	}
	for name, version := range s.version {
		if err := s.event(0, 1, name, version); err != nil {
			return err
		}
	}
	s.connection = s.newID()
	if err := s.event(0, 2, s.nextSerial(), s.connection, s.version["ei_connection"]); err != nil {
		return err
	}
	delete(s.objects, 0)
	s.objects[s.connection] = "ei_connection"
	if !s.sender {
		s.disconnect(2, "Ryoku takes input from libei clients; it does not send any")
		return errEISClosed
	}
	if err := s.blocked(); errors.Is(err, errComputerOff) {
		s.disconnect(0, err.Error())
		return errEISClosed
	}
	s.seat = s.newID()
	s.objects[s.seat] = "ei_seat"
	if err := s.event(s.connection, 1, s.seat, s.version["ei_seat"]); err != nil {
		return err
	}
	if err := s.event(s.seat, 1, "Ryoku"); err != nil {
		return err
	}
	for _, c := range eisCaps {
		if s.version[c.iface] > 0 {
			if err := s.event(s.seat, 2, c.bit, c.iface); err != nil {
				return err
			}
		}
	}
	return s.event(s.seat, 3)
}

// bind makes the one device a client gets, with every capability it asked
// for. ponytail: a later bind does not reshape it; no client has needed that.
func (s *eisServer) bind(caps uint64) error {
	if s.device != 0 || caps == 0 {
		return nil
	}
	s.device = s.newID()
	s.objects[s.device] = "ei_device"
	if err := s.event(s.seat, 4, s.device, s.version["ei_device"]); err != nil {
		return err
	}
	if err := s.event(s.device, 1, "Ryoku agent input"); err != nil {
		return err
	}
	if err := s.event(s.device, 2, uint32(1)); err != nil { // virtual
		return err
	}
	if caps&2 != 0 && s.version["ei_pointer_absolute"] > 0 {
		regions, err := s.sink.regions()
		if err != nil {
			return err
		}
		for _, r := range regions {
			// pairs the region with the ScreenCast stream of the same output,
			// so a client maps the stream's pixels instead of guessing
			if r.output != "" && s.version["ei_device"] >= 2 {
				if err := s.event(s.device, 12, r.output); err != nil {
					return err
				}
			}
			if err := s.event(s.device, 4, uint32(r.x), uint32(r.y), uint32(r.w), uint32(r.h), float32(r.scale)); err != nil {
				return err
			}
		}
	}
	for _, c := range eisCaps {
		if caps&c.bit == 0 || s.version[c.iface] == 0 {
			continue
		}
		id := s.newID()
		s.objects[id] = c.iface
		if err := s.event(s.device, 5, id, c.iface, s.version[c.iface]); err != nil {
			return err
		}
		if c.iface == "ei_keyboard" {
			fd, size, err := keymapFile(s.sink.keymap())
			if err != nil {
				return err
			}
			err = s.event(id, 1, uint32(1), size, eisFD(fd))
			_ = unix.Close(fd)
			if err != nil {
				return err
			}
		}
	}
	if err := s.event(s.device, 6); err != nil {
		return err
	}
	// Resumed right away, not after ei_device.ready: reis 0.7, which OMP
	// links, speaks version 3 but never sends ready, and libei sends it while
	// reading done, before it reads this.
	return s.event(s.device, 7, s.nextSerial())
}

func (s *eisServer) deviceRequest(object uint64, opcode uint32, a *eisArgs) error {
	switch opcode {
	case 0: // release
		delete(s.objects, object)
		s.device = 0
		return s.event(object, 0, s.nextSerial())
	case 3: // frame
		a.u32()
		a.u64()
		return s.frame()
	}
	return nil
}

func (s *eisServer) inputRequest(object uint64, iface string, opcode uint32, a *eisArgs) error {
	if opcode == 0 { // release
		delete(s.objects, object)
		return s.event(object, 0, s.nextSerial())
	}
	e := eisEvent{}
	switch {
	case iface == "ei_pointer" && opcode == 1:
		e = eisEvent{kind: eisRelative, x: a.f32(), y: a.f32()}
	case iface == "ei_pointer_absolute" && opcode == 1:
		e = eisEvent{kind: eisAbsolute, x: a.f32(), y: a.f32()}
	case iface == "ei_scroll" && opcode == 1:
		e = eisEvent{kind: eisScroll, x: a.f32(), y: a.f32()}
	case iface == "ei_scroll" && opcode == 2:
		e = eisEvent{kind: eisDiscrete, x: float64(a.i32()), y: float64(a.i32())}
	case iface == "ei_scroll" && opcode == 3:
		e = eisEvent{kind: eisScrollStop, x: float64(a.u32()), y: float64(a.u32())}
		a.u32()
	case iface == "ei_button" && opcode == 1:
		e = eisEvent{kind: eisButton, code: a.u32(), state: a.u32()}
	case iface == "ei_keyboard" && opcode == 1:
		e = eisEvent{kind: eisKey, code: a.u32(), state: a.u32()}
	case iface == "ei_text" && opcode == 2:
		e = eisEvent{kind: eisText, text: a.str()}
	default:
		return nil
	}
	if a.err == nil {
		s.pending = append(s.pending, e)
	}
	return nil
}

// frame delivers the events since the last frame, or pauses the device when
// the owner has the controls. A paused client sends nothing until resumed.
func (s *eisServer) frame() error {
	events := s.pending
	s.pending = nil
	s.write.Lock()
	paused := s.paused
	s.write.Unlock()
	if paused || len(events) == 0 {
		return nil
	}
	if err := s.blocked(); err != nil {
		return s.pause()
	}
	announceDriving()
	if err := s.sink.apply(events); err != nil {
		s.disconnect(1, err.Error())
		return errEISClosed
	}
	s.frames++
	return nil
}

func (s *eisServer) pause() error {
	s.write.Lock()
	s.paused = true
	s.write.Unlock()
	if err := s.event(s.device, 8, s.nextSerial()); err != nil {
		return err
	}
	device := s.device
	go func() {
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-tick.C:
			}
			if s.blocked() == nil {
				s.write.Lock()
				s.paused = false
				s.write.Unlock()
				_ = s.event(device, 7, s.nextSerial())
				return
			}
		}
	}()
	return nil
}

// wlSink is the real input: the wlr virtual pointer over the whole layout and
// a virtual keyboard with a full keymap, each opened on first use.
type wlSink struct {
	layout   [4]int
	px       float64 // region units per logical point, see eisRegionsFor
	pointer  *wlClient
	keyboard *wlClient
	kbID     uint32
	keys     map[uint32]bool
	buttons  map[uint32]bool
	lastMove time.Time
	km       string
}

func (w *wlSink) regions() ([]eisRegion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := wm.Open()
	state, err := client.StateContext(ctx)
	if err != nil {
		return nil, err
	}
	caps, err := client.CapsContext(ctx)
	if err != nil {
		return nil, err
	}
	w.layout = layoutBox(state.Outputs)
	regions, px := eisRegionsFor(caps.Has(wm.CapScreenCastPixels), state.Outputs, w.layout)
	w.px = px
	if len(regions) == 0 {
		return nil, errors.New("the desktop has no output to point at")
	}
	return regions, nil
}

// eisRegionsFor lays the outputs out in logical points, except for one
// output whose portal stream is sized in pixels (xdg-desktop-portal-hyprland
// does that): clients such as OMP aim with the stream's size, so the region
// uses pixels too. ponytail: several outputs stay logical, since xdph places
// every stream at 0,0; one device per output is the upgrade.
func eisRegionsFor(pixelStreams bool, outputs []wm.Output, layout [4]int) ([]eisRegion, float64) {
	var on []wm.Output
	for _, o := range outputs {
		if !o.Disabled {
			on = append(on, o)
		}
	}
	if pixelStreams && len(on) == 1 && on[0].Scale > 0 && on[0].Scale != 1 {
		o := on[0]
		w, h := int(math.Round(float64(o.Width)*o.Scale)), int(math.Round(float64(o.Height)*o.Scale))
		return []eisRegion{{0, 0, w, h, 1, o.Name}}, o.Scale
	}
	var regions []eisRegion
	for _, o := range on {
		regions = append(regions, eisRegion{o.X - layout[0], o.Y - layout[1], o.Width, o.Height, o.Scale, o.Name})
	}
	return regions, 1
}

var xkbLayout = regexp.MustCompile(`^[a-z0-9_,()-]{1,64}$`)

// keymap is the compositor's US layout, or XKB_DEFAULT_LAYOUT, compiled whole
// so a client never has to resolve includes. ponytail: one layout; reading the
// compositor's live keymap is the upgrade if agents type into other layouts.
func (w *wlSink) keymap() string {
	if w.km != "" {
		return w.km
	}
	layout := os.Getenv("XKB_DEFAULT_LAYOUT")
	if !xkbLayout.MatchString(layout) {
		layout = "us"
	}
	out, err := exec.Command("xkbcli", "compile-keymap", "--layout", layout).Output()
	if err == nil && len(out) > 0 {
		w.km = string(out)
	} else {
		w.km = fmt.Sprintf("xkb_keymap {\n xkb_keycodes { include \"evdev+aliases(qwerty)\" };\n"+
			" xkb_types { include \"complete\" };\n xkb_compat { include \"complete\" };\n"+
			" xkb_symbols { include \"pc+%s+inet(evdev)\" };\n};\n", layout)
	}
	return w.km
}

// modifier masks of the standard keymaps, by evdev code
var eisModifiers = map[uint32]uint32{42: 1, 54: 1, 29: 4, 97: 4, 56: 8, 100: 8, 125: 64, 126: 64}

func fixed(v float64) int32 { return int32(math.Round(v * 256)) }

func (w *wlSink) apply(events []eisEvent) error {
	for _, e := range events {
		switch e.kind {
		case eisKey:
			if err := w.key(e.code, e.state); err != nil {
				return err
			}
			continue
		case eisText:
			if err := runWtype(context.Background(), []string{"-d", "2", "-"}, e.text); err != nil {
				return err
			}
			continue
		}
		if w.pointer == nil {
			if w.layout == [4]int{} {
				if _, err := w.regions(); err != nil {
					return err
				}
			}
			p, err := openPointer()
			if err != nil {
				return err
			}
			w.pointer, w.buttons = p, map[uint32]bool{}
		}
		p := w.pointer
		var err error
		switch e.kind {
		case eisAbsolute:
			width, height := w.layout[2]-w.layout[0], w.layout[3]-w.layout[1]
			px := w.px
			if px <= 0 {
				px = 1
			}
			x := min(max(int(math.Round(e.x/px)), 0), width-1)
			y := min(max(int(math.Round(e.y/px)), 0), height-1)
			err = p.send(p.pointer, 1, stampMs(), uint32(x), uint32(y), uint32(width), uint32(height))
			w.lastMove = time.Now()
		case eisRelative:
			err = p.send(p.pointer, 0, stampMs(), fixed(e.x), fixed(e.y))
			w.lastMove = time.Now()
		case eisButton:
			// An app drops a press that arrives with the move that brought the
			// pointer to it, so let a fresh move land first.
			if wait := 120*time.Millisecond - time.Since(w.lastMove); e.state == 1 && wait > 0 {
				if err = p.frame(); err == nil {
					err = p.roundtrip()
				}
				time.Sleep(wait)
			}
			if err == nil {
				err = p.send(p.pointer, 2, stampMs(), e.code, e.state)
				w.buttons[e.code] = e.state == 1
			}
		case eisScroll:
			err = w.axes(2, e, func(axis uint32, v float64) error {
				return p.send(p.pointer, 3, stampMs(), axis, fixed(v))
			})
		case eisDiscrete:
			err = w.axes(0, e, func(axis uint32, v float64) error {
				return p.send(p.pointer, 7, stampMs(), axis, fixed(v/120*15), int32(math.Round(v/120)))
			})
		case eisScrollStop:
			err = w.axes(2, e, func(axis uint32, _ float64) error {
				return p.send(p.pointer, 6, stampMs(), axis)
			})
		}
		if err != nil {
			return err
		}
	}
	if w.pointer != nil {
		return w.pointer.frame()
	}
	return nil
}

// axes sends the source, then each axis that moved.
func (w *wlSink) axes(source uint32, e eisEvent, send func(axis uint32, v float64) error) error {
	if err := w.pointer.send(w.pointer.pointer, 5, source); err != nil {
		return err
	}
	if e.y != 0 {
		if err := send(axisVertical, e.y); err != nil {
			return err
		}
	}
	if e.x != 0 {
		return send(axisHorizontal, e.x)
	}
	return nil
}

func (w *wlSink) key(code, state uint32) error {
	if w.keyboard == nil {
		c, id, err := openVirtualKeyboard(w.keymap())
		if err != nil {
			return err
		}
		w.keyboard, w.kbID, w.keys = c, id, map[uint32]bool{}
	}
	if err := w.keyboard.send(w.kbID, 1, stampMs(), code, state); err != nil {
		return err
	}
	w.keys[code] = state == 1
	var mask uint32
	for k, down := range w.keys {
		if down {
			mask |= eisModifiers[k]
		}
	}
	return w.keyboard.send(w.kbID, 2, mask, uint32(0), uint32(0), uint32(0))
}

// close lets go of everything the client still held.
func (w *wlSink) close() {
	if w.keyboard != nil {
		for code, down := range w.keys {
			if down {
				_ = w.keyboard.send(w.kbID, 1, stampMs(), code, uint32(0))
			}
		}
		_ = w.keyboard.send(w.kbID, 2, uint32(0), uint32(0), uint32(0), uint32(0))
		_ = w.keyboard.send(w.kbID, 3)
		_ = w.keyboard.roundtrip()
		_ = w.keyboard.conn.Close()
	}
	if w.pointer != nil {
		for code, down := range w.buttons {
			if down {
				_ = w.pointer.send(w.pointer.pointer, 2, stampMs(), code, uint32(0))
			}
		}
		_ = w.pointer.frame()
		w.pointer.close()
	}
}

// eisSocketPath is LIBEI_SOCKET, which libei reads relative to the runtime
// directory, or Ryoku's default name there.
func eisSocketPath() (string, error) {
	name := os.Getenv("LIBEI_SOCKET")
	if name == "" {
		name = eisSocketName
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	return filepath.Join(runtime, name), nil
}

func serveEISConn(conn *net.UnixConn) error {
	defer conn.Close()
	server := newEISServer(conn, &wlSink{}, inputBlocked)
	err := server.serve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ryoku agent eis:", err)
	}
	fmt.Fprintf(os.Stderr, "ryoku agent eis: client %q sent %d input frames\n", server.name, server.frames)
	return err
}

// runEIS serves libei clients. The session daemon owns the socket and hands
// each client over as --fd 3; run alone, it listens itself.
func runEIS(args []string) error {
	if len(args) == 2 && args[0] == "--fd" {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 3 {
			return errors.New("--fd needs a descriptor number of 3 or more")
		}
		file := os.NewFile(uintptr(n), "libei client")
		conn, err := net.FileConn(file)
		_ = file.Close()
		if err != nil {
			return err
		}
		unixConn, ok := conn.(*net.UnixConn)
		if !ok {
			return errors.New("--fd must be a unix socket")
		}
		return serveEISConn(unixConn)
	}
	if len(args) != 0 {
		return errors.New("use ryoku agent eis, or ryoku agent eis --fd <n>")
	}
	path, err := eisSocketPath()
	if err != nil {
		return err
	}
	_ = os.Remove(path)
	old := unix.Umask(0o077)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	unix.Umask(old)
	if err != nil {
		return err
	}
	defer ln.Close()
	fmt.Fprintln(os.Stderr, "ryoku agent eis: serving libei clients at", path)
	for {
		conn, err := ln.AcceptUnix()
		if err != nil {
			return err
		}
		go func() { _ = serveEISConn(conn) }()
	}
}
