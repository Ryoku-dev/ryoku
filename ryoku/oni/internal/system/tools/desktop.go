package tools

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// The desktop verbs, `ryoni tool desktop <verb> ...`. Verbs that name an app
// read its windows through AT-SPI; verbs that act on one answer
// {ok, action, state} or {ok: false, error, state} (desktop_errors.go). An
// element is named by the index a recent state gave it. Window-local
// coordinates are logical pixels from the top left of the window the window
// manager knows; state frames, window pictures and --x/--y all use them.
//
//	status
//	list
//	windows --app A
//	state --app A [--window N] [--element N] [--query T] [--max N] [--frames] [--full]
//	wait --app A (--text T | --enabled T | --window-title T) [--window N] [--timeout MS]
//	click --app A (--element N | --x X --y Y) [--window N] [--button left|right|middle] [--count 1-3] [--focus]
//	move --app A (--element N | --x X --y Y) [--window N] [--focus]
//	action --app A --element N --name ACTION [--window N]
//	set-value --app A --element N [--window N] [--] VALUE
//	type [--app A [--element N] [--window N] [--focus]] [--] TEXT
//	paste [--app A [--window N] [--focus]] [--chord CHORD] [--] TEXT
//	scroll --app A (--element N | --x X --y Y) --direction up|down|left|right [--pages N] [--window N] [--focus]
//	key [--app A [--window N] [--focus]] CHORD
//	screenshot [--app A [--window N] [--annotate]]

const (
	desktopTextLimit   = 16384
	desktopWaitDefault = 10 * time.Second
	desktopWaitLimit   = 120 * time.Second
	desktopWaitPoll    = 250 * time.Millisecond
	// wheelStepsPerPage is how many wheel notches stand for one page when
	// scrolling falls back to the pointer.
	wheelStepsPerPage = 5
)

type desktopArgs struct {
	verb      string
	app       string
	window    *int
	element   *int
	x, y      *float64
	query     string
	max       int
	frames    bool
	full      bool
	text      string
	hasText   bool
	button    string
	count     int
	name      string
	direction string
	pages     int
	timeout   time.Duration
	waitKind  string
	waitValue string
	chord     keyChord
	blocked   string // what a blocked chord would do
	focus     bool
	annotate  bool
}

// desktopVerbs lists each verb's flags; a flag that takes no value is
// marked with a trailing "!".
var desktopVerbs = map[string][]string{
	"status":     {},
	"list":       {},
	"windows":    {"app"},
	"state":      {"app", "window", "element", "query", "max", "frames!", "full!"},
	"wait":       {"app", "window", "text", "enabled", "window-title", "timeout"},
	"click":      {"app", "window", "element", "x", "y", "button", "count", "focus!"},
	"move":       {"app", "window", "element", "x", "y", "focus!"},
	"action":     {"app", "window", "element", "name"},
	"set-value":  {"app", "window", "element"},
	"type":       {"app", "window", "element", "focus!"},
	"paste":      {"app", "window", "chord", "focus!"},
	"scroll":     {"app", "window", "element", "x", "y", "direction", "pages", "focus!"},
	"key":        {"app", "window", "focus!"},
	"screenshot": {"app", "window", "annotate!"},
}

// desktopTakesText says which verbs take one positional argument.
var desktopTakesText = map[string]bool{"set-value": true, "type": true, "paste": true, "key": true}

func parseDesktop(argv []string) (desktopArgs, error) {
	if len(argv) == 0 {
		return desktopArgs{}, invalid("Name a desktop verb: status, list, windows, state, wait, click, move, action, set-value, type, paste, scroll, key or screenshot.")
	}
	a := desktopArgs{verb: argv[0], button: "left", count: 1, pages: 1, timeout: desktopWaitDefault}
	flags, ok := desktopVerbs[a.verb]
	if !ok {
		return desktopArgs{}, invalid("That is not a desktop verb. The verbs are status, list, windows, state, wait, click, move, action, set-value, type, paste, scroll, key and screenshot.")
	}
	allowed := map[string]bool{}
	for _, f := range flags {
		allowed[f] = true
	}
	seen := map[string]bool{}
	var positional []string
	rest := argv[1:]
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--" {
			positional = append(positional, rest[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") || len(arg) == 2 {
			positional = append(positional, arg)
			continue
		}
		name := arg[2:]
		if allowed[name+"!"] {
			if seen[name] {
				return desktopArgs{}, invalid("A desktop flag is given twice.")
			}
			seen[name] = true
			switch name {
			case "frames":
				a.frames = true
			case "full":
				a.full = true
			case "focus":
				a.focus = true
			case "annotate":
				a.annotate = true
			}
			continue
		}
		if !allowed[name] {
			return desktopArgs{}, invalid("desktop " + a.verb + " does not take --" + escapeControl(truncateWord(name)) + ".")
		}
		if seen[name] {
			return desktopArgs{}, invalid("A desktop flag is given twice.")
		}
		seen[name] = true
		if i+1 >= len(rest) {
			return desktopArgs{}, invalid("--" + name + " needs a value.")
		}
		i++
		if err := a.set(name, rest[i]); err != nil {
			return desktopArgs{}, err
		}
	}
	if desktopTakesText[a.verb] {
		if len(positional) != 1 {
			return desktopArgs{}, invalid("desktop " + a.verb + " takes exactly one text argument; put -- before text that starts with a dash.")
		}
		a.text, a.hasText = positional[0], true
	} else if len(positional) > 0 {
		return desktopArgs{}, invalid("desktop " + a.verb + " takes no plain arguments.")
	}
	return a, a.check()
}

func truncateWord(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

func (a *desktopArgs) set(name, value string) error {
	switch name {
	case "app":
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 512 || strings.ContainsRune(value, 0) {
			return invalid("--app needs an app name, part of a window title or pid:N.")
		}
		a.app = value
	case "window", "element":
		n, err := desktopIndex(value)
		if err != nil {
			return invalid("--" + name + " needs an index from a state or the window list.")
		}
		if name == "window" {
			a.window = &n
		} else {
			a.element = &n
		}
	case "x", "y":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 100000 {
			return invalid("--x and --y are window-local pixels: numbers from 0 at the window's top left.")
		}
		if name == "x" {
			a.x = &f
		} else {
			a.y = &f
		}
	case "query":
		if value == "" || len(value) > 512 {
			return invalid("--query needs text of at most 512 bytes.")
		}
		a.query = value
	case "max":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 1200 {
			return invalid("--max is a number of elements from 1 to 1200.")
		}
		a.max = n
	case "text", "enabled", "window-title":
		if a.waitKind != "" {
			return invalid("desktop wait takes one of --text, --enabled or --window-title.")
		}
		if value == "" || len(value) > 512 {
			return invalid("desktop wait needs text of at most 512 bytes to look for.")
		}
		a.waitKind, a.waitValue = name, value
	case "timeout":
		ms, err := strconv.Atoi(value)
		if err != nil || ms < 100 || time.Duration(ms)*time.Millisecond > desktopWaitLimit {
			return invalid("--timeout is milliseconds from 100 to 120000.")
		}
		a.timeout = time.Duration(ms) * time.Millisecond
	case "button":
		if value != "left" && value != "right" && value != "middle" {
			return invalid("--button is left, right or middle.")
		}
		a.button = value
	case "count":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 3 {
			return invalid("--count is 1, 2 or 3.")
		}
		a.count = n
	case "name":
		if strings.TrimSpace(value) == "" || len(value) > 128 {
			return invalid("--name needs the name of one of the element's actions.")
		}
		a.name = value
	case "direction":
		if value != "up" && value != "down" && value != "left" && value != "right" {
			return invalid("--direction is up, down, left or right.")
		}
		a.direction = value
	case "pages":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10 {
			return invalid("--pages is a number from 1 to 10.")
		}
		a.pages = n
	case "chord":
		c, err := parseChord(value)
		if err != nil {
			return err
		}
		if reason := systemShortcut(c); reason != "" {
			return invalid("Oni pastes with a plain paste chord only, such as ctrl+v or ctrl+shift+v.")
		}
		a.chord = c
	}
	return nil
}

// check validates what the flags mean together.
func (a *desktopArgs) check() error {
	needApp := map[string]bool{"windows": true, "state": true, "wait": true, "click": true, "move": true, "action": true, "set-value": true, "scroll": true}
	if needApp[a.verb] && a.app == "" {
		return invalid("desktop " + a.verb + " needs --app.")
	}
	if a.app == "" && (a.window != nil || a.element != nil || a.focus || a.annotate) {
		return invalid("--window, --element, --focus and --annotate need --app.")
	}
	point := a.x != nil || a.y != nil
	if point && (a.x == nil || a.y == nil) {
		return invalid("Give both --x and --y.")
	}
	switch a.verb {
	case "click", "move", "scroll":
		if point == (a.element != nil) {
			return invalid("desktop " + a.verb + " needs either --element or --x and --y.")
		}
	case "action", "set-value":
		if a.element == nil {
			return invalid("desktop " + a.verb + " needs --element.")
		}
	}
	switch a.verb {
	case "action":
		if a.name == "" {
			return invalid("desktop action needs --name.")
		}
	case "wait":
		if a.waitKind == "" {
			return invalid("desktop wait needs --text, --enabled or --window-title.")
		}
	case "scroll":
		if a.direction == "" {
			return invalid("desktop scroll needs --direction.")
		}
	case "set-value", "type", "paste":
		if len(a.text) > desktopTextLimit || strings.ContainsRune(a.text, 0) || (a.verb != "set-value" && a.text == "") {
			return invalid("The text must be at most 16384 bytes without NUL.")
		}
		if a.verb == "paste" && a.chord.Key == "" {
			a.chord = keyChord{Key: "v", Mods: []string{"ctrl"}}
		}
	case "key":
		c, err := parseChord(a.text)
		if err != nil {
			return err
		}
		a.chord, a.blocked = c, systemShortcut(c)
	}
	return nil
}

// desktopApprovalFor is the question a desktop verb asks first. Reading a
// window counts as a screenshot: accessible names and values are the text
// on screen. One answer covers reading every window of that app.
func desktopApprovalFor(argv []string) (Ask, bool) {
	a, err := parseDesktop(argv)
	if err != nil || a.verb == "status" || a.verb == "list" {
		return Ask{}, false
	}
	full := append([]string{"desktop"}, argv...)
	ask := Ask{Risk: RiskNormal, Detail: []string{}, Subject: quote(append([]string{"ryoni", "tool"}, full...))}
	app := escapeControl(a.app)
	readBack := "Oni then reads the window again, and that text may be sent to the model."
	switch a.verb {
	case "windows", "state", "wait":
		ask.Class = wire.ClassScreenshot
		ask.Title = "Oni wants to read what is on screen in " + app + "."
		ask.Detail = append(ask.Detail, "The text may be sent to the model.")
		ask.Key = approvalKey(ask.Class, []string{"desktop read", strings.ToLower(a.app)})
		return ask, true
	case "screenshot":
		ask.Class = wire.ClassScreenshot
		ask.Detail = append(ask.Detail, "The picture may be sent to the model.")
		if a.app == "" {
			ask.Title = "Oni wants to take a picture of the whole screen."
			ask.Key = approvalKey(ask.Class, full)
			return ask, true
		}
		ask.Title = "Oni wants to take a picture of a window of " + app + "."
		ask.Key = approvalKey(ask.Class, []string{"desktop screenshot", strings.ToLower(a.app)})
		return ask, true
	}
	ask.Class = wire.ClassInput
	switch a.verb {
	case "click":
		ask.Title = "Oni wants to click in " + app + "."
		ask.Detail = append(ask.Detail, readBack)
	case "move":
		ask.Title = "Oni wants to move the pointer over " + app + "."
	case "action":
		ask.Title = "Oni wants to use a control in " + app + "."
		ask.Detail = append(ask.Detail, readBack)
	case "set-value":
		ask.Title = "Oni wants to set a field in " + app + "."
		ask.Detail = append(ask.Detail, readBack)
	case "type":
		if a.app == "" {
			ask.Title = "Oni wants to type text."
			ask.Detail = append(ask.Detail, "The text goes to the window that has focus.")
		} else {
			ask.Title = "Oni wants to type into " + app + "."
			ask.Detail = append(ask.Detail, readBack)
		}
	case "paste":
		ask.Title = "Oni wants to paste text."
		if a.app != "" {
			ask.Title = "Oni wants to paste text into " + app + "."
		}
		ask.Detail = append(ask.Detail, "It puts the text on the clipboard for a moment, presses "+a.chord.String()+", then gives the clipboard back.")
	case "scroll":
		ask.Title = "Oni wants to scroll in " + app + "."
	case "key":
		ask.Title = "Oni wants to press " + escapeControl(a.chord.String()) + "."
		if a.app == "" {
			ask.Detail = append(ask.Detail, "The key goes to the window that has focus.")
		}
		if a.blocked != "" {
			ask.Title = "Oni wants to press a system shortcut, " + escapeControl(a.chord.String()) + "."
			ask.Detail = append(ask.Detail, "Pressing it "+a.blocked+".", "Oni asks about this every time, even with full access on.")
			ask.Risk = RiskHigh
			ask.Explicit = true
		}
	}
	if a.focus {
		ask.Detail = append(ask.Detail, "It brings the window to the front first.")
	}
	ask.Key = approvalKey(ask.Class, full)
	return ask, true
}

// desktopTool runs one desktop verb, already approved.
func desktopTool(ctx context.Context, argv []string) (any, error) {
	a, err := parseDesktop(argv)
	if err != nil {
		return nil, err
	}
	switch a.verb {
	case "status":
		return map[string]any{"desktop": os.Getenv("XDG_CURRENT_DESKTOP"), "session_type": os.Getenv("XDG_SESSION_TYPE"), "wayland": os.Getenv("WAYLAND_DISPLAY") != "", "x11": os.Getenv("DISPLAY") != ""}, nil
	case "list":
		var out struct {
			Apps      []helperApp `json:"apps"`
			Truncated bool        `json:"truncated"`
		}
		if err := runDesktopHelper(ctx, helperRequest{Op: "apps"}, &out); err != nil {
			return desktopFailureReply(err)
		}
		if out.Apps == nil {
			out.Apps = []helperApp{}
		}
		return map[string]any{"applications": out.Apps, "truncated": out.Truncated}, nil
	}
	value, err := runDesktopVerb(ctx, a)
	if err != nil {
		return desktopFailureReply(err)
	}
	return value, nil
}

func runDesktopVerb(ctx context.Context, a desktopArgs) (any, error) {
	switch a.verb {
	case "windows":
		return desktopWindows(ctx, a)
	case "state":
		return desktopState(ctx, a)
	case "wait":
		return desktopWait(ctx, a)
	case "screenshot":
		return desktopScreenshot(ctx, a)
	}
	return desktopAct(ctx, a)
}

// readState reads a window into the snapshot store. label is the --app
// text the caller used, which later requests name the app by.
func readState(ctx context.Context, app, label string, window *int, root *helperElement, query string, maxNodes int) (*snapshot, error) {
	var st helperState
	req := helperRequest{Op: "state", App: app, Window: window, Root: root, Query: query, MaxNodes: maxNodes}
	if err := runDesktopHelper(ctx, req, &st); err != nil {
		return nil, err
	}
	return desktopSnapshots.record(desktopOwner(ctx), label, st, root == nil && query == ""), nil
}

// freshState adds the window as it is now to an element failure, so the
// caller can pick again without another request.
func freshState(ctx context.Context, a desktopArgs, err error) error {
	f, ok := err.(*desktopFailure)
	if !ok || f.State != nil || (f.Code != desktopElementNotFound && f.Code != desktopElementNotEnabled && f.Code != desktopWaitTimeout && f.Code != desktopVerificationFailed) {
		return err
	}
	if snap, readErr := readState(ctx, a.app, a.app, a.window, nil, "", 0); readErr == nil {
		f.State = desktopSnapshots.view(snap, a.frames, false)
	}
	return f
}

func desktopState(ctx context.Context, a desktopArgs) (any, error) {
	var root *helperElement
	window := a.window
	app := a.app
	if a.element != nil {
		snap, e, ok := desktopSnapshots.lookup(a.app, a.window, *a.element)
		if !ok {
			return nil, freshState(ctx, a, failDesktop(desktopElementNotFound))
		}
		root = e.signature()
		app = "pid:" + strconv.Itoa(snap.App.Pid)
		window = &snap.Window.Index
	}
	snap, err := readState(ctx, app, a.app, window, root, a.query, a.max)
	if err != nil {
		return nil, freshState(ctx, a, err)
	}
	return desktopReply{OK: true, State: desktopSnapshots.view(snap, a.frames, false)}, nil
}

type windowView struct {
	Index   int    `json:"index"`
	Title   string `json:"title"`
	Role    string `json:"role"`
	Active  bool   `json:"active"`
	Showing bool   `json:"showing"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// X and Y are where the window is on screen, in global logical pixels,
	// when the window manager says.
	X      *int `json:"x,omitempty"`
	Y      *int `json:"y,omitempty"`
	Placed bool `json:"placed"`
}

func desktopWindows(ctx context.Context, a desktopArgs) (any, error) {
	var out struct {
		App     helperAppInfo  `json:"app"`
		Windows []helperWindow `json:"windows"`
	}
	if err := runDesktopHelper(ctx, helperRequest{Op: "windows", App: a.app}, &out); err != nil {
		return nil, err
	}
	st, wmErr := readWM(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	views := make([]windowView, 0, len(out.Windows))
	for _, w := range out.Windows {
		cw, ch := contentSize(w)
		v := windowView{Index: w.Index, Title: w.Title, Role: w.Role, Active: w.Active, Showing: w.Showing, Width: int(math.Round(cw)), Height: int(math.Round(ch))}
		if wmErr == nil {
			if place, err := placeWindow(st, out.App, w); err == nil {
				x, y := int(math.Round(place.X)), int(math.Round(place.Y))
				v.X, v.Y, v.Placed = &x, &y, true
			}
		}
		views = append(views, v)
	}
	return map[string]any{"ok": true, "app": out.App, "windows": views}, nil
}

// desktopWait reads the window every quarter second until it shows the
// text, until every element with the text is enabled, or until a window
// title holds it. Port of Orca's computer wait (cli/computer/computer-wait.js).
func desktopWait(ctx context.Context, a desktopArgs) (any, error) {
	start := time.Now()
	deadline := start.Add(a.timeout)
	needle := strings.ToLower(a.waitValue)
	for {
		if a.waitKind == "window-title" {
			var out struct {
				App     helperAppInfo  `json:"app"`
				Windows []helperWindow `json:"windows"`
			}
			if err := runDesktopHelper(ctx, helperRequest{Op: "windows", App: a.app}, &out); err != nil {
				return nil, err
			}
			for _, w := range out.Windows {
				if strings.Contains(strings.ToLower(w.Title), needle) {
					window := w.Index
					snap, err := readState(ctx, a.app, a.app, &window, nil, "", 0)
					if err != nil {
						return nil, err
					}
					return waitReply(a, start, snap), nil
				}
			}
		} else {
			snap, err := readState(ctx, a.app, a.app, a.window, nil, a.waitValue, 0)
			if err != nil {
				return nil, err
			}
			matched, enabled := 0, 0
			for _, e := range snap.Elements {
				if !strings.Contains(strings.ToLower(e.Line), needle) {
					continue
				}
				matched++
				if !containsAny(e.States, "disabled") {
					enabled++
				}
			}
			if matched > 0 && (a.waitKind == "text" || enabled == matched) {
				return waitReply(a, start, snap), nil
			}
		}
		if time.Now().Add(desktopWaitPoll).After(deadline) {
			return nil, freshState(ctx, a, failDesktop(desktopWaitTimeout))
		}
		if err := sleepCtx(ctx, desktopWaitPoll); err != nil {
			return nil, err
		}
	}
}

type waitView struct {
	OK    bool              `json:"ok"`
	Wait  map[string]any    `json:"wait"`
	State *desktopStateView `json:"state"`
}

func waitReply(a desktopArgs, start time.Time, snap *snapshot) waitView {
	return waitView{
		OK:    true,
		Wait:  map[string]any{"kind": a.waitKind, "value": a.waitValue, "elapsedMs": time.Since(start).Milliseconds()},
		State: desktopSnapshots.view(snap, false, false),
	}
}

func desktopScreenshot(ctx context.Context, a desktopArgs) (any, error) {
	if a.app == "" {
		pic, err := capture(ctx, nil, nil)
		if err != nil {
			return nil, err
		}
		return pictureReply{OK: true, Picture: pic}, nil
	}
	var info helperAppInfo
	var window helperWindow
	var snap *snapshot
	if a.annotate {
		s, err := readState(ctx, a.app, a.app, a.window, nil, "", 0)
		if err != nil {
			return nil, err
		}
		snap, info, window = s, s.App, s.Window
	} else {
		var act helperAct
		if err := runDesktopHelper(ctx, helperRequest{Op: "focus", App: a.app, Window: a.window}, &act); err != nil {
			return nil, err
		}
		info, window = act.App, act.Window
	}
	st, err := readWM(ctx)
	if err != nil {
		return nil, err
	}
	place, err := placeWindow(st, info, window)
	if err != nil {
		return nil, err
	}
	region := &captureRegion{X: int(math.Round(place.X)), Y: int(math.Round(place.Y)), Width: int(math.Round(place.Width)), Height: int(math.Round(place.Height))}
	pic, err := capture(ctx, region, snap)
	if err != nil {
		return nil, err
	}
	if snap != nil {
		pic.State = desktopSnapshots.view(snap, false, false)
	}
	return pictureReply{OK: true, Picture: pic}, nil
}

type pictureReply struct {
	OK      bool        `json:"ok"`
	Picture pictureView `json:"picture"`
}

// desktopAct runs the verbs that change something. A verb without --app
// sends input to whatever window has focus and reads nothing back.
func desktopAct(ctx context.Context, a desktopArgs) (any, error) {
	if a.app == "" {
		var err error
		switch a.verb {
		case "type":
			err = keyboardType(ctx, a.text)
		case "paste":
			err = pasteText(ctx, a.text, a.chord)
		case "key":
			err = keyboardPress(ctx, a.chord)
		}
		if err != nil {
			return nil, err
		}
		path := map[string]string{"type": "keyboard", "paste": "clipboard", "key": "keyboard"}[a.verb]
		return desktopReply{OK: true, Action: &desktopAction{Path: path, Name: a.verb, Delivery: "foreground", Verification: unverifiedInput}}, nil
	}
	reply, err := actOnWindow(ctx, a)
	if err != nil {
		return nil, freshState(ctx, a, err)
	}
	return reply, nil
}

// actOnWindow does one action in one window of an app and reads it back.
func actOnWindow(ctx context.Context, a desktopArgs) (desktopReply, error) {
	req := helperRequest{App: a.app, Window: a.window, State: &helperStateAsk{}}
	if a.element != nil {
		snap, e, ok := desktopSnapshots.lookup(a.app, a.window, *a.element)
		if !ok {
			return desktopReply{}, failDesktop(desktopElementNotFound)
		}
		req.Element = e.signature()
		req.App = "pid:" + strconv.Itoa(snap.App.Pid)
		req.Window = &snap.Window.Index
	}
	switch a.verb {
	case "click":
		req.Op, req.Button, req.Count = "click", a.button, a.count
		if a.element == nil {
			req.Op = "focus"
		}
	case "move":
		req.Op = "focus"
		if a.element != nil {
			req.Op = "element"
		}
	case "action":
		req.Op, req.Name = "action", a.name
	case "set-value":
		req.Op, req.Value = "set_value", new(a.text)
	case "type":
		req.Op, req.Text = "insert", a.text
	case "paste", "key":
		req.Op = "focus"
	case "scroll":
		req.Op, req.Direction, req.Pages = "scroll", a.direction, a.pages
	}
	var act helperAct
	if a.verb == "scroll" && a.element == nil {
		// The helper finds the view under the point from frames, which are
		// measured from the accessible frame of the window.
		var probe helperAct
		if err := runDesktopHelper(ctx, helperRequest{Op: "focus", App: req.App, Window: req.Window}, &probe); err != nil {
			return desktopReply{}, err
		}
		ox, oy := contentOffset(probe.Window)
		req.Point = &desktopPoint{X: *a.x + ox, Y: *a.y + oy}
		req.Window = &probe.Window.Index
	}
	if err := runDesktopHelper(ctx, req, &act); err != nil {
		return desktopReply{}, err
	}
	if act.Action != nil {
		reply := desktopReply{OK: true, Action: &desktopAction{
			Path: act.Action.Path, Name: act.Action.ActionName, Delivery: act.Action.Delivery,
			Verification: act.Action.Verification,
		}}
		if act.State != nil {
			snap := desktopSnapshots.record(desktopOwner(ctx), a.app, *act.State, true)
			reply.State = desktopSnapshots.view(snap, false, true)
		}
		return reply, nil
	}
	// What is left needs the pointer or the keyboard, which reach only the
	// window in front, so the window must have focus or be given it.
	st, wmErr := readWM(ctx)
	if err := ctx.Err(); err != nil {
		return desktopReply{}, err
	}
	var place screenPlace
	var placeErr error
	if wmErr == nil {
		place, placeErr = placeWindow(st, act.App, act.Window)
	} else {
		placeErr = wmErr
	}
	focused := act.WasActive || (placeErr == nil && st.FocusHistory && st.focused(place.WM))
	needPointer := a.verb == "click" || a.verb == "move" || a.verb == "scroll"
	if needPointer && placeErr != nil {
		return desktopReply{}, placeErr
	}
	if !focused {
		if !a.focus {
			return desktopReply{}, failDesktop(desktopWindowNotFocused)
		}
		if placeErr != nil {
			mw, ok := st.match(act.App.Pid, act.Window.Title)
			if wmErr != nil || !ok {
				return desktopReply{}, failDesktop(desktopWindowNotFocused)
			}
			place.WM = mw
		}
		if err := focusWindow(ctx, st, place.WM, act.App, act.Window.Index); err != nil {
			return desktopReply{}, err
		}
	}
	action := &desktopAction{Delivery: "foreground", Verification: unverifiedInput, Window: &desktopWindowSummary{Index: act.Window.Index, Title: act.Window.Title}}
	switch {
	case needPointer:
		var local desktopPoint
		if a.element != nil && act.Pointer != nil {
			ox, oy := contentOffset(act.Window)
			local = desktopPoint{X: act.Pointer.X - ox, Y: act.Pointer.Y - oy}
		} else {
			local = desktopPoint{X: *a.x, Y: *a.y}
		}
		target, err := pointerAt(st, place, local)
		if err != nil {
			return desktopReply{}, err
		}
		action.Path, action.Point = "pointer", &local
		switch a.verb {
		case "click":
			action.Name = "click"
			if a.element != nil {
				action.Fallback = "no_accessible_action"
			}
			err = pointerClick(ctx, target, a.button, a.count)
		case "move":
			action.Name = "move"
			err = pointerMove(ctx, target)
		case "scroll":
			action.Name, action.Fallback = "wheel", "no_scrollable_view"
			err = pointerWheel(ctx, target, a.direction, a.pages*wheelStepsPerPage)
		}
		if err != nil {
			return desktopReply{}, err
		}
	case a.verb == "type":
		action.Path, action.Name = "keyboard", "type"
		if err := keyboardType(ctx, a.text); err != nil {
			return desktopReply{}, err
		}
	case a.verb == "paste":
		action.Path, action.Name = "clipboard", "paste"
		if err := pasteText(ctx, a.text, a.chord); err != nil {
			return desktopReply{}, err
		}
	case a.verb == "key":
		action.Path, action.Name = "keyboard", "key"
		if err := keyboardPress(ctx, a.chord); err != nil {
			return desktopReply{}, err
		}
	}
	reply := desktopReply{OK: true, Action: action}
	window := act.Window.Index
	if snap, err := readState(ctx, "pid:"+strconv.Itoa(act.App.Pid), a.app, &window, nil, "", 0); err == nil {
		reply.State = desktopSnapshots.view(snap, false, true)
	} else if ctx.Err() != nil {
		return desktopReply{}, ctx.Err()
	}
	return reply, nil
}

// desktopIndex reads a nonnegative decimal index of at most six digits.
func desktopIndex(s string) (int, error) {
	if s == "" || len(s) > 6 {
		return 0, errors.New("expected a nonnegative decimal index")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("expected a nonnegative decimal index")
		}
	}
	return strconv.Atoi(s)
}
