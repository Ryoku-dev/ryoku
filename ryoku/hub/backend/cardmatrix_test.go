package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"math"
	"os/exec"
	"testing"
)

func matrixTestPayload(n int) []byte {
	p := make([]byte, n)
	copy(p, playableMagic)
	for i := 4; i < n; i++ {
		p[i] = byte(i*13 + i/7)
	}
	return p
}

func TestMatrixChat(t *testing.T) {
	for _, tc := range []struct {
		width, height, n int
		stamp            studioSticker
	}{
		{630, 880, 284, studioSticker{Back: true, Finish: "orbit"}},
		{630, 880, 173, studioSticker{X: .38, Y: .09, Finish: "foil", Color: "#ff5e11"}},
		{630, 880, 159, studioSticker{X: 1, Y: 0, Finish: "prism", Color: "#ffffff", Large: true}},
		{630, 880, 284, studioSticker{X: 0, Y: 1, Finish: "plain"}},
		{1260, 1760, 284, studioSticker{Hidden: true, Color: "#16113a"}},
	} {
		img := image.NewNRGBA(image.Rect(8, 6, tc.width+8, tc.height+6))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{43, 26, 75, 255}), image.Point{}, draw.Src)
		want := matrixTestPayload(tc.n)
		if err := paintMatrix(img, want, tc.stamp); err != nil {
			t.Fatal(err)
		}
		check := func(label string, pic image.Image) {
			t.Helper()
			got, err := readMatrix(pic)
			if err != nil || !bytes.Equal(want, got) {
				t.Errorf("%s %d %s %v: %v", label, tc.width, tc.stamp.Finish, pic.Bounds(), err)
			}
		}
		check("original", img)
		for _, width := range []int{630, 553, 480, 420} {
			pic := studioScale(img, width, width*880/630)
			check("copy", pic)
			jpg, err := jpeg.Decode(bytes.NewReader(jpegOf(t, pic, 74)))
			if err != nil {
				t.Fatal(err)
			}
			check("jpeg", jpg)
		}
		var out bytes.Buffer
		if err := gif.Encode(&out, img, &gif.Options{NumColors: 64}); err != nil {
			t.Fatal(err)
		}
		pic, err := gif.Decode(&out)
		if err != nil {
			t.Fatal(err)
		}
		check("gif", pic)
	}
}

func TestMatrixInlay(t *testing.T) {
	// Every data cell must survive even if the entire logo is covered.
	// Spending error-correction bytes on branding breaks small GIFs.
	p := matrixTestPayload(matrixCapacity)
	img := image.NewNRGBA(image.Rect(0, 0, 630, 880))
	if err := paintMatrix(img, p, studioSticker{Finish: "plain"}); err != nil {
		t.Fatal(err)
	}
	const unit = 3
	if img.NRGBAAt(30*unit, 28*unit-1).R < 200 || img.NRGBAAt(30*unit, 30*unit).R > 50 {
		t.Error("expected the horizontal stroke across the dark enamel centre")
	}
	draw.Draw(img, image.Rect(23*unit, 23*unit, 37*unit, 37*unit), image.White, image.Point{}, draw.Src)
	code := matrixEncode(p)
	for i := range matrixField * matrixField {
		x, y := matrixCell(i, true)
		dark := img.NRGBAAt((4+x)*unit+1, (4+y)*unit+1).R < 128
		if (dark == matrixMask(i)) != (code[i/8]&(128>>uint(i%8)) != 0) {
			t.Fatalf("inlay consumed a correction bit at %d, %d", x, y)
		}
	}
	got, err := readMatrix(img)
	if err != nil || !bytes.Equal(got, p) {
		t.Fatalf("inlay covered a data cell: %v", err)
	}
	copy(p, legacyPlayableMagic)
	if err := paintMatrix(img, p, studioSticker{Finish: "plain"}); err != nil {
		t.Fatal(err)
	}
	if got, err = readMatrix(img); err != nil || !bytes.Equal(got, p) {
		t.Fatalf("legacy sticker: %v", err)
	}
}

func TestMatrixRejectsDamageAndMultiple(t *testing.T) {
	p := matrixTestPayload(220)
	img := image.NewNRGBA(image.Rect(0, 0, 630, 880))
	if err := paintMatrix(img, p, studioSticker{}); err != nil {
		t.Fatal(err)
	}
	if err := paintMatrix(img, p, studioSticker{Back: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := readMatrix(img); !errors.Is(err, errScenePrint) {
		t.Fatalf("two matrices: %v", err)
	}
	one := img.SubImage(image.Rect(0, 0, 220, 250))
	draw.Draw(img, image.Rect(50, 50, 58, 58), image.Black, image.Point{}, draw.Src)
	if got, err := readMatrix(one); err != nil || !bytes.Equal(p, got) {
		t.Fatalf("recoverable damage: %v", err)
	}
	draw.Draw(img, image.Rect(30, 50, 160, 110), image.Black, image.Point{}, draw.Src)
	if _, err := readMatrix(one); !errors.Is(err, errScenePrint) {
		t.Fatalf("accepted corrupted payload: %v", err)
	}
}

func TestMatrixOnlyRyoku(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 630, 880))
	putSticker(t, img, image.Pt(0, 0), 4, codedDesign{kind: 2, name: "legacy"})
	// QR-like finder squares are not recognized as Ryoku matrices.
	for _, at := range []image.Point{{50, 300}, {350, 300}, {50, 600}} {
		for i, c := range []color.Color{color.Black, color.White, color.Black} {
			draw.Draw(img, image.Rect(0, 0, 140, 140).Inset(i*20).Add(at), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
	if _, err := readMatrix(img); !errors.Is(err, errNoMatrix) {
		t.Errorf("ordinary picture: %v", err)
	}
	for _, p := range [][]byte{nil, []byte("https://example.org"), []byte("RYM\x03"), matrixTestPayload(285)} {
		if err := paintMatrix(img, p, studioSticker{}); err == nil {
			t.Errorf("encoded invalid payload of length %d", len(p))
		}
	}
	if err := paintMatrix(img, matrixTestPayload(8), studioSticker{X: math.NaN()}); err == nil {
		t.Error("invalid coordinates")
	}
}

func TestMatrixFractionalChatScaling(t *testing.T) {
	// Exercise different phases of the resampling grid, including the
	// two-pixel threshold, without multiplying the cost of the full suite.
	for _, j := range []int{0, 2, 9, 15, 35, 41, 53, 59} {
		c := []string{"#003030", "#ed2111", "#faffff", "#ff9911", "#896bea"}[j%5]
		w := 420 + (j*23)%193
		pic := image.NewNRGBA(image.Rect(0, 0, 630, 880))
		p := matrixTestPayload(283)
		if err := paintMatrix(pic, p, studioSticker{X: float64(j%23) / 22, Y: float64(j%13) / 12, Color: c}); err != nil {
			t.Fatal(err)
		}
		jpg, err := jpeg.Decode(bytes.NewReader(jpegOf(t, studioScale(pic, w, w*880/630), 76)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := readMatrix(jpg)
		if err != nil || !bytes.Equal(p, got) {
			t.Errorf("id=%d color=%s width=%d: %v", j, c, w, err)
		}
	}
}

func TestMatrixCanonicalFraming(t *testing.T) {
	// Regenerate parity over an otherwise valid frame with nonzero unused
	// bytes. These must not act as a second, unsigned data channel.
	dirty := matrixEncode(matrixTestPayload(20))
	var even [matrixBlock - matrixParity]byte
	for i := range even {
		even[i] = dirty[i*2]
	}
	even[len(even)-1] = 1
	for i, b := range rsEncode(even[:], matrixParity) {
		dirty[i*2] = b
	}
	for _, code := range [][]byte{dirty, dirty[1:], matrixEncode([]byte("https://example.org")), matrixEncode([]byte("RYM\x03"))} {
		if _, err := matrixDecode(code); !errors.Is(err, errScenePrint) {
			t.Errorf("accepted malformed matrix: %v", err)
		}
	}
}

func TestMatrixFinishAndCreatorTint(t *testing.T) {
	scene := studioScene{Preset: "dragon", Sticker: studioSticker{Finish: "orbit"}}
	if matrixStyle(scene).Color != "#83dbff" {
		t.Fatal("missing ice tint")
	}
	scene.Sticker.Color = "#ec4193"
	if matrixStyle(scene) != scene.Sticker {
		t.Fatal("replaced creator's colour")
	}
	// The same payload stays readable in either finish. A decorated
	// quiet band is dark enamel, while plain keeps its white paper.
	for _, finish := range []string{"orbit", "foil", "prism", "plain"} {
		img := image.NewNRGBA(image.Rect(0, 0, 630, 880))
		scene.Sticker.Finish = finish
		payload := matrixTestPayload(280)
		if err := paintMatrix(img, payload, matrixStyle(scene)); err != nil {
			t.Fatal(err)
		}
		if bright := img.NRGBAAt(8, 78).R > 128; bright != (finish == "plain") {
			t.Errorf("incorrect %s band", finish)
		}
		got, err := readMatrix(img)
		if err != nil || !bytes.Equal(got, payload) {
			t.Errorf("%s: %v", finish, err)
		}
	}
}

func TestMatrixMovingPalette(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	payload := matrixTestPayload(matrixCapacity)
	for _, preset := range []string{"dragon", "pond"} {
		scene := studioScene{Preset: preset, Sticker: studioSticker{Back: true, Finish: "orbit"}}
		img := image.NewNRGBA(image.Rect(0, 0, 630, 880))
		// Include a broad range of competing colours around the sticker.
		for y := range 880 {
			for x := range 630 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(x / 3), uint8(y / 4), uint8((x + y) / 6), 255})
			}
		}
		if err := paintMatrix(img, payload, matrixStyle(scene)); err != nil {
			t.Fatal(err)
		}
		raw, err := encodeMovingCard([][]byte{img.Pix, img.Pix}, 630, 880, 70, 64)
		if err != nil {
			t.Fatal(err)
		}
		frame, err := gif.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		got, err := readMatrix(frame)
		if err != nil || !bytes.Equal(got, payload) {
			t.Errorf("%s reduced GIF palette: %v", preset, err)
		}
	}
}

func TestCodePlaceMovesOnlyThePicture(t *testing.T) {
	scene := studioScene{Sticker: studioSticker{Back: true, X: .5, Y: .5}}
	for _, bad := range []string{"", "0.5", "0.5,", "2,0", "-1,0", "NaN,0", "a,b"} {
		t.Setenv(cardCodeEnv, bad)
		if matrixStyle(scene) != scene.Sticker {
			t.Errorf("%q moved the code", bad)
		}
	}
	t.Setenv(cardCodeEnv, "0.035,0.975")
	if s := matrixStyle(scene); s.X != .035 || s.Y != .975 || s.Back {
		t.Fatalf("the code did not move: %+v", s)
	}
	if !scene.Sticker.Back || scene.Sticker.X != .5 {
		t.Fatal("the scene's own sticker changed")
	}
	img, p := image.NewNRGBA(image.Rect(0, 0, 630, 880)), matrixTestPayload(40)
	if err := paintMatrix(img, p, matrixStyle(scene)); err != nil {
		t.Fatal(err)
	}
	if img.NRGBAAt(600, 850).A != 0 || img.NRGBAAt(60, 800).A == 0 {
		t.Fatal("the code is not at the bottom left")
	}
	if got, err := readMatrix(img); err != nil || !bytes.Equal(got, p) {
		t.Fatalf("the moved code does not read: %v", err)
	}
}
