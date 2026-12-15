package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// speakLook finds a program; tests swap it for fakes.
var speakLook = exec.LookPath

// piperDefault is the voice Ryoku ships for Oni Helper's read aloud.
const piperDefault = "en_US-ljspeech-medium.onnx"

var errNoSpeech = errors.New("no Piper voice or eSpeak NG to read with")

// readAloud says text and returns once it has been said or ctx ends. It
// uses Piper with the voice Oni Helper reads with when both are installed,
// and eSpeak NG otherwise.
func readAloud(ctx context.Context, text string) error {
	line := strings.Join(strings.Fields(text), " ") + "\n"
	// the hosted voice the owner chose, then the voice on this machine
	if voice := dictationSetting("tts"); voice == "openai" || voice == "elevenlabs" || voice == "xai" {
		if err := readAloudHosted(ctx, voice, strings.TrimSpace(line)); err == nil || ctx.Err() != nil {
			return err
		}
	}
	if model, rate := piperVoice(); model != "" {
		piper, perr := speakLook("piper-tts")
		play, aerr := speakLook("pw-play")
		if perr == nil && aerr == nil {
			gen := exec.CommandContext(ctx, piper, "--model", model, "--config", model+".json", "--output-raw", "--quiet")
			gen.Stdin = strings.NewReader(line)
			out := exec.CommandContext(ctx, play, "--raw", "--rate", strconv.Itoa(rate), "--channels", "1",
				"--format", "s16", "--media-role", "Accessibility", "-")
			pipe, err := gen.StdoutPipe()
			if err != nil {
				return err
			}
			out.Stdin = pipe
			if err := gen.Start(); err != nil {
				return err
			}
			if err := out.Run(); err != nil {
				_ = gen.Wait()
				return err
			}
			return gen.Wait()
		}
	}
	espeak, err := speakLook("espeak-ng")
	if err != nil {
		return errNoSpeech
	}
	cmd := exec.CommandContext(ctx, espeak)
	cmd.Stdin = strings.NewReader(line)
	return cmd.Run()
}

// piperVoice is the first Piper voice under piper-voices in the data
// directories, the shipped one first, with its sample rate.
func piperVoice() (string, int) {
	for _, root := range desktopEntryRoots() {
		models, _ := filepath.Glob(filepath.Join(filepath.Dir(root), "piper-voices", "*.onnx"))
		slices.SortStableFunc(models, func(a, b string) int {
			return boolRank(filepath.Base(b) == piperDefault) - boolRank(filepath.Base(a) == piperDefault)
		})
		for _, model := range models {
			var cfg struct {
				Audio struct {
					SampleRate int `json:"sample_rate"`
				} `json:"audio"`
			}
			body, err := os.ReadFile(model + ".json")
			if err == nil && json.Unmarshal(body, &cfg) == nil && cfg.Audio.SampleRate >= 8000 && cfg.Audio.SampleRate <= 96000 {
				return model, cfg.Audio.SampleRate
			}
		}
	}
	return "", 0
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// readAloudHosted asks `ryoku agent speech`, which holds the owner's key, for
// the answer's audio and plays it.
func readAloudHosted(ctx context.Context, voice, text string) error {
	ryoku, err := speakLook("ryoku")
	if err != nil {
		return err
	}
	play, err := speakLook("pw-play")
	if err != nil {
		return err
	}
	audio := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "ryoku-answer.audio")
	defer os.Remove(audio)
	if err := exec.CommandContext(ctx, ryoku, "agent", "speech", "say", voice, text, audio).Run(); err != nil {
		return err
	}
	return exec.CommandContext(ctx, play, "--media-role", "Accessibility", audio).Run()
}
