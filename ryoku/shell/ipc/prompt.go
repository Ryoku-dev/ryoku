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
	d           *daemon
	mu          sync.Mutex
	active      *updatePromptWait
	nextID      int
	redrawGrace time.Duration
}

// updatePromptWait is one caller blocked on an answer. answer is buffered: a
// choice that arrives while the caller is between selects is never lost.
type updatePromptWait struct {
	id      string
	card    map[string]any
	display sync.Mutex // serialize initial push, replay and final hide without blocking replies
	done    bool
	answer  chan string
	epoch   int
	shown   bool
}

type updatePromptRequest struct {
	Eyebrow   string   `json:"eyebrow,omitempty"`
	Title     string   `json:"title"`
	Detail    string   `json:"detail,omitempty"`
	Items     []string `json:"items,omitempty"`
	Icon      string   `json:"icon,omitempty"`
	Positive  string   `json:"positive"`
	Negative  string   `json:"negative"`
	TimeoutMs int      `json:"timeoutMs,omitempty"`
}

func (d *daemon) startUpdatePrompt() {
	s := &updatePromptState{d: d, redrawGrace: 30 * time.Second}
	d.updatePrompt = s
	d.registerCall("prompt.confirm", s.confirm)
	d.registerCall("prompt.confirmItems", s.confirm)
	d.registerCall("prompt.answer", s.answer)
	d.registerCall("prompt.cancel", s.cancel)
	d.registerCall("prompt.state", s.state)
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

	mon := ""
	if s.d != nil {
		mon = s.d.activeMonitor()
	}
	s.mu.Lock()
	if s.active != nil {
		s.mu.Unlock()
		return nil, errors.New("the desktop is already waiting on an answer")
	}
	s.nextID++
	id := strconv.Itoa(s.nextID)
	card := map[string]any{
		"id":       id,
		"mon":      mon,
		"eyebrow":  req.Eyebrow,
		"title":    req.Title,
		"detail":   req.Detail,
		"icon":     req.Icon,
		"positive": req.Positive,
		"negative": req.Negative,
	}
	if len(req.Items) > 0 {
		card["items"] = req.Items
	}
	w := &updatePromptWait{
		id:     id,
		card:   card,
		answer: make(chan string, 1),
	}
	w.display.Lock()
	s.active = w
	s.mu.Unlock()

	payload, err := json.Marshal(w.card)
	if err != nil {
		s.release(w)
		w.display.Unlock()
		return nil, errors.New("prompt.confirm: could not build the card")
	}
	response := shellIpc("updatePrompt", string(payload))
	s.mu.Lock()
	// A newly connected shell may have pulled the card during the first push.
	failed := strings.HasPrefix(response, "err") && !w.shown
	if failed {
		w.done = true
	} else if w.epoch == 0 {
		w.shown = true
	}
	s.mu.Unlock()
	if failed {
		// A timed-out push can still be queued. Retire it before a new
		// caller can take the slot or the updater falls back to a terminal.
		shellIpc("hideUpdatePrompt")
		s.release(w)
		w.display.Unlock()
		return nil, errors.New("no desktop is showing prompts")
	}
	w.display.Unlock()

	choice := "negative"
	select {
	case choice = <-w.answer:
	case <-time.After(promptTimeout(req.TimeoutMs)):
	case <-s.d.quit:
	}
	// Keep the slot until the previous card is gone. Its hide request
	// must never reach a new question.
	s.mu.Lock()
	w.done = true
	s.mu.Unlock()
	w.display.Lock()
	shellIpc("hideUpdatePrompt")
	s.release(w)
	w.display.Unlock()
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
	defer s.mu.Unlock()
	if w := s.active; w != nil && w.id == id {
		w.decide(choice)
	}
}

// Called with s.mu held. Once the first answer wins, pull and replay must
// already report the question closed, even if the hide is still in flight.
func (w *updatePromptWait) decide(choice string) {
	if !w.done {
		w.done = true
		w.answer <- choice
	}
}

// state is what a shell that just loaded asks for. The push from confirm can
// land before QML is listening, and a reload creates a new singleton that
// never saw it.
func (s *updatePromptState) state(json.RawMessage) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil || s.active.done {
		return map[string]any{"active": false}, nil
	}
	s.active.shown = true
	out := map[string]any{"active": true}
	for k, v := range s.active.card {
		out[k] = v
	}
	return out, nil
}

// replay pushes the pending card again. A failed push leaves shown false so
// the exit grace can still decline a shell that never draws it.
func (s *updatePromptState) replay() {
	s.mu.Lock()
	w := s.active
	if w == nil || w.done || w.shown {
		s.mu.Unlock()
		return
	}
	epoch := w.epoch
	s.mu.Unlock()

	w.display.Lock()
	defer w.display.Unlock()
	s.mu.Lock()
	stale := s.active != w || w.done || w.shown || w.epoch != epoch
	s.mu.Unlock()
	if stale {
		return
	}
	payload, err := json.Marshal(w.card)
	if err != nil {
		return
	}
	if res := shellIpc("updatePrompt", string(payload)); strings.HasPrefix(res, "err") {
		return
	}
	s.mu.Lock()
	if s.active == w && !w.done && w.epoch == epoch {
		w.shown = true
	}
	s.mu.Unlock()
}

// A restart may pull or replay the same question. Only the most recent
// process exit can decline it, and the original caller deadline still applies.
func (s *updatePromptState) shellExited() {
	s.mu.Lock()
	w := s.active
	if w == nil || w.done {
		s.mu.Unlock()
		return
	}
	w.epoch++
	w.shown = false
	epoch := w.epoch
	s.mu.Unlock()
	time.AfterFunc(s.redrawGrace, func() {
		// Let a redraw already in flight report whether the card was shown.
		w.display.Lock()
		defer w.display.Unlock()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.active == w && w.epoch == epoch && !w.shown {
			w.decide("negative")
		}
	})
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
