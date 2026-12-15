package agentdesktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestVoiceMarkAndToggleRouting(t *testing.T) {
	for heard, want := range map[string]string{
		"show numbers":       "showNumbers",
		"show the grid":      "showGrid",
		"hide numbers":       "hide",
		"click seven":        "7",
		"twelve":             "12",
		"double click 3":     "double click",
		"turn off bluetooth": "off",
		"turn Bluetooth on":  "on",
		"do not disturb on":  "on",
		"airplane mode on":   "on",
		"wi-fi off":          "off",
		"press five":         "5",
	} {
		rule, m, ok := findVoiceRule(heard)
		if !ok || rule.run == nil {
			t.Errorf("%q matched no rule", heard)
			continue
		}
		switch want {
		case "showNumbers", "showGrid", "hide":
			if m[0] != normalizeSpeech(heard, true) {
				t.Errorf("%q matched %q", heard, m[0])
			}
		default:
			found := false
			for _, part := range m[1:] {
				found = found || part == want
			}
			if !found {
				t.Errorf("%q captured %q, want %q", heard, m, want)
			}
		}
	}
	// "press 5" stays a key press, not a mark
	if rule, _, _ := findVoiceRule("press 5"); !strings.HasPrefix(rule.pattern.String(), "^press ") {
		t.Errorf("press 5 went to %s", rule.pattern)
	}
}

// Airplane mode turns the radios off; the others pass their state through.
func TestOnOffRuleRunsItsOperations(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ran")
	for _, name := range []string{"nmcli", "ryoku-bluetooth-power"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> " + log + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	provider := "#!/bin/sh\necho '{\"name\":\"fake\",\"instance\":\"t\"}'\n"
	if err := os.WriteFile(filepath.Join(dir, "ryoku-wm-fake"), []byte(provider), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("XDG_RUNTIME_DIR", dir)
	rule := onOffRule(`(?:airplane|flight) mode`, "Airplane mode", "network.wifi", "network.bluetooth")
	m := rule.pattern.FindStringSubmatch("turn on airplane mode")
	if reply, err := rule.run(context.Background(), &voiceRun{client: wm.OpenNamed("fake")}, m); err != nil || reply != "Airplane mode on" {
		t.Fatalf("reply %q, %v", reply, err)
	}
	ran, _ := os.ReadFile(log)
	if string(ran) != "nmcli radio wifi off\nryoku-bluetooth-power off\n" {
		t.Fatalf("ran %q", ran)
	}
}

func TestGridCellsCoverTheRectangle(t *testing.T) {
	cells := gridCells(10, 20, 100, 50)
	if len(cells) != 9 || cells[0].N != 1 || cells[8].N != 9 {
		t.Fatalf("cells %+v", cells)
	}
	area := 0
	for _, c := range cells {
		area += c.W * c.H
	}
	last := cells[8]
	if area != 100*50 || cells[0].X != 10 || cells[0].Y != 20 || last.X+last.W != 110 || last.Y+last.H != 70 {
		t.Fatalf("cells do not tile the rectangle: %+v", cells)
	}
	if cells[4].X != 10+33 || cells[4].Y != 20+16 {
		t.Fatalf("centre cell %+v", cells[4])
	}
}

func TestNumberControlsKeepsWhatCanBeActedOn(t *testing.T) {
	out := wm.Output{Name: "DP-1", X: 1920, Y: 0, Width: 1280, Height: 800}
	snap := uiSnapshot{
		Elements: []uiElement{
			{Ref: "e1", Role: "push button", Name: "Save"},
			{Ref: "e2", Role: "label", Name: "Title"},
			{Ref: "e3", Role: "push button", Name: "Off", States: []string{"disabled"}},
			{Ref: "e4", Role: "entry"},
			{Ref: "e5", Role: "push button", Name: "Elsewhere"},
			{Ref: "e6", Role: "push button", Name: "No box"},
			{Ref: "e7", Role: "dialog", Name: "Probe"},
		},
		Refs: map[string]uiRef{
			"e1": {Area: []int{2000, 100, 80, 30}},
			"e2": {Area: []int{2000, 140, 80, 30}},
			"e3": {Area: []int{2000, 180, 80, 30}},
			"e4": {Area: []int{2100, 100, 200, 30}},
			"e5": {Area: []int{100, 100, 80, 30}},
			"e6": {},
			"e7": {Area: []int{1990, 90, 300, 200}},
		},
	}
	marks := numberControls(snap, out)
	if len(marks) != 2 || marks[0].Ref != "e1" || marks[1].Ref != "e4" || marks[1].N != 2 {
		t.Fatalf("marks %+v", marks)
	}
	if marks[0].X != 80 || marks[0].Y != 100 {
		t.Fatalf("marks are not output-local: %+v", marks[0])
	}
}

// A bare number on the grid looks closer; once the cell is small it clicks.
func TestPickMarkZoomsTheGrid(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var shown []voiceMarks
	origShow, origHide := showMarks, hideMarks
	t.Cleanup(func() { showMarks, hideMarks = origShow, origHide })
	showMarks = func(m voiceMarks) error { shown = append(shown, m); return nil }
	hideMarks = func() error { return nil }

	if _, err := pickMark(context.Background(), &voiceRun{}, []string{"5", "", "5"}); err == nil {
		t.Fatal("a number with no marks on screen must say how to show them")
	}
	if err := saveMarks(voiceMarks{Output: "DP-1", Grid: true, Marks: gridCells(0, 0, 900, 900)}); err != nil {
		t.Fatal(err)
	}
	if reply, err := pickMark(context.Background(), &voiceRun{}, []string{"5", "", "5"}); err != nil || reply != "Closer" {
		t.Fatalf("reply %q, %v", reply, err)
	}
	centre := shown[len(shown)-1].Marks[0]
	if centre.X != 300 || centre.Y != 300 || centre.W != 100 {
		t.Fatalf("zoomed into %+v", centre)
	}
	if _, err := pickMark(context.Background(), &voiceRun{}, []string{"10", "", "10"}); err == nil {
		t.Fatal("a number that is not on screen must be refused")
	}
}
