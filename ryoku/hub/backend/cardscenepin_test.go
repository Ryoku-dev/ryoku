package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"path/filepath"
	"testing"
)

func TestScenePinRequiresTheBadgeAndThisExactPrint(t *testing.T) {
	studioTestHome(t)
	owner, _, _ := badgeTestKeys(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), threads: 16, name: "lamp"}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	token := badgeTestCode(t, 1, 4, owner, seed, "tester")
	if err = badgeActivate(token); err != nil {
		t.Fatal(err)
	}
	s := pullState{Checked: 1, Badges: []string{token}}
	spec := testScene()
	spec.PinAccent = "#f3cf87"
	spec.Sticker.PinMoved, spec.Sticker.PinX = true, .12
	levels, _ := encodeLevels(d)
	settings, _ := json.Marshal(spec)
	code, _ := json.Marshal(levels)
	path := filepath.Join(t.TempDir(), "pin.png")
	if err = writeSceneCard(saveScenePicture(t, testSceneImage()), path, string(settings), string(code), "-"); err != nil {
		t.Fatal(err)
	}
	setCardMachine(t)
	raw, err := readPictureFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := addCard(saveScenePicture(t, img))
	if err != nil {
		t.Fatal(err)
	}
	if entry.ScenePin != nil {
		t.Fatal("offline import issued a pin without a list")
	}
	enriched := recordEnrichCard(entry, s, s.team())
	if enriched.ScenePin == nil || enriched.ScenePin.Login != "tester" || enriched.ScenePin.Code != "" || enriched.Scene.Sticker.PinX != .12 || enriched.Scene.PinAccent != spec.PinAccent || enriched.Signed || enriched.Verified || enriched.Badge != nil {
		t.Fatal("the pin should be verified separately from an online card")
	}
	if recordEnrichCard(enriched, s, teamVerifiedList{}).ScenePin != nil {
		t.Fatal("pin survived removal from verified list")
	}
	replacement := badgeTestCode(t, 1, 3, owner, seed, "tester")
	if recordEnrichCard(entry, s, pullState{Badges: []string{replacement}}.team()).ScenePin != nil {
		t.Fatal("a different badge authorized the print")
	}
	moved := spec
	moved.Sticker.PinX = .7
	changed := entry
	changed.Scene = &moved
	if recordEnrichCard(changed, s, s.team()).ScenePin != nil {
		t.Fatal("trusted edited binder settings")
	}
	n := img.(*image.NRGBA)
	n.Pix[n.PixOffset(300, 300)] ^= 128
	another, err := addCard(saveScenePicture(t, n))
	if err != nil {
		t.Fatal(err)
	}
	if recordEnrichCard(another, s, s.team()).ScenePin != nil {
		t.Fatal("pin survived a picture edit")
	}
	old, err := attachScenePrint(testSceneImage(), levels, spec)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := addCard(saveScenePicture(t, old))
	if err != nil || unsigned.Scene == nil || recordEnrichCard(unsigned, s, s.team()).ScenePin != nil {
		t.Fatal("old prints play without a pin", err)
	}
}
