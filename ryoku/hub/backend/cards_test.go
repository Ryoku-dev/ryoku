package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sharedCard(t *testing.T, d codedDesign, format string) string {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	img := drawCard(levels, 1.45, color.RGBA{18, 12, 0, 255}, color.RGBA{226, 214, 196, 255})
	var raw bytes.Buffer
	switch format {
	case "png":
		err = png.Encode(&raw, img)
	case "gif":
		err = gif.Encode(&raw, img, nil)
	default:
		raw.Write(jpegOf(t, img, 80))
	}
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "shared."+format)
	if err := os.WriteFile(path, raw.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCardsAddStoresEntryAndLiftsOwnPicture(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := atomicWrite(profileConfigPath(), []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	d := codedDesign{kind: 2, cardID: [8]byte{0x3f, 0xa2, 0xc1, 4, 5, 6, 7, 8}, name: "friend", tagline: "hello", epithet: "Ryoku",
		threads: 16, ramGb: 46, refresh: 165, width: 2560, gpuClass: 2, gpu: "NVIDIA GeForce RTX 4060 Laptop GPU", distro: 1, wm: 2}
	out := captureStdout(t, func() {
		if err := runCards([]string{"add", sharedCard(t, d, "jpg")}); err != nil {
			t.Fatal(err)
		}
	})
	var entry binderCard
	if err := json.Unmarshal([]byte(out), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.ID != "3fa2c10405060708" || entry.Name != d.name || entry.Tagline != d.tagline || entry.Epithet != d.epithet || entry.Added.IsZero() {
		t.Fatalf("bad entry: %+v", entry)
	}
	wantHW := cardHardware{Threads: 16, RamGb: 46, Refresh: 164, Width: 2560, GPUClass: 2, GPU: "RTX 4060", Distro: "Arch Linux", WM: "Niri"}
	if entry.HW != wantHW {
		t.Fatalf("hardware = %+v, want %+v", entry.HW, wantHW)
	}
	if entry.Hero.Kind != "custom" || entry.Hero.Source != "" || !filepath.IsAbs(entry.Hero.File) || entry.Hero.File != filepath.Join(cardsDir(), entry.ID+".png") {
		t.Fatalf("bad lifted hero: %+v", entry.Hero)
	}
	f, err := os.Open(entry.Hero.File)
	if err != nil {
		t.Fatal(err)
	}
	pic, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := pic.At(pic.Bounds().Dx()/2, pic.Bounds().Dy()/2).RGBA()
	if pic.Bounds().Dx() != 813 || pic.Bounds().Dy() != 566 || r>>8 < 150 {
		t.Fatalf("lifted %v, red %d: not the visible window", pic.Bounds(), r>>8)
	}
	stored, err := os.ReadFile(filepath.Join(cardsDir(), entry.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved binderCard
	if err := json.Unmarshal(stored, &saved); err != nil || !reflect.DeepEqual(saved, entry) {
		t.Fatalf("stored entry differs: %+v (%v)", saved, err)
	}
	d.refresh, d.gpu = 164, "RTX 4060"
	decoded, err := decodeLevels(entry.Levels)
	if err != nil || decoded != d {
		t.Fatalf("entry levels = %+v (%v), want %+v", decoded, err, d)
	}
	if profile, err := os.ReadFile(profileConfigPath()); err != nil || string(profile) != sampleProfile {
		t.Fatalf("adding a card changed my profile: %q (%v)", profile, err)
	}
}

func TestCardsSameOwnerReplacesKeepingAdded(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	d := codedDesign{kind: 2, cardID: [8]byte{1, 2, 3}, name: "first"}
	entry, err := addCard(sharedCard(t, d, "png"))
	if err != nil {
		t.Fatal(err)
	}
	entry.Added = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	old, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(cardsDir(), entry.ID+".json"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	d.kind, d.name, d.gallerySrc = 1, "second", "hawk"
	updated, err := addCard(sharedCard(t, d, "gif"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != entry.ID || !updated.Added.Equal(entry.Added) || updated.Name != "second" || updated.Hero != (cardHero{Kind: "gallery", Source: "hawk.png"}) {
		t.Fatalf("bad replacement: %+v", updated)
	}
	if _, err := os.Stat(entry.Hero.File); !os.IsNotExist(err) {
		t.Fatalf("replacement left the old own picture: %v", err)
	}
	view, err := listCards(false)
	cards := view.Cards
	if err != nil || len(cards) != 1 || !reflect.DeepEqual(cards[0], updated) {
		t.Fatalf("replaced card list = %+v (%v)", cards, err)
	}
}

// A friend's newer card brings its picture into the same file, so the picture's revision must
// change with it or Settings goes on showing the picture it loaded first.
func TestCardsReplacedPictureGetsANewRevision(t *testing.T) {
	setCardMachine(t)
	d := codedDesign{kind: 2, cardID: [8]byte{4, 5, 6}, name: "friend"}
	painted := func(fill color.RGBA) string {
		path := sharedCard(t, d, "png")
		raw, _ := os.ReadFile(path)
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		card := image.NewRGBA(img.Bounds())
		draw.Draw(card, card.Bounds(), img, img.Bounds().Min, draw.Src)
		figure := image.Rect(windowRect.Min.X*3/2, windowRect.Min.Y*3/2, windowRect.Max.X*4/3, windowRect.Max.Y*4/3)
		draw.Draw(card, figure, &image.Uniform{fill}, image.Point{}, draw.Src)
		var out bytes.Buffer
		if err := png.Encode(&out, card); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first, err := addCard(painted(color.RGBA{200, 40, 40, 255}))
	if err != nil || !validPictureRev(first.Hero.Rev) {
		t.Fatalf("first card: %+v (%v)", first.Hero, err)
	}
	second, err := addCard(painted(color.RGBA{40, 40, 200, 255}))
	if err != nil || second.Hero.File != first.Hero.File || second.Hero.Rev == first.Hero.Rev || !validPictureRev(second.Hero.Rev) {
		t.Fatalf("replaced picture kept its revision: %+v then %+v (%v)", first.Hero, second.Hero, err)
	}
	view, err := listCards(false)
	cards := view.Cards
	if err != nil || len(cards) != 1 || cards[0].Hero.Rev != second.Hero.Rev {
		t.Fatalf("listed revision: %+v (%v)", cards, err)
	}
}

func TestCardsRefuseOwnCardAndGarbage(t *testing.T) {
	owner := setCardMachine(t)
	if _, err := addCard(sharedCard(t, codedDesign{cardID: owner}, "jpg")); err == nil || !strings.Contains(err.Error(), "your own card") {
		t.Fatalf("own card refusal = %v", err)
	}
	plain := filepath.Join(t.TempDir(), "plain.png")
	writeTinyPNG(t, plain)
	garbage := filepath.Join(t.TempDir(), "garbage.jpg")
	if err := os.WriteFile(garbage, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{plain, garbage} {
		if _, err := addCard(path); !errors.Is(err, errNoCardCode) {
			t.Fatalf("garbage refusal = %v", err)
		}
	}
	if _, err := os.Stat(cardsDir()); !os.IsNotExist(err) {
		t.Fatalf("refused card wrote to the binder: %v", err)
	}
}

func TestCardsListOrderAndRemove(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	out := captureStdout(t, func() {
		if err := runCards([]string{"list"}); err != nil {
			t.Fatal(err)
		}
	})
	var empty binderView
	if e := json.Unmarshal([]byte(out), &empty); e != nil || empty.Cards == nil || len(empty.Cards) != 0 || empty.Checked != 0 || empty.Next != 0 || empty.Paused != "" ||
		empty.Holder || empty.HolderLeft != -1 || empty.HolderReset%86400 != 0 || empty.HolderReset <= time.Now().Unix() {
		t.Fatalf("empty binder = %q", out)
	}
	var entries []binderCard
	for i := range 3 {
		d := codedDesign{kind: 2, cardID: [8]byte{byte(i + 1), 2, 3}, name: "friend"}
		entry, err := addCard(sharedCard(t, d, "png"))
		if err != nil {
			t.Fatal(err)
		}
		entry.Added = time.Date(2026, 11, 10+i, 20, 45, 0, 0, time.UTC)
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(cardsDir(), entry.ID+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	view, err := listCards(false)
	cards := view.Cards
	if err != nil || len(cards) != 3 || cards[0].ID != entries[2].ID || cards[1].ID != entries[1].ID || cards[2].ID != entries[0].ID {
		t.Fatalf("list order = %+v (%v)", cards, err)
	}
	if err := runCards([]string{"remove", entries[1].ID}); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".json", ".png"} {
		if _, err := os.Stat(filepath.Join(cardsDir(), entries[1].ID+ext)); !os.IsNotExist(err) {
			t.Fatalf("remove left %s: %v", ext, err)
		}
	}
	view, err = listCards(false)
	cards = view.Cards
	if err != nil || len(cards) != 2 {
		t.Fatalf("list after remove = %+v (%v)", cards, err)
	}
	if err := removeCard("../escape"); err == nil {
		t.Fatal("remove accepted a path instead of an id")
	}
}

func TestCardsClipboardFallsBackToJPEG(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	d := codedDesign{cardID: [8]byte{4, 5, 6}, name: "clipboard"}
	path := sharedCard(t, d, "jpg")
	bin := t.TempDir()
	// A private wl-paste substitute leaves the real clipboard untouched.
	if err := os.WriteFile(filepath.Join(bin, "wl-paste"), []byte("#!/bin/sh\n[ \"$3\" = image/jpeg ] || exit 1\nexec /usr/bin/cat \"$CARD_CLIPBOARD_TEST\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Card media inspection still decodes through bubblewrap, which TestMain
	// exposes on the suite PATH; keep it reachable beside the private stub.
	stubPath := bin
	if bwrapPath, err := exec.LookPath("bwrap"); err == nil {
		stubPath += string(os.PathListSeparator) + filepath.Dir(bwrapPath)
	}
	t.Setenv("PATH", stubPath)
	t.Setenv("CARD_CLIPBOARD_TEST", path)
	entry, err := addCard("--clipboard")
	if err != nil || entry.ID != hex.EncodeToString(d.cardID[:]) || entry.Hero != (cardHero{Kind: "default"}) {
		t.Fatalf("clipboard card = %+v (%v)", entry, err)
	}
}
