package main

import "testing"

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{
		"1920x1080@60010": "1920x1080@60.01",
		"1024x768@60004":  "1024x768@60.004",
		"2560x1440@144":   "2560x1440@144",
		"1920x1080":       "1920x1080",
		"1920x1080@bad":   "",
	}
	for in, want := range cases {
		if got := normalizeMode(in); got != want {
			t.Fatalf("normalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStateMarksOnlyTheFocusedWindowMostRecent(t *testing.T) {
	s := uState{
		Outputs:    []uOutput{{Name: "DP-1", ActiveWorkspace: "1"}},
		Workspaces: []uWorkspace{{ID: "1", Output: "DP-1"}, {ID: "2", Output: "DP-1", Active: true}},
		Windows:    []uWindow{{ID: "a"}, {ID: "b", Focused: true}},
	}
	wins := windowsOf(s)
	if wins[0].FocusOrder == 0 || wins[1].FocusOrder != 0 {
		t.Fatalf("focus order = %d, %d; want only the focused window at 0", wins[0].FocusOrder, wins[1].FocusOrder)
	}
	if got := outputsOf(s)[0].ActiveWorkspace; got != "2" {
		t.Fatalf("active workspace = %q, want the one the workspace list marks active", got)
	}
}

// Umbriel places every window it sizes, so a window at the layout origin still
// reads as placed, and one it gives no size does not.
func TestStatePlacesSizedWindows(t *testing.T) {
	wins := windowsOf(uState{Windows: []uWindow{{ID: "a", W: 800, H: 600}, {ID: "b"}}})
	if !wins[0].Placed || wins[0].X != 0 || wins[0].Y != 0 {
		t.Fatalf("window at the origin = %+v, want placed at (0,0)", wins[0])
	}
	if wins[1].Placed {
		t.Fatalf("window without a size = %+v, want unplaced", wins[1])
	}
}
