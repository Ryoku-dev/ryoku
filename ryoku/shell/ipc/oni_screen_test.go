package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOniScreenImage(t *testing.T) {
	for _, size := range []image.Point{{100, 80}, {640, 480}, {1920, 1080}, {3000, 500}} {
		t.Run(size.String(), func(t *testing.T) {
			var src bytes.Buffer
			picture := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
			draw.Draw(picture, picture.Bounds(), &image.Uniform{C: color.RGBA{R: 180, G: 70, B: 30, A: 255}}, image.Point{}, draw.Src)
			if err := png.Encode(&src, picture); err != nil {
				t.Fatal(err)
			}
			encoded, err := oniScreenImage(src.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if len(data) > oniScreenImageLimit {
				t.Fatalf("image is too large: %d", len(data))
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width < 280 || cfg.Height < 280 || cfg.Width > 1568 || cfg.Height > 1568 {
				t.Fatalf("invalid image dimensions: %dx%d", cfg.Width, cfg.Height)
			}
			got, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			r, g, b, a := got.At(cfg.Width/2, cfg.Height/2).RGBA()
			if r>>8 != 180 || g>>8 != 70 || b>>8 != 30 || a>>8 != 255 {
				t.Fatal("screen pixels changed")
			}
		})
	}
	if _, err := oniScreenImage([]byte("not a png")); err == nil {
		t.Fatal("accepted invalid image")
	}
}

func TestOniScreenLocked(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	oldProof := lockProofValid
	lockProofValid = func() bool { return true }
	t.Cleanup(func() { lockProofValid = oldProof })
	if err := os.WriteFile(lockMarker(), []byte("locked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := oniCaptureScreen("display"); err == nil {
		t.Fatal("captured a locked screen")
	}
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	if _, err := d.callHandler("oni.voice.start")(nil); err == nil || err.Error() != "Unlock your session to use voice" {
		t.Fatalf("voice capture was not blocked while locked: %v", err)
	}
}

func TestOniPrivateScreen(t *testing.T) {
	if os.Getenv("RYOKU_LIVE_DBUS") != "oni-private-screen" {
		t.Skip("requires a private compositor")
	}
	useLiveSession(t)
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	prefix := filepath.Join("/run/user", fmt.Sprint(os.Getuid()), "oni-screen-proof-")
	if !strings.HasPrefix(runtime, prefix) || !strings.HasPrefix(os.Getenv("NIRI_SOCKET"), runtime+"/") || !strings.HasPrefix(os.Getenv("WAYLAND_DISPLAY"), runtime+"/") {
		t.Fatal("refusing to capture outside the private compositor")
	}
	data, err := oniCaptureScreen("winit")
	if err != nil || len(data) == 0 {
		t.Fatalf("private screen capture failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runtime, "oni-capture-proof.png"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := oniCaptureScreen("not-an-output"); err == nil {
		t.Fatal("accepted an unknown display")
	}
}
