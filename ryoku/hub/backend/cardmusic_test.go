package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
)

func TestPlayableMusicBothContainersAndEditions(t *testing.T) {
	studioTestHome(t)
	design := codedDesign{kind: 2, cardID: setCardMachine(t), name: "arc"}
	id, _ := studioTestCreate(t, "sound")
	source := musicTestSource(t, "12")
	musicTestCall(t, "inspect", id, source)
	musicTestCall(t, "set", id, "5100", "5200")
	clip, err := studioMusicBytes(id)
	if err != nil || len(clip) == 0 {
		t.Fatal("missing clip", err)
	}
	copyID, err := studioDuplicate(id)
	if err != nil {
		t.Fatal(err)
	}
	if copyClip, err := studioMusicBytes(copyID); err != nil || !bytes.Equal(clip, copyClip) {
		t.Fatal("duplicate lost its clip", err)
	}
	settings, _ := json.Marshal(testScene())
	code, _ := json.Marshal(mustOriginalLevels(t, design))
	src := saveScenePicture(t, testSceneImage())
	png := filepath.Join(t.TempDir(), "original.png")
	args := []string{"card", "--signed-scene", string(settings), string(code), "-", src, png, "--music-project", id}
	if err := runProfile(args); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(png)
	if err != nil || bytes.Count(raw, clip) != 1 || bytes.Contains(raw, []byte("private recording")) || bytes.Contains(raw, []byte(id)) {
		t.Fatal("only the selected clip may travel", err)
	}
	img, err := decodePicture(raw)
	if err != nil {
		t.Fatal(err)
	}
	gift, err := openCardImage(raw, img)
	if err != nil || !bytes.HasSuffix(gift.media.body, clip) {
		t.Fatal("cannot read the music in the original", err)
	}
	device, err := parseStickerPacket(gift.packet)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(gift.media.body)
	changed[len(changed)-1] ^= 1
	for _, body := range [][]byte{changed, {1}, make([]byte, maxMusicBytes+65)} {
		swapped := (cardMedia{musicChunk, body}).embed(raw)
		if _, err := readCardMedia(swapped, gift.packet, device.device); !errors.Is(err, errStickerSignature) {
			t.Fatal("accepted invalid clip with new CRC", err)
		}
		if _, err := openCardImage(swapped, img); !errors.Is(err, errStickerSignature) {
			t.Fatal("accepted invalid original", err)
		}
	}
	if _, err := readCardMedia(raw, append(bytes.Clone(gift.packet), 1), device.device); !errors.Is(err, errStickerSignature) {
		t.Fatal("reused music with a different sticker", err)
	}
	dir := t.TempDir()
	for i := range 3 {
		n := studioNRGBA(testSceneImage())
		draw.Draw(n, image.Rect(20, 20, 160, 160), image.NewUniform(color.RGBA{B: byte(i * 90), A: 255}), image.Point{}, draw.Src)
		data, err := pngBytes(n)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("frame-%03d.png", i)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	gif := filepath.Join(t.TempDir(), "moving.gif")
	if err := runProfile([]string{"card", "--signed-frames", png, "--frames", dir, "--delay", "100", "--name", "ryoku-card-art", gif}); err != nil {
		t.Fatal(err)
	}
	if _, err := runStudioMusic([]string{"remove", id}); err != nil {
		t.Fatal(err)
	}
	silent := filepath.Join(t.TempDir(), "silent.png")
	args[6] = silent
	if err := runProfile(args); err != nil {
		t.Fatal(err)
	}
	preview := musicTestCall(t, "inspect", copyID, source)
	if err := studioDelete(copyID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(preview.Source); !os.IsNotExist(err) {
		t.Fatal("deleted project left source audio behind")
	}

	setCardMachine(t)
	var entry binderCard
	for _, path := range []string{png, gif} {
		next, err := addCard(path)
		if err != nil || !next.SceneOriginal || !validPictureRev(next.MusicRev) || entry.ID != "" && next.PrintRev != entry.PrintRev {
			t.Fatal("lost the signed audio edition", err)
		}
		entry = next
		view, err := listCards(false)
		if err != nil || len(view.Cards) != 1 || view.Cards[0].MusicRev != entry.MusicRev {
			t.Fatal("music lost after reopening Binder", err)
		}
	}
	file := filepath.Join(cardsDir(), entry.ID+".png")
	if _, err = addCard(file); !errors.Is(err, errOriginalRequired) {
		t.Fatal("normalized poster accepted as original", err)
	}
	other, err := addCard(silent)
	if err != nil || other.MusicRev != "" || other.PrintRev == entry.PrintRev {
		t.Fatal("unexpected silent print", err)
	}
	if _, err = playCardMedia(entry.ID, entry.MusicRev, false); err == nil {
		t.Fatal("played an inactive edition")
	}
	back, err := chooseEdition(entry.ID, entry.PrintRev, "")
	if err != nil || back.MusicRev != entry.MusicRev {
		t.Fatal("edition lost music", err)
	}
	playback, err := playCardMedia(entry.ID, entry.MusicRev, false)
	if err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(playback)
	if err != nil || !bytes.HasPrefix(wav, []byte("RIFF")) || len(wav) != musicHeaderSize+5200*musicBytesPerMS {
		t.Fatal("wrong playback duration", err)
	}
	if err := os.WriteFile(file, raw[:len(raw)/2], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := playCardMedia(entry.ID, entry.MusicRev, false); err == nil {
		t.Fatal("played changed poster")
	}
	if err := removeCard(entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(playback); !os.IsNotExist(err) {
		t.Fatal("forgot to remove the decoded track")
	}
}
