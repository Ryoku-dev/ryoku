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

// promptRedrawGrace is how long a pending question waits for the shell to
// come back after its process exits. A reload respawns at once and redraws
// the card. A shell that stays down declines here, before the request timeout.
var promptRedrawGrace = 30 * time.Second

type updatePromptState struct {
	d      *daemon
	mu     sync.Mutex
	ipc    sync.Mutex // one card push or hide at a time, in that order
	cond   *sync.Cond
	active *updatePromptWait
	nextID int
}

// updatePromptWait is one caller blocked on an answer. answer is buffered: a
// choice that arrives while the caller is between selects is never lost.
// pushing is true while that card's updatePrompt call is in flight, so the
// exit grace waits for the redraw to finish instead of declining it.
// closed is set in the same critical section as a grace decline, so a later
// redraw cannot show a question that was already answered.
type updatePromptWait struct {
	id      string
	card    map[string]any
	answer  chan string
	epoch   int
	shown   bool
	pushing bool
	closed  bool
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
	s.cond = sync.NewCond(&s.mu)
	d.updatePrompt = s
	d.registerCall("prompt.confirm", s.confirm)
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
	w := &updatePromptWait{
		id: strconv.Itoa(s.nextID),
		card: map[string]any{
			"id":       strconv.Itoa(s.nextID),
			"mon":      mon,
			"eyebrow":  req.Eyebrow,
			"title":    req.Title,
			"detail":   req.Detail,
			"icon":     req.Icon,
			"positive": req.Positive,
			"negative": req.Negative,
		},
		answer: make(chan string, 1),
		shown:  true,
	}
	s.active = w
	s.mu.Unlock()

	payload, err := json.Marshal(w.card)
	if err != nil {
		s.ipc.Lock()
		s.release(w)
		s.ipc.Unlock()
		return nil, errors.New("prompt.confirm: could not build the card")
	}
	s.ipc.Lock()
	res := shellIpc("updatePrompt", string(payload))
	if strings.HasPrefix(res, "err") {
		s.release(w)
		s.ipc.Unlock()
		return nil, errors.New("no desktop is showing prompts")
	}
	s.ipc.Unlock()

	choice := "negative"
	select {
	case choice = <-w.answer:
	case <-time.After(promptTimeout(req.TimeoutMs)):
	case <-s.d.quit:
	}
	// Keep the slot until this card is gone. Hide takes the same lock as
	// replay, and names the id, so a redraw cannot land after this question
	// ends or clear a newer one.
	s.ipc.Lock()
	shellIpc("hideUpdatePrompt", w.id)
	s.release(w)
	s.ipc.Unlock()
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
	w := s.active
	if w == nil || w.id != id || w.closed {
		return
	}
	select {
	case w.answer <- choice:
	default:
	}
}

// state is what a shell that just loaded asks for. The push from confirm can
// land before QML is listening, and a reload creates a new singleton that
// never saw it.
func (s *updatePromptState) state(json.RawMessage) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.active
	if w == nil || w.closed {
		return map[string]any{"active": false}, nil
	}
	w.shown = true
	out := map[string]any{"active": true}
	for k, v := range w.card {
		out[k] = v
	}
	return out, nil
}

// stopPushing clears an in-flight redraw and wakes the exit grace. The caller
// holds s.mu.
func (s *updatePromptState) stopPushing(w *updatePromptWait) {
	w.pushing = false
	s.cond.Broadcast()
}

// replay pushes the pending card again. The push holds the same lock as hide,
// and the card is sent only while this wait is still the active one, so a
// question that already ended cannot appear afterwards. A failed push leaves
// shown false so the exit grace can still decline a shell that never draws it.
func (s *updatePromptState) replay() {
	s.ipc.Lock()
	defer s.ipc.Unlock()

	s.mu.Lock()
	w := s.active
	if w == nil || w.closed {
		s.mu.Unlock()
		return
	}
	epoch := w.epoch
	w.pushing = true
	payload, err := json.Marshal(w.card)
	if err != nil {
		s.stopPushing(w)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	s.mu.Lock()
	current := s.active == w && w.epoch == epoch && !w.closed
	if !current {
		s.stopPushing(w)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	res := shellIpc("updatePrompt", string(payload))
	ok := !strings.HasPrefix(res, "err")

	s.mu.Lock()
	still := s.active == w && w.epoch == epoch && !w.closed
	if still && ok {
		w.shown = true
	}
	s.stopPushing(w)
	s.mu.Unlock()

	// The shell can exit during the push and bump the epoch. Hide this id
	// before dropping the lock so that card cannot stay up. A newer question
	// cannot be showing yet: its push needs the same lock.
	if ok && !still {
		shellIpc("hideUpdatePrompt", w.id)
	}
}

// shellExited starts the redraw grace. The next shell process pulls the card
// through prompt.state, or replay pushes it. A shell that does not come back
// declines once the grace ends. Stopping the daemon still declines at once.
func (s *updatePromptState) shellExited() {
	s.mu.Lock()
	w := s.active
	if w == nil || w.closed {
		s.mu.Unlock()
		return
	}
	w.epoch++
	w.shown = false
	epoch := w.epoch
	s.mu.Unlock()
	time.AfterFunc(promptRedrawGrace, func() {
		s.declineIfUnseen(w, epoch)
	})
}

// declineIfUnseen answers in the negative when the shell never redrew this
// epoch. The stale check and the send share one critical section, and an
// in-flight redraw is waited out, so a card that made it back on screen is
// not declined.
func (s *updatePromptState) declineIfUnseen(w *updatePromptWait, epoch int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.active == w && w.epoch == epoch && !w.shown && !w.closed && w.pushing {
		s.cond.Wait()
	}
	if s.active != w || w.epoch != epoch || w.shown || w.closed {
		return
	}
	w.closed = true
	select {
	case w.answer <- "negative":
	default:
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
