package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
)

func TestSceneControlsAndReviewBackdrop(t *testing.T) {
	studioCLIHome(t)
	id, _ := studioTestCreate(t, "Wharf")
	studioSay(t, "set", id, "card.sticker.enabled=true", "card.sticker.back=true", "card.sticker.pinStyle=halo", "card.scene.preset=city", "card.scene.filter=ascii", "card.scene.finish=spectrum", "card.scene.foilMask=spot", "card.scene.radius=0.27", "card.scene.mood=noir", "card.scene.reveal=turn")
	p, _, err := studioLoad(id)
	if err != nil || p.Card.Scene.Mood != "noir" || p.Card.Scene.Filter != "ascii" || p.Card.Sticker.PinStyle != "halo" {
		t.Fatalf("controls lost: %+v %v", p.Card, err)
	}
	review, err := studioCheck(id)
	if err != nil || !review.CanSubmit || review.Frames["background"] != 1 {
		t.Fatalf("a scene without art needs a classic backdrop: %+v %v", review, err)
	}
	for _, bad := range []string{"card.scene.preset=file:///unknown", "card.scene.preset=cloud", "card.scene.reveal=custom", "card.scene.mood=unknown", "card.scene.zoom=8", "card.scene.mesh=[{}]", "card.scene.loopMs=1800", "card.scene.sticker.enabled=true", "card.scene.radius=-0.1", "card.sticker.pinStyle=admin", "card.sticker.pinX=2"} {
		if _, e := studioCommand([]string{"set", id, bad}, nil); e == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestStudioHDAndLocalLasso(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Edge")
	src := image.NewNRGBA(image.Rect(0, 0, 1260, 1760))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{R: 210, A: 255}), image.Point{}, draw.Src)
	raw, err := pngBytes(src)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, "sheet.png")
	if err = os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := studioImport(id, file)
	if err != nil || got.Width != 1260 || got.Height != 1760 || studioImportLimit(2) != 1024 {
		t.Fatalf("the still should keep its native pixels: %+v %v", got, err)
	}
	l, err := studioAdd(id, "image", []string{"src=" + got.Asset, "plane=background"})
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"bogus"}, {"cutout", "NaN,.2,1"}, {"map", "-1,0,1"}, {"parallax", "0.4,0.2,5"}, {"lasso", "0,0,1", "1,1,1"}} {
		if _, err = studioDepth(append([]string{id, l.ID}, args...)); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	before, _ := studioMD5(dir)
	var patch struct {
		Layers []studioLayer
		Assets map[string]studioAsset
		Hide   string
	}
	if err := json.Unmarshal([]byte(studioSay(t, "depth", id, l.ID, "lasso", "0,0,1", "1,0,1", "0,1,1", "--patch")), &patch); err != nil {
		t.Fatal(err)
	}
	if after, err := studioMD5(dir); err != nil || after != before || len(patch.Layers) != 1 || patch.Hide != l.ID ||
		patch.Assets[patch.Layers[0].Src].Frames != 1 || !studioHasAsset(dir, patch.Layers[0].Src) {
		t.Fatalf("invalid depth patch: %+v, %v", patch, err)
	}
	// No network or Python dependency for a hand drawn mask.
	if _, err = studioDepth([]string{id, l.ID, "lasso", "0,0,1", "1,0,1", "0,1,1"}); err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil || len(p.Layers) != 2 || p.Layers[0].Visible || p.Layers[0].Src != got.Asset || !p.Layers[1].Visible {
		t.Fatalf("lost source or matte: %+v %v", p.Layers, err)
	}
	cut, err := readPictureFile(filepath.Join(dir, "assets", p.Layers[1].Src))
	if err != nil {
		t.Fatal(err)
	}
	pic, err := decodePictureLocal(cut)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, a := pic.At(100, 100).RGBA()
	_, _, _, b := pic.At(1100, 1200).RGBA()
	if a == 0 || b != 0 {
		t.Fatal("lasso failed to cut the selected triangle")
	}
}
