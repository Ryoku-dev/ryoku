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
	list := teamVerifyWire(teamWireList{V: 1, Badges: []string{token}})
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
	enriched := binderEnrichCard(entry, list, true)
	if enriched.ScenePin == nil || enriched.ScenePin.Login != "tester" || enriched.ScenePin.Code != "" || enriched.Scene.Sticker.PinX != .12 || enriched.Scene.PinAccent != spec.PinAccent || !enriched.Verified || enriched.Badge == nil || enriched.Badge.Login != "tester" || enriched.BadgeCheck != "ok" {
		t.Fatal("a signed print with an active badge should show it")
	}
	if binderEnrichCard(enriched, teamVerifiedList{}, true).ScenePin != nil {
		t.Fatal("pin survived removal from verified list")
	}
	replacement := badgeTestCode(t, 1, 3, owner, seed, "tester")
	if binderEnrichCard(entry, teamVerifyWire(teamWireList{V: 1, Badges: []string{replacement}}), true).ScenePin != nil {
		t.Fatal("a different badge authorized the print")
	}
	moved := spec
	moved.Sticker.PinX = .7
	changed := entry
	changed.Scene = &moved
	if binderEnrichCard(changed, list, true).ScenePin != nil {
		t.Fatal("trusted edited binder settings")
	}
	n := img.(*image.NRGBA)
	n.Pix[n.PixOffset(300, 300)] ^= 128
	another, err := addCard(saveScenePicture(t, n))
	if err != nil {
		t.Fatal(err)
	}
	if binderEnrichCard(another, list, true).ScenePin != nil {
		t.Fatal("pin survived a picture edit")
	}
	old, err := attachScenePrint(testSceneImage(), levels, spec)
	if err != nil {
		t.Fatal(err)
	}
	unsigned, err := addCard(saveScenePicture(t, old))
	if err != nil || unsigned.Scene == nil || binderEnrichCard(unsigned, list, true).ScenePin != nil {
		t.Fatal("old prints play without a pin", err)
	}
}

func TestUnsignedLegacyPrintGainsNoSignature(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "print"}
	path := savedEdition(t, d, 0)
	setCardMachine(t)
	legacy, err := addCard(path)
	if err != nil || legacy.SceneSigned || legacy.Scene == nil {
		t.Fatal("unsigned legacy print gained a device signature", err)
	}
}
