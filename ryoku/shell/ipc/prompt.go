package main

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The daemon owns one pending decision. Losing the desktop or reaching
// the deadline must never grant permission to change the checkout.

const (
	promptMinTimeout     = 5 * time.Second
	promptMaxTimeout     = 10 * time.Minute
	promptDefaultTimeout = 2 * time.Minute
)

type updatePromptState struct {
	d      *daemon
	mu     sync.Mutex
	active *updatePromptWait
	nextID int
}

// updatePromptWait is one caller blocked on an answer. answer is buffered: a
// choice that arrives while the caller is between selects is never lost.
type updatePromptWait struct {
	id     string
	answer chan string
}

type updatePromptRequest struct {
	Eyebrow   string `json:"eyebrow,omitempty"`
	Title     string `json:"title"`
	Detail    string `json:"detail,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Positive  string `json:"positive"`
	Negative  string `json:"negative"`
	TimeoutMs int    `json:"timeoutMs,omitempty"`
}

func (d *daemon) startUpdatePrompt() {
	s := &updatePromptState{d: d}
	d.updatePrompt = s
	d.registerCall("prompt.confirm", s.confirm)
	d.registerCall("prompt.answer", s.answer)
	d.registerCall("prompt.cancel", s.cancel)
}

// confirm shows the card and blocks until the person answers, the request
// times out, or the daemon stops. The card is pushed to the focused monitor,
// the same one the session and keyring surfaces use.
func (s *updatePromptState) confirm(raw json.RawMessage) (any, error) {
	var req updatePromptRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("prompt.confirm: unreadable request")
	}
	if strings.TrimSpace(req.Title) == "" {
		return nil, errors.New("prompt.confirm: title is required")
	}
	req.Positive = defaultLabel(req.Positive, "OK")
	req.Negative = defaultLabel(req.Negative, "Cancel")

	s.mu.Lock()
	if s.active != nil {
		s.mu.Unlock()
		return nil, errors.New("the desktop is already waiting on an answer")
	}
	s.nextID++
	w := &updatePromptWait{id: strconv.Itoa(s.nextID), answer: make(chan string, 1)}
	s.active = w
	s.mu.Unlock()

	mon := ""
	if s.d != nil {
		mon = s.d.activeMonitor()
	}
	payload, err := json.Marshal(map[string]any{
		"id":       w.id,
		"mon":      mon,
		"eyebrow":  req.Eyebrow,
		"title":    req.Title,
		"detail":   req.Detail,
		"icon":     req.Icon,
		"positive": req.Positive,
		"negative": req.Negative,
	})
	if err != nil {
		s.release(w)
		return nil, errors.New("prompt.confirm: could not build the card")
	}
	if res := shellIpc("updatePrompt", string(payload)); strings.HasPrefix(res, "err") {
		s.release(w)
		return nil, errors.New("no desktop is showing prompts")
	}

	choice := "negative"
	select {
	case choice = <-w.answer:
	case <-time.After(promptTimeout(req.TimeoutMs)):
	case <-s.d.quit:
	}
	// Keep the slot until the previous card is gone. Its hide request
	// must never reach a new question.
	shellIpc("hideUpdatePrompt")
	s.release(w)
	return map[string]any{"id": w.id, "choice": choice}, nil
}

// answer carries the card's choice back. A stale id (the card timed out and a
// newer prompt took its place) is ignored, so a late click cannot answer the
// wrong question.
func (s *updatePromptState) answer(raw json.RawMessage) (any, error) {
	var args struct {
		ID     string `json:"id"`
		Choice string `json:"choice"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, errors.New("prompt.answer: unreadable request")
		}
	}
	choice := "negative"
	if args.Choice == "positive" {
		choice = "positive"
	}
	s.deliver(args.ID, choice)
	return map[string]any{"ok": true}, nil
}

// cancel is answer with a negative choice, kept as its own call so QML and the
// CLI can say what they mean.
func (s *updatePromptState) cancel(raw json.RawMessage) (any, error) {
	var args struct {
		ID string `json:"id"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, errors.New("prompt.cancel: unreadable request")
		}
	}
	s.deliver(args.ID, "negative")
	return map[string]any{"ok": true}, nil
}

func (s *updatePromptState) deliver(id, choice string) {
	s.mu.Lock()
	w := s.active
	s.mu.Unlock()
	if w == nil || w.id != id {
		return
	}
	select {
	case w.answer <- choice:
	default:
	}
}

func (s *updatePromptState) shellExited() {
	s.mu.Lock()
	w := s.active
	s.mu.Unlock()
	if w != nil {
		s.deliver(w.id, "negative")
	}
}

func (s *updatePromptState) release(w *updatePromptWait) {
	s.mu.Lock()
	if s.active == w {
		s.active = nil
	}
	s.mu.Unlock()
}

func promptTimeout(ms int) time.Duration {
	if ms <= 0 {
		return promptDefaultTimeout
	}
	d := time.Duration(ms) * time.Millisecond
	if d < promptMinTimeout {
		return promptMinTimeout
	}
	if d > promptMaxTimeout {
		return promptMaxTimeout
	}
	return d
}

func defaultLabel(label, fallback string) string {
	if strings.TrimSpace(label) == "" {
		return fallback
	}
	return label
}
