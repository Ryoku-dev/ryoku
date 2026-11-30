package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSubshellDesignIsIndependentOfStyleAndPalette(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shell.json")
	store := newSettingsStore(path)
	if got := frameGet(t, store.frameLocked(), "theme.subshellDesign"); got != "system" {
		t.Fatalf("default source = %v, want system", got)
	}
	for _, value := range []struct{ key, json string }{
		{"theme.design", `"fluent"`},
		{"theme.colours", `"wallpaper"`},
		{"theme.subshellDesign", `"original"`},
	} {
		if err := store.patch(value.key, rm(value.json)); err != nil {
			t.Fatal(err)
		}
	}
	reloaded := newSettingsStore(path)
	for key, want := range map[string]string{
		"theme.design": "fluent", "theme.colours": "wallpaper", "theme.subshellDesign": "original",
	} {
		if got := frameGet(t, reloaded.frameLocked(), key); got != want {
			t.Fatalf("%s = %v, want %s", key, got, want)
		}
	}
	if err := reloaded.patch("theme.design", rm(`"material"`)); err != nil {
		t.Fatal(err)
	}
	if got := frameGet(t, reloaded.frameLocked(), "theme.subshellDesign"); got != "original" {
		t.Fatalf("changing the app style reset the desktop design source: %v", got)
	}
	if err := reloaded.patch("theme.subshellDesign", rm(`"system"`)); err != nil {
		t.Fatal(err)
	}
	if got := frameGet(t, reloaded.frameLocked(), "theme.design"); got != "material" {
		t.Fatalf("changing the desktop design source reset the app style: %v", got)
	}
}

func TestSubshellDesignRejectsUnknownWritesAndLoadsOldFiles(t *testing.T) {
	store := newTestStore(t)
	for _, bad := range []string{`"unknown"`, `true`, `7`} {
		if err := store.patch("theme.subshellDesign", rm(bad)); err == nil {
			t.Fatalf("accepted invalid design source %s", bad)
		}
	}
	for _, saved := range []string{`{"theme":{"design":"adwaita"}}`, `{"theme":{"design":"adwaita","subshellDesign":"future"}}`} {
		path := filepath.Join(t.TempDir(), "shell.json")
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded := newSettingsStore(path)
		if got := frameGet(t, loaded.frameLocked(), "theme.subshellDesign"); got != "system" {
			t.Fatalf("legacy/future source = %v, want system", got)
		}
		if got := frameGet(t, loaded.frameLocked(), "theme.design"); got != "adwaita" {
			t.Fatalf("design = %v, want existing adwaita", got)
		}
	}
}
