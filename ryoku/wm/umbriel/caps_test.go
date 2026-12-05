package main

import (
	"testing"

	wm "ryoku-wm"
)

func TestCapsManifestHonoursClaims(t *testing.T) {
	want := []wm.Capability{
		wm.CapWorkspaces, wm.CapMonitorConfig, wm.CapNativeOverview, wm.CapOverviewState,
		wm.CapOutputPower, wm.CapSessionExit, wm.CapTouchpadToggle,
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

// Umbriel 0.1.0 has no action that sets a floating window's rectangle or moves
// it to a named output, so window.place cannot be honoured. Claiming windowFloat
// without windowPlace is what keeps the shell from calling it.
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
