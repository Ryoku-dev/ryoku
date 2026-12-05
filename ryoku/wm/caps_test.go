package wm

import "testing"

// window.place rides CapWindowFloat, so a compositor that can float a window but
// cannot position or size one claimed a placement it then failed.
func TestWindowPlaceNeedsItsOwnCapability(t *testing.T) {
	if got := ActionWindowPlace.Capability(); got != CapWindowPlace {
		t.Fatalf("window.place needs %q, got %q", CapWindowPlace, got)
	}
	if got := ActionWindowFloat.Capability(); got != CapWindowFloat {
		t.Fatalf("window.float needs %q, got %q", CapWindowFloat, got)
	}
	found := false
	for _, c := range All() {
		if c == CapWindowPlace {
			found = true
		}
	}
	if !found {
		t.Fatal("All() does not carry windowPlace, so a caps payload cannot declare it")
	}
}
