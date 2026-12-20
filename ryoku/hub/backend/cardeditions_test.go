package main

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func savedEdition(t *testing.T, d codedDesign, variant byte) string {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	scene := testScene()
	if variant%2 == 1 {
		scene.Preset = "city"
	}
	img := testSceneImage()
	img.SetRGBA(80, 600, color.RGBA{R: variant, G: 120, B: 80, A: 255})
	out, err := attachScenePrint(img, levels, scene)
	if err != nil {
		t.Fatal(err)
	}
	return saveScenePicture(t, out)
}

func TestPrintedEditionsShareOneSignedRecord(t *testing.T) {
	_, _, device := badgeTestKeys(t)
	setCardMachine(t)
	g := newFakeGate(t)
	id := cardID(badgeDevicePublic(device))
	live := codedDesign{cardID: id, name: "live", kind: 2, threads: 16}
	r, err := recordSign(live, nil, device, 1000, recordLook{})
	if err != nil {
		t.Fatal(err)
	}
	g.records[r.ID] = r
	print := codedDesign{cardID: id, name: "print", kind: 2, threads: 3}
	first := savedEdition(t, print, 0)
	a, err := addCard(first)
	if err != nil {
		t.Fatal(err)
	}
	again, err := addCard(first)
	if err != nil || len(again.Editions) != 0 || again.PrintRev != a.PrintRev {
		t.Fatal("duplicated a print", err)
	}
	b, err := addCard(savedEdition(t, print, 1))
	if err != nil || b.ID != a.ID || !b.Added.Equal(a.Added) || len(b.Editions) != 2 || !slices.Contains(b.Editions, a.PrintRev) || !slices.Contains(b.Editions, b.PrintRev) {
		t.Fatal("lost a print", b.Editions, err)
	}
	if view := listed(t); len(view.Cards) != 1 || len(view.Cards[0].Editions) != 2 {
		t.Fatal("duplicated a synced friend")
	}
	// A cached record still works if the service is unreachable.
	t.Setenv("RYOKU_CARDS_URL", "http://127.0.0.1:1")
	switched, err := chooseEdition(b.ID, a.PrintRev, "")
	if err != nil || switched.Name != "live" || !switched.Signed || switched.Verified || switched.Badge != nil || switched.Scene == nil || switched.Scene.Preset != "pond" || !slices.Equal(switched.Editions, b.Editions) {
		t.Fatal("edition changed identity", err)
	}
	if _, err = chooseEdition(a.ID, b.PrintRev, "111111111111"); err == nil {
		t.Fatal("ignored stale removal")
	}
	dropped, err := chooseEdition(a.ID, b.PrintRev, a.PrintRev)
	if err != nil || dropped.Scene == nil || dropped.Scene.Preset != "city" || len(dropped.Editions) != 0 || dropped.PrintRev != b.PrintRev {
		t.Fatal("discarded wrong edition", err)
	}
	if _, err = chooseEdition(a.ID, a.PrintRev, ""); err == nil {
		t.Fatal("reopened discarded print")
	}
}

func TestPrintedEditionIdentityAndLimit(t *testing.T) {
	setCardMachine(t)
	d := codedDesign{cardID: [8]byte{4, 1, 6}, kind: 2, name: "friend"}
	var first, last binderCard
	for i := range maxCardEditions {
		var err error
		last, err = addCard(savedEdition(t, d, byte(i)))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = last
		}
	}
	if _, err := addCard(savedEdition(t, d, maxCardEditions)); err == nil || !strings.Contains(err.Error(), "edition limit") {
		t.Fatal("did not bound disk use", err)
	}
	if cards, err := storedCards(); err != nil || len(cards) != 1 || cards[0].PrintRev != last.PrintRev || len(cards[0].Editions) != maxCardEditions {
		t.Fatal("limit evicted an existing print", err)
	}
	if _, err := chooseEdition(last.ID, first.PrintRev, ""); err != nil {
		t.Fatal("could not switch at cap", err)
	}
	if _, err := chooseEdition("../"+last.ID, last.PrintRev, ""); err == nil {
		t.Fatal("accepted invalid path")
	}
	other := d
	other.cardID[0]++
	raw, err := os.ReadFile(savedEdition(t, other, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(editionPath(last.ID, pictureRev(raw)), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = chooseEdition(last.ID, pictureRev(raw), ""); err == nil {
		t.Fatal("selected another identity")
	}
	if err = removeCard(last.ID); err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(cardsDir(), last.ID+"*")); err != nil || len(files) != 0 {
		t.Fatal("erasure left archived prints", files, err)
	}
}
