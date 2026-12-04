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

func TestSelectingHyakkiProtectsDataFromOlderDoctor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", "")
	if err := markHyakkiRetained(home); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, ".local/state/ryoku/hyakki-retired")
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("older doctor would remove Hyakki: %v", err)
	}
}
