package agentdesktop

import (
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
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

// A link around a photo was not listed, and a yes for one photo deleted the
// next: the colours tell them apart, and a caret does not.
func TestColoursTellOnePhotoFromAnother(t *testing.T) {
	draw := func(photo color.Color, caret bool) string {
		img := image.NewRGBA(image.Rect(0, 0, 400, 300))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		for y := 100; y < 180; y++ {
			for x := 100; x < 180; x++ {
				img.Set(x, y, photo)
			}
		}
		if caret {
			for y := 20; y < 36; y++ {
				img.Set(60, y, color.Black)
			}
		}
		for x := range 90 { // beside the window
			img.Set(x, 5, photo)
		}
		path := filepath.Join(t.TempDir(), "a.png")
		f, _ := os.Create(path)
		_ = png.Encode(f, img)
		f.Close()
		colors, err := colorsOf(capture{Path: path, Window: []int{40, 10, 320, 280}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := base64.StdEncoding.DecodeString(colors)
		return string(raw)
	}
	far := func(a, b string) (n int) {
		for i := range len(a) {
			if d := int(a[i]) - int(b[i]); d > 24 || d < -24 {
				n++
			}
		}
		return n
	}
	teal, red := color.RGBA{0, 128, 128, 255}, color.RGBA{255, 99, 71, 255}
	if len(draw(teal, false)) != 8*7*3 {
		t.Errorf("%d bytes", len(draw(teal, false)))
	}
	if far(draw(teal, false), draw(red, false)) == 0 || far(draw(teal, false), draw(teal, true)) != 0 {
		t.Error("the photo or the caret is judged wrong")
	}
}
