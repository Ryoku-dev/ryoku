package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func videoTestCall(t *testing.T, args ...string) *studioVideo {
	t.Helper()
	v, err := studioCommand(append([]string{"video"}, args...), bytes.NewReader(nil))
	if err != nil {
		t.Fatal(args[0], err)
	}
	m, _ := v.(*studioVideo)
	return m
}

func TestSignedVideoThumbnail(t *testing.T) {
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), name: "film"}
	id, dir := studioTestCreate(t, "cinema")
	source := movieFixture(t, "private-take.mp4", "testsrc2=s=240x128:r=30", "-f", "lavfi", "-i", "sine=frequency=520", "-c:v", "libx264", "-c:a", "aac", "-t", "2")
	draft := videoTestCall(t, "inspect", id, source)
	if !draft.Audio {
		t.Fatal("inspected preview is missing its audio track")
	}
	if draft.DurationMS != 2000 {
		t.Fatalf("preview duration = %d ms, want 2000 ms", draft.DurationMS)
	}
	if videoTestCall(t, "get", id) != nil {
		t.Fatal("get found a saved video after inspect, before set")
	}
	if _, err := runStudioVideo([]string{"set", id, "2000", draft.Revision}); err == nil {
		t.Fatal("accepted frame after end")
	}
	first, err := os.ReadFile(draft.Poster)
	if err != nil {
		t.Fatal(err)
	}
	saved := videoTestCall(t, "set", id, "1030", draft.Revision)
	if _, err = os.Stat(draft.Source); !os.IsNotExist(err) {
		t.Fatal("pending clip left on disk")
	}
	poster, err := os.ReadFile(saved.Poster)
	if err != nil || bytes.Equal(first, poster) || saved.PosterMS != 1030 {
		t.Fatal("wrong selected frame", err)
	}
	if _, err = runStudioVideo([]string{"remove", id, draft.Revision}); !errors.Is(err, errVideoChanged) {
		t.Fatal("stale picker removed saved clip", err)
	}
	copyID, err := studioDuplicate(id)
	if err != nil || videoTestCall(t, "get", copyID).Revision != saved.Revision {
		t.Fatal("local duplicate lost clip", err)
	}
	clip, err := os.ReadFile(saved.Source)
	if err != nil {
		t.Fatal(err)
	}
	scene := testScene()
	scene.Preset = "print"
	settings, _ := json.Marshal(scene)
	code, _ := json.Marshal(mustOriginalLevels(t, d))
	src := saveScenePicture(t, testSceneImage())
	file := filepath.Join(t.TempDir(), "movie.png")
	args := []string{"card", "--signed-scene", string(settings), string(code), "-", src, file, "--video-project", id, saved.Revision}
	if err = runProfile(args); err != nil {
		t.Fatal(err)
	}
	if err = runProfile(append(args[:7:7], "--music-project", id)); !errors.Is(err, errVideoChanged) {
		t.Fatal("saved video silently lost", err)
	}
	if _, err = stampMovingFrames(file, nil, 0, 0); err == nil {
		t.Fatal("accepted video as a GIF companion")
	}
	raw, err := os.ReadFile(file)
	if err != nil || bytes.Contains(raw, []byte("private-take")) || bytes.Contains(raw, []byte("secret-take")) || bytes.Contains(raw, []byte(id)) {
		t.Fatal("source details in PNG", err)
	}
	img, err := decodePicture(raw)
	if err != nil {
		t.Fatal(err)
	}
	gift, err := openCardImage(raw, img)
	if err != nil || gift.media.kind != videoChunk || !bytes.HasSuffix(gift.media.body, clip) || !gift.full {
		t.Fatal("video print did not verify", err)
	}
	packet, err := parseStickerPacket(gift.packet)
	if err != nil {
		t.Fatal(err)
	}
	bare, err := pngBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = openCardImage(bare, img); !errors.Is(err, errOriginalRequired) {
		t.Fatal("accepted screenshot", err)
	}
	altered := bytes.Clone(gift.media.body)
	altered[len(altered)-1] ^= 1
	for _, m := range []cardMedia{{videoChunk, altered}, {musicChunk, gift.media.body}, {videoChunk, make([]byte, maxVideoBytes+65)}} {
		swapped := m.embed(bare)
		if _, err = readCardMedia(swapped, gift.packet, packet.device); err == nil {
			t.Fatal("accepted changed media with a fresh CRC")
		}
		if _, err = openCardImage(swapped, img); err == nil {
			t.Fatal("accepted changed file")
		}
	}
	if _, err = readCardMedia(raw, append(bytes.Clone(gift.packet), 1), packet.device); err == nil {
		t.Fatal("accepted a different sticker")
	}
	if _, err = readCardMedia(gift.media.embed(raw), gift.packet, packet.device); err == nil {
		t.Fatal("accepted duplicate clip")
	}
	updated := videoTestCall(t, "set", id, "450", saved.Revision)
	if err = runProfile(args); !errors.Is(err, errVideoChanged) {
		t.Fatal("signed a different revision", err)
	}
	videoTestCall(t, "remove", id, updated.Revision)
	if _, err = os.Stat(filepath.Join(dir, "video")); !os.IsNotExist(err) {
		t.Fatal("saved clip not removed")
	}
	silent := filepath.Join(t.TempDir(), "silent.png")
	args[6] = silent
	if err = runProfile(args[:7]); err != nil {
		t.Fatal(err)
	}
	other := videoTestCall(t, "get", copyID)
	if err = os.WriteFile(other.Poster, first, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = runStudioVideo([]string{"get", copyID}); !errors.Is(err, errVideoChanged) {
		t.Fatal("tampered cover trusted", err)
	}
	draft = videoTestCall(t, "inspect", id, source)
	videoTestCall(t, "cancel", id, draft.Revision)
	if _, err = os.Stat(draft.Source); !os.IsNotExist(err) {
		t.Fatal("cancel left preview")
	}

	setCardMachine(t)
	entry, err := addCard(file)
	if err != nil || !entry.SceneOriginal || !validPictureRev(entry.VideoRev) || entry.MusicRev != "" {
		t.Fatal("missing video", err)
	}
	view, err := listCards(false)
	if err != nil || len(view.Cards) != 1 || view.Cards[0].VideoRev != entry.VideoRev {
		t.Fatal("lost on reload", err)
	}
	cache, err := teamCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cache, "card-video-"+entry.ID+"-"+entry.VideoRev+".mp4")
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("decoded before Play")
	}
	stored := filepath.Join(cardsDir(), entry.ID+".png")
	if _, err = addCard(stored); !errors.Is(err, errOriginalRequired) {
		t.Fatal("accepted Binder copy", err)
	}
	if _, err = addCard(silent); err != nil {
		t.Fatal(err)
	}
	if _, err = playCardMedia(entry.ID, entry.VideoRev, true); err == nil {
		t.Fatal("played inactive print")
	}
	back, err := chooseEdition(entry.ID, entry.PrintRev, "")
	if err != nil || back.VideoRev != entry.VideoRev {
		t.Fatal("switch lost video", err)
	}
	if _, err = playCardMedia(entry.ID, entry.VideoRev, false); err == nil {
		t.Fatal("played video as music")
	}
	output, err := playCardMedia(entry.ID, entry.VideoRev, true)
	if err != nil || output != path {
		t.Fatal("playback", err)
	}
	local, err := os.ReadFile(output)
	if err != nil || bytes.Equal(local, clip) || videoEnvelope(local, mediaOutputLimit) != nil {
		t.Fatal("expected a fresh MP4", err)
	}
	if err = os.WriteFile(stored, bare, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = playCardMedia(entry.ID, entry.VideoRev, true); err == nil {
		t.Fatal("trusted modified poster")
	}
	if err = removeCard(entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cached playback left behind")
	}
}

func TestLargeVideoUsesSmallPNGChunks(t *testing.T) {
	// Standalone image readers can discard or warn on one multi-megabyte unknown chunk.
	raw, err := pngBytes(testSceneImage())
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{42}, maxVideoBytes+64)
	out := (cardMedia{videoChunk, payload}).embed(raw)
	if _, err = decodePicture(out); err != nil {
		t.Fatal(err)
	}
	rest := out[afterIHDR:]
	for len(payload) > 0 {
		n := int(binary.BigEndian.Uint32(rest))
		if n < 1 || n > 1<<20 || n > len(payload) || string(rest[4:8]) != videoChunk || !bytes.Equal(rest[8:8+n], payload[:n]) {
			t.Fatal("invalid PNG block", n)
		}
		rest, payload = rest[n+12:], payload[n:]
	}
	if !bytes.Equal(rest, raw[afterIHDR:]) {
		t.Fatal("damaged thumbnail")
	}
}
