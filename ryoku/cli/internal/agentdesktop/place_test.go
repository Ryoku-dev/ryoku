package agentdesktop

import (
	"fmt"
	"slices"
	"testing"

	wm "ryoku-wm"
)

// a wallpaper, a bar and two tiles of one size, with text in them
func tiledPicture() []byte {
	const width, height = 1280, 800
	frame := []byte(fmt.Sprintf("P6\n%d %d\n255\n", width, height))
	seed := uint32(7)
	for y := range height {
		for x := range width {
			seed = seed*1664525 + 1013904223
			v := byte(40 + x/32 + int(seed>>28))
			tile := y >= 44 && y < 788 && (x >= 12 && x < 634 || x >= 646 && x < 1268)
			if y < 32 {
				v = 20
			} else if tile {
				v = 240
				if y%30 < 10 && x%200 > 60 && seed>>31 == 1 {
					v = 10
				}
			}
			frame = append(frame, v, v, v)
		}
	}
	return frame
}

func TestTiledWindowsAreFoundInThePicture(t *testing.T) {
	pixels, width, height := readPPM(tiledPicture())
	spots := findTiles(pixels, width, height, 622, 744)
	if !slices.Equal(spots, [][2]int{{12, 44}, {646, 44}}) {
		t.Fatalf("tiles at %v", spots)
	}
	a := wm.Window{ID: "a", Width: 622, Height: 744, Column: 1, Row: 1}
	b := wm.Window{ID: "b", Width: 622, Height: 744, Column: 2, Row: 1}
	if x, y, ok := pickTile(spots, b, []wm.Window{b, a}); !ok || x != 646 || y != 44 {
		t.Errorf("second column at %d,%d %v", x, y, ok)
	}
	// a third column is off screen: the one in front says which two are shown
	c := wm.Window{ID: "c", Width: 622, Height: 744, Column: 3, Row: 1}
	a.FocusOrder, b.FocusOrder = 2, 1
	if x, _, ok := pickTile(spots, b, []wm.Window{c, b, a}); !ok || x != 12 {
		t.Errorf("with the third in front, the second is at %d %v", x, ok)
	}
	if _, _, ok := pickTile(spots, a, []wm.Window{c, b, a}); ok {
		t.Error("placed a window that is scrolled away")
	}
	b.FocusOrder, c.FocusOrder = 0, 1
	if _, _, ok := pickTile(spots, b, []wm.Window{b, c, a}); ok {
		t.Error("guessed between two answers")
	}
	if spots := findTiles(pixels, width, height, 500, 744); len(spots) != 0 {
		t.Errorf("found a window that is not there at %v", spots)
	}
}

func TestPicturesThatAreNotPictures(t *testing.T) {
	for _, frame := range []string{"", "P6", "P6\n9 9\n255\nshort", "P6\n-1 4\n255\n"} {
		if pixels, _, _ := readPPM([]byte(frame)); pixels != nil {
			t.Errorf("%q read as a picture", frame)
		}
	}
}
