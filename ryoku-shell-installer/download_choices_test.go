package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOptionalDownloadsHaveDedicatedEngineStep(t *testing.T) {
	edition := sourceEditionChoices("Arch")
	f := &facts{}
	p := defaultPlanForEdition(f, edition)
	p.setComponent("codex", true)
	e := newEngine(f, p, true, "main", "")
	for _, step := range e.steps {
		if step.id == "optional-downloads" {
			if !strings.Contains(strings.ToLower(step.title), "optional") {
				t.Fatalf("unclear title %q", step.title)
			}
			return
		}
	}
	t.Fatal("selected optional download has no engine step")
}

func ryoniEngine(t *testing.T, dry bool) (*engine, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", "")
	p := defaultPlanForEdition(&facts{}, sourceEditionChoices("Arch"))
	p.setComponent("ryoni", true)
	e := &engine{f: &facts{homeDir: home}, p: p, dry: dry, events: make(chan any, 64)}
	return e, filepath.Join(home, ".local/state/ryoku/first-login/ryoni")
}

func TestDryRunWithRyoniNamesFirstLoginMarker(t *testing.T) {
	e, marker := ryoniEngine(t, true)
	if err := e.writeFirstLoginMarkers(); err != nil {
		t.Fatal(err)
	}
	close(e.events)
	var said []string
	for ev := range e.events {
		if l, ok := ev.(evLine); ok {
			said = append(said, l.line)
		}
	}
	if log := strings.Join(said, "\n"); !strings.Contains(log, "DRYRUN: write "+marker) {
		t.Fatalf("dry run must name the Ryoni marker:\n%s", log)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote the marker: %v", err)
	}
}

func TestSelectingRyoniLeavesFirstLoginMarker(t *testing.T) {
	e, marker := ryoniEngine(t, false)
	if err := e.writeFirstLoginMarkers(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("Ryoni would not turn on at the first login: %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("marker = %q, want empty", data)
	}
}
