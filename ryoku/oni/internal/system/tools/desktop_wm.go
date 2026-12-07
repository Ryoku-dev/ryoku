package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Where a window sits on screen comes from the window-manager seam, never
// from a compositor's own IPC: `ryoku wm state` lists outputs and windows,
// and `ryoku wm caps` says whether every window carries its position or
// only floating ones do.
var wmProgram = "ryoku"

const wmTimeout = 5 * time.Second

// wmStateLimit bounds what `ryoku wm state` may print.
const wmStateLimit = 4 << 20

type wmOutput struct {
	Name     string  `json:"name"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Scale    float64 `json:"scale"`
	X        int     `json:"x"`
	Y        int     `json:"y"`
	Disabled bool    `json:"disabled"`
	Mode     string  `json:"mode"`
}

// logical is the output's size in logical pixels. A provider may report the
// mode's own size on a scaled output (Hyprland does); a size equal to the
// mode, at a scale other than one, is divided by the scale.
func (o wmOutput) logical() (int, int) {
	if o.Scale > 0 && o.Scale != 1 {
		var mw, mh int
		if _, err := fmt.Sscanf(o.Mode, "%dx%d", &mw, &mh); err == nil && ((mw == o.Width && mh == o.Height) || (mw == o.Height && mh == o.Width)) {
			return int(math.Round(float64(o.Width) / o.Scale)), int(math.Round(float64(o.Height) / o.Scale))
		}
	}
	return o.Width, o.Height
}

type wmWindow struct {
	ID         string `json:"id"`
	AppID      string `json:"appId"`
	Title      string `json:"title"`
	Pid        int    `json:"pid"`
	FocusOrder int    `json:"focusOrder"`
	Floating   bool   `json:"floating"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
}

type wmState struct {
	Outputs []wmOutput `json:"outputs"`
	Windows []wmWindow `json:"windows"`
	// Geometry says every window carries its position; without it only
	// floating windows do. FocusHistory says FocusOrder is meaningful.
	Geometry     bool `json:"-"`
	FocusHistory bool `json:"-"`
}

func runWM(ctx context.Context, out any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, wmTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, wmProgram, append([]string{"wm"}, args...)...)
	cmd.Env = childEnv()
	stdout := &desktopVisualBuffer{limit: wmStateLimit}
	var stderr limitedToolOutput
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || stdout.exceeded {
		fmt.Fprintf(diagnostics, "onid: ryoku wm %s: %s (%v)\n", strings.Join(args, " "), strings.TrimSpace(stderr.buf.String()), err)
		return failDesktop(desktopWindowUnplaced)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(stdout.buf.Bytes(), out); err != nil {
		fmt.Fprintf(diagnostics, "onid: ryoku wm %s: %v\n", strings.Join(args, " "), err)
		return failDesktop(desktopWindowUnplaced)
	}
	return nil
}

// readWM reads outputs, windows and whether every window has a position.
func readWM(ctx context.Context) (wmState, error) {
	var st wmState
	if err := runWM(ctx, &st, "state"); err != nil {
		return wmState{}, err
	}
	var caps struct {
		Supports []string `json:"supports"`
	}
	if err := runWM(ctx, &caps, "caps"); err != nil {
		return wmState{}, err
	}
	st.Geometry = slices.Contains(caps.Supports, "windowGeometry")
	st.FocusHistory = slices.Contains(caps.Supports, "focusHistory")
	return st, nil
}

// placed reports whether the seam gave w a position, not only a size.
func (st wmState) placed(w wmWindow) bool {
	return w.Width > 0 && w.Height > 0 && (st.Geometry || w.Floating)
}

// layout is the box every enabled output covers, in global logical pixels,
// which is the space an absolute pointer motion is measured in.
func (st wmState) layout() (x, y, width, height int, ok bool) {
	first := true
	var x1, y1, x2, y2 int
	for _, o := range st.Outputs {
		w, h := o.logical()
		if o.Disabled || w <= 0 || h <= 0 {
			continue
		}
		if first {
			x1, y1, x2, y2 = o.X, o.Y, o.X+w, o.Y+h
			first = false
			continue
		}
		x1, y1 = min(x1, o.X), min(y1, o.Y)
		x2, y2 = max(x2, o.X+w), max(y2, o.Y+h)
	}
	return x1, y1, x2 - x1, y2 - y1, !first
}

// match finds the window manager's window for an accessible window: by
// process and then title, or by a title only one window has.
func (st wmState) match(pid int, title string) (wmWindow, bool) {
	var byPid []wmWindow
	for _, w := range st.Windows {
		if pid > 0 && w.Pid == pid {
			byPid = append(byPid, w)
		}
	}
	pick := func(list []wmWindow) (wmWindow, bool) {
		if len(list) == 1 {
			return list[0], true
		}
		var titled []wmWindow
		for _, w := range list {
			if w.Title == title {
				titled = append(titled, w)
			}
		}
		if len(titled) == 1 {
			return titled[0], true
		}
		return wmWindow{}, false
	}
	if len(byPid) > 0 {
		return pick(byPid)
	}
	if title == "" {
		return wmWindow{}, false
	}
	return pick(st.Windows)
}

// screenPlace is a window on screen: where its window-local origin is in
// global logical pixels, and its size.
type screenPlace struct {
	X, Y          float64
	Width, Height float64
	WM            wmWindow
}

// placeWindow puts an accessible window on screen. A toolkit that draws its
// own decorations reports a frame that includes their shadow; the box its
// children cover is then the window the window manager knows. Whichever of
// the two the window manager's size matches tells where window-local (0, 0)
// is. A size neither matches leaves the window unplaced rather than guessed.
func placeWindow(st wmState, app helperAppInfo, w helperWindow) (screenPlace, error) {
	mw, ok := st.match(app.Pid, w.Title)
	if !ok || !st.placed(mw) {
		return screenPlace{}, failDesktop(desktopWindowUnplaced)
	}
	near := func(a float64, b int) bool { return math.Abs(a-float64(b)) <= 2 }
	cw, ch := contentSize(w)
	cx, cy := contentOffset(w)
	place := screenPlace{X: float64(mw.X), Y: float64(mw.Y), Width: cw, Height: ch, WM: mw}
	switch {
	case near(cw, mw.Width) && near(ch, mw.Height):
	case w.Size != nil && near(w.Size.Width, mw.Width) && near(w.Size.Height, mw.Height):
		place.X += cx
		place.Y += cy
	default:
		return screenPlace{}, failDesktop(desktopWindowUnplaced)
	}
	return place, nil
}

// focusWindow asks the window manager to focus w and waits until the app
// says its window is active, or the window manager says w has focus.
func focusWindow(ctx context.Context, st wmState, w wmWindow, app helperAppInfo, window int) error {
	if err := runWM(ctx, nil, "act", "window.focus", w.ID); err != nil {
		return failDesktop(desktopWindowNotFocused)
	}
	deadline := time.Now().Add(time.Second)
	for {
		var act helperAct
		if err := runDesktopHelper(ctx, helperRequest{Op: "focus", App: "pid:" + strconv.Itoa(app.Pid), Window: &window}, &act); err == nil && act.WasActive {
			return nil
		}
		if st.FocusHistory {
			var now wmState
			if err := runWM(ctx, &now, "state"); err == nil && now.focused(w) {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return failDesktop(desktopWindowNotFocused)
		}
		if err := sleepCtx(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// focused reports whether the window manager has w focused.
func (st wmState) focused(w wmWindow) bool {
	for _, other := range st.Windows {
		if other.ID == w.ID {
			return other.FocusOrder == 0
		}
	}
	return false
}
