package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testScene() studioScene {
	return studioScene{Preset: "pond", Zoom: 1, Night: true, Sticker: studioSticker{Enabled: true, Finish: "orbit", X: .25, Y: .74}}
}

func testSceneImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(51, 21, 681, 901))
	draw.Draw(img, img.Bounds().Inset(8), image.NewUniform(color.RGBA{0x32, 0x79, 0x38, 255}), image.Point{}, draw.Src)
	return img
}

func saveScenePicture(t *testing.T, img image.Image) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pond.ryokucard")
	raw, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScenePrintRoundTrip(t *testing.T) {
	d := codedDesign{kind: 2, cardID: [8]byte{15, 19}, threads: 24, name: "print"}
	levels, _ := encodeLevels(d)
	for _, visible := range []bool{true, false} {
		img := testSceneImage()
		if visible {
			putSticker(t, img, img.Bounds().Min.Add(image.Pt(405, 396)), 3, d)
		}
		scene := testScene()
		scene.Sticker.Back = !visible
		out, err := attachScenePrint(img, levels, scene)
		if err != nil {
			t.Fatal(err)
		}
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
				a, b, c, d := img.At(x, y).RGBA()
				aa, bb, cc, dd := out.At(x, y).RGBA()
				if a != aa || b != bb || uint8(c>>8)^uint8(cc>>8) > 1 || d != dd {
					t.Fatalf("changed more than one low bit at %d,%d", x, y)
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, out); err != nil {
			t.Fatal(err)
		}
		// Simulate a clipboard that decodes and re-encodes pixels.
		reloaded, err := png.Decode(&buf)
		if err != nil {
			t.Fatal(err)
		}
		// The 2.0.6 binder can only see the printed face. A modern
		// round trip alone would pass even if the front sticker broke.
		face, sticker, err := readVisibleCard(reloaded)
		if visible && (err != nil || !sticker || face != d) {
			t.Fatalf("front sticker lost its identity: %+v, %v", face, err)
		}
		if !visible && !errors.Is(err, errNoCardCode) {
			t.Fatalf("unexpected code on clean face: %+v, %v", face, err)
		}
		got, print, imported, _, err := readSharedPrint(reloaded)
		if err != nil || got != d || !print || !reflect.DeepEqual(imported, &scene) {
			t.Fatalf("visible %v, got %+v: %v", visible, got, err)
		}
	}
}

func TestScenePrintRejectsConflictAndInvalidSettings(t *testing.T) {
	d := codedDesign{kind: 2, cardID: [8]byte{1}}
	levels, _ := encodeLevels(d)
	img := testSceneImage()
	bad := testScene()
	bad.Preset = "../../foreign.qml"
	if _, err := attachScenePrint(img, levels, bad); err == nil {
		t.Fatal("accepted unknown preset")
	}
	if _, err := attachScenePrint(img, nil, testScene()); err == nil {
		t.Fatal("accepted missing identity")
	}
	if _, err := attachScenePrint(img, levels, testScene(), []byte("not a picture")); err == nil {
		t.Fatal("accepted invalid overlay")
	}
	if _, err := attachScenePrint(image.NewRGBA(image.Rect(0, 0, 8, 8)), levels, testScene()); err == nil {
		t.Fatal("accepted clipped payload")
	}
	out, err := attachScenePrint(img, levels, testScene())
	if err != nil {
		t.Fatal(err)
	}
	putSticker(t, out.(draw.Image), img.Bounds().Min.Add(image.Pt(410, 480)), 4, codedDesign{cardID: [8]byte{2}})
	if _, _, err := readSharedCard(out); !errors.Is(err, errMultipleCards) {
		t.Fatalf("conflicting cards: %v", err)
	}
}

func TestScenePrintBinder(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), threads: 16, name: "scene"}
	levels, _ := encodeLevels(d)
	code, _ := json.Marshal(levels)
	settings, _ := json.Marshal(testScene())
	art := image.NewNRGBA(image.Rect(0, 0, 161, 270))
	art.SetNRGBA(31, 27, color.NRGBA{0x2e, 0x66, 0xf1, 128})
	rendered, overlay := saveScenePicture(t, testSceneImage()), saveScenePicture(t, art)
	path := filepath.Join(t.TempDir(), "export.ryokucard")
	if err := writeSceneCard(rendered, path, string(settings), string(code), overlay); err != nil {
		t.Fatal(err)
	}
	if _, err := addCard(path); err == nil {
		t.Fatal("imported own scene")
	}
	// A separate temporary machine can add this card but cannot reissue its code.
	setCardMachine(t)
	if err := writeSceneCard(rendered, path, string(settings), string(code), overlay); err == nil {
		t.Fatal("exported foreign code")
	}
	entry, err := addCard(path)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Scene == nil || !reflect.DeepEqual(*entry.Scene, testScene()) || entry.PrintRev == "" || entry.SceneArtRev == "" || entry.Verified || entry.Signed || entry.Badge != nil {
		t.Fatalf("unexpected scene entry: %+v", entry)
	}
	artPath := filepath.Join(cardsDir(), entry.ID+".scene.png")
	pngFile, err := os.ReadFile(artPath)
	if err != nil || entry.SceneArtRev != pictureRev(pngFile) {
		t.Fatal("missing scene artwork", err)
	}
	cards, err := storedCards()
	if err != nil || len(cards) != 1 || !reflect.DeepEqual(cards[0].Scene, entry.Scene) || cards[0].SceneArtRev != entry.SceneArtRev {
		t.Fatal("lost scene", cards, err)
	}
	if err := os.WriteFile(artPath, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	cards, err = storedCards()
	if err != nil || len(cards) != 1 || cards[0].Scene != nil || cards[0].PrintRev == "" {
		t.Fatal("damaged artwork should fall back to still", err)
	}
	if err := os.WriteFile(artPath, pngFile, 0600); err != nil {
		t.Fatal(err)
	}
	// Modified binder metadata cannot grant a role or activate unknown scene code.
	entry.Verified = true
	entry.Signed = true
	entry.Scene.Preset = "foreign"
	raw, _ := json.Marshal(entry)
	if err = os.WriteFile(filepath.Join(cardsDir(), entry.ID+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	cards, err = storedCards()
	if err != nil || len(cards) != 1 || cards[0].Scene != nil || cards[0].Verified || cards[0].Signed || cards[0].SceneArtRev != "" {
		t.Fatal("trusted injected scene", cards, err)
	}
	if _, err := addCard(sharedCard(t, d, "png")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(artPath); !os.IsNotExist(err) {
		t.Fatal("classic replacement left scene artwork", err)
	}
}

func TestScenePrintCorruption(t *testing.T) {
	levels, _ := encodeLevels(codedDesign{kind: 2, cardID: [8]byte{6}})
	for _, bit := range []int{sceneHeader*8 + 4, (len(sceneMagic)+2)*8 + 7} {
		out, err := attachScenePrint(testSceneImage(), levels, testScene())
		if err != nil {
			t.Fatal(err)
		}
		n := out.(*image.NRGBA)
		n.Pix[n.PixOffset(n.Rect.Min.X+8+bit, n.Rect.Min.Y+8)+2] ^= 1
		if _, _, err := readSharedCard(out); !errors.Is(err, errScenePrint) {
			t.Fatalf("accepted damage at %d: %v", bit, err)
		}
	}
}

func TestScenePrintCopyFile(t *testing.T) {
	for _, tc := range []struct{ flag, dest, ext string }{
		{"--scene", "--copy-file", ".ryokucard"},
		{"--signed-scene", "--copy", ".png"},
	} {
		t.Run(tc.ext, func(t *testing.T) { testCopySceneFile(t, tc.flag, tc.dest, tc.ext) })
	}
}

func testCopySceneFile(t *testing.T, flag, dest, ext string) {
	studioTestHome(t)
	t.Chdir(t.TempDir())
	id := setCardMachine(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache with spaces"))
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	clip := filepath.Join(bin, "uri")
	t.Setenv("CARD_CLIPBOARD_TEST", clip)
	for name, cmd := range map[string]string{
		"wl-copy":  `[ "$2" = text/uri-list ] && cat > "$CARD_CLIPBOARD_TEST"`,
		"wl-paste": `[ "$3" = text/uri-list ] && cat "$CARD_CLIPBOARD_TEST"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+cmd+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	levels, _ := encodeLevels(codedDesign{kind: 2, cardID: id})
	code, _ := json.Marshal(levels)
	rendered := saveScenePicture(t, testSceneImage())
	copyFile := func(preset string) string {
		t.Helper()
		scene := testScene()
		scene.Preset = preset
		settings, _ := json.Marshal(scene)
		if err := runProfile([]string{"card", flag, string(settings), string(code), "-", rendered, dest}); err != nil {
			t.Fatal(err)
		}
		uri, err := os.ReadFile(clip)
		if err != nil {
			t.Fatal(err)
		}
		path, ok := clipboardFile(string(uri))
		if !ok || filepath.Ext(path) != ext || filepath.Dir(path) != filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ryoku", "card-share") {
			t.Fatalf("bad card URI %q", uri)
		}
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("expected a private file", err)
		}
		return path
	}
	first := copyFile("pond")
	if copyFile("city") == first {
		t.Fatal("overwrote a queued card")
	}
	for _, dst := range []string{"--copy-file", "still.ryokucard"} {
		if err := runProfile([]string{"card", rendered, dst}); err == nil {
			t.Fatal("exported a plain image as a playable file", dst)
		}
	}
	setCardMachine(t)
	for path, preset := range map[string]string{first: "pond", "--clipboard": "city"} {
		entry, err := addCard(path)
		if err != nil || entry.Scene == nil || entry.Scene.Preset != preset || entry.SceneOriginal != (ext == ".png") {
			t.Fatal("lost queued scene", preset, err)
		}
	}
}

func TestScenePrintClipboardKeepsSignedIdentitySeparate(t *testing.T) {
	owner, _, device := badgeTestKeys(t)
	setCardMachine(t)
	g := newFakeGate(t)
	id := cardID(badgeDevicePublic(device))
	live := codedDesign{cardID: id, name: "live", kind: 2, threads: 16}
	record, err := recordSign(live, nil, device, 1000, recordLook{})
	if err != nil {
		t.Fatal(err)
	}
	g.records[record.ID] = record
	original := codedDesign{cardID: id, name: "print", kind: 2, threads: 2}
	levels, _ := encodeLevels(original)
	out, err := attachScenePrint(testSceneImage(), levels, testScene())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err = os.WriteFile(filepath.Join(bin, "wl-paste"), []byte("#!/bin/sh\n[ \"$3\" = image/png ] || exit 1\nexec cat \"$CARD_CLIPBOARD_TEST\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CARD_CLIPBOARD_TEST", saveScenePicture(t, out))
	entry, err := addCard("--clipboard")
	if err != nil {
		t.Fatal(err)
	}
	check := func(c binderCard, wantBadge bool) {
		t.Helper()
		gotLive, e := decodeLevels(c.Levels)
		gotPrint, f := decodeLevels(c.SceneLevels)
		if e != nil || f != nil || gotLive != live || gotPrint != original || c.Scene == nil || c.PrintRev == "" || !c.Signed || c.Verified != wantBadge || (c.Badge != nil) != wantBadge {
			t.Fatalf("unexpected live or print identity: %v, %v, %v, %v, %v %v", gotLive, gotPrint, c.Signed, c.Verified, e, f)
		}
	}
	check(entry, false)
	g.badges = []string{badgeTestCode(t, 1, 4, owner, device, "Neur0map")}
	makeDue(t)
	check(listed(t).Cards[0], true)
	g.badges = nil
	makeDue(t)
	check(listed(t).Cards[0], false)
}
