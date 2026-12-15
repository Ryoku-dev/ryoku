package mobile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type musicSpectrum struct {
	mu                              sync.Mutex
	playingUntil, freshUntil, retry time.Time
	frame                           [64]float32
	idle                            *time.Timer
	cancel                          context.CancelFunc
}

func (v *musicSpectrum) current() []float32 {
	if time.Now().Before(v.playingUntil) && time.Now().Before(v.freshUntil) {
		return append([]float32{}, v.frame[:]...)
	}
	return []float32{}
}

func (v *musicSpectrum) playback(playing bool) []float32 {
	v.mu.Lock()
	defer v.mu.Unlock()
	if playing {
		v.playingUntil = time.Now().Add(3 * time.Second)
	} else {
		v.playingUntil = time.Time{}
		v.freshUntil = time.Time{}
		if v.cancel != nil {
			v.cancel()
		}
	}
	return v.current()
}

func (m *musicBridge) levels(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	if !m.eventUnlocked(r.Context()) {
		fail(w, 403, "Unlock your desktop first")
		return
	}
	v := &m.spectrum
	v.mu.Lock()
	if time.Now().Before(v.playingUntil) {
		if v.idle != nil {
			v.idle.Reset(time.Second)
		} else if time.Now().After(v.retry) {
			ctx, cancel := context.WithCancel(context.Background())
			v.idle = time.AfterFunc(time.Second, cancel)
			v.cancel = cancel
			go m.analyse(ctx)
		}
	}
	levels := v.current()
	v.mu.Unlock()
	send(w, 200, map[string]any{"levels": levels})
}

// As in RyoTunes, analyse only a playback sink, never a microphone. No PCM
// leaves the analyser and it stops a second after the view goes away.
func (m *musicBridge) analyse(ctx context.Context) {
	v := &m.spectrum
	defer func() {
		v.mu.Lock()
		defer v.mu.Unlock()
		if ctx.Err() == nil {
			v.retry = time.Now().Add(3 * time.Second)
		}
		v.cancel()
		v.idle.Stop()
		v.idle = nil
		v.cancel = nil
		v.freshUntil = time.Time{}
	}()
	if _, err := exec.LookPath("cava"); err != nil {
		return
	}
	dumpCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	raw, err := m.Output(exec.CommandContext(dumpCtx, "pw-dump"), 8<<20)
	cancel()
	if err != nil {
		return
	}
	sink := tunesSink(raw)
	if sink == "" {
		return
	}
	cmd := exec.CommandContext(ctx, "cava", "-p", "/dev/stdin")
	cmd.Stdin = strings.NewReader(`[general]
framerate = 24
bars = 64
[input]
method = pipewire
source = ` + sink + `.monitor
[output]
method = raw
raw_target = /dev/stdout
data_format = binary
bit_format = 8bit
channels = mono
mono_option = average
[smoothing]
noise_reduction = 30
`)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	defer cmd.Wait()
	var b [64]byte
	for {
		if _, err := io.ReadFull(out, b[:]); err != nil {
			return
		}
		v.mu.Lock()
		for i, n := range b {
			v.frame[i] = float32(n) / 255
		}
		v.freshUntil = time.Now().Add(250 * time.Millisecond)
		v.mu.Unlock()
	}
}

func tunesSink(raw []byte) string {
	var objects []struct {
		ID   int
		Info struct {
			Input  int `json:"input-node-id"`
			Output int `json:"output-node-id"`
			Props  struct {
				Class  string `json:"media.class"`
				Binary string `json:"application.process.binary"`
				App    string `json:"application.name"`
				Name   string `json:"node.name"`
			}
		}
	}
	if json.Unmarshal(raw, &objects) != nil {
		return ""
	}
	sinks := map[int]string{}
	streams := map[int]bool{}
	for _, o := range objects {
		p := o.Info.Props
		switch p.Class {
		case "Audio/Sink":
			if !strings.ContainsAny(p.Name, "\r\n#;[]") {
				sinks[o.ID] = p.Name
			}
		case "Stream/Output/Audio":
			streams[o.ID] = p.Binary == "ryotunesd" || p.App == "Ryotunes" || p.Name == "Ryotunes"
		}
	}
	for _, o := range objects {
		if streams[o.Info.Output] && sinks[o.Info.Input] != "" {
			return sinks[o.Info.Input]
		}
	}
	return ""
}
