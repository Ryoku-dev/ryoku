package agentdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestVoiceMarkAndToggleRouting(t *testing.T) {
	for heard, want := range map[string]string{
		"show numbers":          "showNumbers",
		"show the grid":         "showGrid",
		"hide numbers":          "hide",
		"click seven":           "7",
		"twelve":                "12",
		"double click 3":        "double click",
		"turn off bluetooth":    "off",
		"turn Bluetooth on":     "on",
		"do not disturb on":     "on",
		"airplane mode on":      "on",
		"wi-fi off":             "off",
		"press five":            "5",
		"middle click 4":        "middle click",
		"drag 3 to 7":           "7",
		"hints":                 "showNumbers",
		"scroll left":           "left",
		"go to tab 3":           "3",
		"last tab":              "hide",
		"press down five":       "down",
		"backspace 3":           "3",
		"new paragraph":         "hide",
		"go to sleep":           "hide",
		"go to github.com":      "github com",
		"visit example dot app": "example dot app",
		"search for cats":       "for cats",
	} {
		rule, m, ok := findVoiceRule(heard)
		if !ok || rule.run == nil {
			t.Errorf("%q matched no rule", heard)
			continue
		}
		switch want {
		case "showNumbers", "showGrid", "hide": // whole-phrase rules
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
	// "press f 5" is the F5 key, not f five times
	if _, m, _ := findVoiceRule("press f five"); m[1] != "f 5" {
		t.Errorf("press f five captured %q", m)
	}
	for _, app := range []string{"open terminal", "open my documents", "go to firefox", "open visual studio code"} {
		if rule, _, _ := findVoiceRule(app); strings.Contains(rule.pattern.String(), "dot") {
			t.Errorf("%q was taken for a web address", app)
		}
	}
}

// A web search keeps the words as said, an address becomes a host, and
// going to sleep turns the wake word off through the settings tool.
func TestVoiceWebAndSleepRunTheirCommands(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ran")
	for _, name := range []string{"xdg-open", "ryoku-hub"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> " + log + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	for _, heard := range []string{"Search for The Beatles.", "Go to GitHub.com.", "go to example dot app", "Go to sleep.", "search for ryoku on YouTube"} {
		rule, m, ok := findVoiceRule(heard)
		if !ok || rule.run == nil {
			t.Fatalf("%q matched no rule", heard)
		}
		if _, err := rule.run(context.Background(), &voiceRun{}, m); err != nil {
			t.Fatalf("%q: %v", heard, err)
		}
	}
	// xdg-open starts in the background, so the lines may land in any order
	want := []string{"ryoku-hub dictation set {\"wake\":false}", "xdg-open https://example.app",
		"xdg-open https://github.com", "xdg-open https://www.google.com/search?q=The+Beatles",
		"xdg-open https://www.youtube.com/results?search_query=ryoku"}
	var ran []string
	for range 50 {
		out, _ := os.ReadFile(log)
		ran = strings.Split(strings.TrimSpace(string(out)), "\n")
		if slices.Sort(ran); slices.Equal(ran, want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("ran %q\nwant %q", ran, want)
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

// the bar and quick settings are the shell's, not an app's: with no app in
// focus "show numbers" still numbers them, where it used to give up
func TestShowNumbersIncludesTheShell(t *testing.T) {
	dir := t.TempDir()
	provider := `#!/bin/sh
case "$1" in
state) echo '{"outputs":[{"name":"DP-1","width":1280,"height":800,"scale":1,"focused":true}]}' ;;
*) echo '{"name":"fake","instance":"t"}' ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ryoku-wm-fake"), []byte(provider), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("XDG_RUNTIME_DIR", dir)
	var shown []voiceMarks
	asked := ""
	origShow, origControls := showMarks, shellControls
	t.Cleanup(func() { showMarks, shellControls = origShow, origControls })
	showMarks = func(m voiceMarks) error { shown = append(shown, m); return nil }
	shellControls = func(output string) [][4]int {
		asked = output
		return [][4]int{{8, 4, 40, 24}, {1060, 48, 90, 40}}
	}
	if _, err := showNumbers(context.Background(), &voiceRun{client: wm.OpenNamed("fake")}, nil); err != nil {
		t.Fatal(err)
	}
	if asked != "DP-1" || len(shown) != 1 || shown[0].Output != "DP-1" {
		t.Fatalf("asked %q, shown %+v", asked, shown)
	}
	want := []voiceMark{{N: 1, X: 8, Y: 4, W: 40, H: 24}, {N: 2, X: 1060, Y: 48, W: 90, H: 40}}
	if !slices.Equal(shown[0].Marks, want) {
		t.Fatalf("marks %+v", shown[0].Marks)
	}
}

// An agent points at what it means: screenshot pixels become the output's
// logical pixels, a note needs words, and an unknown shape is refused.
func TestAnnotateDrawsInOutputPixels(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	dir, _ := agentRuntime()
	shot := capture{Output: "DP-1", Width: 1920, Height: 1080, ImageWidth: 3840, ImageHeight: 2160, Scale: 2}
	body, _ := json.Marshal(shot)
	if err := os.WriteFile(filepath.Join(dir, "screen.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	var drawn []agentNote
	erased := false
	draw, erase := drawNote, eraseNotes
	t.Cleanup(func() { drawNote, eraseNotes = draw, erase })
	drawNote = func(n agentNote) error { drawn = append(drawn, n); return nil }
	eraseNotes = func() error { erased = true; return nil }

	if _, err := annotate(context.Background(), []string{"circle", "200", "100", "60", "40", ""}); err != nil {
		t.Fatal(err)
	}
	if want := (agentNote{Output: "DP-1", Kind: "circle", X: 100, Y: 50, W: 30, H: 20}); len(drawn) != 1 || !reflect.DeepEqual(drawn[0], want) {
		t.Errorf("drew %+v, want %+v", drawn, want)
	}
	if _, err := annotate(context.Background(), []string{"note", "0", "0", "0", "0", ""}); err == nil {
		t.Error("a note without words must be refused")
	}
	if _, err := annotate(context.Background(), []string{"star", "0", "0", "10", "10", ""}); err == nil {
		t.Error("an unknown shape must be refused")
	}
	if _, err := clearNotes(context.Background(), nil); err != nil || !erased {
		t.Errorf("clear: %v, erased %v", err, erased)
	}
}

// Steps, handwriting and pen strokes reach the shell in the output's logical
// pixels, and each refuses what it cannot draw.
func TestAnnotateNewKinds(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	dir, _ := agentRuntime()
	body, _ := json.Marshal(capture{Output: "DP-1", Width: 1920, Height: 1080, ImageWidth: 3840, ImageHeight: 2160, Scale: 2})
	if err := os.WriteFile(filepath.Join(dir, "screen.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	var drawn []agentNote
	draw := drawNote
	t.Cleanup(func() { drawNote = draw })
	drawNote = func(n agentNote) error { drawn = append(drawn, n); return nil }

	for _, note := range []agentNote{
		{Kind: "step", N: 2, X: 200, Y: 100, W: 60, H: 40, Text: "Search"},
		{Kind: "write", X: 400, Y: 300, W: 600, Size: 52, Text: "Press this last"},
		{Kind: "pen", Points: [][2]int{{100, 100}, {300, 50}, {200, 400}}},
		{Kind: "box", X: 0, Y: 0, W: 20, H: 20},
	} {
		if _, err := drawOnShot(note); err != nil {
			t.Fatalf("%s: %v", note.Kind, err)
		}
	}
	want := []agentNote{
		{Output: "DP-1", Kind: "step", N: 2, X: 100, Y: 50, W: 30, H: 20, Text: "Search"},
		{Output: "DP-1", Kind: "write", X: 200, Y: 150, W: 300, Size: 26, Text: "Press this last"},
		{Output: "DP-1", Kind: "pen", X: 50, Y: 25, W: 100, H: 175, Points: [][2]int{{50, 50}, {150, 25}, {100, 200}}},
		{Output: "DP-1", Kind: "box", W: 10, H: 10},
	}
	if !reflect.DeepEqual(drawn, want) {
		t.Errorf("drew %+v\nwant %+v", drawn, want)
	}
	raw, _ := json.Marshal(drawn[1])
	if string(raw) != `{"output":"DP-1","kind":"write","x":200,"y":150,"w":300,"h":0,"text":"Press this last","size":26}` {
		t.Errorf("write JSON %s", raw)
	}
	for _, bad := range []agentNote{{Kind: "step", Text: "no number"}, {Kind: "write"}, {Kind: "pen", Points: [][2]int{{1, 1}}},
		{Kind: "pen", Points: make([][2]int, 401)}} {
		if _, err := drawOnShot(bad); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
}

// The owner clears what was drawn by voice, and writes words on the screen
// without typing them into the app.
func TestVoiceClearsAndWritesNotes(t *testing.T) {
	for _, said := range []string{"clear that", "erase the circle", "clear the screen", "remove the drawings"} {
		rule, _, ok := findVoiceRule(said)
		if !ok || rule.run == nil {
			t.Fatalf("%q matched no rule", said)
		}
		erased := false
		erase := eraseNotes
		eraseNotes = func() error { erased = true; return nil }
		_, err := rule.run(context.Background(), &voiceRun{}, nil)
		eraseNotes = erase
		if err != nil || !erased {
			t.Errorf("%q did not clear: %v", said, err)
		}
	}
	rule, m, ok := findVoiceRule("write Meeting at 5 on the screen")
	if !ok || m[len(m)-1] != "Meeting at 5" {
		t.Fatalf("write on screen -> %q, %v", m, ok)
	}
	if typed, _, _ := findVoiceRule("write hello"); typed.pattern == rule.pattern {
		t.Error("plain write must still type into the app")
	}
}

// Recording a demo, the agent circled a word two to the left of the year it
// meant: it guessed from the screenshot. annotate's find boxes the thing first.
func TestAnnotateFindsWhatToMark(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	dir, _ := agentRuntime()
	body, _ := json.Marshal(capture{Output: "DP-1", Width: 1920, Height: 1080, ImageWidth: 1920, ImageHeight: 1080, Scale: 1})
	if err := os.WriteFile(filepath.Join(dir, "screen.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	var drawn []agentNote
	draw, find := drawNote, findToMark
	t.Cleanup(func() { drawNote, findToMark = draw, find })
	drawNote = func(n agentNote) error { drawn = append(drawn, n); return nil }
	var asked string
	findToMark = func(_ context.Context, what string) (int, int, int, int, error) {
		asked = what
		return 737, 284, 94, 39, nil
	}
	for _, tool := range mcpTools() {
		if tool.Name == "annotate" {
			if _, err := tool.run(context.Background(), map[string]any{"kind": "circle", "x": 10.0, "y": 10.0, "find": "the year 1991"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if asked != "the year 1991" || len(drawn) != 1 || drawn[0].X != 737 || drawn[0].Y != 284 || drawn[0].W != 94 || drawn[0].H != 39 {
		t.Errorf("asked %q, drew %+v", asked, drawn)
	}
	// a listed control needs no search: its own box is used, and one out of view is refused
	ui, _ := json.Marshal(savedUI{Refs: map[string]uiRef{"e4": {Box: []int{346, 60, 588, 34}}, "e5": {}}})
	if err := os.WriteFile(filepath.Join(dir, "ui.json"), ui, 0o600); err != nil {
		t.Fatal(err)
	}
	asked, drawn = "", nil
	for _, tool := range mcpTools() {
		if tool.Name == "annotate" {
			if _, err := tool.run(context.Background(), map[string]any{"kind": "box", "ref": "e4", "find": "the name", "text": "Your name"}); err != nil {
				t.Fatal(err)
			}
			if _, err := tool.run(context.Background(), map[string]any{"kind": "box", "ref": "e5"}); err == nil {
				t.Error("drew around a control that is out of view")
			}
		}
	}
	if asked != "" || len(drawn) != 1 || drawn[0].X != 346 || drawn[0].Y != 60 || drawn[0].W != 588 || drawn[0].H != 34 {
		t.Errorf("asked %q, drew %+v", asked, drawn)
	}
}

// Recording a demo, the agent wrote two notes in a row and the second landed on
// the first: both were placed on the same screenshot, which showed neither.
func TestTwoNotesInARowDoNotOverlap(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := setAgentSetting("computer_use", "true"); err != nil {
		t.Fatal(err)
	}
	dir, _ := agentRuntime()
	page := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	draw.Draw(page, page.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	shotPath := filepath.Join(dir, "page.png")
	f, _ := os.Create(shotPath)
	if err := png.Encode(f, page); err != nil {
		t.Fatal(err)
	}
	f.Close()
	body, _ := json.Marshal(capture{Path: shotPath, Output: "DP-1", Width: 1200, Height: 800, ImageWidth: 1200, ImageHeight: 800, Scale: 1})
	if err := os.WriteFile(filepath.Join(dir, "screen.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	var drawn []agentNote
	draw0 := drawNote
	t.Cleanup(func() { drawNote = draw0; inked.rects = nil })
	drawNote = func(n agentNote) error { drawn = append(drawn, n); return nil }
	for _, text := range []string{"Latest releases", "niri v26.04"} {
		if _, err := drawOnShot(agentNote{Kind: "write", X: 600, Y: 300, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	a, b := textBox(drawn[0], 30), textBox(drawn[1], 30)
	if a.Overlaps(b) {
		t.Errorf("the second note %v lands on the first %v", b, a)
	}
}

// A circle drawn before a scroll was left over other words once the page moved.
func TestScrollWipesTheMarks(t *testing.T) {
	erase := eraseNotes
	t.Cleanup(func() { eraseNotes = erase })
	erased := 0
	eraseNotes = func() error { erased++; return nil }
	inked.rects = []image.Rectangle{image.Rect(0, 0, 10, 10)}
	if err := scrolled(errors.New("no wheel")); err == nil || erased != 0 {
		t.Fatalf("a failed scroll moved nothing and must keep the marks: erased %d", erased)
	}
	if err := scrolled(nil); err != nil || erased != 1 || len(inked.rects) != 0 {
		t.Errorf("after a scroll: err %v, erased %d, notes left %d", err, erased, len(inked.rects))
	}
}
