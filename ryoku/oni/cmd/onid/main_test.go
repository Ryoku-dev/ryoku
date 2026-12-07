package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

func TestRetireUndoesGateWiring(t *testing.T) {
	home := harnesstest.Home(t)
	harnesstest.Settings(t, home, map[string]any{"on": false})
	rec, err := harness.Lookup("claude")
	if err != nil {
		t.Fatal(err)
	}
	settingsFile := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	before := []byte(`{"theme":"dark"}` + "\n")
	if err := os.WriteFile(settingsFile, before, 0o600); err != nil {
		t.Fatal(err)
	}
	d := harness.DriverFor(rec)
	if _, err := d.Wire(rec, home, harness.Endpoint{URL: "http://127.0.0.1:4102", Token: "oni-" + strings.Repeat("A", 32)}); err != nil {
		t.Fatal(err)
	}
	if got := d.WireState(rec, home); got != wire.WireOn {
		t.Fatalf("wiring state before retire: %s", got)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"retire"}, "", &stdout, &stderr); code != 0 {
		t.Fatalf("retire exited %d: %s", code, stderr.String())
	}
	if got := d.WireState(rec, home); got != wire.WireOff {
		t.Fatalf("wiring state after retire: %s", got)
	}
	after, err := os.ReadFile(settingsFile)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("retire left %q, want %q back (%v)", after, before, err)
	}
}

func TestRolesAndUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, "", &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "onid ") {
		t.Fatalf("version: %d %q", code, stdout.String())
	}
	for _, tc := range []struct {
		args []string
		role string
	}{
		{[]string{"serve"}, ""},
		{[]string{"version", "now"}, ""},
		{nil, "shell"},
		{[]string{"retire"}, "kura"},
	} {
		stderr.Reset()
		if code := run(tc.args, tc.role, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
			t.Fatalf("%v with role %q: exit %d, %q", tc.args, tc.role, code, stderr.String())
		}
	}
}
