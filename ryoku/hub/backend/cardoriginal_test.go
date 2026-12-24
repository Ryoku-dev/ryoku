package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestPlayableNeedsOriginalEvenWithPerfectPixels(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "moon"}
	spec := testScene()
	spec.Sticker.Back = true
	pic := signedSample(t, d, spec, nil, "")
	packet, err := readMatrix(pic)
	if err != nil {
		t.Fatal(err)
	}
	setCardMachine(t)
	frame := frameWithPacket(t, packet, spec.Sticker)
	for name, sample := range map[string]image.Image{
		"whole screenshot": pic, "single frame": frame,
		"sticker crop": frame.SubImage(image.Rect(413, 640, 630, 880)),
	} {
		t.Run(name, func(t *testing.T) {
			path := saveScenePicture(t, sample)
			for _, manual := range []bool{false, true} {
				if _, err := importCard(path, manual); !errors.Is(err, errOriginalRequired) {
					t.Fatal("expected a recognized sticker to request the original", err)
				}
			}
		})
	}
	if list, err := storedCards(); err != nil || len(list) != 0 {
		t.Fatal("stored a copy", err)
	}
}

func savePlayablePNG(t *testing.T, pic image.Image) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "original.png")
	if err := writePlayablePNG(pic, path, cardMedia{}); err != nil {
		t.Fatal(err)
	}
	return path
}

func legacyPacket(packet, seed []byte) []byte {
	body := bytes.Clone(packet[:len(packet)-ed25519.SignatureSize])
	copy(body, legacyPlayableMagic)
	return append(body, signDomain(seed, playableDomain, body)...)
}

func TestOriginalFileProofBindsExactPNGAndOwner(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "moon"}
	pic := signedSample(t, d, testScene(), nil, "")
	file := savePlayablePNG(t, pic)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addCard(file); err == nil {
		t.Fatal("accepted own card")
	}
	setCardMachine(t)
	for _, i := range []int{0, 20, len(raw) - 101, len(raw) - 80, len(raw) - 42, len(raw) - 16, len(raw) - 1} {
		altered := bytes.Clone(raw)
		altered[i] ^= 1
		if _, err := openCardImage(altered, pic); err == nil {
			t.Fatal("accepted altered file", i)
		}
	}
	// The poster is identical, but signed with a different identity.
	if _, err := addCard(savePlayablePNG(t, pic)); !errors.Is(err, errStickerSignature) {
		t.Fatal("replacement proof changed creator", err)
	}
	if _, err := signPlayableImage(pic, mustOriginalLevels(t, d), testScene(), nil, ""); !errors.Is(err, errStickerSignature) {
		t.Fatal("signed a traded card", err)
	}
	if _, err := stampMovingFrames(file, nil, 630, 880); !errors.Is(err, errStickerSignature) {
		t.Fatal("re-exported someone else's GIF", err)
	}
	got, err := addCard(file)
	if err != nil || got.SceneCreator != d.name {
		t.Fatal("creator missing", err)
	}
	// A new receiver gets the same attribution, even after a rename.
	renamed := filepath.Join(t.TempDir(), "somebody-else.png")
	if err = os.WriteFile(renamed, raw, 0600); err != nil {
		t.Fatal(err)
	}
	setCardMachine(t)
	forwarded, err := addCard(renamed)
	if err != nil || forwarded.ID != got.ID || forwarded.SceneCreator != d.name {
		t.Fatal("attribution changed on forward", err)
	}
	cache := filepath.Join(cardsDir(), got.ID+".json")
	data, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	var stored binderCard
	if err = json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	stored.Name, stored.SceneCreator = "different", "altered"
	data, err = json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cache, data, 0600); err != nil {
		t.Fatal(err)
	}
	view, err := listCards()
	if err != nil || len(view.Cards) != 1 || !view.Cards[0].SceneOriginal || view.Cards[0].SceneCreator != d.name {
		t.Fatal("creator was not derived from the signed sticker", err)
	}
}

func mustOriginalLevels(t *testing.T, d codedDesign) [][]int {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	return levels
}

func TestOriginalReopensArchiveAndLegacyPrint(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "artist"}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(seed)
	spec := testScene()
	packet, err := stickerPacket(seed, "", d, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	base := frameWithPacket(t, legacyPacket(packet, seed), spec.Sticker)
	full, err := attachSceneVersion(base, mustOriginalLevels(t, d), spec, signedSceneMagic, nil)
	if err != nil {
		t.Fatal(err)
	}
	signScenePrint(full, "")
	legacy := saveScenePicture(t, full)
	spec.Preset = "dragon"
	dragon := savePlayablePNG(t, signedSample(t, d, spec, nil, ""))
	setCardMachine(t)
	a, err := addCard(dragon)
	if err != nil {
		t.Fatal(err)
	}
	b, err := addCard(legacy)
	if err != nil || b.SceneOriginal || b.SceneCreator != d.name || b.Scene.Preset != "pond" {
		t.Fatal("legacy full print", err)
	}
	if _, err = addCard(editionPath(a.ID, a.PrintRev)); !errors.Is(err, errOriginalRequired) {
		t.Fatal("archive re-export", err)
	}
	restore, err := chooseEdition(a.ID, a.PrintRev, "")
	if err != nil || !restore.SceneOriginal || restore.SceneCreator != d.name || restore.Scene.Preset != "dragon" {
		t.Fatal("archive restore", err)
	}
}

// Card Studio asks before it uses a picture as artwork: a friend's card belongs in the binder,
// under their name. A tester put a friend's card on their own as "Figure by" themselves.
func TestPeekKnowsAFriendsCardFromAPicture(t *testing.T) {
	studioTestHome(t)
	pic := signedSample(t, codedDesign{kind: 2, cardID: setCardMachine(t), name: "Nova"}, testScene(), nil, "")
	card, screenshot := savePlayablePNG(t, pic), saveScenePicture(t, pic)
	if got, err := peekCard(card); err != nil || got != (cardPeek{Card: true, Name: "Nova", Own: true}) {
		t.Fatalf("own card read as %+v, %v", got, err)
	}
	setCardMachine(t)
	if got, err := peekCard(card); err != nil || got != (cardPeek{Card: true, Name: "Nova"}) {
		t.Fatalf("a friend's card read as %+v, %v", got, err)
	}
	if got, err := peekCard(screenshot); err != nil || !got.Card || got.Own {
		t.Fatalf("a screenshot of a card read as %+v, %v", got, err)
	}
	plain := saveScenePicture(t, image.NewNRGBA(image.Rect(0, 0, 630, 880)))
	if got, err := peekCard(plain); err != nil || got.Card {
		t.Fatalf("a plain picture read as %+v, %v", got, err)
	}
	if list, err := storedCards(); err != nil || len(list) != 0 {
		t.Fatal("peeking stored a card", err)
	}
}

func TestACopiedCardIsNamedAfterItsDesign(t *testing.T) {
	for name, want := range map[string]string{"Moonfang": "Ryoku-Moonfang.gif", "  Night / Fox! ": "Ryoku-Night-Fox.gif", "月のうさぎ": "Ryoku-月のうさぎ.gif"} {
		if got := cardShareName(name, ".gif"); got != want {
			t.Errorf("%q became %q, want %q", name, got, want)
		}
	}
	if a, b := cardShareName("..//", ".png"), cardShareName("", ".png"); a == b || filepath.Base(a) != a {
		t.Errorf("a design with no usable name became %q and %q", a, b)
	}
}
