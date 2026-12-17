package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func photographedCard(t *testing.T, d codedDesign, dark bool) string {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	paper, ink := color.RGBA{238, 232, 224, 255}, color.RGBA{52, 48, 43, 255}
	if dark {
		paper, ink = ink, paper
	}
	card := drawCard(levels, 2, paper, ink)
	if !dark {
		// Defocus spreads ink into the gaps between ticks on a photographed screen.
		for _, v := range rulerY {
			for y := int(2 * v); y < int(2*v)+20; y++ {
				row := append([]byte(nil), card.Pix[y*card.Stride:(y+1)*card.Stride]...)
				for x := 8; x < len(row)-8; x++ {
					card.Pix[y*card.Stride+x] = byte((int(row[x-8]) + int(row[x-4]) + int(row[x]) + int(row[x+4]) + int(row[x+8])) / 5)
				}
			}
		}
	}
	photo := image.NewRGBA(image.Rect(0, 0, 1520, 2112))
	// A tilted screen in a larger photograph, with horizontal and vertical perspective.
	for y := range photo.Bounds().Dy() {
		for x := range photo.Bounds().Dx() {
			xx, yy := float64(x-760), float64(y-1056)
			depth := 1 + xx*.000072 - yy*.00004
			u, v := 630+(xx+.082*yy)/depth, 880+(yy-.076*xx)/depth
			c := card.RGBAAt(int(u), int(v))
			if c.A == 0 {
				c = color.RGBA{97, 79, 42, 255}
			}
			photo.SetRGBA(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, jpegOf(t, photo, 85), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCardsScanPhoto(t *testing.T) {
	owner := setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d := codedDesign{kind: 2, cardID: [8]byte{6, 5, 4, 3, 2, 1}, name: "Rei", tagline: "One more turn", threads: 24, ramGb: 32, refresh: 144, width: 2560}
	// The later codes once split or lost a tick in this photo and were refused.
	scans := []struct {
		id   [8]byte
		dark bool
	}{
		{d.cardID, true}, {d.cardID, false},
		{[8]byte{187, 17, 109, 192, 195, 127, 168, 39}, true}, {[8]byte{107, 224, 0, 198, 42, 39, 195, 216}, true},
		{[8]byte{196, 199, 94, 103, 125, 7, 211, 134}, false}, {[8]byte{128, 174, 252, 25, 75, 228, 183, 147}, false},
	}
	for _, scan := range scans {
		d, dark := d, scan.dark
		d.cardID = scan.id
		path := photographedCard(t, d, dark)
		out := captureStdout(t, func() {
			if err := runCards([]string{"scan", path}); err != nil {
				t.Fatal(err)
			}
		})
		var entry binderCard
		if err := json.Unmarshal([]byte(out), &entry); err != nil {
			t.Fatal(err)
		}
		got, err := decodeLevels(entry.Levels)
		if err != nil || got != d {
			t.Fatalf("got %+v, %v", got, err)
		}
		b, err := os.ReadFile(entry.Hero.File)
		if err != nil {
			t.Fatal(err)
		}
		hero, err := decodePictureLocal(b)
		if err != nil {
			t.Fatal(err)
		}
		r, g, _, _ := hero.At(10, 10).RGBA()
		if r>>8 < 155 || g>>8 > 75 || hero.Bounds().Dx() != 1120 || hero.Bounds().Dy() != 780 {
			t.Fatalf("wrong picture crop %v", hero.Bounds())
		}
	}
	data, err := os.ReadFile(photographedCard(t, d, true))
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodePictureLocal(data)
	if err != nil {
		t.Fatal(err)
	}
	cropped := img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(image.Rect(0, 800, 1520, 2112))
	if _, _, err := scanCard(cropped); err == nil {
		t.Fatal("accepted code cut out of a photo")
	}
	d.cardID = owner
	if err := runCards([]string{"scan", photographedCard(t, d, true)}); err == nil || !strings.Contains(err.Error(), "your own card") {
		t.Fatalf("own card refusal = %v", err)
	}
	cards, err := storedCards()
	if err != nil || len(cards) != len(scans)-1 {
		t.Fatalf("got %d cards, %v", len(cards), err)
	}
}

func TestCardsScanOriginal(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	d := codedDesign{cardID: [8]byte{1, 2, 3}, name: "Yu"}
	for _, format := range []string{"png", "jpg", "gif"} {
		entry, err := importCard(sharedCard(t, d, format), true)
		if err != nil || entry.Name != d.name {
			t.Fatalf("%s scan returned %q, %v", format, entry.Name, err)
		}
	}
}

func TestScanSmallDisplay(t *testing.T) {
	want := codedDesign{cardID: [8]byte{4, 3, 2, 1}, name: "Aria", tagline: "See you", threads: 12}
	levels, err := encodeLevels(want)
	if err != nil {
		t.Fatal(err)
	}
	card := drawCard(levels, 1.12, color.RGBA{23, 17, 16, 255}, color.RGBA{219, 218, 212, 255})
	photo := image.NewRGBA(card.Bounds().Inset(-70).Add(image.Pt(70, 70)))
	draw.Draw(photo, card.Bounds().Add(image.Pt(70, 70)), card, image.Point{}, draw.Src)
	src, err := decodePictureLocal(jpegOf(t, photo, 86))
	if err != nil {
		t.Fatal(err)
	}
	_, got, err := scanCard(src)
	if err != nil || got != want {
		t.Fatalf("small card returned %q, %v", got.name, err)
	}
}

// On narrow photographed ticks a camera's resampler can split a single
// stroke into two around the midpoint between paper and ink.
func TestScanCameraRinging(t *testing.T) {
	want := codedDesign{cardID: [8]byte{1, 2, 4, 8, 16, 32, 64, 128}, name: "Azusa", tagline: "Waves across the bay", threads: 16, ramGb: 32, refresh: 120}
	levels, err := encodeLevels(want)
	if err != nil {
		t.Fatal(err)
	}
	card := drawCard(levels, 1.25, color.RGBA{20, 20, 20, 255}, color.RGBA{160, 160, 160, 255})
	for _, y0 := range rulerY {
		for _, tick := range []int{18, 66, 111} {
			x := int((rulerX + float64(tick)*rulerPitch) * 1.25)
			y := int(1.25 * y0)
			for j := y; j < y+4; j++ {
				card.Set(x+1, j, color.Gray{Y: 80})
				card.Set(x+2, j, color.Gray{Y: 106})
			}
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 960, 1280))
	draw.Draw(img, card.Bounds().Add(image.Pt(86, 90)), card, image.Point{}, draw.Src)
	photo, err := decodePictureLocal(jpegOf(t, img, 93))
	if err != nil {
		t.Fatal(err)
	}
	_, d, err := scanCard(photo)
	if err != nil || d != want {
		t.Fatalf("ringing at camera resolution returned %q, %v", d.name, err)
	}
}
