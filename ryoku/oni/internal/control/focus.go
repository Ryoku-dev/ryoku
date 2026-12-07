package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"syscall"
	"time"

	"ryoku/oni/internal/system/tools"
	"ryoku/oni/wire"
)

// Bounds on one read of the window manager's state.
const (
	focusLimit  = 2 * time.Second
	focusOutput = 4 << 20
)

// focusedWindow asks the desktop's window-manager seam, `ryoku wm state`,
// which window has the keyboard. Whether the focused control is a password
// field is not something the seam knows, so it stays unknown.
func focusedWindow(parent context.Context) (wire.WindowFocusResult, error) {
	ctx, cancel := context.WithTimeout(parent, focusLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ryoku", "wm", "state")
	cmd.Env = tools.CleanEnv(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	out := &cappedBuffer{limit: focusOutput}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.over {
		return wire.WindowFocusResult{}, noFocus()
	}
	return focusFrom(out.data)
}

// focusFrom reads the focused window from a state snapshot: the one window
// first in focus order. A snapshot where several share that place does not
// say which one has the keyboard.
func focusFrom(data []byte) (wire.WindowFocusResult, error) {
	var snap struct {
		Windows []struct {
			ID         string `json:"id"`
			AppID      string `json:"appId"`
			Title      string `json:"title"`
			Pid        int    `json:"pid"`
			FocusOrder int    `json:"focusOrder"`
		} `json:"windows"`
	}
	if json.Unmarshal(data, &snap) != nil {
		return wire.WindowFocusResult{}, noFocus()
	}
	found := -1
	for i, w := range snap.Windows {
		if w.FocusOrder != 0 {
			continue
		}
		if found >= 0 {
			return wire.WindowFocusResult{}, noFocus()
		}
		found = i
	}
	if found < 0 || snap.Windows[found].ID == "" {
		return wire.WindowFocusResult{}, noFocus()
	}
	w := snap.Windows[found]
	return wire.WindowFocusResult{ID: w.ID, AppID: w.AppID, Title: w.Title, Pid: w.Pid}, nil
}

func noFocus() error {
	return wire.NewError(wire.CodeUnavailable, "Oni cannot tell which window has the keyboard.")
}

// cappedBuffer keeps at most limit bytes and remembers being offered more.
type cappedBuffer struct {
	data  []byte
	limit int
	over  bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(b.data)+len(p) > b.limit {
		b.over = true
		return 0, errTooMuch
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

var errTooMuch = wire.NewError(wire.CodeTooLarge, "The window manager's answer is too long.")
