package agentdesktop

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// A Wayland client for the few requests computer use sends: the seat, the
// outputs by connector name and the wlr virtual pointer. Hyprland and niri both
// offer that protocol, so the pointer needs no helper binary or uinput access.

const (
	wlDisplayID = 1

	// wl_pointer button state and axis values
	buttonReleased  = 0
	buttonPressed   = 1
	axisVertical    = 0
	axisHorizontal  = 1
	axisSourceWheel = 0

	btnLeft   = 0x110
	btnRight  = 0x111
	btnMiddle = 0x112
)

type wlGlobal struct {
	name    uint32
	iface   string
	version uint32
}

type wlClient struct {
	conn     net.Conn
	reader   *bufio.Reader
	next     uint32
	registry uint32
	globals  []wlGlobal
	// object id to connector name, filled by wl_output.name
	outputs map[uint32]string
	pointer uint32
}

func wlSocket() (string, error) {
	display := os.Getenv("WAYLAND_DISPLAY")
	if display == "" {
		display = "wayland-0"
	}
	if filepath.IsAbs(display) {
		return display, nil
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set, so the Wayland session cannot be reached")
	}
	return filepath.Join(runtime, display), nil
}

func (c *wlClient) newID() uint32 {
	c.next++
	return c.next
}

func (c *wlClient) send(object uint32, opcode uint16, args ...any) error {
	return c.sendFD(object, opcode, -1, args...)
}

// sendFD sends a request whose fd argument travels beside the bytes, as the
// wire protocol carries file descriptors.
func (c *wlClient) sendFD(object uint32, opcode uint16, fd int, args ...any) error {
	body := []byte{}
	for _, arg := range args {
		switch v := arg.(type) {
		case uint32:
			body = binary.NativeEndian.AppendUint32(body, v)
		case int32:
			body = binary.NativeEndian.AppendUint32(body, uint32(v))
		case string:
			body = binary.NativeEndian.AppendUint32(body, uint32(len(v)+1))
			body = append(body, v...)
			body = append(body, 0)
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
		default:
			return fmt.Errorf("wayland: unsupported argument %T", arg)
		}
	}
	frame := binary.NativeEndian.AppendUint32(nil, object)
	frame = binary.NativeEndian.AppendUint32(frame, uint32(8+len(body))<<16|uint32(opcode))
	if fd < 0 {
		_, err := c.conn.Write(append(frame, body...))
		return err
	}
	unixConn, ok := c.conn.(*net.UnixConn)
	if !ok {
		return errors.New("wayland: fd passing needs a unix socket")
	}
	_, _, err := unixConn.WriteMsgUnix(append(frame, body...), unix.UnixRights(fd), nil)
	return err
}

func wlString(body []byte) (string, []byte) {
	if len(body) < 4 {
		return "", nil
	}
	n := int(binary.NativeEndian.Uint32(body))
	padded := (n + 3) &^ 3
	if n == 0 || 4+padded > len(body) {
		return "", nil
	}
	return string(body[4 : 4+n-1]), body[4+padded:]
}

// roundtrip reads events until the compositor has handled every request sent
// so far, and turns a protocol error into a Go error.
func (c *wlClient) roundtrip() error {
	callback := c.newID()
	if err := c.send(wlDisplayID, 0, callback); err != nil {
		return err
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(c.reader, header); err != nil {
			return fmt.Errorf("wayland: %w", err)
		}
		object := binary.NativeEndian.Uint32(header)
		word := binary.NativeEndian.Uint32(header[4:])
		size, opcode := int(word>>16), uint16(word&0xffff)
		if size < 8 {
			return errors.New("wayland: malformed event")
		}
		body := make([]byte, size-8)
		if _, err := io.ReadFull(c.reader, body); err != nil {
			return fmt.Errorf("wayland: %w", err)
		}
		switch {
		case object == wlDisplayID && opcode == 0 && len(body) >= 8:
			message, _ := wlString(body[8:])
			return fmt.Errorf("wayland protocol error: %s", message)
		case object == callback && opcode == 0:
			return nil
		case object == c.registry && opcode == 0 && len(body) >= 4:
			name := binary.NativeEndian.Uint32(body)
			iface, rest := wlString(body[4:])
			if len(rest) >= 4 {
				c.globals = append(c.globals, wlGlobal{name, iface, binary.NativeEndian.Uint32(rest)})
			}
		case c.outputs != nil && opcode == 4:
			if _, ok := c.outputs[object]; ok {
				c.outputs[object], _ = wlString(body)
			}
		}
	}
}

func (c *wlClient) bind(global wlGlobal, version uint32) (uint32, error) {
	id := c.newID()
	return id, c.send(c.registry, 0, global.name, global.iface, min(version, global.version), id)
}

func (c *wlClient) global(iface string) (wlGlobal, bool) {
	for _, g := range c.globals {
		if g.iface == iface {
			return g, true
		}
	}
	return wlGlobal{}, false
}

func dialWayland() (*wlClient, error) {
	path, err := wlSocket()
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return nil, fmt.Errorf("the Wayland session is not reachable: %w", err)
	}
	c := &wlClient{conn: conn, reader: bufio.NewReader(conn), next: 1}
	c.registry = c.newID()
	if err := c.send(wlDisplayID, 1, c.registry); err == nil {
		err = c.roundtrip()
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

// openPointer connects and creates a virtual pointer. Bound to a named output,
// absolute motion spans exactly that output; without one it spans the layout.
func openPointer(output string) (*wlClient, bool, error) {
	c, err := dialWayland()
	if err != nil {
		return nil, false, err
	}
	fail := func(err error) (*wlClient, bool, error) {
		_ = c.conn.Close()
		return nil, false, err
	}
	managerGlobal, ok := c.global("zwlr_virtual_pointer_manager_v1")
	if !ok {
		return fail(errors.New("this compositor does not offer a virtual pointer, so the agent cannot move the mouse"))
	}
	seatGlobal, ok := c.global("wl_seat")
	if !ok {
		return fail(errors.New("the Wayland session has no seat"))
	}
	seat, err := c.bind(seatGlobal, 1)
	if err != nil {
		return fail(err)
	}
	manager, err := c.bind(managerGlobal, 2)
	if err != nil {
		return fail(err)
	}
	var target uint32
	if output != "" && managerGlobal.version >= 2 {
		c.outputs = map[uint32]string{}
		for _, g := range c.globals {
			if g.iface == "wl_output" && g.version >= 4 {
				id, err := c.bind(g, 4)
				if err != nil {
					return fail(err)
				}
				c.outputs[id] = ""
			}
		}
		if err := c.roundtrip(); err != nil {
			return fail(err)
		}
		for id, name := range c.outputs {
			if name == output {
				target = id
			}
		}
	}
	c.pointer = c.newID()
	if target != 0 {
		err = c.send(manager, 2, seat, target, c.pointer)
	} else {
		err = c.send(manager, 0, seat, c.pointer)
	}
	if err == nil {
		err = c.roundtrip()
	}
	if err != nil {
		return fail(err)
	}
	return c, target != 0, nil
}

func stampMs() uint32 { return uint32(time.Now().UnixMilli()) }

func (c *wlClient) moveAbsolute(x, y, width, height uint32) error {
	if err := c.send(c.pointer, 1, stampMs(), x, y, width, height); err != nil {
		return err
	}
	return c.frame()
}

func (c *wlClient) button(code uint32, pressed bool) error {
	state := uint32(buttonReleased)
	if pressed {
		state = buttonPressed
	}
	if err := c.send(c.pointer, 2, stampMs(), code, state); err != nil {
		return err
	}
	return c.frame()
}

// scroll sends wheel notches; negative is up or left.
func (c *wlClient) scroll(axis uint32, notches int32) error {
	if err := c.send(c.pointer, 5, uint32(axisSourceWheel)); err != nil {
		return err
	}
	if err := c.send(c.pointer, 7, stampMs(), axis, notches*15*256, notches); err != nil {
		return err
	}
	return c.frame()
}

func (c *wlClient) frame() error { return c.send(c.pointer, 4) }

func (c *wlClient) close() {
	if c.pointer != 0 {
		_ = c.send(c.pointer, 8)
		_ = c.roundtrip()
	}
	_ = c.conn.Close()
}

// modifierKeymap is the whole keymap of the modifier keyboard: Shift, Control
// and Alt and nothing else, so it can never type a character.
const modifierKeymap = `xkb_keymap {
xkb_keycodes "ryoku" { minimum = 8; maximum = 255; <LFSH> = 50; <LCTL> = 37; <LALT> = 64; };
xkb_types "ryoku" { include "complete" };
xkb_compatibility "ryoku" { include "complete" };
xkb_symbols "ryoku" {
	key <LFSH> { [ Shift_L ] }; key <LCTL> { [ Control_L ] }; key <LALT> { [ Alt_L ] };
	modifier_map Shift { <LFSH> }; modifier_map Control { <LCTL> }; modifier_map Mod1 { <LALT> };
};
};
`

// evdev code and modifier mask of each holdable modifier
var modifierKeys = map[string][2]uint32{"shift": {42, 1}, "ctrl": {29, 4}, "alt": {56, 8}}

// openModifierKeyboard holds modifiers while the pointer clicks, the way a
// person holds Ctrl to click a link into a new tab.
func openModifierKeyboard(names []string) (func(), error) {
	c, err := dialWayland()
	if err != nil {
		return nil, err
	}
	fail := func(err error) (func(), error) {
		_ = c.conn.Close()
		return nil, err
	}
	managerGlobal, ok := c.global("zwp_virtual_keyboard_manager_v1")
	seatGlobal, hasSeat := c.global("wl_seat")
	if !ok || !hasSeat {
		return fail(errors.New("this compositor does not offer a virtual keyboard"))
	}
	seat, err := c.bind(seatGlobal, 1)
	if err != nil {
		return fail(err)
	}
	manager, err := c.bind(managerGlobal, 1)
	if err != nil {
		return fail(err)
	}
	keyboard := c.newID()
	if err := c.send(manager, 0, seat, keyboard); err != nil {
		return fail(err)
	}
	fd, err := unix.MemfdCreate("ryoku-agent-keymap", unix.MFD_CLOEXEC)
	if err != nil {
		return fail(err)
	}
	keymap := append([]byte(modifierKeymap), 0)
	_, err = unix.Write(fd, keymap)
	if err == nil {
		err = c.sendFD(keyboard, 0, fd, uint32(1), uint32(len(keymap)))
	}
	_ = unix.Close(fd)
	if err != nil {
		return fail(err)
	}
	var mask uint32
	for _, name := range names {
		key := modifierKeys[name]
		mask |= key[1]
		if err := c.send(keyboard, 1, stampMs(), key[0], uint32(buttonPressed)); err != nil {
			return fail(err)
		}
	}
	if err := c.send(keyboard, 2, mask, uint32(0), uint32(0), uint32(0)); err == nil {
		err = c.roundtrip()
	}
	if err != nil {
		return fail(err)
	}
	return func() {
		for _, name := range names {
			_ = c.send(keyboard, 1, stampMs(), modifierKeys[name][0], uint32(buttonReleased))
		}
		_ = c.send(keyboard, 2, uint32(0), uint32(0), uint32(0), uint32(0))
		_ = c.send(keyboard, 3)
		_ = c.roundtrip()
		_ = c.conn.Close()
	}, nil
}
