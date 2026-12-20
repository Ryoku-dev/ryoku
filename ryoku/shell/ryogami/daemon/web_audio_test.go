package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpectrumBandsFindsSinePeak(t *testing.T) {
	samples := make([]float64, webAudioWindow)
	for i := range samples {
		samples[i] = 0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(webAudioRate))
	}
	bands := spectrumBands(samples)
	peak := 0
	for i, v := range bands {
		if v > bands[peak] {
			peak = i
		}
	}
	if peak < 32 || peak > 37 {
		t.Fatalf("1 kHz peak band = %d (%v)", peak, bands)
	}
	if bands[peak] < 0.3 {
		t.Fatalf("1 kHz peak amplitude = %v", bands[peak])
	}
	if bands[0] > 0.1 || bands[60] > 0.1 {
		t.Fatalf("out-of-band energy: low=%v high=%v", bands[0], bands[60])
	}
}

func TestDecodeStereoF32(t *testing.T) {
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:], math.Float32bits(0.25))
	binary.LittleEndian.PutUint32(buf[4:], math.Float32bits(-0.5))
	left, right := make([]float64, 2), make([]float64, 2)
	decodeStereoF32(buf, left, right)
	if left[0] != 0.25 || right[0] != -0.5 || left[1] != 0 || right[1] != 0 {
		t.Fatalf("decoded left=%v right=%v", left, right)
	}
}

func TestAudioLoopStreamsSpectrumFrames(t *testing.T) {
	dir := t.TempDir()
	pcm := make([]byte, webAudioWindow*2*4)
	for i := 0; i < webAudioWindow; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(webAudioRate)))
		binary.LittleEndian.PutUint32(pcm[i*8:], math.Float32bits(v))
		binary.LittleEndian.PutUint32(pcm[i*8+4:], math.Float32bits(v))
	}
	pcmPath := filepath.Join(dir, "pcm.bin")
	if err := os.WriteFile(pcmPath, pcm, 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nexec /bin/cat " + pcmPath + "\n"
	if err := os.WriteFile(filepath.Join(dir, "parec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	m := newWebManager()
	out := make(chan string, 4)
	m.helper = &webHelper{out: out}
	m.slots["DP-2"] = &webSlot{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.audioLoop(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("audioLoop did not stop after cancel")
		}
	}()

	var line string
	select {
	case line = <-out:
	case <-time.After(3 * time.Second):
		t.Fatal("no audio frame arrived")
	}
	if !strings.HasPrefix(line, "A[") {
		t.Fatalf("unexpected audio line %q", line)
	}
	var bands []float64
	if err := json.Unmarshal([]byte(line[1:]), &bands); err != nil {
		t.Fatalf("audio frame json: %v", err)
	}
	if len(bands) != webAudioBands*2 {
		t.Fatalf("audio frame length = %d, want %d", len(bands), webAudioBands*2)
	}
	for _, offset := range []int{0, webAudioBands} {
		peak := 0.0
		for _, v := range bands[offset : offset+webAudioBands] {
			if v > peak {
				peak = v
			}
		}
		if peak < 0.3 {
			t.Fatalf("channel at %d has peak %v, want a 1 kHz tone", offset, peak)
		}
	}
}

func TestAudioLoopRetriesMissingParec(t *testing.T) {
	dir := t.TempDir()
	pcm := make([]byte, webAudioWindow*2*4)
	for i := 0; i < webAudioWindow; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(webAudioRate)))
		binary.LittleEndian.PutUint32(pcm[i*8:], math.Float32bits(v))
		binary.LittleEndian.PutUint32(pcm[i*8+4:], math.Float32bits(v))
	}
	pcmPath := filepath.Join(dir, "pcm.bin")
	if err := os.WriteFile(pcmPath, pcm, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	m := newWebManager()
	out := make(chan string, 4)
	m.helper = &webHelper{out: out}
	m.slots["DP-2"] = &webSlot{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.audioLoop(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("audioLoop did not stop after cancel")
		}
	}()

	time.Sleep(100 * time.Millisecond)
	script := "#!/bin/sh\nexec /bin/cat " + pcmPath + "\n"
	if err := os.WriteFile(filepath.Join(dir, "parec"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	select {
	case line := <-out:
		if !strings.HasPrefix(line, "A[") {
			t.Fatalf("unexpected audio line %q", line)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("audioLoop did not pick up parec after it appeared")
	}
}
