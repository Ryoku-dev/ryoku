package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func needTools(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range append(names, "bwrap") {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is not installed", name)
		}
	}
}

// A picture past a card's limits is made smaller when a person picks it from their own disk,
// and is still refused everywhere a picture arrives from someone else.
func TestOwnPictureIsMadeSmaller(t *testing.T) {
	needTools(t, "ffmpeg", "ffprobe", "dwebp", "cwebp")
	dir := t.TempDir()
	big := image.NewGray(image.Rect(0, 0, 8400, 3000))
	for i := range big.Pix {
		big.Pix[i] = uint8(i / 8400 / 12)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, big, nil); err != nil {
		t.Fatal(err)
	}
	clear := image.NewNRGBA(image.Rect(0, 0, 6000, 5000))
	for y := 1000; y < 4000; y++ {
		for x := 1000; x < 5000; x++ {
			clear.SetNRGBA(x, y, color.NRGBA{200, 40, 40, 255})
		}
	}
	var alpha bytes.Buffer
	if err := png.Encode(&alpha, clear); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		raw  []byte
		ext  string
		w, h int
	}{{"photo.jpg", jpg.Bytes(), "jpg", 2560, 914}, {"cut.png", alpha.Bytes(), "png", 2560, 2133}} {
		if _, err := inspectMedia(context.Background(), c.raw, false); !errors.Is(err, errPictureTooLarge) {
			t.Fatalf("%s: a card's own check let it through: %v", c.name, err)
		}
		path := filepath.Join(dir, c.name)
		if err := os.WriteFile(path, c.raw, 0o600); err != nil {
			t.Fatal(err)
		}
		small, err := readOwnPicture(path)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		media, err := inspectMedia(context.Background(), small, false)
		if err != nil || media.Extension != c.ext || media.Width != c.w || media.Height != c.h {
			t.Fatalf("%s: got %s %dx%d, %v", c.name, media.Extension, media.Width, media.Height, err)
		}
	}
	// a still WebP is held to 2048 px, less than many wallpapers
	if err := exec.Command("cwebp", "-quiet", "-resize", "3840", "2160", filepath.Join(dir, "photo.jpg"), "-o", filepath.Join(dir, "wall.webp")).Run(); err == nil {
		small, err := readOwnPicture(filepath.Join(dir, "wall.webp"))
		if err != nil {
			t.Fatal(err)
		}
		if media, err := inspectMedia(context.Background(), small, false); err != nil || media.Width != 2560 || media.Height != 1440 {
			t.Fatalf("webp: %dx%d, %v", media.Width, media.Height, err)
		}
	}
	// nothing is touched when it already fits
	fits := filepath.Join(dir, "fits.png")
	var same bytes.Buffer
	_ = png.Encode(&same, image.NewNRGBA(image.Rect(0, 0, 30, 20)))
	_ = os.WriteFile(fits, same.Bytes(), 0o600)
	if got, err := readOwnPicture(fits); err != nil || !bytes.Equal(got, same.Bytes()) {
		t.Fatalf("a picture that fits was changed: %v", err)
	}
}

// the hard cap stays: a small file that unpacks into too many pixels is refused
func TestOwnPictureKeepsAPixelCap(t *testing.T) {
	needTools(t, "ffmpeg", "ffprobe")
	var bomb bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&bomb, image.NewPaletted(image.Rect(0, 0, 12000, 12000), color.Palette{color.Black})); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bomb.png")
	if err := os.WriteFile(path, bomb.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOwnPicture(path); err == nil {
		t.Fatal("a 144 megapixel picture was taken")
	}
}

// Art that arrives as a lossy animation grew past the limit when its frames were kept without
// loss, so a published design refused to load.
func TestLossyAnimationStaysWithinTheLimit(t *testing.T) {
	needTools(t, "dwebp", "cwebp")
	const w, h, frames = 840, 585, 36
	dir := t.TempDir()
	rng := rand.New(rand.NewSource(1))
	noise := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rng.Intn(256))
		if i%4 == 3 {
			noise.Pix[i] = 255
		}
	}
	file, err := os.Create(filepath.Join(dir, "f.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(file, noise)
	file.Close()
	if err := exec.Command("cwebp", "-quiet", "-q", "30", file.Name(), "-o", filepath.Join(dir, "f.webp")).Run(); err != nil {
		t.Fatal(err)
	}
	still, err := os.ReadFile(filepath.Join(dir, "f.webp"))
	if err != nil {
		t.Fatal(err)
	}
	chunks := append(webpExtended(w, h, 2), webpChunkBytes("ANIM", make([]byte, 6))...)
	for range frames {
		head := make([]byte, 16)
		putWebp24(head[6:9], w-1)
		putWebp24(head[9:12], h-1)
		putWebp24(head[12:15], 100)
		chunks = append(chunks, webpChunkBytes("ANMF", append(head, still[12:]...))...)
	}
	raw := webpContainer(chunks)
	media, err := inspectMedia(context.Background(), raw, false)
	if err != nil {
		t.Fatalf("%d byte animation: %v", len(raw), err)
	}
	if media.Frames != frames || media.Width != w || media.Height != h || len(media.Data) > maxMovingBytes {
		t.Fatalf("got %d frames, %dx%d, %d bytes", media.Frames, media.Width, media.Height, len(media.Data))
	}
}
