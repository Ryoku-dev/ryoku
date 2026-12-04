package main

import (
	"strings"
	"testing"
)

func TestReviewSectionsKeepDiskConsequenceVisible(t *testing.T) {
	m := newModel()
	m.w, m.h, m.state, m.enterPos = 80, 24, "wizard", 1
	m.idx = flowIndex(m.flow, "review")
	m.diskDev = "/dev/example"
	m.picks["disk"] = "whole"
	m.keep = appDefaults()
	for _, section := range []string{"Overview", "Storage", "Apps"} {
		frame := m.fittedFrame()
		if !strings.Contains(frame, section) || !strings.Contains(frame, "ERASE") || !strings.Contains(frame, "/dev/example") {
			t.Fatalf("section %s obscures the disk consequence:\n%s", section, frame)
		}
		next, _ := m.onKey("]")
		m = next.(model)
	}
}

func TestErasePromptKeepsDiskVisibleWithWarnings(t *testing.T) {
	m := newModel()
	m.w, m.h, m.state, m.enterPos = 80, 24, "wizard", 1
	m.idx = flowIndex(m.flow, "review")
	m.diskDev = "/dev/example"
	m.picks["disk"] = "whole"
	m.bitlocker = true
	m.wipeStage = 1
	frame := m.fittedFrame()
	for _, value := range []string{"/dev/example", "type ERASE", "ERASE"} {
		if !strings.Contains(frame, value) {
			t.Errorf("erase screen hides %q:\n%s", value, frame)
		}
	}
}

func TestAlongsideReclaimPromptShowsWhatWillBeErased(t *testing.T) {
	m := newModel()
	m.w, m.h, m.state, m.enterPos = 80, 24, "wizard", 1
	m.idx = flowIndex(m.flow, "review")
	m.diskDev = "/dev/example"
	m.picks["disk"] = "alongside"
	m.netOnline = true
	m.bitlocker = true
	m.reclaim = []part{{dev: "/dev/example1", reclaim: true}}
	m.wipeStage = 1
	frame := m.fittedFrame()
	for _, value := range []string{"/dev/example", "reclaimed", "type ERASE"} {
		if !strings.Contains(frame, value) {
			t.Errorf("reclaim screen hides %q:\n%s", value, frame)
		}
	}
}

func TestISODryRunCompletionCannotReboot(t *testing.T) {
	t.Setenv("RYOKU_DRYRUN", "1")
	m := newModel()
	m.w, m.h, m.state = 80, 24, "done"
	screen := m.fittedFrame()
	if !strings.Contains(screen, "Dry run complete") || strings.Contains(screen, "Reboot now") || strings.Contains(screen, "Ryoku installed") {
		t.Fatalf("misleading dry run completion: %s", screen)
	}
	next, _ := m.onKey("enter")
	if action := next.(model).exitAction; action == "reboot" || action == "poweroff" {
		t.Fatalf("dry run selected %s", action)
	}
}
