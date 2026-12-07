// Package harnesstest builds isolated harness homes for tests in the packages
// that run harnesses.
package harnesstest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Home makes an isolated home whose PATH holds only no-op programs named after
// the built-in harnesses, points every XDG directory inside it, and clears
// every harness location override.
func Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"omp", "pi", "codex", "claude", "hermes"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	for _, name := range []string{"CODEX_HOME", "PI_CODING_AGENT_DIR", "PI_CONFIG_DIR", "CLAUDE_CONFIG_DIR", "HERMES_HOME"} {
		t.Setenv(name, "")
	}
	return home
}

// Settings writes the oni object of the desktop settings inside home.
func Settings(t *testing.T, home string, oni map[string]any) {
	t.Helper()
	path := filepath.Join(home, "config", "ryoku", "shell.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]any{"oni": oni})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

// Selected prepares a Home with Oni on and id selected, connects id through
// connect, then replaces the harness program with script.
func Selected(t *testing.T, id, script string, connect func(id string) error) string {
	t.Helper()
	home := Home(t)
	Settings(t, home, map[string]any{"on": true, "harness": id})
	if err := connect(id); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", id), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return home
}
