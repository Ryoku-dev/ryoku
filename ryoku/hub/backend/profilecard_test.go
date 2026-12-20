package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// movingCardFrames writes frames of this machine's card in which something in the window moves,
// the way Settings renders a moving card for Share
func movingCardTestFrames(t *testing.T, owner [8]byte, frames int) string {
	t.Helper()
	levels, err := encodeLevels(codedDesign{kind: 2, cardID: owner, name: "nero", tagline: "moving", epithet: "Ryoku"})
	if err != nil {
		t.Fatal(err)
	}
	still := drawCard(levels, 1, color.RGBA{18, 12, 0, 255}, color.RGBA{226, 214, 196, 255})
	dir := t.TempDir()
	for i := range frames {
		frame := image.NewRGBA(still.Bounds())
		draw.Draw(frame, frame.Bounds(), still, image.Point{}, draw.Src)
		patch := image.Rect(60+i*40, 150, 140+i*40, 230)
		draw.Draw(frame, patch, &image.Uniform{color.RGBA{40, uint8(30 * i), 220, 255}}, image.Point{}, draw.Src)
		var raw bytes.Buffer
		if err := png.Encode(&raw, frame); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("frame-%03d.png", i)), raw.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMovingCardPlaysAndOpensAsThisCard(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	owner := setCardMachine(t)
	out := filepath.Join(t.TempDir(), "card.gif")
	if err := writeMovingCard(movingCardTestFrames(t, owner, 6), 100, "ryoku-card-nero", out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) < 2 || g.LoopCount != 0 || g.Delay[1] != 10 {
		t.Fatalf("not a looping moving card: %d frames, loop %d, delays %v", len(g.Image), g.LoopCount, g.Delay)
	}
	// a friend pasting it reads this machine's card
	img, err := decodeCardPicture(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, d, err := readCard(img); err != nil || d.cardID != owner {
		t.Fatalf("moving card read back as %x (%v)", d.cardID, err)
	}
}

func TestMovingCardRefusesForeignOrBrokenFrames(t *testing.T) {
	owner := setCardMachine(t)
	dir := movingCardTestFrames(t, owner, 3)
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMovingCard(dir, 100, "ryoku-card-nero", filepath.Join(t.TempDir(), "a.gif")); err == nil || !strings.Contains(err.Error(), "unexpected file") {
		t.Fatalf("stray file accepted: %v", err)
	}
	dir = movingCardTestFrames(t, owner, 3)
	if err := os.Rename(filepath.Join(dir, "frame-002.png"), filepath.Join(dir, "frame-005.png")); err != nil {
		t.Fatal(err)
	}
	if err := writeMovingCard(dir, 100, "ryoku-card-nero", filepath.Join(t.TempDir(), "b.gif")); err == nil {
		t.Fatal("gap in the frames accepted")
	}
	if err := writeMovingCard(movingCardTestFrames(t, owner, 1), 100, "ryoku-card-nero", filepath.Join(t.TempDir(), "c.gif")); err == nil {
		t.Fatal("a single frame passed as a moving card")
	}
	if err := writeMovingCard(movingCardTestFrames(t, owner, 2), 100, "../escape", filepath.Join(t.TempDir(), "d.gif")); err == nil {
		t.Fatal("a path passed as the card's file name")
	}
}

func TestMovingCardFromAnotherMachineIsNotShared(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	setCardMachine(t)
	err := writeMovingCard(movingCardTestFrames(t, [8]byte{9, 9, 9}, 3), 100, "ryoku-card-nero", filepath.Join(t.TempDir(), "e.gif"))
	if err == nil || !strings.Contains(err.Error(), "another card") {
		t.Fatalf("someone else's card was shared as this one: %v", err)
	}
}

func TestClipboardFileNamesOneLocalFile(t *testing.T) {
	for _, tc := range []struct {
		list string
		want string
	}{
		{"file:///home/nero/.cache/ryoku/card-share/ryoku-card-nero.gif\r\n", "/home/nero/.cache/ryoku/card-share/ryoku-card-nero.gif"},
		{"# copied\nfile://localhost/tmp/card%20one.gif\n", "/tmp/card one.gif"},
		{"file:///a.gif\nfile:///b.gif\n", ""},
		{"https://example.com/card.gif\n", ""},
		{"file://otherhost/tmp/card.gif\n", ""},
		{"file:relative.gif\n", ""},
		{"", ""},
	} {
		got, ok := clipboardFile(tc.list)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("%q: got %q %v, want %q", tc.list, got, ok, tc.want)
		}
	}
}

func TestBinderOpensACardAChatAppTurnedIntoVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	friend := codedDesign{kind: 2, cardID: [8]byte{4, 5, 6}, name: "friend"}
	still := sharedCard(t, friend, "png")
	video := filepath.Join(t.TempDir(), "card.mp4")
	// Telegram and WhatsApp send a GIF on as H.264 MP4 in yuv420p
	if out, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-loop", "1", "-i", still, "-t", "1", "-r", "10",
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-pix_fmt", "yuv420p", video).CombinedOutput(); err != nil {
		t.Skip("ffmpeg cannot make an MP4 here: ", string(out))
	}
	entry, err := addCard(video)
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "0405060000000000" || entry.Name != "friend" {
		t.Fatalf("video card opened as %s %q", entry.ID, entry.Name)
	}
}

func TestMovingCardRetriesOversizedPalette(t *testing.T) {
	owner := setCardMachine(t)
	dir := movingCardTestFrames(t, owner, 2)
	// Cross the encoder's bounded pipe on purpose. The second invocation
	// should get a smaller palette without raising the upload cap.
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
cat >/dev/null
case "$*" in
 *max_colors=256*) printf '%010000000d' 0 ;;
 *max_colors=128*) echo "second palette" >&2; exit 1 ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	err := writeMovingCard(dir, 100, "ryoku-card-test", filepath.Join(bin, "card.gif"))
	if err == nil || !strings.Contains(err.Error(), "second palette") {
		t.Fatalf("did not retry the oversized palette: %v", err)
	}
}

func TestMovingCardShrinksOnlySignedChatPreview(t *testing.T) {
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	studioTestHome(t)
	owner := setCardMachine(t)
	spec := testScene()
	spec.Sticker.Back = true
	full := signedSample(t, codedDesign{kind: 2, cardID: owner}, spec, nil, "")
	signed := saveScenePicture(t, full)
	original, err := os.ReadFile(signed)
	if err != nil {
		t.Fatal(err)
	}
	frames := t.TempDir()
	for i := range 3 {
		frame := testSceneImage()
		draw.Draw(frame, image.Rect(80, 90, 165, 195), image.NewUniform(color.RGBA{R: byte(i * 103), A: 255}), image.Point{}, draw.Src)
		raw, err := pngBytes(frame)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(frames, fmt.Sprintf("frame-%03d.png", i)), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pixels, w, h, err := readMovingFrames(frames)
	if err != nil {
		t.Fatal(err)
	}
	native, err := encodeMovingCard(pixels, w, h, 100, 256)
	if err != nil {
		t.Fatal(err)
	}
	config, err := gif.DecodeConfig(bytes.NewReader(native))
	if err != nil || config.Width != w || config.Height != h || hasGIFPrint(native) {
		t.Fatal("native encoder changed the card", err)
	}
	// At the native resolution the GIF alone fits exactly, but adding the
	// signed PNG crosses the cap. Run the real encoder for the smaller GIF.
	bin := t.TempDir()
	t.Setenv("REAL_FFMPEG", real)
	t.Setenv("PREVIEW_LIMIT", fmt.Sprint(movingCardBytes))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
case "$*" in
 *"scale=$PREVIEW_WIDTH:-1"*) exec "$REAL_FFMPEG" "$@" ;;
esac
cat >/dev/null
printf 'GIF89a%0*d' "$((PREVIEW_LIMIT-6))" 0
`
	if err = os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{525, 420} {
		t.Setenv("PREVIEW_WIDTH", fmt.Sprint(width))
		dst := filepath.Join(bin, "result.gif")
		if err = writeMovingImage(frames, 100, "ryoku-card", dst, "", signed); err != nil {
			t.Fatal(width, err)
		}
		raw, err := os.ReadFile(dst)
		if err != nil || len(raw) > movingCardBytes {
			t.Fatal(len(raw), err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if len(g.Image) != len(pixels) || g.LoopCount != 0 || g.Config.Width != width || g.Config.Height != (width*h+w/2)/w {
			t.Fatalf("bad GIF layout: %dx%d %d frames", g.Config.Width, g.Config.Height, len(g.Image))
		}
		for _, delay := range g.Delay {
			if delay != 10 {
				t.Errorf("changed GIF timing: %v", g.Delay)
			}
		}
		packet, err := readMatrix(g.Image[0])
		if err != nil {
			t.Fatal(err)
		}
		sticker, err := parseStickerPacket(packet)
		if err != nil {
			t.Fatal(err)
		}
		print, err := gifPrint(raw, sticker.device)
		if err != nil || !bytes.Equal(print, original) {
			t.Fatal("signed PNG changed", err)
		}
	}
	// A legacy GIF has no signed full-resolution companion. Do not
	// rescale its machine-readable ticks after all three palettes fail.
	t.Setenv("PREVIEW_LIMIT", fmt.Sprint(movingCardBytes+1))
	t.Setenv("PREVIEW_WIDTH", "525")
	err = writeMovingCard(frames, 100, "legacy", filepath.Join(bin, "legacy.gif"))
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("legacy fallback: %v", err)
	}
}
