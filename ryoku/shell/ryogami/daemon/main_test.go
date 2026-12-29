package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	wm "ryoku-wm"
)

// TestMain points HOME, the XDG dirs and the runtime dir at a throwaway tree, so
// no test can write into the developer's or CI runner's real config, cache,
// data, or trash, or reach a running shell through its socket. It also drops
// every live session handle and re-resolves the window-manager client the
// package opened at init, so no test can query or drive the compositor, bus or
// display of the session the tests were started from, and shadows pkill, which
// a full video stop runs user-wide against the live wallpaper player.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "ryogami-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "ryogami tests: temp home:", err)
		os.Exit(1)
	}
	runtime := filepath.Join(root, "run")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{runtime, bin} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "ryogami tests:", err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "pkill"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "ryogami tests: fake pkill:", err)
		os.Exit(1)
	}
	env := map[string]string{
		"HOME":            root,
		"XDG_CONFIG_HOME": filepath.Join(root, ".config"),
		"XDG_CACHE_HOME":  filepath.Join(root, ".cache"),
		"XDG_DATA_HOME":   filepath.Join(root, ".local", "share"),
		"XDG_STATE_HOME":  filepath.Join(root, ".local", "state"),
		"XDG_RUNTIME_DIR": runtime,
		"PATH":            bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	for k, v := range env {
		os.Setenv(k, v)
	}
	live := append(wm.SessionHandles(), "RYOKU_WM", "XDG_CURRENT_DESKTOP", "WAYLAND_DISPLAY", "DISPLAY", "DBUS_SESSION_BUS_ADDRESS")
	for _, k := range live {
		os.Unsetenv(k)
	}
	wmClient = wm.Open()
	// The video-job tests spawn the real worker as this same test binary (the
	// daemon re-execs itself for workers); send those children down the worker
	// entry instead of running the suite again.
	if len(os.Args) > 1 && os.Args[1] == "upscale-worker" {
		err := runUpscaleWorker(os.Args[2:])
		os.RemoveAll(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ryogami:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

func TestImportLineResolvesRelativePathsInTheCaller(t *testing.T) {
	dir := t.TempDir()
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
	cases := map[string][]string{
		"wallpaper import " + filepath.Join(dir, "my photo.jpg"):                {"wallpaper", "import", "my", "photo.jpg"},
		"wallpaper import --screen DP-1 " + filepath.Join(dir, "a.png"):         {"wallpaper", "import", "--screen", "DP-1", "a.png"},
		"wallpaper import /already/abs.png":                                     {"wallpaper", "import", "/already/abs.png"},
		"wallpaper set photo.jpg":                                               {"wallpaper", "set", "photo.jpg"},
		"wallpaper import --screen DP-1 " + filepath.Join(dir, "sub", "b.webp"): {"wallpaper", "import", "--screen", "DP-1", "sub/b.webp"},
	}
	for want, args := range cases {
		if got := clientLine(args); got != want {
			t.Errorf("clientLine(%q) = %q, want %q", args, got, want)
		}
	}
}
