package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Pointer and keyboard input go through onid's own Wayland helpers: a wlr
// virtual pointer that moves in absolute layout coordinates, and a virtual
// keyboard. Both reach whatever window is under the pointer or has focus,
// so callers check the target first.

const inputTimeout = 12 * time.Second

func runInputHelper(ctx context.Context, name string, stdin []byte, args ...string) error {
	timeout := inputTimeout + time.Duration(len(stdin))*4*time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, helperPath(name), args...)
	cmd.Env = childEnv()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr limitedToolOutput
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		fmt.Fprintf(diagnostics, "onid: %s %s: %s (%v)\n", name, args[0], strings.TrimSpace(stderr.buf.String()), err)
		return failDesktop(desktopInputFailed)
	}
	return nil
}

// pointerTarget is a point in global logical pixels with the layout box an
// absolute motion is measured against.
type pointerTarget struct {
	X, Y                  int
	LayoutX, LayoutY      int
	LayoutW, LayoutHeight int
}

func (p pointerTarget) args() []string {
	return []string{strconv.Itoa(p.X - p.LayoutX), strconv.Itoa(p.Y - p.LayoutY), strconv.Itoa(p.LayoutW), strconv.Itoa(p.LayoutHeight)}
}

// pointerAt turns a window-local point into a pointer target. The point
// must lie inside the window, or the input would land on something else.
func pointerAt(st wmState, place screenPlace, local desktopPoint) (pointerTarget, error) {
	if local.X < 0 || local.Y < 0 || local.X >= place.Width || local.Y >= place.Height {
		return pointerTarget{}, failDesktop(desktopElementOutside)
	}
	lx, ly, lw, lh, ok := st.layout()
	if !ok {
		return pointerTarget{}, failDesktop(desktopWindowUnplaced)
	}
	x := int(math.Floor(place.X + local.X))
	y := int(math.Floor(place.Y + local.Y))
	if x < lx || y < ly || x >= lx+lw || y >= ly+lh {
		return pointerTarget{}, failDesktop(desktopElementOutside)
	}
	return pointerTarget{X: x, Y: y, LayoutX: lx, LayoutY: ly, LayoutW: lw, LayoutHeight: lh}, nil
}

func pointerClick(ctx context.Context, p pointerTarget, button string, count int) error {
	return runInputHelper(ctx, "onid-pointer", nil, append(append([]string{"click"}, p.args()...), button, strconv.Itoa(count))...)
}

func pointerMove(ctx context.Context, p pointerTarget) error {
	return runInputHelper(ctx, "onid-pointer", nil, append([]string{"move"}, p.args()...)...)
}

func pointerWheel(ctx context.Context, p pointerTarget, direction string, steps int) error {
	return runInputHelper(ctx, "onid-pointer", nil, append(append([]string{"wheel"}, p.args()...), direction, strconv.Itoa(steps))...)
}

func keyboardPress(ctx context.Context, c keyChord) error {
	return runInputHelper(ctx, "onid-keyboard", nil, c.keyboardArgs()...)
}

// keyboardType types text into the focused window. The text goes on
// standard input so it never shows in a process list.
func keyboardType(ctx context.Context, text string) error {
	return runInputHelper(ctx, "onid-keyboard", []byte(text), "type", "-")
}

// The clipboard is borrowed for one paste: what it held is read first and
// put back after, and when it could not be read the clipboard is cleared,
// so the pasted text is never left there. The pasted text is marked
// sensitive, which clipboard history keepers honour by not saving it. Port
// of Orca's paste_text (runtime.py), with that last rule changed.
const (
	clipboardTimeout = 2 * time.Second
	clipboardLimit   = 16 << 20
	// pasteSettle is how long the pasted text stays on the clipboard: an app
	// reads it after the key press, not during it.
	pasteSettle = 300 * time.Millisecond
)

var (
	wlPaste = "wl-paste"
	wlCopy  = "wl-copy"
)

// clipboardContent is what the clipboard held: one MIME type and its bytes.
// Empty means it held nothing; ok false means it could not be read.
type clipboardContent struct {
	mime string
	data []byte
}

func runClipboard(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, clipboardTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = childEnv()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out := &desktopVisualBuffer{limit: clipboardLimit}
	var stderr limitedToolOutput
	// wl-copy leaves a process behind that serves the clipboard; it must
	// not hold pipes this request waits on, so its output is not read.
	if name != wlCopy {
		cmd.Stdout, cmd.Stderr = out, &stderr
	}
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if err == nil && out.exceeded {
		err = errors.New("clipboard content exceeds the limit")
	}
	if err != nil && ctx.Err() == nil {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.buf.String()))
	}
	return out.buf.Bytes(), err
}

// readClipboard reports what the clipboard holds. ok is false when it
// holds something Oni could not read back whole.
func readClipboard(ctx context.Context) (content clipboardContent, empty, ok bool) {
	types, err := runClipboard(ctx, nil, wlPaste, "--list-types")
	if err != nil {
		if strings.Contains(err.Error(), "Nothing is copied") {
			return clipboardContent{}, true, true
		}
		return clipboardContent{}, false, false
	}
	var list []string
	for _, t := range strings.Split(strings.TrimSpace(string(types)), "\n") {
		if t = strings.TrimSpace(t); t != "" {
			list = append(list, t)
		}
	}
	if len(list) == 0 {
		return clipboardContent{}, true, true
	}
	pick := preferredType(list)
	data, err := runClipboard(ctx, nil, wlPaste, "--no-newline", "--type", pick)
	if err != nil {
		return clipboardContent{}, false, false
	}
	return clipboardContent{mime: pick, data: data}, false, true
}

// preferredType is the plain-text type when the clipboard offers one, so
// text comes back as text; otherwise the first type it lists.
func preferredType(list []string) string {
	for _, preferred := range []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain"} {
		for _, t := range list {
			if t == preferred {
				return t
			}
		}
	}
	return list[0]
}

func restoreClipboard(ctx context.Context, old clipboardContent, empty, ok bool) error {
	if ok && !empty {
		_, err := runClipboard(ctx, old.data, wlCopy, "--type", old.mime)
		return err
	}
	_, err := runClipboard(ctx, nil, wlCopy, "--clear")
	return err
}

// pasteText puts text on the clipboard, presses chord in the focused
// window and gives the clipboard back.
func pasteText(ctx context.Context, text string, chord keyChord) error {
	old, empty, ok := readClipboard(ctx)
	if _, err := runClipboard(ctx, []byte(text), wlCopy, "--sensitive", "--type", "text/plain;charset=utf-8"); err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop paste: %v\n", err)
		if restoreErr := restoreClipboard(context.WithoutCancel(ctx), old, empty, ok); restoreErr != nil {
			fmt.Fprintf(diagnostics, "onid: tool desktop paste: restoring the clipboard: %v\n", restoreErr)
		}
		return failDesktop(desktopClipboardFailed)
	}
	pressErr := keyboardPress(ctx, chord)
	if pressErr == nil {
		pressErr = sleepCtx(ctx, pasteSettle)
	}
	// The clipboard is given back even when the request was cancelled
	// meanwhile: the person's clipboard must not keep the pasted text.
	if err := restoreClipboard(context.WithoutCancel(ctx), old, empty, ok); err != nil {
		fmt.Fprintf(diagnostics, "onid: tool desktop paste: restoring the clipboard: %v\n", err)
		return failDesktop(desktopClipboardFailed)
	}
	return pressErr
}
