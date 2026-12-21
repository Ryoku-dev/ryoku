package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func musicTestSource(t *testing.T, duration string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "my song.m4a")
	if out, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
		"aevalsrc=0.12*sin(2*PI*440*t)*gte(t\\,5):s=48000:d="+duration,
		"-metadata", "title=private recording", "-c:a", "aac", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	return path
}

func musicTestCall(t *testing.T, args ...string) musicInfo {
	t.Helper()
	result, err := runStudioMusic(args)
	if err != nil {
		t.Fatal(args, err)
	}
	info, ok := result.(musicInfo)
	if !ok {
		t.Fatal("missing preview", result)
	}
	return info
}

func TestStudioMusicSelection(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "song")
	wantError := func(args ...string) {
		t.Helper()
		if _, err := runStudioMusic(args); err == nil {
			t.Fatal("accepted", args)
		}
	}
	empty := func() {
		t.Helper()
		if out, err := studioMusicBytes(id); err != nil || len(out) != 0 {
			t.Fatal("unexpected clip", err)
		}
	}
	private := func(path string) {
		t.Helper()
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("audio file is not private", path, err)
		}
	}
	empty()
	wantError("inspect", id, "https://example.invalid/song.mp3")
	wantError("inspect", id, musicTestSource(t, "2"))
	wantError("set", id, "0", "5000")
	path := musicTestSource(t, "10.3")
	link := filepath.Join(t.TempDir(), "link.m4a")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	wantError("inspect", id, link)
	playlist := filepath.Join(t.TempDir(), "playlist.m3u")
	if err := os.WriteFile(playlist, []byte("#EXTM3U\n"+path+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wantError("inspect", id, playlist)
	if err := os.Truncate(playlist, maxSongBytes+1); err != nil {
		t.Fatal(err)
	}
	wantError("inspect", id, playlist)
	preview := musicTestCall(t, "inspect", id, path)
	private(preview.Source)
	if preview.DurationMS < 10200 || preview.DurationMS > 10350 || len(preview.Peaks) < 200 || preview.Revision == "" {
		t.Fatal("incorrect duration or waveform", preview.DurationMS)
	}
	if filepath.Dir(preview.Source) == dir || filepath.Ext(preview.Source) != ".wav" || preview.Peaks[0] != 0 {
		t.Fatal("preview leaks into the project or incorrect starting waveform")
	}
	for _, args := range [][]string{{"-1", "5000"}, {"0", "4999"}, {"0", "60001"}, {"7000", "5000"}, {"0", "5000", "stale"}} {
		wantError(append([]string{"set", id}, args...)...)
	}
	empty()
	clip := musicTestCall(t, "set", id, "5100", "5000", preview.Revision)
	private(clip.Source)
	if clip.DurationMS != 5000 || clip.Source != filepath.Join(dir, "music.opus") || clip.Peaks[0] < 0.5 {
		t.Fatal("wrong excerpt", clip.DurationMS, clip.Peaks[0])
	}
	if _, err := os.Stat(preview.Source); !os.IsNotExist(err) {
		t.Fatal("source preview retained")
	}
	raw, err := studioMusicBytes(id)
	if err != nil || len(raw) > 65000 || bytes.Contains(raw, []byte("private recording")) {
		t.Fatal("wrong clip", len(raw), err)
	}
	wav, err := musicWave(raw)
	if err != nil || len(wav) != 44+5*192000 || string(wav[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(wav[40:44])) != len(wav)-44 {
		t.Fatal("wrong playback", len(wav), err)
	}
	for _, altered := range [][]byte{raw[:len(raw)-1], append(bytes.Clone(raw), 0), bytes.Repeat(raw, 2), []byte("OggS")} {
		if musicClipShape(altered) == nil {
			t.Fatal("bad Ogg accepted")
		}
	}
	withTags := bytes.Clone(raw)
	i := bytes.Index(withTags, []byte("OpusTags"))
	if i < 0 {
		t.Fatal("missing Opus tags")
	}
	withTags[i+18] = 1 // A non-empty user comment list is outside the card format.
	if musicClipShape(withTags) == nil {
		t.Fatal("metadata accepted")
	}
	mutated := bytes.Clone(raw)
	mutated[len(mutated)-55] ^= 1
	if validateMusicClip(mutated) == nil {
		t.Fatal("corrupt packet accepted")
	}
	replacement := musicTestCall(t, "inspect", id, path)
	wantError("cancel", id, preview.Revision)
	wantError("set", id, "0", "5000", preview.Revision)
	if _, err := runStudioMusic([]string{"cancel", id, replacement.Revision}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	saved := musicTestCall(t, "get", id)
	if saved.Revision != clip.Revision || saved.DurationMS != clip.DurationMS {
		t.Fatal("lost saved selection")
	}
	wantError("remove", id, "stale")
	if _, err := runStudioMusic([]string{"remove", id, saved.Revision}); err != nil {
		t.Fatal(err)
	}
	empty()
}

func TestStudioMusicMaximumAndCancel(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "one minute")
	source := musicTestSource(t, "61")
	first := musicTestCall(t, "inspect", id, source)
	if _, err := runStudioMusic([]string{"cancel", id, first.Revision}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.Source); !os.IsNotExist(err) {
		t.Fatal("preview survived cancellation")
	}
	next := musicTestCall(t, "inspect", id, source)
	clip := musicTestCall(t, "set", id, "500", "60000", next.Revision)
	if clip.DurationMS != 60000 {
		t.Fatal(clip.DurationMS)
	}
	raw, err := studioMusicBytes(id)
	if err != nil || len(raw) > maxMusicBytes || len(raw) < 720000 {
		t.Fatal(len(raw), err)
	}
	if err := os.Remove(clip.Source); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(dir, "music.opus")); err != nil {
		t.Fatal(err)
	}
	if _, err := studioMusicBytes(id); err == nil {
		t.Fatal("followed a symlink")
	}
}

func TestStudioMusicFormats(t *testing.T) {
	studioTestHome(t)
	id, _ := studioTestCreate(t, "sources")
	for i, ext := range []string{"wav", "mp3", "ogg", "opus", "flac", "aac"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test."+ext)
			if out, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
				"sine=frequency=440:sample_rate=44100:duration=7", path).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			p := musicTestCall(t, "inspect", id, path)
			// Exercise partial packets on either side of the encoder's
			// 6.5 ms delay as well as the 1-second Ogg page boundary.
			ms := []int{5001, 5013, 5014, 5993, 5994, 6001}[i]
			s := musicTestCall(t, "set", id, "13", strconv.Itoa(ms), p.Revision)
			if s.DurationMS != ms {
				t.Fatalf("expected %d ms, got %d", ms, s.DurationMS)
			}
		})
	}
}
