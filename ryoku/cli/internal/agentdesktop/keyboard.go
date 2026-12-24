package agentdesktop

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	wm "ryoku-wm"
)

// Keys and text go to the focused window through wtype, the virtual keyboard
// voice typing already ships with. Super chords belong to the desktop, so an
// agent asks for the matching operation instead of pressing them.

var keyNames = map[string]string{
	"enter": "Return", "return": "Return", "esc": "Escape", "escape": "Escape", "tab": "Tab",
	"backspace": "BackSpace", "delete": "Delete", "del": "Delete", "insert": "Insert", "space": "space",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right", "arrowup": "Up", "arrowdown": "Down",
	"arrowleft": "Left", "arrowright": "Right", "home": "Home", "end": "End", "pageup": "Page_Up",
	"page_up": "Page_Up", "pagedown": "Page_Down", "page_down": "Page_Down", "menu": "Menu",
	"plus": "plus", "minus": "minus", "comma": "comma", "period": "period", "slash": "slash",
	"printscreen": "Print", "print": "Print",
}

var modifierAliases = map[string]string{
	"ctrl": "ctrl", "control": "ctrl", "shift": "shift", "alt": "alt", "option": "alt",
	"super": "logo", "win": "logo", "meta": "logo", "logo": "logo", "cmd": "logo", "command": "logo",
}

// parseCombo reads "ctrl+shift+t", "Ctrl+S" or OpenAI's ["CTRL","A"] joined by +.
func parseCombo(combo string) ([]string, string, error) {
	// trimmed away here, it hid the key from whoever judged it before
	if strings.ContainsFunc(combo, func(r rune) bool { return r != ' ' && !unicode.IsPrint(r) }) {
		return nil, "", errors.New("name the key in plain letters")
	}
	parts := strings.Split(strings.TrimSpace(combo), "+")
	if combo == "+" || strings.HasSuffix(combo, "++") {
		parts = append(parts[:len(parts)-2], "plus")
	}
	var mods []string
	for _, part := range parts[:len(parts)-1] {
		mod, ok := modifierAliases[strings.ToLower(strings.TrimSpace(part))]
		if !ok {
			return nil, "", fmt.Errorf("%q is not a modifier; use ctrl, shift or alt", part)
		}
		if mod == "logo" {
			return nil, "", errors.New("Super shortcuts control the desktop. Use a ryoku agent operation for that instead")
		}
		if !slices.Contains(mods, mod) {
			mods = append(mods, mod)
		}
	}
	raw := strings.TrimSpace(parts[len(parts)-1])
	lower := strings.ToLower(raw)
	if raw == "" {
		return nil, "", errors.New("name a key, such as ctrl+s or enter")
	}
	if _, isMod := modifierAliases[lower]; isMod {
		return nil, "", errors.New("press a key with the modifier, such as ctrl+s")
	}
	key := raw
	switch {
	case keyNames[lower] != "":
		key = keyNames[lower]
	case len(lower) >= 2 && lower[0] == 'f' && strings.Trim(lower[1:], "0123456789") == "":
		key = strings.ToUpper(lower)
	case utf8.RuneCountInString(raw) == 1:
		key = raw
		if len(mods) > 0 {
			key = strings.ToLower(raw)
		}
	default: // wtype also takes 0xff0d and U000d, which are Enter to an app and to no check
		return nil, "", fmt.Errorf("%q is not a key; use one such as enter, tab, escape, pagedown, f5 or a single character", raw)
	}
	if slices.Contains(mods, "ctrl") && slices.Contains(mods, "alt") &&
		(key == "Delete" || key == "BackSpace" || strings.HasPrefix(key, "F")) {
		return nil, "", errors.New("that chord switches terminals or ends the session and is not available to agents")
	}
	return mods, key, nil
}

// pressKey sends one chord, repeat times.
func pressKey(ctx context.Context, combo string, repeat int) error {
	if err := allowComputer(true); err != nil {
		return err
	}
	if repeat < 1 || repeat > 50 {
		return errors.New("repeat must be 1 to 50")
	}
	mods, key, err := parseCombo(combo)
	if err != nil {
		return err
	}
	if slices.Contains(mods, "shift") && len(key) == 1 && key[0] >= 'a' && key[0] <= 'z' {
		clearKeymap(ctx)
		return pressShifted(ctx, mods, key, repeat)
	}
	return runWtype(ctx, chordArgs(mods, key, repeat), "")
}

// chordArgs is the wtype command for one chord: modifiers down, the key
// repeat times, modifiers up, after the keymap has settled.
func chordArgs(mods []string, key string, repeat int) []string {
	args := []string{"-s", keymapSettleMs}
	for _, mod := range mods {
		args = append(args, "-M", mod)
	}
	for range repeat {
		args = append(args, "-k", key)
	}
	for _, mod := range slices.Backward(mods) {
		args = append(args, "-m", mod)
	}
	return args
}

// typeText types text into the focused window, read on stdin so it never
// shows in a process list.
func typeText(ctx context.Context, text string) error {
	if err := allowComputer(true); err != nil {
		return err
	}
	if text == "" || len(text) > 20000 || !utf8.ValidString(text) {
		return errors.New("type needs 1 to 20000 bytes of UTF-8 text")
	}
	// wtype makes keys of these: Backspace and Delete take away what was shown
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && !strings.ContainsRune("\t"+lineBreaks, r) }) {
		return errors.New("type takes no control characters but tabs and line breaks. Press keys with key")
	}
	// a few characters are in before anything could stop them
	if utf8.RuneCountInString(text) < 20 {
		return runWtype(ctx, typeArgs, text)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stopWhenFrontChanges(ctx, cancel, wm.Open().WatchKinds)
	return runWtype(ctx, typeArgs, text)
}

var errFrontChanged = errors.New("another window came to the front, and the rest would have gone there")

// stopWhenFrontChanges cancels once another window than the one now in front has
// the keyboard: a dialog that opened took the rest of a letter, and a space in
// it pressed its button. It returns when it knows which window is in front.
func stopWhenFrontChanges(ctx context.Context, cancel context.CancelCauseFunc, watch func(context.Context, []wm.FrameKind, func(wm.Frame)) error) {
	known := make(chan struct{})
	know := sync.OnceFunc(func() { close(known) })
	go func() {
		seen, first := false, ""
		_ = watch(ctx, []wm.FrameKind{wm.FrameWindows}, func(frame wm.Frame) {
			if frame.Kind != wm.FrameWindows {
				return
			}
			front := ""
			if at := slices.IndexFunc(frame.Windows, func(w wm.Window) bool { return w.FocusOrder == 0 }); at >= 0 {
				front = frame.Windows[at].ID
			}
			if !seen {
				seen, first = true, front
				know()
			} else if front != "" && front != first {
				cancel(errFrontChanged)
			}
		})
		// a desktop that cannot be asked still types
		know()
	}()
	select {
	case <-known:
	case <-time.After(500 * time.Millisecond):
	}
}

// keymapSettleMs is how long wtype waits between uploading its keymap and the
// first key. A compositor can drop keys that arrive before it has taken the
// new virtual keyboard's keymap (Umbriel 1.1.0 lost about half of them).
const keymapSettleMs = "30"

// lastKey is let go without a press, only so wtype's keymap ends with it. GTK 3
// never looks at the last key of a keymap, and for one chord that was the only
// one: ctrl+s did nothing in Thunar, Mousepad and every other GTK 3 app.
var lastKey = []string{"-p", "F35"}

// typeArgs types stdin with a short gap between keys.
var typeArgs = []string{"-s", keymapSettleMs, "-d", "2", "-"}

// lineBreaks are what a text field takes as Enter when they are typed.
const lineBreaks = "\n\r\v\f\u0085\u2028\u2029"

// runWtype ends at once when the owner stops the agent or starts typing: a
// long text went on for a minute after Stop.
func runWtype(ctx context.Context, args []string, stdin string) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		for ctx.Err() == nil {
			if err := inputHeld(); err != nil {
				cancel(err)
			}
			time.Sleep(40 * time.Millisecond)
		}
	}()
	clearKeymap(ctx)
	cmd := exec.CommandContext(ctx, "wtype", slices.Concat(args, lastKey)...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		if held := context.Cause(ctx); held != nil {
			return fmt.Errorf("the typing was cut short, so look at what is there: %w", held)
		}
		return fmt.Errorf("the keyboard could not type: %s", strings.TrimSpace(string(out)+" "+err.Error()))
	}
	return nil
}

// clearKeymap comes before every keyboard. niri tells apps of a keymap only when
// it differs from the last one it sent, and an app opened since has another:
// "Ada" twice came out as "12", Enter as Escape. A keyboard without keys in
// between makes every keymap a new one.
func clearKeymap(ctx context.Context) {
	_ = exec.CommandContext(ctx, "wtype", "-M", "shift", "-m", "shift").Run()
}

func holdModifiers(names []string) (func(), error) {
	if len(names) == 0 {
		return func() {}, nil
	}
	var mods []string
	for _, name := range names {
		mod, ok := modifierAliases[strings.ToLower(strings.TrimSpace(name))]
		if !ok || mod == "logo" {
			return nil, fmt.Errorf("hold ctrl, shift or alt, not %q", name)
		}
		if !slices.Contains(mods, mod) {
			mods = append(mods, mod)
		}
	}
	return openModifierKeyboard(mods)
}
