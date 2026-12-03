package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestOniGuideRejectsSensitiveLabels(t *testing.T) {
	for _, label := range []string{"Password", "Delete account", "Send message", "Verification code", "Pay now", "bad\nlabel"} {
		if oniGuideSafeLabel(label) {
			t.Fatalf("allowed sensitive control %q", label)
		}
	}
	if !oniGuideSafeLabel("Open settings") {
		t.Fatal("rejected ordinary control")
	}
}

func TestOniGuideRequiresSameFocusedWindow(t *testing.T) {
	guide := &oniGuideState{output: "screen", window: "window", pid: 123}
	state := wm.Snapshot{FocusedOutput: "screen", Outputs: []wm.Output{{Name: "screen", ActiveWorkspace: "1"}}, Windows: []wm.Window{{ID: "window", Output: "screen", Workspace: "1", Pid: 123, FocusOrder: 0}}}
	if !oniGuideWindowMatches(state, guide) {
		t.Fatal("original focused window rejected")
	}
	state.Windows[0].ID = "another"
	if oniGuideWindowMatches(state, guide) {
		t.Fatal("accepted a different focused window")
	}
	state.Windows[0].ID = "window"
	state.Outputs[0].ActiveWorkspace = "2"
	if oniGuideWindowMatches(state, guide) {
		t.Fatal("accepted a different workspace")
	}
}

func TestOniGuideRequiresUnchangedTarget(t *testing.T) {
	control := oniGuideCandidate{ID: "c1", Label: "Settings", ref: oniRef{Bus: ":1.2", Path: "/control"}, role: 43, rect: oniImageRect{X: 10, Y: 20, Width: 90, Height: 30}}
	old := &oniGuideState{output: "display", window: "window", pid: 123, candidates: []oniGuideCandidate{control}}
	current := &oniGuideState{output: "display", window: "window", pid: 123, candidates: []oniGuideCandidate{control}}
	if got, err := oniGuideMatch(old, current, "c1"); err != nil || got != control.rect {
		t.Fatalf("valid target: %v %v", got, err)
	}
	current.candidates[0].rect.X++
	if _, err := oniGuideMatch(old, current, "c1"); err == nil {
		t.Fatal("accepted a moved control")
	}
	current.candidates[0] = control
	current.window = "another-window"
	if _, err := oniGuideMatch(old, current, "c1"); err == nil {
		t.Fatal("accepted a different window")
	}
	current.window = "window"
	current.candidates[0].Label = "Delete account"
	if _, err := oniGuideMatch(old, current, "c1"); err == nil {
		t.Fatal("accepted a changed label")
	}
	if _, err := oniGuideMatch(old, current, "c2"); err == nil {
		t.Fatal("accepted an unknown target")
	}
}

func TestOniPrivateGuide(t *testing.T) {
	if os.Getenv("RYOKU_LIVE_DBUS") != "oni-guide-proof" {
		t.Skip("requires private guide fixture")
	}
	useLiveSession(t)
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	prefix := filepath.Join("/run/user", fmt.Sprint(os.Getuid()), "oni-guide-proof-")
	if !strings.HasPrefix(runtime, prefix) || !strings.HasPrefix(os.Getenv("NIRI_SOCKET"), runtime+"/") || !strings.HasPrefix(os.Getenv("WAYLAND_DISPLAY"), runtime+"/") {
		t.Fatal("refusing to inspect outside private compositor")
	}
	first, err := oniGuideSnapshot("winit")
	if err != nil {
		t.Fatal(err)
	}
	var target string
	for _, candidate := range first.candidates {
		if candidate.Label == "Settings" {
			target = candidate.ID
			t.Logf("target geometry: %+v", candidate.rect)
		}
		if candidate.Label == "Delete account" || candidate.Label == "Password" {
			t.Fatal("sensitive control exposed")
		}
	}
	if target == "" {
		t.Fatal("visible Settings control missing")
	}
	second, err := oniGuideSnapshot("winit")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oniGuideMatch(first, second, target); err != nil {
		t.Fatalf("unchanged control not resolved: %v", err)
	}
	t.Logf("resolved safe target %s among %d visible controls", target, len(first.candidates))
}
