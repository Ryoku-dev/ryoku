package speak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// PiperProgram is the name Piper goes by on every edition: Arch's own
// "piper" is a mouse tool.
const PiperProgram = "piper-tts"

// DefaultPiperVoice is the voice that ships with Ryoku.
const DefaultPiperVoice = "en_US-ljspeech-medium"

// pcmMax bounds the sound of one sentence: a minute at 48 kHz.
const pcmMax = 60 * 48000 * 2

// Piper runs the Piper program once for each sentence, with the text on
// its input and the raw sound on its output.
type Piper struct {
	// Lookup finds a program; nil is exec.LookPath.
	Lookup func(string) (string, error)
}

func (p Piper) program() (string, error) {
	look := p.Lookup
	if look == nil {
		look = exec.LookPath
	}
	path, err := look(PiperProgram)
	if err != nil {
		return "", errors.New("Piper is not installed, so Oni cannot read with a Piper voice. Install the piper-tts-bin package, or pick a cloud voice.")
	}
	return path, nil
}

// Ready reports whether the Piper program is present.
func (p Piper) Ready() bool {
	_, err := p.program()
	return err == nil
}

func (p Piper) Synthesize(ctx context.Context, j Job) (PCM, error) {
	prog, err := p.program()
	if err != nil {
		return PCM{}, err
	}
	cfg, err := readPiperConfig(j.Voice.Config)
	if err != nil {
		return PCM{}, err
	}
	speed := j.Speed
	if speed <= 0 {
		speed = 1
	}
	scale := cfg.Inference.LengthScale
	if scale <= 0 {
		scale = 1
	}
	cmd := exec.CommandContext(ctx, prog,
		"--model", j.Voice.Model, "--config", j.Voice.Config,
		"--output-raw", "--quiet",
		"--length-scale", strconv.FormatFloat(scale/speed, 'f', 3, 64))
	// Piper reads a line at a time; a sentence is one line
	cmd.Stdin = strings.NewReader(strings.Join(strings.FieldsFunc(j.Text, unicode.IsSpace), " ") + "\n")
	var out limited
	out.max = pcmMax
	var errs limited
	errs.max = 4 << 10
	cmd.Stdout, cmd.Stderr = &out, &errs
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return PCM{}, ctx.Err()
		}
		if out.over {
			return PCM{}, errors.New("Piper made more sound for one sentence than Oni plays.")
		}
		return PCM{}, fmt.Errorf("Piper could not read with %s: %s", j.Voice.Name, lastLine(errs.String(), err))
	}
	data := out.Bytes()
	if len(data)%2 == 1 {
		data = data[:len(data)-1]
	}
	return PCM{Rate: cfg.Audio.SampleRate, Data: data}, nil
}

// piperConfig is what Oni reads from a voice's .onnx.json.
type piperConfig struct {
	Dataset string `json:"dataset"`
	Audio   struct {
		SampleRate int    `json:"sample_rate"`
		Quality    string `json:"quality"`
	} `json:"audio"`
	Language struct {
		Code string `json:"code"`
	} `json:"language"`
	Espeak struct {
		Voice string `json:"voice"`
	} `json:"espeak"`
	Inference struct {
		LengthScale float64 `json:"length_scale"`
	} `json:"inference"`
}

func readPiperConfig(path string) (piperConfig, error) {
	var c piperConfig
	f, err := os.Open(path)
	if err != nil {
		return c, fmt.Errorf("Oni cannot read the voice settings %s beside the voice.", filepath.Base(path))
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&c); err != nil || c.Audio.SampleRate < 8000 || c.Audio.SampleRate > 96000 {
		return c, fmt.Errorf("%s is not the settings file of a Piper voice.", filepath.Base(path))
	}
	return c, nil
}

// limited is a buffer that stops taking bytes past max.
type limited struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	max  int
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buf.Len()+len(p) > l.max {
		l.over = true
		return 0, errors.New("too much output")
	}
	return l.buf.Write(p)
}

func (l *limited) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Bytes()
}

func (l *limited) String() string { return string(l.Bytes()) }

func lastLine(s string, err error) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		if len(last) > 300 {
			last = last[:300]
		}
		return last
	}
	return err.Error()
}
