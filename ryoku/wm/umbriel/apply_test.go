package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"testing"

	wm "ryoku-wm"
)

// The greeter reads Num Lock from a hand-off only a provider writes, so an
// apply that skips it leaves the sign-in screen on the last compositor's value.
func TestApplyHandsNumlockToTheGreeter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("RYOKU_GREETER_NUMLOCK_FILE", filepath.Join(dir, "numlock"))
	old := stdout
	stdout = bufio.NewWriter(io.Discard)
	t.Cleanup(func() { stdout = old })
	store := filepath.Join(dir, "desktop.json")
	apply := func(body string, args ...string) string {
		t.Helper()
		if err := os.WriteFile(store, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := runApply(append(args, store)); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(wm.GreeterNumlockPath())
		return string(got)
	}
	on := `{"desktop":{"input":{"numlockByDefault":true}}}`
	if got := apply(on, "--preview"); got != "" {
		t.Fatalf("a preview published %q", got)
	}
	if got := apply(on); got != "on\n" {
		t.Fatalf("numlock on published %q", got)
	}
	if got := apply(`{}`); got != "off\n" {
		t.Fatalf("an unset numlock published %q", got)
	}
}
