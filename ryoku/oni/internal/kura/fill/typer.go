// Package fill types a login into the window the user approved and computes
// one-time codes. Text reaches the keyboard helper only on its stdin, never
// in its argv, so no other process can read it from /proc.
package fill

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxText is the most the keyboard helper accepts in one call.
const MaxText = 64 * 1024

// Typer drives the onid-keyboard helper.
type Typer struct {
	// Helper is the absolute path of onid-keyboard.
	Helper string
}

// Type types text into the focused window.
func (t Typer) Type(ctx context.Context, text []byte) error {
	switch {
	case len(text) == 0:
		return errors.New("There is nothing to type.")
	case len(text) > MaxText:
		return errors.New("The text is longer than the 64 KiB that can be typed at once.")
	case bytes.IndexByte(text, 0) >= 0:
		return errors.New("The text contains a zero byte, which cannot be typed.")
	case !utf8.Valid(text):
		return errors.New("The text is not valid UTF-8.")
	}
	// The helper drops one final newline from its input, so one is added to
	// keep a text that ends in a newline whole.
	input := make([]byte, len(text)+1)
	copy(input, text)
	input[len(text)] = '\n'
	defer clear(input)
	return t.run(ctx, bytes.NewReader(input), "type", "-")
}

// Key presses one key, named by its XKB keysym, such as Tab or Return.
func (t Typer) Key(ctx context.Context, keysym string) error {
	if !validKeysym(keysym) {
		return fmt.Errorf("%q is not a key name.", keysym)
	}
	return t.run(ctx, nil, "key", keysym)
}

// Fill performs the steps of a Sequence in order.
func (t Typer) Fill(ctx context.Context, steps []Step) error {
	for _, step := range steps {
		var err error
		if step.Key != "" {
			err = t.Key(ctx, step.Key)
		} else {
			err = t.Type(ctx, step.Text)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (t Typer) run(ctx context.Context, stdin *bytes.Reader, args ...string) error {
	if !filepath.IsAbs(t.Helper) {
		return errors.New("The keyboard helper is not set to an absolute path.")
	}
	cmd := exec.CommandContext(ctx, t.Helper, args...)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var stderr bytes.Buffer
	cmd.Stderr = &limited{buf: &stderr, left: 512}
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err == nil {
		return nil
	}
	reason, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
	if reason == "" {
		reason = err.Error()
	}
	return fmt.Errorf("The keyboard helper could not type: %s.", strings.TrimSuffix(reason, "."))
}

func validKeysym(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, c := range []byte(name) {
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}

// limited keeps the first bytes of the helper's error output and drops the
// rest, so a misbehaving helper cannot grow the daemon's memory.
type limited struct {
	buf  *bytes.Buffer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.left > 0 {
		n := min(len(p), l.left)
		l.buf.Write(p[:n])
		l.left -= n
	}
	return len(p), nil
}
