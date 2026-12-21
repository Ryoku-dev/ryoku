package main

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func movieFixture(t *testing.T, name, source string, args ...string) string {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe", "bwrap"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " unavailable")
		}
	}
	path := filepath.Join(t.TempDir(), name)
	args = append([]string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", source}, args...)
	if out, err := exec.Command("ffmpeg", append(args, "-threads:v", "1", "-metadata", "title=secret-take", "-metadata:s:v", "comment=secret-take", path)...).CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v: %s", err, out)
	}
	return path
}

func TestVideoCardCodec(t *testing.T) {
	path := movieFixture(t, "clip.mp4", "testsrc2=s=128x240:r=30", "-f", "lavfi", "-i", "sine=frequency=400", "-c:v", "libx264", "-c:a", "aac", "-t", "2")
	clip, info, err := prepareVideo(path)
	if err != nil {
		t.Fatal(err)
	}

	// AAC pads its last frame: some ffmpeg builds (GitHub's runner) report the
	// 2 s clip as 2020 ms, and the poster clamps to the last video frame anyway.
	if info.Width != 128 || info.Height != 240 || !info.Audio || info.DurationMS < 2000 || info.DurationMS > 2050 || len(clip) > maxVideoBytes || bytes.Contains(clip, []byte("secret-take")) {
		t.Fatalf("unexpected output %+v, %d bytes", info, len(clip))
	}
	if got, err := checkVideo(clip); err != nil || got != info {
		t.Fatalf("probe: %+v, %v", got, err)
	}
	first, err := videoPoster(clip, 0)
	if err != nil {
		t.Fatal(err)
	}
	last, err := videoPoster(clip, info.DurationMS-1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(last))
	if err != nil || img.Bounds().Dx() != info.Width || img.Bounds().Dy() != info.Height || bytes.Equal(first, last) {
		t.Fatalf("selected frame mismatch: %v", err)
	}
	played, err := videoPlayback(clip)
	if err != nil || bytes.Equal(played, clip) || videoEnvelope(played, mediaOutputLimit) != nil || bytes.Contains(played, []byte("secret-take")) {
		t.Fatalf("playback: %d bytes, %v", len(played), err)
	}
	if playInfo, err := checkVideo(played); err != nil || !playInfo.Audio {
		t.Fatalf("sound lost in playback: %+v %v", playInfo, err)
	}
	for _, malformed := range [][]byte{nil, clip[:11], clip[:len(clip)-1], append(bytes.Clone(clip), 0), make([]byte, maxVideoBytes+1)} {
		if videoShape(malformed) == nil {
			t.Error("malformed envelope accepted")
		}
	}
	external := bytes.Clone(clip)
	i := bytes.Index(external, []byte("url "))
	if i < 0 {
		t.Fatal("no data reference")
	}
	external[i+7] = 0 // clear the self-contained flag
	if _, err := checkVideo(external); err == nil {
		t.Fatal("external track accepted")
	}
	broken := bytes.Clone(clip)
	i = bytes.Index(broken, []byte("mdat"))
	if i < 0 {
		t.Fatal("no media data")
	}
	clear(broken[i+4:])
	if mp4, err := videoPlayback(broken); err == nil || len(mp4) != 0 {
		t.Fatal("bad frames reached player")
	}
	t.Setenv("PATH", t.TempDir())
	if mp4, err := videoPlayback(clip); err == nil || len(mp4) != 0 {
		t.Fatal("played without sandbox")
	}
}

func TestVideoCardLengthBoundary(t *testing.T) {
	path := movieFixture(t, "minute.mov", "testsrc2=s=96x54:r=2:d=60", "-c:v", "libx264")
	clip, info, err := prepareVideo(path)
	if err != nil || info.DurationMS != 60000 || info.Audio || len(clip) > maxVideoBytes {
		t.Fatalf("60-second silent movie: %+v %v", info, err)
	}
	path = movieFixture(t, "long.mp4", "testsrc2=s=96x54:r=2:d=60.5", "-c:v", "libx264")
	if _, _, err := prepareVideo(path); err != errVideoLength {
		t.Fatalf("long movie: %v", err)
	}
	path = movieFixture(t, "sound.mp4", "testsrc2=s=96x54:r=2:d=1", "-f", "lavfi", "-i", "sine=frequency=400:duration=60.5:sample_rate=8000", "-c:v", "libx264", "-c:a", "aac")
	if _, _, err := prepareVideo(path); err != errVideoLength {
		t.Fatalf("long audio: %v", err)
	}
}

func TestVideoCardRejectsTracks(t *testing.T) {
	const source = "testsrc2=s=96x54:r=2:d=1"
	for _, args := range [][]string{
		{"-map", "0:v", "-map", "0:v", "-c:v", "libx264"},
		{"-f", "lavfi", "-i", "sine=frequency=400:duration=1", "-map", "0:v", "-map", "1:a", "-map", "1:a", "-c:v", "libx264", "-c:a", "aac"},
	} {
		path := movieFixture(t, "extra.mp4", source, args...)
		if _, _, err := prepareVideo(path); err != errVideoFormat {
			t.Fatalf("extra track: %v", err)
		}
	}
}

func TestVideoCardLocalInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(path, []byte("#EXTM3U\nsegment.mp4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, dir, link, "https://example.invalid/movie.mp4", "relative.mov"} {
		if _, _, err := prepareVideo(name); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	if err := os.Truncate(path, maxVideoInput+1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareVideo(path); err == nil {
		t.Fatal("oversized input accepted")
	}
}

func TestVideoCardWebM(t *testing.T) {
	path := movieFixture(t, "clip.webm", "testsrc2=s=192x108:r=24:d=1", "-c:v", "libvpx", "-f", "webm")
	clip, info, err := prepareVideo(path)
	if err != nil || info.Audio || info.Width != 192 || info.Height != 108 || info.DurationMS != 1000 || videoShape(clip) != nil {
		t.Fatalf("webm conversion: %+v %v", info, err)
	}
}
