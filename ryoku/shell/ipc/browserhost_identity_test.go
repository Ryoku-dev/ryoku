package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBrowserIDFromExe(t *testing.T) {
	for exe, want := range map[string]string{
		"/usr/lib/firefox/firefox":           "firefox",
		"/usr/lib64/firefox/firefox":         "firefox",
		"/usr/lib/librewolf/librewolf":       "librewolf",
		"/opt/zen-browser-bin/zen-bin":       "zen",
		"/usr/lib/chromium/chromium":         "chromium",
		"/usr/lib64/chromium-browser/chrome": "chromium",
		"/opt/google/chrome/chrome":          "google-chrome",
		"/opt/brave.com/brave/brave":         "brave",
		"/opt/vivaldi/vivaldi-bin":           "vivaldi",
		"/opt/microsoft/msedge/msedge":       "microsoft-edge",
		"/usr/lib/firefox/firefox (deleted)": "firefox",
		"/usr/bin/bash":                      "",
	} {
		if got := browserIDFromExe(exe); got != want {
			t.Errorf("%s: %q, want %q", exe, got, want)
		}
	}
	if got := browserIdentify(-1, []string{"chrome-extension://abc/"}); got != "chromium" {
		t.Errorf("origin arg: %q", got)
	}
	if got := browserIdentify(-1, []string{"/home/u/.mozilla/native-messaging-hosts/ryoku_theme.json", "ryoku-theme@ryoku.arch"}); got != "firefox" {
		t.Errorf("gecko args: %q", got)
	}
}

func TestBrowserConnectionMarkerUsesPaletteNamespace(t *testing.T) {
	runtime := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	mark := browserConnectionMark("firefox")
	want := filepath.Join(runtime, "ryoku", "browser", "browsers", "firefox-"+strconv.Itoa(os.Getpid()))
	if mark != want {
		t.Fatalf("mark = %q, want %q", mark, want)
	}
	data, err := os.ReadFile(mark)
	if err != nil || strings.TrimSpace(string(data)) != strconv.Itoa(os.Getpid()) {
		t.Fatalf("marker = %q %v", data, err)
	}
	info, err := os.Stat(mark)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("marker permissions = %v %v", info, err)
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
}
