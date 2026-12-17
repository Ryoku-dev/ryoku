package agentdesktop

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Near words on one line join; a wide gap, a new line, a guess and a lone
// mark do not.
func TestScreenLinesGroupsWhatCanBeClicked(t *testing.T) {
	row := func(block, line, x, y, w, h, conf, text string) string {
		return strings.Join([]string{"5", "1", block, "1", line, "1", x, y, w, h, conf, text}, "\t")
	}
	tsv := strings.Join([]string{
		"level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext",
		"4\t1\t1\t1\t1\t0\t10\t10\t300\t20\t-1\t",
		row("1", "1", "10", "10", "40", "20", "96", "Now"),
		row("1", "1", "58", "12", "60", "18", "91", "Playing"),
		row("1", "1", "300", "10", "50", "20", "95", "Pause"),
		row("1", "2", "10", "50", "40", "20", "30", "Ghost"),
		row("1", "2", "60", "50", "10", "20", "90", "|"),
		row("2", "1", "10", "90", "70", "20", "88", "Library"),
	}, "\n")
	got := screenLines([]byte(tsv))
	want := []screenLine{
		{"Now Playing", []int{10, 10, 108, 20}},
		{"Pause", []int{300, 10, 50, 20}},
		{"Library", []int{10, 90, 70, 20}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

// Text read from the screen has no accessibility object, so only a click
// can reach it.
func TestScreenTextOnlyClicks(t *testing.T) {
	_, err := clickScreenText(context.Background(), "set", "e3", uiRef{Box: []int{1, 2, 3, 4}})
	if err == nil || !strings.Contains(err.Error(), "only be clicked") {
		t.Fatalf("set on screen text: %v", err)
	}
}

// Filming a demo, Jev boxed "ds was a computer science" for Linus Torvalds and
// "On 25" for the year 1991. The words read off the screen put the mark on them,
// the nearest of their places winning.
func TestFindSnapsOntoTheNamedWords(t *testing.T) {
	w := func(text, line string, l, top, r, b int) screenWord {
		return screenWord{text, line, [4]int{l, top, r, b}}
	}
	words := []screenWord{
		w("Linus", "1", 824, 288, 846, 295), // the infobox, far from the guess
		w("Torvalds", "1", 850, 288, 890, 295),
		w("In", "2", 316, 328, 328, 336), w("1991,", "2", 332, 328, 354, 336),
		w("Linus", "2", 361, 329, 384, 336), w("Torvalds", "2", 390, 328, 428, 336),
		w("On", "3", 470, 343, 484, 351), w("25", "3", 488, 343, 500, 351),
		w("August", "3", 504, 343, 540, 351), w("1991,", "3", 544, 343, 566, 351),
		w("version", "4", 600, 380, 640, 388), w("0.02.21120", "4", 644, 380, 694, 388),
		w("Linuses", "5", 380, 400, 420, 408),
	}
	for _, c := range []struct {
		find string
		near [4]int
		want [4]int
	}{
		{"the name Linus Torvalds in the History section", [4]int{380, 325, 560, 350}, [4]int{361, 328, 428, 336}},
		{`the year "1991" in "On 25 August 1991"`, [4]int{455, 340, 520, 356}, [4]int{544, 343, 566, 351}},
		{`the version number "0.02"`, [4]int{560, 370, 700, 400}, [4]int{644, 380, 694, 388}},
	} {
		got, ok := snapToWords(words, labelOf(c.find), c.near)
		if !ok || got != c.want {
			t.Errorf("%s: got %v %v, want %v", c.find, got, ok, c.want)
		}
	}
	// a Calc cell cuts a long title short, and the dash is a mark of its own
	cells := []screenWord{
		w("Niri", "6", 100, 500, 120, 508), w("Linux", "6", 124, 500, 150, 508), w("Window", "6", 154, 500, 190, 508),
		w("Niri", "7", 100, 516, 120, 524), w("–", "7", 123, 516, 128, 524), w("A", "7", 131, 516, 137, 524), w("scrolla", "7", 140, 516, 176, 524),
	}
	if got, ok := snapToWords(cells, labelOf(`"Niri – A scrollable-tiling Wayland compositor" in Calc`), [4]int{90, 480, 200, 500}); !ok || got != [4]int{100, 516, 137, 524} {
		t.Errorf("cut-off title: got %v %v", got, ok)
	}
	if _, ok := snapToWords(words, "Linu", [4]int{0, 0, 10, 10}); ok {
		t.Error("part of a word is not the word")
	}
	if _, ok := snapToWords(words, "Hurd", [4]int{0, 0, 10, 10}); ok {
		t.Error("words that are not on screen leave the guess alone")
	}
}

// Small print is read from a copy twice the size: the infobox's "0.02" was
// missed at the agent's scale. Each pixel becomes a 2x2 block.
func TestWordsAreReadFromADoubledCopy(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	src.SetGray(2, 1, color.Gray{Y: 200})
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	f, _ := os.Create(from)
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := doubled(from, to); err != nil {
		t.Fatal(err)
	}
	in, _ := os.Open(to)
	defer in.Close()
	big, err := png.Decode(in)
	if err != nil {
		t.Fatal(err)
	}
	if b := big.Bounds(); b.Dx() != 6 || b.Dy() != 4 {
		t.Fatalf("size %v", b)
	}
	for _, p := range []image.Point{{4, 2}, {5, 2}, {4, 3}, {5, 3}} {
		if g := color.GrayModel.Convert(big.At(p.X, p.Y)).(color.Gray); g.Y != 200 {
			t.Errorf("pixel %v = %d, want 200", p, g.Y)
		}
	}
	if g := color.GrayModel.Convert(big.At(3, 3)).(color.Gray); g.Y != 0 {
		t.Errorf("pixel 3,3 = %d, want 0", g.Y)
	}
}
