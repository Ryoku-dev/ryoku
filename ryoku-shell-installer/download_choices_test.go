package main

import (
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
