package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStudioPackLease(t *testing.T) {
	home := studioCLIHome(t)
	id, dir := studioTestCreate(t, "Lease")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	// Pause the renderer after it has been given its frame directory.
	if err := os.WriteFile(filepath.Join(home, "qs"), []byte(`#!/bin/sh
printf '%s' "$RYOKU_STUDIO_JOB" > "$HOME/job"
while [ ! -f "$HOME/finish" ]; do sleep 0.02; done
`), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "pack"), 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "pack", "old")
	if err := os.WriteFile(old, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{"cancel", "edit", "finish"} {
		t.Run(mode, func(t *testing.T) {
			os.Remove(filepath.Join(home, "job"))
			os.Remove(filepath.Join(home, "finish"))
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			done := make(chan struct{})
			var result studioBakeResult
			var err error
			go func() {
				defer close(done)
				result, err = studioBakeProject(ctx, id, true)
			}()
			var job studioRenderJob
			for {
				data, _ := os.ReadFile(filepath.Join(home, "job"))
				if json.Unmarshal(data, &job) == nil {
					break
				}
				select {
				case <-done:
					t.Fatalf("pack returned before drawing: %v, %v", result, err)
				case <-ctx.Done():
					t.Fatal("renderer did not start")
				case <-time.After(10 * time.Millisecond):
				}
			}
			if job.Frames == "" || job.Frames == filepath.Join(dir, "frames") {
				t.Fatalf("expected private frames, got %q", job.Frames)
			}
			if mode == "cancel" {
				if other, err := studioPack(id); err != nil || other.OK || other.Error != "busy" {
					t.Fatalf("second pack: %+v, %v", other, err)
				}
				if _, err := studioFrames(id); err == nil || err.Error() != "busy" {
					t.Fatalf("frames: %v", err)
				}
				if other, err := studioBake(id); err != nil || other.OK || other.Error != "busy" {
					t.Fatalf("bake: %+v, %v", other, err)
				}
				cancel()
			} else {
				if mode == "edit" {
					studioSay(t, "rename", id, "Changed")
				}
				for path, body := range map[string]string{
					filepath.Join(job.Frames, "bake.json"): `{"fps":12,"planes":{}}`,
					job.Answer:                             `{"ok":true}`,
				} {
					if err := os.WriteFile(path, []byte(body), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(home, "finish"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("the lease was not released")
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) ||
				mode == "edit" && (err != nil || result.Error != "changed" || result.OK || result.Pack != "") ||
				mode == "finish" && (err != nil || !result.OK || !studioRegular(filepath.Join(result.Pack, "design.json"))) {
				t.Fatalf("pack: %+v, %v", result, err)
			}
			if studioRegular(old) != (mode != "finish") {
				t.Fatal("the previous pack was replaced at the wrong time")
			}
			if _, err := os.Stat(job.Frames); !os.IsNotExist(err) {
				t.Fatalf("private frames left behind: %v", err)
			}
		})
	}
}

func TestStudioBakeRefusesEarlierFrames(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "Early")
	if _, err := studioFrames(id); err != nil {
		t.Fatal(err)
	}
	studioSay(t, "set", id, "name=Late")
	if got := studioSay(t, "bake", id); got != `{"ok":false,"error":"changed"}` {
		t.Fatalf("bake used frames from an earlier revision: %s", got)
	}
}

// Qt grabs at the window's scale: on the owner's 4/3 screen every pack bake failed with
// "background frame 0 is 840x1173, not 630x880". A frame of the plane's shape is scaled
// back to its size; a frame of another shape is still refused.
func TestStudioFramePathsTakeAScaledScreen(t *testing.T) {
	dir := t.TempDir()
	for i := range 2 {
		studioTestFrame(t, dir, "art0", i, 747, 520, image.Rect(0, 0, 100, 100))
	}
	paths, err := studioFramePaths(dir, "art0", 2)
	if err != nil {
		t.Fatalf("a frame drawn on a 4/3 screen was refused: %v", err)
	}
	for _, p := range paths {
		raw, _ := os.ReadFile(p)
		if cfg, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil || cfg.Width != 560 || cfg.Height != 390 {
			t.Fatalf("%s is %dx%d, %v", p, cfg.Width, cfg.Height, err)
		}
	}
	studioTestFrame(t, dir, "art0", 1, 560, 560, image.Rect(0, 0, 10, 10))
	if _, err := studioFramePaths(dir, "art0", 2); err == nil || !strings.Contains(err.Error(), "art0 frame 1 is 560x560, not 560x390") {
		t.Fatalf("a frame of another shape: %v", err)
	}
}

func TestStudioPackExchangeFallback(t *testing.T) {
	original := studioExchange
	t.Cleanup(func() { studioExchange = original })
	for _, failure := range []error{syscall.EINVAL, syscall.ENOSYS, syscall.EOPNOTSUPP, syscall.EACCES} {
		studioExchange = func(int, string, int, string, uint) error { return failure }
		dir := filepath.Join(t.TempDir(), "pack")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		old := filepath.Join(dir, "old")
		if err := os.WriteFile(old, nil, 0600); err != nil {
			t.Fatal(err)
		}
		err := studioInstallPack(designPack{root: dir, names: []string{"new"}, files: map[string][]byte{"new": []byte("pack")}})
		if failure == syscall.EACCES {
			if err != failure || !studioRegular(old) {
				t.Fatal("unexpected swap error discarded the previous pack")
			}
		} else if err != nil || studioRegular(old) || !studioRegular(filepath.Join(dir, "new")) {
			t.Fatalf("swap error %v: %v", failure, err)
		}
	}
}

func TestStudioBakeEncoderHonoursCancellation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "img2webp"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		studioTestFrame(t, dir, "art0", i, 560, 390, image.Rect(0, 0, 10, 10))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := studioBakePlanes(ctx, dir, studioBakeRequest{Planes: map[string]studioBakePlaneRequest{"art0": {Frames: 2}}})
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("encoder ignored cancellation: %v", err)
	}
}
