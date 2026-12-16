package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadLidPolicyPreservesLegacyDefaultsAndExplicitBatteryOptIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "power.json")
	check := func(wantOn, wantAcOnly bool) {
		t.Helper()
		got := readLidPolicy(path)
		if got.KeepRunningOnAC != wantOn || got.OnlyWhenPluggedIn != wantAcOnly || got.Error != "" {
			t.Fatalf("readLidPolicy = %+v, want keep=%v acOnly=%v", got, wantOn, wantAcOnly)
		}
	}
	check(false, true) // Missing file: the original feature is off.
	if err := os.WriteFile(path, []byte(`{"lid":{"keepRunningOnAc":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check(true, true) // Legacy config still suspends on battery.
	if err := os.WriteFile(path, []byte(`{"lid":{"keepRunningOnAc":true,"onlyWhenPluggedIn":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check(true, false) // An explicit battery choice survives the daemon read.
}

func TestReadLidPolicyFailsClosedOnMalformedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "power.json")
	if err := os.WriteFile(path, []byte(`{"lid":`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readLidPolicy(path)
	if got.KeepRunningOnAC || !got.OnlyWhenPluggedIn || got.Error == "" {
		t.Fatalf("malformed policy = %+v, want disabled, AC-only and an error", got)
	}
}

func TestLidPolicyTopicRefreshPublishesSavedChange(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	path := filepath.Join(cfg, "ryoku", "power.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	d := &daemon{}
	d.startLidPolicy()
	if d.topic("lidpolicy") == nil || d.callHandler("lidpolicy.refresh") == nil {
		t.Fatal("lid policy topic or refresh call is missing")
	}
	if err := os.WriteFile(path, []byte(`{"lid":{"keepRunningOnAc":true,"onlyWhenPluggedIn":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := d.callHandler("lidpolicy.refresh")(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := lidPolicyFrame{KeepRunningOnAC: true, OnlyWhenPluggedIn: false}
	if result != want {
		t.Fatalf("refresh result = %+v, want %+v", result, want)
	}
	var got lidPolicyFrame
	if err := json.Unmarshal(d.topic("lidpolicy").last, &got); err != nil || got != want {
		t.Fatalf("published topic = %+v, err %v, want %+v", got, err, want)
	}
}
