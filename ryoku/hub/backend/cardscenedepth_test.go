package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func depthTestScene() studioScene {
	s := testScene()
	s.Preset = "print"
	s.Parallax = &sceneParallax{Back: .15, Front: 1, Blend: "normal", Plate: "#182737"}
	return s
}

func TestSceneDepthBothPrintFormats(t *testing.T) {
	owner := setCardMachine(t)
	levels, _ := encodeLevels(codedDesign{kind: 2, cardID: owner, name: "Depth"})
	code, _ := json.Marshal(levels)
	s := depthTestScene()
	settings, _ := json.Marshal(s)
	poster := image.NewNRGBA(image.Rect(0, 0, 1260, 1760))
	draw.Draw(poster, poster.Bounds(), image.Black, image.Point{}, draw.Src)
	rendered := saveScenePicture(t, poster)
	// The local renderer may use a fractional scale. Only a normalized
	// two-tile sheet may leave the machine.
	pair := image.NewNRGBA(image.Rect(0, 0, 1680, 1173))
	draw.Draw(pair, image.Rect(0, 0, 840, 1173), image.NewUniform(color.NRGBA{G: 215, A: 255}), image.Point{}, draw.Src)
	draw.Draw(pair, image.Rect(900, 100, 1510, 1024), image.NewUniform(color.NRGBA{R: 207, A: 120}), image.Point{}, draw.Src)
	src := saveScenePicture(t, pair)
	var first []byte
	for _, ext := range []string{".png", ".ryokucard"} {
		path := filepath.Join(t.TempDir(), "depth"+ext)
		if err := writeSceneCard(rendered, path, string(settings), string(code), src); err != nil {
			t.Fatal(err)
		}
		got, err := readPictureFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && !bytes.Equal(first, got) {
			t.Fatal("print formats do not agree")
		}
		first = got
	}
	setCardMachine(t)
	path := filepath.Join(t.TempDir(), "friend.ryokucard")
	if err := os.WriteFile(path, first, 0600); err != nil {
		t.Fatal(err)
	}
	entry, err := addCard(path)
	if err != nil || entry.Scene == nil || entry.Scene.Parallax == nil || *entry.Scene.Parallax != *s.Parallax || entry.Badge != nil || entry.Signed || entry.Verified {
		t.Fatal("depth entry", err)
	}
	data, err := os.ReadFile(filepath.Join(cardsDir(), entry.ID+".scene.png"))
	if err != nil || pictureRev(data) != entry.SceneArtRev {
		t.Fatal("depth art", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Size() != image.Pt(1260, 880) {
		t.Fatal("bad depth grid", err)
	}
	_, g, _, a := img.At(100, 200).RGBA()
	_, _, _, alpha := img.At(920, 305).RGBA()
	if g>>8 != 215 || a != 65535 || alpha>>8 != 120 {
		t.Fatal("lost front alpha or back colour")
	}
}

func TestSceneDepthMetadataAndGridAreBounded(t *testing.T) {
	s := depthTestScene()
	for _, bad := range []sceneParallax{
		{Back: -.1, Front: .5, Blend: "normal", Plate: "#123456"},
		{Back: .1, Front: 1.1, Blend: "normal", Plate: "#123456"},
		{Back: .5, Front: .5, Blend: "normal", Plate: "#123456"},
		{Back: 0, Front: .5, Blend: "file:///other.qml", Plate: "#123456"},
		{Back: 0, Front: .5, Blend: "normal", Plate: "not a colour"},
	} {
		s.Parallax = &bad
		if validateStudioScene(s) == nil {
			t.Fatalf("accepted invalid settings %+v", bad)
		}
	}
	s = depthTestScene()
	s.LoopMS = 2000
	if validateStudioScene(s) == nil {
		t.Fatal("competing atlas layouts")
	}
	s.LoopMS = 0
	one, _ := pngBytes(testSceneImage())
	for _, raw := range [][]byte{nil, one} {
		if _, err := sceneArtwork(raw, s); err == nil {
			t.Fatal("accepted missing or wrong grid")
		}
	}
	if got, _ := storedScene(binderCard{Scene: &s}); got != nil {
		t.Fatal("played a pair without its sidecar")
	}
}

func TestSceneDepthDensePairFitsBudget(t *testing.T) {
	pair := image.NewNRGBA(image.Rect(0, 0, 1260, 880))
	_, _ = rand.New(rand.NewSource(7)).Read(pair.Pix)
	raw, err := publicDepthPair(saveScenePicture(t, pair))
	if err != nil || len(raw) > maxSceneArtBytes {
		t.Fatal("exceeded budget", err)
	}
	if _, err := sceneArtwork(raw, depthTestScene()); err != nil {
		t.Fatal(err)
	}
}
