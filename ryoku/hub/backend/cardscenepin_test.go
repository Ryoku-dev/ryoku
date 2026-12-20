package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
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

func TestLinkedSceneMatchesClassicRecordWithoutGrantingBadge(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "print"}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	levels, err := encodeEditionLevels(d, [12]byte{9})
	if err != nil {
		t.Fatal(err)
	}
	img := testSceneImage()
	putStickerLevels(img, image.Pt(351, 501), 4, levels)
	print := saveScenePicture(t, img)
	art := image.NewNRGBA(image.Rect(0, 0, 161, 270))
	art.Pix[3] = 255
	code, _ := json.Marshal(levels)
	settings, _ := json.Marshal(testScene())
	if err = writeSceneCard(print, print, string(settings), string(code), saveScenePicture(t, art)); err != nil {
		t.Fatal(err)
	}
	live := d
	live.name = "live"
	record, err := recordSign(live, nil, seed, 1000, recordLook{})
	if err != nil {
		t.Fatal(err)
	}

	setCardMachine(t)
	g := newFakeGate(t)
	g.records[record.ID] = record
	entry, err := addCard(print)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_CARDS_URL", "http://127.0.0.1:1")
	view := listed(t)
	if len(view.Cards) != 1 {
		t.Fatal("lost the linked print")
	}
	for _, card := range []binderCard{entry, view.Cards[0]} {
		if !card.Signed || card.Name != live.name || !card.SceneSigned || card.SceneArtRev == "" || card.ScenePin != nil || card.Badge != nil || card.Verified || card.Publication != "" {
			t.Fatal("the owner's linked print must survive alongside a classic record without a badge or approval")
		}
	}
	if recordEnrichCard(entry, pullState{}, teamVerifiedList{}).SceneSigned {
		t.Fatal("trusted the stored sceneSigned flag")
	}
	if err = os.WriteFile(filepath.Join(cardsDir(), record.ID+".scene.png"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if listed(t).Cards[0].SceneSigned {
		t.Fatal("trusted an edited sidecar")
	}
	legacy, err := addCard(savedEdition(t, d, 0))
	if err != nil || !legacy.Signed || legacy.SceneSigned || legacy.Scene == nil {
		t.Fatal("unsigned legacy print gained a device signature", err)
	}
}
