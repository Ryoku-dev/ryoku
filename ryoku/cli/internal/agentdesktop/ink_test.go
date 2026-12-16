package agentdesktop

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

// The owner found pale notes over busy pages hard to see: the pen must
// stand out on what is under it, and words must not sit on other words.
func TestNotePenStandsOut(t *testing.T) {
	if ink, _ := penFor(1); ink != "#d92d2d" {
		t.Errorf("on a white page the pen is %s, want red", ink)
	}
	if ink, _ := penFor(0.01); hexLuminance(ink) < 0.4 {
		t.Errorf("on a dark page the pen is %s, want a light one", ink)
	}
	for _, bg := range []float64{0, 0.05, 0.2, 0.5, 1} {
		ink, _ := penFor(bg)
		if contrast(hexLuminance(ink), bg) < 4 {
			t.Errorf("pen %s on background %.2f has contrast %.1f", ink, bg, contrast(hexLuminance(ink), bg))
		}
	}
}

func TestWrittenNoteMovesOffText(t *testing.T) {
	// a white page: the left half is lines of "text", the right half is empty
	img := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for y := 0; y < 800; y += 6 {
		for x := 0; x < 600; x += 3 {
			img.Set(x, y, color.Black)
		}
	}
	note := agentNote{Kind: "write", X: 100, Y: 300, Text: "old CPUs are fine", W: 300}
	if !placeAndInk(img, &note, 1) {
		t.Fatal("a note on text should move")
	}
	if note.X < 600 {
		t.Errorf("moved to %d,%d, still over the text", note.X, note.Y)
	}
	if note.Ink != "#d92d2d" {
		t.Errorf("pen %s on the white half, want red", note.Ink)
	}
	calm := agentNote{Kind: "write", X: 700, Y: 300, Text: "fine here", W: 300}
	if placeAndInk(img, &calm, 1) || calm.X != 700 || calm.Y != 300 {
		t.Errorf("a note on a clear spot moved to %d,%d", calm.X, calm.Y)
	}
}

// Recording a demo, a four-line note near the bottom ran off the screen: the
// size guess ignored its newlines and nothing kept it inside.
func TestWrittenNoteStaysOnScreen(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	note := agentNote{Kind: "write", X: 1000, Y: 650, Text: "Latest releases\nniri: v26.04\nHyprland: v0.57.2\nSway: 1.12", W: 0}
	placeAndInk(img, &note, 1)
	box := textBox(note, 30)
	if !box.In(img.Bounds()) {
		t.Errorf("the note covers %v, off the %v screen", box, img.Bounds())
	}
	if lines := textBox(agentNote{Text: "a\nb\nc"}, 30).Dy(); lines < 3*45 {
		t.Errorf("three lines measure %d px tall", lines)
	}
}
