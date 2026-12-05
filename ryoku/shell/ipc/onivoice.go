package main

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

// oniVoice is the Alt+Ctrl hold voice-command session. It captures speech with
// the existing dictation engine in capture-only mode (transcribe, never insert)
// and hands the transcript to the Oni assistant instead of typing it, so a
// spoken request goes straight to the harness the reader configured.
type oniVoice struct {
	mu      sync.Mutex
	d       *daemon
	topic   *stateTopic
	active  bool
	working bool
	timer   *time.Timer
}

type oniVoiceFrame struct {
	Active bool   `json:"active"`
	State  string `json:"state"`
	Text   string `json:"text,omitempty"`
}

func (v *oniVoice) publish(active bool, state, text string) {
	body, err := json.Marshal(oniVoiceFrame{Active: active, State: state, Text: text})
	if err != nil {
		return
	}
	v.topic.publish(body)
}

func (d *daemon) startOniVoice() {
	if d.oniVoice == nil {
		d.oniVoice = &oniVoice{d: d}
	}
	v := d.oniVoice
	v.topic = d.registerTopic("oni_voice")
	v.publish(false, "idle", "")
	d.registerCall("oni.voicecommand", func(json.RawMessage) (any, error) {
		return nil, v.start()
	})
	d.registerCall("oni.voicecommand.cancel", func(json.RawMessage) (any, error) {
		v.cancel()
		return nil, nil
	})
}

func (v *oniVoice) start() error {
	v.mu.Lock()
	if v.active {
		v.mu.Unlock()
		return nil
	}
	if _, enabled := v.d.oni.access(); !enabled {
		v.mu.Unlock()
		return errors.New("Turn on Oni in Settings")
	}
	if !v.d.dictationEnabled() {
		v.mu.Unlock()
		return errors.New("Turn on voice typing in Settings to use voice commands")
	}
	v.active = true
	v.working = false
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	v.mu.Unlock()
	v.publish(true, "listening", "")
	if _, err := v.d.dictateCommand("start capture"); err != nil {
		v.mu.Lock()
		v.active = false
		v.mu.Unlock()
		v.publish(false, "idle", "")
		return err
	}
	return nil
}

// stop ends the capture when the chord is released; the engine finalises and
// the transcript goes straight to the harness.
func (v *oniVoice) stop() {
	v.mu.Lock()
	if !v.active || v.working {
		v.mu.Unlock()
		return
	}
	v.armTimer(8*time.Second, v.cancel)
	v.mu.Unlock()
	if _, err := v.d.dictateCommand("stop capture"); err != nil {
		v.cancel()
	}
}

func (v *oniVoice) cancel() {
	v.mu.Lock()
	if !v.active {
		v.mu.Unlock()
		return
	}
	v.active = false
	v.working = false
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	v.mu.Unlock()
	_, _ = v.d.dictateCommand("cancel")
	v.publish(false, "idle", "")
}

// armTimer replaces the session timer with one fallback action.
func (v *oniVoice) armTimer(delay time.Duration, fn func()) {
	if v.timer != nil {
		v.timer.Stop()
	}
	v.timer = time.AfterFunc(delay, fn)
}

// final hands a finished transcript straight to the configured harness: no
// ask bar, no typed text in between. The light follows the run to its answer.
func (v *oniVoice) final(text string) {
	v.mu.Lock()
	if !v.active || v.working {
		v.mu.Unlock()
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		v.mu.Unlock()
		v.cancel()
		return
	}
	v.working = true
	v.armTimer(120*time.Second, v.cancel)
	v.mu.Unlock()
	v.publish(true, "working", text)
	if err := v.d.oniMachine.start(text); err != nil {
		v.finish("error", err.Error(), 4*time.Second)
	}
}

// machineFrame follows the voice-initiated run so the light can show the
// answer, or hand approval over to the Oni bar.
func (v *oniVoice) machineFrame(frame oniMachineFrame) {
	v.mu.Lock()
	if !v.active || !v.working {
		v.mu.Unlock()
		return
	}
	v.mu.Unlock()
	switch frame.State {
	case "done":
		v.finish("answer", frame.Text, 6*time.Second)
	case "error":
		v.finish("error", frame.Text, 4*time.Second)
	case "approval":
		v.publish(true, "approval", "")
	}
}

func (v *oniVoice) finish(state, text string, hold time.Duration) {
	v.mu.Lock()
	if !v.active {
		v.mu.Unlock()
		return
	}
	v.working = false
	v.armTimer(hold, v.cancel)
	v.mu.Unlock()
	v.publish(true, state, text)
}
