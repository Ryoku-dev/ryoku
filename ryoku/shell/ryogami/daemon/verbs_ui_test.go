package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUIVerbHandsChosenPickerToShell(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RYOGAMI_HEADLESS", "")
	d := newSettingsDaemon(t)
	d.ui = &managedProcess{
		qml: "/tmp/ryogami-ui-handoff-test.qml",
		command: func(string, ...string) *exec.Cmd {
			return exec.Command("sleep", "30")
		},
	}
	t.Cleanup(d.ui.kill)
	handed := 0
	prev := openShellPicker
	openShellPicker = func() error {
		handed++
		return nil
	}
	t.Cleanup(func() { openShellPicker = prev })

	if got := d.wallpaperVerb("wallpaper ui"); got != "ok" {
		t.Fatal(got)
	}
	d.ui.mu.Lock()
	started := d.ui.cmd != nil
	d.ui.mu.Unlock()
	if !started || handed != 0 {
		t.Fatalf("no choice: picker started %v, handed to shell %d times", started, handed)
	}

	dir := ryokuConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shell.json"), []byte(`{"designs":{"wallpaperPicker":"demo-picker"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := d.wallpaperVerb("wallpaper ui"); got != "ok" {
		t.Fatal(got)
	}
	if handed != 1 {
		t.Fatalf("chosen picker handed to shell %d times, want 1", handed)
	}
	if got := d.wallpaperVerb("wallpaper ui builtin"); got != "ok" {
		t.Fatal(got)
	}
	if handed != 1 {
		t.Fatal("`ui builtin` went to the shell instead of Ryogami's picker")
	}
}
