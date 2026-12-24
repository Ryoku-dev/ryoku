package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func signedSample(t *testing.T, d codedDesign, spec studioScene, art []byte, badge string) image.Image {
	t.Helper()
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	img, err := signPlayableImage(testSceneImage(), levels, spec, art, badge)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func frameWithPacket(t *testing.T, packet []byte, sticker studioSticker) *image.NRGBA {
	t.Helper()
	n := studioNRGBA(testSceneImage())
	if err := paintMatrix(n, packet, sticker); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPlayableStickerOfflineCopyAndReopen(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), threads: 16, name: "moon"}
	spec := testScene()
	spec.Preset = "dragon"
	spec.Yaw = -21
	spec.Sticker.Back = true
	img := signedSample(t, d, spec, nil, "")
	path := savePlayablePNG(t, img)
	packet, err := readMatrix(img)
	if err != nil {
		t.Fatal(err)
	}
	setCardMachine(t)
	for range 2 {
		got, err := addCard(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Editions) != 0 || got.SceneCreator != d.name {
			t.Fatal("lost creator or duplicated a forwarded edition")
		}
		if !got.SceneSticker || !reflect.DeepEqual(got.Scene, &spec) || got.Name != "moon" || got.Verified || got.ScenePin != nil || got.Badge != nil {
			t.Fatal("wrong scene or trust level")
		}
		list, err := storedCards()
		if err != nil || len(list) != 1 || !list[0].SceneSticker || !reflect.DeepEqual(list[0].Scene, &spec) {
			t.Fatal("reopening lost validated scene", err)
		}
		got.StickerProof = packet
		if stored, _ := storedScene(got); stored == nil {
			t.Fatal("lost validated scene")
		}
		got.Scene.Preset = "city"
		if stored, _ := storedScene(got); stored != nil {
			t.Fatal("accepted edited cached settings")
		}
	}
}

func TestPlayableRejectsLegacyReplacement(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
	spec := testScene()
	path := savePlayablePNG(t, signedSample(t, d, spec, nil, ""))
	setCardMachine(t)
	if _, err := addCard(path); err != nil {
		t.Fatal(err)
	}
	old := testSceneImage()
	putSticker(t, old, image.Pt(90, 90), 3, d)
	if _, err := addCard(saveScenePicture(t, old)); !errors.Is(err, errStickerSignature) {
		t.Fatal("untrusted downgrade", err)
	}
	if list, err := storedCards(); err != nil || len(list) != 1 || !list[0].SceneSticker {
		t.Fatal("signed print was replaced", err)
	}
}

func TestPreviouslyCollectedVectorStickerReopensOffline(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(seed)
	setCardMachine(t)
	for _, kind := range []string{"puppet", "morph"} {
		spec := testScene()
		spec.Preset, spec.Builtin, spec.LoopMS = "print", kind, 3000
		packet, err := stickerPacket(seed, "", d, spec, []byte("vector fallback"), nil)
		if err != nil {
			t.Fatal(err)
		}
		packet = legacyPacket(packet, seed)
		frame := frameWithPacket(t, packet, spec.Sticker)
		if _, err = addCard(saveScenePicture(t, frame)); !errors.Is(err, errOriginalRequired) {
			t.Fatal("imported a frame as a new card", err)
		}
		local, err := readCardImage(nil, frame, true)
		if err != nil || !reflect.DeepEqual(local.scene, &spec) {
			t.Fatal("lost saved vector loop", err)
		}
	}
}

func TestPlayablePacketBindsDeviceAndRecipe(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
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
	for i := range packet {
		if _, err := parseStickerPacket(packet[:i]); err == nil {
			t.Fatalf("truncation %d", i)
		}
		edited := bytes.Clone(packet)
		edited[i] ^= 1
		if _, err := parseStickerPacket(edited); err == nil {
			t.Fatalf("mutation %d", i)
		}
	}
	other := bytes.Repeat([]byte{3}, ed25519.SeedSize)
	body := bytes.Clone(packet[:len(packet)-ed25519.SignatureSize])
	copy(body[len(playableMagic):], badgeDevicePublic(other))
	if _, err := parseStickerPacket(append(body, signDomain(other, playableDomain, body)...)); err == nil {
		t.Fatal("another device claimed the original card ID")
	}
	// Even a correctly signed unknown recipe or URL cannot invoke a handler.
	body = bytes.Clone(packet[:len(packet)-ed25519.SignatureSize-compactBase])
	body = append(body, "https://example.invalid/"...)
	unknown := append(body, signDomain(seed, playableDomain, body)...)
	if _, err := openCardImage(nil, frameWithPacket(t, unknown, spec.Sticker)); !errors.Is(err, errStickerSignature) {
		t.Fatal("accepted non-scene", err)
	}
}

func TestPlayableTamperAndMixedCodesFailClosed(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
	spec := testScene()
	pic := studioNRGBA(signedSample(t, d, spec, nil, ""))
	packet, err := readMatrix(pic)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the inner pixel and sticker checks even with an authentic
	// outer file signature. No altered image should reach the Binder.
	pic.Pix[pic.PixOffset(320, 321)] ^= 8
	changed := savePlayablePNG(t, pic)
	pic.Pix[pic.PixOffset(320, 321)] ^= 8
	pic.Pix[pic.PixOffset(8, 8)] ^= 1
	damaged := savePlayablePNG(t, pic)
	mixed := frameWithPacket(t, packet, spec.Sticker)
	putSticker(t, mixed, image.Pt(35, 50), 3, d)
	two := savePlayablePNG(t, mixed)
	packet[len(packet)-1] ^= 1
	forged := savePlayablePNG(t, frameWithPacket(t, packet, spec.Sticker))
	setCardMachine(t)
	for path, want := range map[string]error{changed: errStickerSignature, damaged: errStickerSignature, two: errMultipleCards, forged: errStickerSignature} {
		if _, err := importCard(path, true); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	}
	if cards, err := storedCards(); err != nil || len(cards) > 0 {
		t.Fatal("stored rejected card", err)
	}
}

func TestPlayableBadgeNeedsExactPrintAndTeam(t *testing.T) {
	studioTestHome(t)
	owner, _, _ := badgeTestKeys(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(seed)
	token := badgeTestCode(t, 1, 4, owner, seed, "artist")
	if err = badgeActivate(token); err != nil {
		t.Fatal(err)
	}
	badge, err := badgeActive()
	if err != nil {
		t.Fatal(err)
	}
	team := teamVerifyWire(teamWireList{V: 1, Badges: []string{token}})
	spec := testScene()
	full := signedSample(t, d, spec, nil, badge.ID)
	packet, err := readMatrix(full)
	if err != nil {
		t.Fatal(err)
	}
	path := savePlayablePNG(t, full)
	setCardMachine(t)
	entry, err := addCard(path)
	if err != nil || entry.ScenePin != nil {
		t.Fatal("sticker issued a team badge", err)
	}
	if live := binderEnrichCard(entry, team, true); live.ScenePin == nil {
		t.Fatal("lost verified team pin")
	}
	if _, err = addCard(saveScenePicture(t, frameWithPacket(t, packet, spec.Sticker))); !errors.Is(err, errOriginalRequired) {
		t.Fatal("accepted a screenshot of a team card", err)
	}
	list, err := storedCards()
	if err != nil || len(list) != 1 || binderEnrichCard(list[0], team, true).ScenePin == nil {
		t.Fatal("lost original team pin after rejected paste", err)
	}
}

func TestPlayableCustomGIFCompanion(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "art"}
	spec := testScene()
	// The exporter must sign the cleaned artwork, even if the source
	// PNG was written with different compression.
	var encoded bytes.Buffer
	writer := png.Encoder{CompressionLevel: png.NoCompression}
	if err := writer.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	art := encoded.Bytes()
	full := signedSample(t, d, spec, art, "")
	path := savePlayablePNG(t, full)
	dir := t.TempDir()
	for i := range 3 {
		n := studioNRGBA(testSceneImage())
		draw.Draw(n, image.Rect(10, 10, 200, 200), image.NewUniform(color.RGBA{R: byte(i * 90), A: 255}), image.Point{}, draw.Src)
		data, err := pngBytes(n)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("frame-%03d.png", i)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(t.TempDir(), "moving.gif")
	if err := runProfile([]string{"card", "--signed-frames", path, "--frames", dir, "--delay", "100", "--name", "ryoku-card-art", dst}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil || len(g.Image) != 3 || g.LoopCount != 0 {
		t.Fatal("chat GIF", err)
	}
	frame, err := decodeCardPicture(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = openCardImage(nil, frame); !errors.Is(err, errOriginalRequired) {
		t.Fatal("lost artwork must request the original", err)
	}
	swapped := signedSample(t, d, spec, nil, "")
	if _, err = openCardImage(raw, swapped); !errors.Is(err, errStickerSignature) {
		t.Fatal("swapped print", err)
	}
	altered := bytes.Clone(raw)
	altered[len(altered)-3] ^= 1
	if _, err = openCardImage(altered, frame); !errors.Is(err, errStickerSignature) {
		t.Fatal("accepted an alteration after the first frame", err)
	}
	packet, err := readMatrix(frame)
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseStickerPacket(packet)
	if err != nil {
		t.Fatal(err)
	}
	start := gifPrintStart(raw) + len(gifPrintID)
	for _, n := range []int{0, 1, 10, 256, 264} {
		if _, err = gifPrint(raw[:start+n], s.device); err == nil {
			t.Fatal("truncated GIF extension", n)
		}
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CLIP_FILE", filepath.Join(bin, "uri"))
	if err = os.WriteFile(filepath.Join(bin, "wl-copy"), []byte("#!/bin/sh\n[ \"$2\" = text/uri-list ] && cat > \"$CLIP_FILE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var first string
	for range 2 {
		if err = writeMovingImage(dir, 100, "ryoku-card-art", "--copy", path); err != nil {
			t.Fatal(err)
		}
		uri, err := os.ReadFile(os.Getenv("CLIP_FILE"))
		if err != nil {
			t.Fatal(err)
		}
		queued, ok := clipboardFile(string(uri))
		if !ok || queued == first || filepath.Ext(queued) != ".gif" {
			t.Fatal("overwrote a queued GIF")
		}
		if first == "" {
			first = queued
		}
	}
	setCardMachine(t)
	if original, err := addCard(first); err != nil || !original.SceneOriginal {
		t.Fatal("lost queued GIF", err)
	}
	entry, err := addCard(dst)
	if err != nil || !entry.SceneSticker || entry.SceneCreator != d.name || entry.SceneArtRev == "" || !reflect.DeepEqual(entry.Scene, &spec) {
		t.Fatal("lost custom art", err)
	}
	if list, err := storedCards(); err != nil || len(list) != 1 || list[0].Scene == nil {
		t.Fatal("invalid stored full print")
	}
}

func TestPlayableIgnoresOrdinaryQR(t *testing.T) {
	if _, err := exec.LookPath("qrencode"); err != nil {
		t.Skip("qrencode not installed")
	}
	studioTestHome(t)
	setCardMachine(t)
	dst := filepath.Join(t.TempDir(), "code.png")
	if err := exec.Command("qrencode", "-s", "19", "-o", dst, "https://example.invalid/").Run(); err != nil {
		t.Fatal(err)
	}
	for _, manual := range []bool{false, true} {
		if _, err := importCard(dst, manual); !errors.Is(err, errNoCardCode) && !errors.Is(err, errSmallCardCode) {
			t.Fatalf("ordinary QR accepted or routed: %v", err)
		}
	}
}

func TestPlayablePhotoKeepsFoilOnlyOnOriginal(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t)}
	spec := testScene()
	spec.Preset, spec.Finish, spec.FoilMask, spec.Mood = "print", "glass", "ink", "noir"
	levels, _ := encodeLevels(d)
	var packets [][]byte
	for i := range 2 {
		pic := studioNRGBA(testSceneImage())
		pic.Pix[pic.PixOffset(180, 160)] += byte(i)
		full, err := signPlayableImage(pic, levels, spec, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		packet, err := readMatrix(full)
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, packet)
		raw, err := os.ReadFile(savePlayablePNG(t, full))
		if err != nil {
			t.Fatal(err)
		}
		got, err := openCardImage(raw, full)
		if err != nil || !got.full || !reflect.DeepEqual(got.scene, &spec) {
			t.Fatal("lost foil in original", err)
		}
		if _, err := openCardImage(nil, frameWithPacket(t, packet, spec.Sticker)); !errors.Is(err, errOriginalRequired) {
			t.Fatal("accepted a single chat frame", err)
		}
	}
	if bytes.Equal(packets[0], packets[1]) {
		t.Fatal("different artwork with the same controls collapsed into one edition")
	}
}

// `studio render --code none`: a picture to post anywhere. It shows and carries nothing of the card.
func TestPlainShareIsNoCard(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "art"}
	settings, _ := json.Marshal(testScene())
	levels, err := encodeLevels(d)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := json.Marshal(levels)
	rendered, still := filepath.Join(t.TempDir(), "rendered.png"), filepath.Join(t.TempDir(), "still.png")
	want, err := pngBytes(testSceneImage())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(rendered, want, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(cardCodeEnv, "none")
	if err = writeSceneImage(rendered, still, string(settings), string(code), "-", true, cardMedia{}); err != nil {
		t.Fatal(err)
	}
	frames, moving := t.TempDir(), filepath.Join(t.TempDir(), "moving.gif")
	for i := range 2 {
		if err = os.WriteFile(filepath.Join(frames, fmt.Sprintf("frame-%03d.png", i)), want, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = writeMovingImage(frames, 100, "plain", moving, still); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{still, moving} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if hasPNGProof(raw) || hasGIFPrint(raw) {
			t.Fatal(filepath.Base(path), "still carries the card")
		}
		if peek, err := peekCard(path); err != nil || peek.Card {
			t.Fatal(filepath.Base(path), "reads as a card", err)
		}
	}
}
