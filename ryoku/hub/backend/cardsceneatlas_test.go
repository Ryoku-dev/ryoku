package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestSceneLoopPrint(t *testing.T) {
	dir := t.TempDir()
	for i := range sceneCols * sceneRows {
		// Fractional Wayland scale of 4/3 on a 252 x 352 logical capture.
		frame := image.NewNRGBA(image.Rect(0, 0, 336, 469))
		x := (20 + i) * 336 / 252
		for j := range 2 {
			for _, y := range []int{67, 68} {
				frame.SetNRGBA(x+j, y, color.NRGBA{R: 242, G: 141, B: 79, A: 255})
			}
		}
		if err := studioWritePNG(filepath.Join(dir, fmt.Sprintf("frame-%03d.png", i)), frame, png.BestSpeed); err != nil {
			t.Fatal(err)
		}
	}
	s := testScene()
	s.LoopMS = 1920
	art, err := publicSceneArt(dir, &s)
	if err != nil || s.LoopMS != 1920 {
		t.Fatal("lost scene animation", err)
	}
	levels, _ := encodeLevels(codedDesign{kind: 2, cardID: [8]byte{91}})
	poster := image.NewNRGBA(image.Rect(0, 0, 1260, 1760))
	draw.Draw(poster, poster.Bounds(), image.Black, image.Point{}, draw.Src)
	print, err := attachScenePrint(poster, levels, s, art)
	if err != nil {
		t.Fatal(err)
	}
	setCardMachine(t)
	// Exercise both real clipboard commands with private in-test binaries.
	// No desktop clipboard or live profile is touched.
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CARD_CLIPBOARD_TEST", filepath.Join(bin, "copy.png"))
	for name, cmd := range map[string]string{
		"wl-copy":  `[ "$2" = image/png ] && cat > "$CARD_CLIPBOARD_TEST"`,
		"wl-paste": `[ "$3" = image/png ] && cat "$CARD_CLIPBOARD_TEST"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+cmd+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeCardPixels(print, "--copy"); err != nil {
		t.Fatal(err)
	}
	entry, err := addCard("--clipboard")
	if err != nil || entry.Scene == nil || entry.Scene.LoopMS != 1920 || entry.SceneArtRev == "" {
		t.Fatal("lost animation in binder", err)
	}
	saved, err := os.ReadFile(filepath.Join(cardsDir(), entry.ID+".scene.png"))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := png.Decode(bytes.NewReader(saved))
	if err != nil || sheet.Bounds().Size() != image.Pt(2016, 2112) {
		t.Fatal("incorrect atlas", err)
	}
	for i := range sceneCols * sceneRows {
		r, _, _, a := sheet.At(i%sceneCols*252+20+i, i/sceneCols*352+51).RGBA()
		if a != 65535 || r>>8 != 242 {
			t.Fatalf("missing frame %d", i)
		}
	}
}

func TestSceneLoopRejectsBadGridAndDuration(t *testing.T) {
	s := testScene()
	levels, _ := encodeLevels(codedDesign{kind: 2, cardID: [8]byte{91}})
	for _, ms := range []int{-1, 999, 6001} {
		s.LoopMS = ms
		if err := validateStudioScene(s); err == nil {
			t.Fatalf("accepted loop duration %d", ms)
		}
	}
	s.LoopMS = 1000
	still, _ := pngBytes(testSceneImage())
	for _, p := range [][]byte{nil, still} {
		if _, err := attachScenePrint(testSceneImage(), levels, s, p); err == nil {
			t.Fatal("accepted missing or wrong grid")
		}
	}
	if _, err := publicSceneArt(t.TempDir(), &s); err == nil {
		t.Fatal("accepted missing frames")
	}
}

func TestSceneLoopLargeArtworkFallsBack(t *testing.T) {
	rng := rand.New(rand.NewSource(30))
	frames := make([]*image.NRGBA, sceneCols*sceneRows)
	for i := range frames {
		frames[i] = image.NewNRGBA(image.Rect(0, 0, 252, 352))
		_, _ = rng.Read(frames[i].Pix)
	}
	if raw, err := makeSceneAtlas(frames); err != nil || raw != nil {
		t.Fatal("oversized loop not dropped", err)
	}
}

func TestSceneCaptureScalingOnlyForLocalArt(t *testing.T) {
	art := image.NewNRGBA(image.Rect(0, 0, 840, 1173))
	art.SetNRGBA(43, 94, color.NRGBA{R: 186, G: 149, B: 82, A: 255})
	raw, err := publicOverlay(saveScenePicture(t, art))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 630 || cfg.Height != 880 {
		t.Fatal("fractional scale was not normalized", cfg, err)
	}
	unscaled, err := pngBytes(art)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneArtwork(unscaled, testScene()); err == nil {
		t.Fatal("accepted an oversized received overlay")
	}
}
