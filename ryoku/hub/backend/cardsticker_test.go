package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Render independently of the scanner, including the quiet margin used in Studio.
func putSticker(t *testing.T, img draw.Image, at image.Point, unit int, d codedDesign) {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	putStickerLevels(img, at, unit, levels)
}

func putStickerLevels(img draw.Image, at image.Point, unit int, levels [][]int) {
	for row := range 37 {
		for col := range 37 {
			edge := min(row, col, 36-row, 36-col)
			dark := edge == 2
			if edge >= 4 {
				bit := (row-4)*29 + col - 4
				n := bit / 2
				if n < 414 {
					dark = (levels[n/138][n%138]&(2>>(bit%2)) != 0) != (bit%2 == 1)
				}
			}
			c := color.White
			if dark {
				c = color.Black
			}
			r := image.Rect(col*unit, row*unit, (col+1)*unit, (row+1)*unit).Add(at)
			draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
}

func TestStickerPlacementAndJPEG(t *testing.T) {
	d := codedDesign{kind: 2, threads: 16, ramGb: 46, refresh: 164, width: 2560, cardID: [8]byte{1, 2, 3}, name: "friend", gpu: "RTX 4060"}
	for _, tc := range []struct {
		size, at image.Point
		unit     int
	}{
		{image.Pt(630, 880), image.Pt(0, 0), 3},
		{image.Pt(1260, 1760), image.Pt(1038, 1538), 6},
		{image.Pt(960, 540), image.Pt(375, 141), 4},
		{image.Pt(256, 256), image.Pt(182, 0), 2},
	} {
		img := image.NewRGBA(image.Rectangle{Max: tc.size})
		putSticker(t, img, tc.at, tc.unit, d)
		pic, err := jpeg.Decode(bytes.NewReader(jpegOf(t, img, 72)))
		if err != nil {
			t.Fatal(err)
		}
		got, sticker, err := readSharedCard(pic)
		if err != nil || !sticker || got != d {
			t.Fatalf("%+v: %+v, %v", tc, got, err)
		}
	}
}

func TestStickerResizedTopEdge(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 240, 240))
	putSticker(t, img, image.Pt(20, 20), 3, codedDesign{name: "resized", cardID: [8]byte{1}})
	// The first scanline can lose a corner after a fractional resize.
	img.SetGray(26, 26, color.Gray{Y: 160})
	d, ok, err := readSharedCard(img)
	if err != nil || !ok || d.name != "resized" {
		t.Fatal(d, err)
	}
}

func TestStickerRejectsDamageAndAmbiguity(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 460, 260))
	d := codedDesign{cardID: [8]byte{1}, name: "first"}
	putSticker(t, img, image.Pt(0, 0), 4, d)
	d.cardID[0] = 2
	putSticker(t, img, image.Pt(240, 10), 4, d)
	if _, _, err := readSharedCard(img); !errors.Is(err, errMultipleCards) {
		t.Fatal(err)
	}
	draw.Draw(img, image.Rect(0, 40, 460, 140), image.Black, image.Point{}, draw.Src)
	if _, _, err := readSharedCard(img); err == nil {
		t.Fatal("accepted damaged codes")
	}
}

func TestStickerBinderKeepsWholePrintUnverified(t *testing.T) {
	setCardMachine(t)
	studioTestHome(t)
	img := image.NewRGBA(image.Rect(0, 0, 960, 540))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{120, 80, 20, 255}), image.Point{}, draw.Src)
	d := codedDesign{kind: 2, cardID: [8]byte{1, 2, 3, 4}, name: "friend", threads: 12, ramGb: 32}
	putSticker(t, img, image.Pt(780, 304), 4, d)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "print.png")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := addCard(path)
	if err != nil {
		t.Fatal(err)
	}
	cards, err := storedCards()
	if err != nil || len(cards) != 1 {
		t.Fatal(cards, err)
	}
	got := cards[0]
	if got.PrintRev == "" || got.PrintRev != entry.PrintRev || got.Verified || got.Hero.File != "" || got.HW.Threads != 12 || got.Name != d.name {
		t.Fatalf("%+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(cardsDir(), got.ID+".png"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := png.Decode(bytes.NewReader(raw))
	if err != nil || saved.Bounds() != img.Bounds() {
		t.Fatal("lost the original layout", err)
	}
}

func TestStudioStickerSettings(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Free")
	_, err := studioCommand([]string{"set", id, "card.sticker.enabled=true", "card.sticker.finish=prism", "card.sticker.details=true", "card.sticker.x=0.35", "card.sticker.y=1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil || p.Card.Sticker != (studioSticker{Finish: "prism", Enabled: true, Details: true, X: .35, Y: 1}) {
		t.Fatal(p.Card.Sticker, err)
	}
	p.Card.Sticker.Finish = "orbit"
	if err := studioTestSave(id, p); err != nil {
		t.Fatal("rejected round sticker", err)
	}
	p.Card.Sticker.Finish = "unknown"
	if err := studioTestSave(id, p); err == nil {
		t.Fatal("accepted unsupported finish")
	}
	p.Card.Sticker.Finish = "foil"
	p.Card.Sticker.X = -0.1
	if err := studioTestSave(id, p); err == nil {
		t.Fatal("accepted a clipped sticker")
	}
}
