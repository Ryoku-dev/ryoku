package main

import (
	"testing"

	wm "ryoku-wm"
)

// A capability the manifest claims but wm.All() omits never reaches a QML
// consumer: the caps frame carries one boolean per All() entry, so the shell
// reads the gate as false and the affordance silently disappears.
func TestManifestIsDeliverable(t *testing.T) {
	all := map[wm.Capability]bool{}
	for _, c := range wm.All() {
		all[c] = true
	}
	for _, c := range capsManifest {
		if !all[c] {
			t.Errorf("manifest claims %q but wm.All() omits it, so it never rides the caps frame", c)
		}
	}
}

// The advertised rule vocabulary is the writer's own table, so it cannot
// drift from what rulesSettings renders.
func TestRuleVocabularyMatchesWriter(t *testing.T) {
	if len(windowRuleActionIDs) != len(windowRuleActions) {
		t.Fatalf("advertised %d actions for %d table entries", len(windowRuleActionIDs), len(windowRuleActions))
	}
	seen := map[string]bool{}
	for _, id := range windowRuleActionIDs {
		if seen[id] {
			t.Errorf("duplicate window rule action %q", id)
		}
		seen[id] = true
		if _, ok := lookupWindowRuleAction(id); !ok {
			t.Errorf("advertised action %q has no writer", id)
		}
	}
	seen = map[string]bool{}
	for _, f := range appOverrideFields {
		if seen[f] {
			t.Errorf("duplicate app override field %q", f)
		}
		seen[f] = true
	}
}

func TestCapsManifestHonoursClaims(t *testing.T) {
	want := []wm.Capability{
		wm.CapWorkspaces, wm.CapMonitorConfig, wm.CapNativeOverview, wm.CapOverviewState,
		wm.CapOutputPower, wm.CapSessionExit, wm.CapTouchpadToggle, wm.CapTitleBar,
		wm.CapAnimations, wm.CapWindowRules, wm.CapLayerRules, wm.CapPaletteBorder,
		wm.CapOutputHdr, wm.CapCursorSet, wm.CapTiledLayout, wm.CapStackingLayout,
		wm.CapWindowWorkspaceMap, wm.CapWorkspaceMoveToOutput,
	}
	for _, c := range want {
		found := false
		for _, have := range capsManifest {
			if have == c {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("capsManifest missing %s", c)
		}
	}
}

// Umbriel has no action that sets a floating window's rectangle by id (its
// resize actions act on the focused window), so window.place cannot be
// honoured honestly. Claiming windowFloat without windowPlace is what keeps
// the shell from calling it.
func TestCapsDoesNotClaimWindowPlace(t *testing.T) {
	for _, have := range capsManifest {
		if have == wm.CapWindowPlace {
			t.Fatal("capsManifest claims windowPlace, which this provider cannot perform")
		}
	}
	for _, want := range []wm.Capability{wm.CapWindowFloat, wm.CapNightLight} {
		found := false
		for _, have := range capsManifest {
			if have == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("capsManifest is missing %s", want)
		}
	}
}
