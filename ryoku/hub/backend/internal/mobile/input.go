package mobile

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

func inputEnabled(p permissions) bool { return p.Input }

type inputEvent struct {
	Action, Text, Key string
	X, Y              *int
}

func (e inputEvent) command() string {
	x, y := 0, 0
	if e.X != nil {
		x = *e.X
	}
	if e.Y != nil {
		y = *e.Y
	}
	switch e.Action {
	case "point-click", "point-right", "point-drag", "point-move":
		if e.X == nil || e.Y == nil || e.Text != "" || e.Key != "" || x < 0 || x > 65535 || y < 0 || y > 65535 {
			break
		}
		return fmt.Sprintf("%s %d %d", e.Action, x, y)
	case "move", "scroll", "drag":
		if e.Text != "" || e.Key != "" || x < -2048 || x > 2048 || y < -2048 || y > 2048 {
			break
		}
		return fmt.Sprintf("%s %d %d", e.Action, x, y)
	case "click", "right", "release":
		if e.Text == "" && e.Key == "" && x == 0 && y == 0 {
			return e.Action
		}
	case "text":
		if e.Text != "" && utf8.RuneCountInString(e.Text) <= 512 && strings.IndexFunc(e.Text, unicode.IsControl) == -1 && e.Key == "" && x == 0 && y == 0 {
			return "text " + e.Text
		}
	case "key":
		if e.Text != "" || x != 0 || y != 0 {
			break
		}
		switch e.Key {
		case "BackSpace", "Delete", "Return", "Escape", "Tab", "Left", "Right", "Up", "Down", "Home", "End":
			return "key " + e.Key
		}
	}
	return ""
}

type inputBridge struct {
	Service
	direct func(string) bool
	mu     sync.Mutex
	helper *inputHelper
	idle   *time.Timer
}

func newInputBridge(s Service) *inputBridge { return &inputBridge{Service: s} }

func (b *inputBridge) handle(w http.ResponseWriter, r *http.Request, _ state, id string) {
	var e inputEvent
	if !decode(w, r, 4096, &e) {
		return
	}
	cmd := e.command()
	if cmd == "" {
		fail(w, 400, "Unsupported trackpad or keyboard action")
		return
	}
	if !b.mu.TryLock() {
		fail(w, 429, "The trackpad is busy. Try again.")
		return
	}
	defer b.mu.Unlock()
	st, err := b.read()
	if err != nil || !st.Input || st.authorized(r) != id || !b.eventUnlocked(r.Context()) || r.Context().Err() != nil {
		b.stop()
		fail(w, 403, "Unlock the computer and allow the trackpad in Phone.")
		return
	}
	point := strings.HasPrefix(e.Action, "point-")
	if point && (!st.Screen || b.direct == nil || !b.direct(id)) {
		if b.helper != nil && b.helper.owner == id {
			b.stop()
		}
		fail(w, 403, "Direct touch needs a live desktop view.")
		return
	}
	if b.helper != nil && b.helper.owner != id {
		b.stop()
	}
	if b.helper == nil && e.Action != "release" {
		b.helper = openInput(id)
		if b.helper == nil {
			fail(w, 503, "Update Ryoku on your computer to use the trackpad.")
			return
		}
	}
	if h := b.helper; h != nil {
		if !h.write(cmd) {
			b.stop()
			if point {
				fail(w, 503, "Direct touch needs one display. Switch to trackpad.")
			} else {
				fail(w, 503, "The desktop could not accept this input.")
			}
			return
		}
		// A lost release must not leave a button down. The phone renews an active drag.
		lifetime := 30 * time.Second
		if e.Action == "drag" || e.Action == "point-drag" {
			lifetime = 900 * time.Millisecond
		}
		if b.idle != nil {
			b.idle.Stop()
		}
		var timer *time.Timer
		timer = time.AfterFunc(lifetime, func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.idle == timer {
				b.stop()
			}
		})
		b.idle = timer
	}
	send(w, 200, struct{}{})
}

type inputHelper struct {
	owner string
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   io.ReadCloser
}

func openInput(owner string) *inputHelper {
	cmd := exec.Command("ryoku-hub-input")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil
	}
	return &inputHelper{owner, cmd, in, out}
}

func (h *inputHelper) write(line string) bool {
	deadline := time.AfterFunc(2*time.Second, func() { h.cmd.Process.Kill() })
	defer deadline.Stop()
	if _, err := io.WriteString(h.in, line+"\n"); err != nil {
		return false
	}
	var ack [3]byte
	_, err := io.ReadFull(h.out, ack[:])
	return err == nil && string(ack[:]) == "ok\n"
}

func (b *inputBridge) stop() {
	if b.idle != nil {
		b.idle.Stop()
		b.idle = nil
	}
	if h := b.helper; h != nil {
		b.helper = nil
		h.in.Close()
		deadline := time.AfterFunc(500*time.Millisecond, func() { h.cmd.Process.Kill() })
		_ = h.cmd.Wait()
		deadline.Stop()
	}
}
