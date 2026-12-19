package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func captureApply(t *testing.T, args ...string) wm.ApplyReport {
	t.Helper()
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	if err := runApply(args); err != nil {
		t.Fatal(err)
	}
	if err := stdout.Flush(); err != nil {
		t.Fatal(err)
	}
	var rep wm.ApplyReport
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestApplyWritesKeysoundsConf(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	store := filepath.Join(t.TempDir(), "desktop.json")
	body := `{"wm":{"umbriel":{"keysounds":{"enabled":true,"profile":"topre","volume":0.25,"release":false}}}}`
	if err := os.WriteFile(store, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep := captureApply(t, "--preview", store); len(rep.Written) != 0 {
		t.Fatalf("preview reported writes: %+v", rep)
	}
	if _, err := os.Stat(wm.KeysoundsConfPath()); !os.IsNotExist(err) {
		t.Fatalf("preview wrote keysounds conf: %v", err)
	}
	rep := captureApply(t, store)
	for _, u := range rep.Unhonored {
		if strings.HasPrefix(u.Key, "wm.umbriel.keysounds") {
			t.Fatalf("valid keysounds leaf reported unhonoured: %+v", u)
		}
	}
	b, err := os.ReadFile(wm.KeysoundsConfPath())
	if err != nil {
		t.Fatalf("apply wrote no keysounds conf: %v", err)
	}
	if want := "enabled=true\nprofile=topre\nvolume=0.25\nrelease=false\n"; string(b) != want {
		t.Fatalf("keysounds conf = %q, want %q", b, want)
	}
}

func TestApplyDefaultsKeysoundsOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	store := filepath.Join(t.TempDir(), "desktop.json")
	if err := os.WriteFile(store, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	captureApply(t, store)
	b, err := os.ReadFile(wm.KeysoundsConfPath())
	if err != nil {
		t.Fatal(err)
	}
	if want := "enabled=false\nprofile=cherry-mx-brown\nvolume=0.6\nrelease=true\n"; string(b) != want {
		t.Fatalf("default keysounds conf = %q, want %q", b, want)
	}
}

func TestKeysoundsSettingsReportsBadValues(t *testing.T) {
	store := map[string]any{"wm": map[string]any{"umbriel": map[string]any{
		"keysounds": map[string]any{
			"enabled": "yes", "profile": 3.0, "volume": 2.0, "release": "no",
		},
	}}}
	got, unhonored, mapped := keysoundsSettings(store)
	if got != wm.DefaultKeysounds() {
		t.Fatalf("bad values changed defaults: %+v", got)
	}
	if len(unhonored) != 4 {
		t.Fatalf("want 4 unhonoured rows, got %+v", unhonored)
	}
	for _, key := range []string{
		"wm.umbriel.keysounds.enabled", "wm.umbriel.keysounds.profile",
		"wm.umbriel.keysounds.volume", "wm.umbriel.keysounds.release",
	} {
		if !mapped[key] {
			t.Errorf("%s was not consumed", key)
		}
	}
	badSection := map[string]any{"wm": map[string]any{"umbriel": map[string]any{"keysounds": "on"}}}
	_, rows, _ := keysoundsSettings(badSection)
	if len(rows) != 1 || rows[0].Key != "wm.umbriel.keysounds" {
		t.Fatalf("bad section = %+v", rows)
	}
}

func TestDefaultsKeysoundsOff(t *testing.T) {
	var buf bytes.Buffer
	old := stdout
	stdout = bufio.NewWriter(&buf)
	defer func() { stdout = old }()
	if err := runDefaults(); err != nil {
		t.Fatal(err)
	}
	stdout.Flush()
	var tree map[string]any
	if err := json.Unmarshal(buf.Bytes(), &tree); err != nil {
		t.Fatal(err)
	}
	ks := tree["wm"].(map[string]any)["umbriel"].(map[string]any)["keysounds"].(map[string]any)
	if ks["enabled"] != false || ks["profile"] != "cherry-mx-brown" || ks["volume"] != 0.6 || ks["release"] != true {
		t.Fatalf("defaults keysounds = %+v", ks)
	}
}
