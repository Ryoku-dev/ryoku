package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type oniService struct {
	mu         sync.Mutex
	enabled    bool
	epoch      uint64
	voice      bool
	stop       context.CancelFunc
	generation uint64
	target     *oniReplaceTarget
	targetID   uint64
	guide      *oniGuideState
	guideID    uint64
	run        func(context.Context, json.RawMessage) (json.RawMessage, error)
}

var oniHTTPError = regexp.MustCompile(`^Oni request failed \(HTTP [1-5][0-9][0-9]\)$`)

func (s *oniService) action(input json.RawMessage) (json.RawMessage, error) {
	if len(input) > 2_800_000 || !json.Valid(input) {
		return nil, errors.New("Selection is too large or invalid")
	}
	s.mu.Lock()
	if !s.enabled {
		s.mu.Unlock()
		return nil, errors.New("Turn on Oni in Settings")
	}
	if s.stop != nil {
		s.stop()
	}
	ctx, stop := context.WithTimeout(context.Background(), 95*time.Second)
	s.generation++
	id := s.generation
	s.stop = stop
	s.mu.Unlock()
	defer func() {
		stop()
		s.mu.Lock()
		if s.generation == id {
			s.stop = nil
		}
		s.mu.Unlock()
	}()
	return s.run(ctx, input)
}

func (s *oniService) cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		s.stop()
	}
}

func (s *oniService) isEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled
}

func (s *oniService) access() (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch, s.enabled
}

func (s *oniService) accepts(epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enabled && s.epoch == epoch
}

func (s *oniService) setEnabled(enabled bool, d *daemon) {
	s.mu.Lock()
	wasEnabled := s.enabled
	if wasEnabled != enabled {
		s.epoch++
	}
	s.enabled = enabled
	cancelVoice := wasEnabled && !enabled && s.voice
	if wasEnabled && !enabled {
		if s.stop != nil {
			s.stop()
		}
		s.generation++
		s.target = nil
		s.targetID++
		s.guide = nil
		s.guideID++
		s.voice = false
	}
	s.mu.Unlock()
	if cancelVoice {
		go d.dictateCommand("cancel capture")
	}
}

func oniRunBackend(ctx context.Context, input json.RawMessage) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, "ryoku-hub", "oni", "action")
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(strings.TrimPrefix(stderr.String(), "ryoku-hub:"))
		if oniHTTPError.MatchString(msg) {
			return nil, errors.New(msg)
		}
		switch msg {
		case "Oni cannot guide sensitive or destructive actions", "No accessible controls to guide":
			return nil, errors.New(msg)
		case "Selection is too large", "Could not read the action", "Select a valid image", "Select some text (up to 12,000 bytes)", "Choose a target language", "Choose an available action", "Could not prepare the request", "Could not connect to Oni", "Your account does not have Oni access", "Oni usage limit reached for this billing period", "Oni returned no readable text", "Connect your Ryoku Account", "Could not connect to your account", "Review and accept the current terms in your Ryoku Account", "Oni access is on hold; contact Ryoku support":
			return nil, errors.New(msg)
		default:
			return nil, errors.New("Oni could not complete the action")
		}
	}
	if stdout.Len() > 1<<20 || !json.Valid(stdout.Bytes()) {
		return nil, errors.New("Oni returned an invalid response")
	}
	return append(json.RawMessage(nil), stdout.Bytes()...), nil
}

func oniReadSelection(primary bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := []string{"--no-newline", "--type", "text/plain"}
	if primary {
		args = append(args, "--primary")
	}
	cmd := exec.CommandContext(ctx, "wl-paste", args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.New("Could not read the selection")
	}
	if err = cmd.Start(); err != nil {
		return "", errors.New("Could not read the selection")
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, 65537))
	if len(raw) > 65536 {
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if len(raw) > 65536 {
		return "", errors.New("Selection is too large")
	}
	if readErr != nil || err != nil || !utf8.Valid(raw) || strings.TrimSpace(string(raw)) == "" {
		return "", errors.New("Copy some text, then open Oni")
	}
	return string(raw), nil
}

func (d *daemon) startOni() {
	if d.oni == nil {
		d.oni = &oniService{run: oniRunBackend}
	}
	if d.oniMachine == nil {
		d.oniMachine = &oniMachine{}
	}
	machine := d.oniMachine
	machine.mu.Lock()
	machine.topic = d.registerTopic("oni_machine")
	machine.publishLocked(oniMachineFrame{State: "idle"})
	machine.mu.Unlock()
	s := d.oni
	register := func(name string, fn callFunc) {
		d.registerCall(name, func(raw json.RawMessage) (any, error) {
			epoch, enabled := s.access()
			if !enabled {
				return nil, errors.New("Turn on Oni in Settings")
			}
			value, err := fn(raw)
			if !s.accepts(epoch) {
				return nil, errors.New("Turn on Oni in Settings")
			}
			return value, err
		})
	}
	if d.settings != nil {
		d.settings.mu.Lock()
		frame := d.settings.frameLocked()
		d.settings.mu.Unlock()
		d.syncOniHold(frame)
	}
	register("oni.machine.start", func(raw json.RawMessage) (any, error) {
		var request struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errors.New("Enter a question")
		}
		return nil, machine.start(request.Text)
	})
	register("oni.machine.approve", func(raw json.RawMessage) (any, error) {
		var request struct {
			ID uint64 `json:"id"`
		}
		if json.Unmarshal(raw, &request) != nil {
			return nil, errors.New("This action is no longer available")
		}
		return nil, machine.approve(request.ID)
	})
	d.setCallLane("oni.machine.cancel", "cancel")
	d.registerCall("oni.machine.cancel", func(json.RawMessage) (any, error) { machine.cancel(); return nil, nil })
	register("oni.action", func(raw json.RawMessage) (any, error) { return s.action(raw) })
	d.setCallLane("oni.cancel", "cancel")
	d.registerCall("oni.cancel", func(json.RawMessage) (any, error) { s.cancel(); return nil, nil })
	register("oni.voice.start", func(json.RawMessage) (any, error) {
		epoch, _ := s.access()
		if isLocked() {
			return nil, errors.New("Unlock your session to use voice")
		}
		if !d.dictationEnabled() {
			return nil, errors.New("Turn on voice typing in Settings to ask by voice")
		}
		value, err := d.dictateCommand("start capture")
		if err == nil {
			s.mu.Lock()
			if s.enabled && s.epoch == epoch {
				s.voice = true
				s.mu.Unlock()
			} else {
				s.mu.Unlock()
				_, _ = d.dictateCommand("cancel capture")
				return nil, errors.New("Turn on Oni in Settings")
			}
		}
		return value, err
	})
	register("oni.voice.stop", func(json.RawMessage) (any, error) {
		return d.dictateCommand("stop capture")
	})
	d.registerCall("oni.voice.cancel", func(json.RawMessage) (any, error) {
		s.mu.Lock()
		s.voice = false
		s.mu.Unlock()
		return d.dictateCommand("cancel capture")
	})
	register("oni.screen.capture", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
			Guide  bool   `json:"guide"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Output == "" {
			return nil, errors.New("Could not capture the screen")
		}
		if a.Guide && !s.guideFocused(a.Output) {
			return nil, errOniGuideUnavailable
		}
		data, err := oniCaptureScreen(a.Output)
		if err != nil {
			return nil, err
		}
		if a.Guide && !s.guideFocused(a.Output) {
			return nil, errOniGuideUnavailable
		}
		return map[string]string{"mime": "image/png", "data": data}, nil
	})
	register("oni.guide.prepare", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Output == "" {
			return nil, errOniGuideUnavailable
		}
		return s.prepareGuide(a.Output)
	})
	register("oni.guide.resolve", func(raw json.RawMessage) (any, error) {
		var a struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &a) != nil || a.ID == "" {
			return nil, errOniGuideUnavailable
		}
		return s.resolveGuide(a.ID)
	})
	d.registerCall("oni.guide.clear", func(json.RawMessage) (any, error) {
		s.clearGuide()
		return nil, nil
	})
	register("oni.image.read", func(raw json.RawMessage) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("Could not read the selected image")
		}
		data, err := oniReadImage(a.Path)
		if err != nil {
			return nil, err
		}
		return map[string]string{"mime": "image/png", "data": data}, nil
	})
	register("oni.image.point", func(raw json.RawMessage) (any, error) {
		var a struct {
			Output string `json:"output"`
			X      int32  `json:"x"`
			Y      int32  `json:"y"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("No accessible image at the pointer")
		}
		path, err := oniPointedImage(a.Output, a.X, a.Y)
		if err != nil {
			return nil, err
		}
		return map[string]string{"path": path}, nil
	})
	d.registerCall("oni.clear", func(raw json.RawMessage) (any, error) {
		var a struct {
			Target uint64 `json:"target"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errOniReplaceUnavailable
		}
		s.mu.Lock()
		if s.targetID == a.Target {
			s.target = nil
		}
		s.mu.Unlock()
		return nil, nil
	})
	register("oni.replace", func(raw json.RawMessage) (any, error) {
		var a struct {
			Target uint64 `json:"target"`
			Text   string `json:"text"`
			Append bool   `json:"append"`
		}
		if json.Unmarshal(raw, &a) != nil || a.Target == 0 {
			return nil, errOniReplaceUnavailable
		}
		s.mu.Lock()
		if s.targetID != a.Target || s.target == nil {
			s.mu.Unlock()
			return nil, errOniReplaceUnavailable
		}
		target := s.target
		s.target = nil
		s.mu.Unlock()
		if a.Append {
			var err error
			a.Text, err = oniContinuationText(target, a.Text)
			if err != nil {
				return nil, err
			}
		}
		return nil, oniReplace(target, a.Text)
	})
	register("oni.selection", func(raw json.RawMessage) (any, error) {
		var a struct {
			Copied  bool `json:"copied"`
			Primary bool `json:"primary"`
		}
		if json.Unmarshal(raw, &a) != nil {
			return nil, errors.New("Could not read the selection")
		}
		s.mu.Lock()
		s.targetID++
		id := s.targetID
		s.target = nil
		s.mu.Unlock()
		if !a.Copied && !a.Primary {
			current, err := oniFocusedContext()
			if err == nil {
				if current.target != nil {
					s.mu.Lock()
					if s.targetID == id {
						s.target = current.target
					}
					s.mu.Unlock()
					return map[string]any{"text": current.Text, "source": current.Source, "target": id}, nil
				}
				return map[string]any{"text": current.Text, "source": current.Source}, nil
			}
			if errors.Is(err, errOniContextUnavailable) {
				return nil, errors.New("Can't detect text here. Use highlighted or copied text.")
			}
			return nil, err
		}
		text, err := oniReadSelection(a.Primary && !a.Copied)
		if err != nil {
			return nil, err
		}
		return map[string]string{"text": text, "source": "clipboard"}, nil
	})
	register("oni.copy", func(raw json.RawMessage) (any, error) {
		var a struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &a) != nil || len(a.Text) > 1<<20 || a.Text == "" {
			return nil, errors.New("Nothing to copy")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain;charset=utf-8")
		cmd.Stdin = strings.NewReader(a.Text)
		if cmd.Run() != nil {
			return nil, errors.New("Could not copy the result")
		}
		return nil, nil
	})
}
