package agentdesktop

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestClickRunsOnlyAPressingAction(t *testing.T) {
	for _, c := range []struct {
		names []string
		field bool
		want  int
	}{
		{[]string{"clipboard.copy", "menu.popup"}, false, -1}, // a GTK 4 check box
		{[]string{"clipboard.copy", "Click"}, false, 1},
		{[]string{"activate"}, true, -1}, // Enter in a text field
		{nil, false, -1},
	} {
		if got := pressAction(c.names, c.field); got != c.want {
			t.Errorf("pressAction(%q, %v) = %d, want %d", c.names, c.field, got, c.want)
		}
	}
}

func TestReadingDropsRepeats(t *testing.T) {
	snap := uiSnapshot{Refs: map[string]uiRef{"e1": {}, "e2": {}, "e3": {}, "e4": {}, "e5": {}, "e6": {}}, Elements: []uiElement{
		{Ref: "e1", Role: "label", Name: "Email", Depth: 1},
		{Ref: "e2", Role: "text box", Name: "Email", Depth: 1},
		{Ref: "e3", Role: "list item", Depth: 1},
		{Ref: "e4", Role: "label", Name: "Track 01", Depth: 2},
		{Ref: "e5", Role: "button", Name: "Play", Depth: 2},
		{Ref: "e6", Role: "list item", Depth: 1}, // nothing under it: the only way to pick that row
	}}
	snap.dropRepeats()
	var got string
	for _, el := range snap.Elements {
		got += el.Ref
	}
	if got != "e2e4e5e6" || len(snap.Refs) != 4 {
		t.Errorf("kept %s with %d refs", got, len(snap.Refs))
	}
}

func TestWaitUntilStill(t *testing.T) {
	old := stillFrame
	defer func() { stillFrame = old }()
	frames := 0
	// moves for three frames, then only a caret blinks
	stillFrame = func(context.Context, wm.Output) []byte {
		frames++
		body := make([]byte, 26000)
		if frames <= 3 {
			for i := range body {
				body[i] = byte(frames)
			}
		} else if frames%2 == 0 {
			body[0] = 9
		}
		return body
	}
	waitUntilStill(context.Background(), wm.Output{})
	if frames != 5 {
		t.Errorf("settled after %d frames, want 5", frames)
	}
	stillFrame = func(context.Context, wm.Output) []byte { frames++; return []byte{byte(frames)} }
	began := time.Now()
	waitUntilStill(context.Background(), wm.Output{})
	if took := time.Since(began); took > stillMax+4*stillGap {
		t.Errorf("a video held the look for %v", took)
	}
}

func TestShadowInset(t *testing.T) {
	window := wm.Window{Width: 624, Height: 700}
	for _, c := range []struct {
		frame  []int
		dx, dy int
	}{{[]int{0, 0, 644, 720}, 10, 10}, {[]int{0, 0, 624, 700}, 0, 0}, {[]int{0, 0, 300, 200}, 0, 0}, {nil, 0, 0}} {
		if dx, dy := shadowInset(c.frame, window); dx != c.dx || dy != c.dy {
			t.Errorf("shadowInset(%v) = %d, %d", c.frame, dx, dy)
		}
	}
}

func TestATitleBarAloneIsNotAReading(t *testing.T) {
	windows := []lookWindow{{ID: "5", Title: "Backup"}}
	bar := []uiElement{{Role: "label", Name: "Backup"}, {Role: "button", Name: "Close"}, {Role: "icon"}}
	if !onlyFrame(bar, windows, "5") || onlyFrame(append(bar, uiElement{Role: "button", Name: "Skip"}), windows, "5") {
		t.Error("a window that lists only its title bar needs a picture, one with a button does not")
	}
}

// Firefox gives a paragraph's words only as the paragraph's own text, while
// Chromium puts them in a child that is listed already.
func TestAPageParagraphIsListedOnce(t *testing.T) {
	alone := &uiNode{role: "paragraph", name: "Price: 128 EUR", prose: true, states: map[int]bool{}}
	if !alone.listed() || alone.name != "Price: 128 EUR" {
		t.Error("a paragraph with its own words is not listed")
	}
	twice := &uiNode{role: "paragraph", name: "Price: 128 EUR", prose: true, states: map[int]bool{}, kids: []*uiNode{{role: "static"}}}
	if twice.listed() {
		t.Error("the same words are listed twice")
	}
}

// With 300 links in view the focused password field was not listed, and the
// agent typed there.
func TestALongPageKeepsWhatMatters(t *testing.T) {
	snap := uiSnapshot{Refs: map[string]uiRef{}}
	add := func(el uiElement) {
		el.Ref = fmt.Sprintf("e%d", len(snap.Elements)+1)
		snap.Refs[el.Ref] = uiRef{}
		snap.Elements = append(snap.Elements, el)
	}
	add(uiElement{Role: "document web", Name: "Shop"})
	for range 200 {
		add(uiElement{Role: "link", Name: "above", Off: true})
	}
	for range 298 {
		add(uiElement{Role: "link", Name: "in view"})
	}
	add(uiElement{Role: "password text"})
	add(uiElement{Role: "button", Name: "below", Off: true})
	snap.shorten()
	count := map[string]int{}
	for _, el := range snap.Elements {
		count[el.Role+el.Name]++
	}
	if !snap.cut || len(snap.Elements) != uiElementLimit || len(snap.Refs) != uiElementLimit || count["linkin view"] != 298 || count["password text"] != 1 || count["document webShop"] != 1 {
		t.Errorf("kept %v, cut %v", count, snap.cut)
	}
	add(uiElement{Role: "link", Name: "in view"})
	snap.shorten()
	if last := snap.Elements[len(snap.Elements)-1]; last.Role != "password text" || len(snap.Elements) != uiElementLimit {
		t.Errorf("the field with the focus went, %v is last", last)
	}
	files := uiSnapshot{Refs: map[string]uiRef{}}
	for range 400 {
		files.Elements = append(files.Elements, uiElement{Role: "table cell", Name: "a file out of view"})
	}
	files.Elements = append(files.Elements, uiElement{Role: "button", Name: "Cancel", Box: []int{5, 5, 90, 30}}, uiElement{Role: "button", Name: "Save", Box: []int{100, 5, 90, 30}})
	if files.shorten(); files.Elements[len(files.Elements)-1].Name != "Save" || len(files.Elements) != uiElementLimit {
		t.Error("the files of a folder pushed Save out")
	}
	short := uiSnapshot{Elements: []uiElement{{Role: "button"}}}
	if short.shorten(); short.cut {
		t.Error("a short window is called cut")
	}
}

func TestClipboardSumTellsWhatElseIsOffered(t *testing.T) {
	types, html := "text/plain\ntext/plain;charset=utf-8\nTEXT\nSTRING\nUTF8_STRING\n", ""
	old := wlPaste
	t.Cleanup(func() { wlPaste = old })
	wlPaste = func(_ context.Context, args ...string) []byte {
		switch {
		case args[0] == "--list-types":
			return []byte(types)
		case slices.Contains(args, "text/html"):
			return []byte(html)
		}
		return []byte("echo fine")
	}
	want := fmt.Sprintf("%x", sha256.Sum256([]byte("echo fine")))
	if got := clipboardSum(context.Background()); got != want {
		t.Errorf("plain text gives %s", got)
	}
	types, html = types+"text/html\n", "<b>rm</b>"
	first := clipboardSum(context.Background())
	html = "<b>ls</b>"
	if first == want || clipboardSum(context.Background()) == first {
		t.Error("other words beside the plain ones went unseen")
	}
}

// GTK 4 calls its alerts "alert dialog", and a dialog that is not known is not
// judged as one.
func TestEveryDialogIsKnownAsOne(t *testing.T) {
	for _, role := range []string{"alert dialog", "message box", "file chooser"} {
		if known := roleAlias[role]; known != "dialog" && known != "alert" {
			t.Errorf("%s is read as %q", role, known)
		}
	}
	for role, known := range roleAlias {
		if !slices.Contains(actionableRoles, known) {
			t.Errorf("%s becomes %s, which is not listed", role, known)
		}
	}
	// what Qt 6 and GTK 3 really say, by name and number
	for _, c := range []struct {
		name   string
		number uint32
		want   string
	}{{"push button", 43, "button"}, {"alert message", 2, "alert"}, {"popup menu", 41, "menu"}, {"web document", 95, "document web"},
		{"spin box", 52, "spin button"}, {"button with drop down", 43, "button"}, {"search box", 79, "search box"}, {"text", 40, "password text"}, {"filler", 20, "filler"}} {
		if got := roleOf(c.name, c.number); got != c.want {
			t.Errorf("%s (%d) is read as %q, not %q", c.name, c.number, got, c.want)
		}
	}
}

// An owner can lock with another program than Ryoku's own.
func TestAnyLockScreenHoldsAgentsBack(t *testing.T) {
	procDir = t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	defer func() { procDir, lockSeen.at = "/proc", time.Time{} }()
	for i, name := range []string{"bash", "hyprlock"} {
		dir := filepath.Join(procDir, strconv.Itoa(100+i))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		lockSeen.at = time.Time{}
		if got := secureOpen(); got != (name == "hyprlock") {
			t.Errorf("with %s running, held is %v", name, got)
		}
	}
}
