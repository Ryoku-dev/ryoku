package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// promptHarness drives updatePromptState with a captured shellIpc: no QML, no
// socket, just the push the card would receive.
type promptHarness struct {
	s    *updatePromptState
	push chan string
	prev func(string, ...string) string
}

func newPromptHarness(t *testing.T, pushResult string) *promptHarness {
	t.Helper()
	h := &promptHarness{push: make(chan string, 8), prev: shellIpc}
	shellIpc = func(fn string, args ...string) string {
		line := fn
		if len(args) > 0 {
			line += " " + strings.Join(args, " ")
		}
		h.push <- line
		if fn == "updatePrompt" {
			return pushResult
		}
		return "ok"
	}
	t.Cleanup(func() { shellIpc = h.prev })

	d := &daemon{quit: make(chan struct{})}
	d.startUpdatePrompt()
	h.s = d.updatePrompt
	return h
}

func (h *promptHarness) waitPush(t *testing.T) string {
	t.Helper()
	select {
	case line := <-h.push:
		return line
	case <-time.After(3 * time.Second):
		t.Fatal("no card was pushed")
		return ""
	}
}

// payloadOf returns the JSON card the daemon pushed.
func payloadOf(t *testing.T, line, fn string) map[string]any {
	t.Helper()
	rest, ok := strings.CutPrefix(line, fn+" ")
	if !ok {
		t.Fatalf("push = %q, want %s first", line, fn)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(rest), &m); err != nil {
		t.Fatalf("card payload %q: %v", rest, err)
	}
	return m
}

type confirmResult struct {
	v   any
	err error
}

func startConfirm(s *updatePromptState, body string) <-chan confirmResult {
	out := make(chan confirmResult, 1)
	go func() {
		v, err := s.confirm(json.RawMessage(body))
		out <- confirmResult{v, err}
	}()
	return out
}

func TestPromptConfirmShowsCardAndAnswers(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"eyebrow":"Update","title":"Stash your local edits?","detail":"3 files","icon":"system_update","positive":"Stash and move","negative":"Keep"}`)

	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	if card["title"] != "Stash your local edits?" || card["positive"] != "Stash and move" {
		t.Errorf("card = %v, want the request's title and positive label", card)
	}
	id, _ := card["id"].(string)
	if id == "" {
		t.Fatal("card has no id")
	}

	if _, err := h.s.answer(json.RawMessage(`{"id":"` + id + `","choice":"positive"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	got := <-res
	if got.err != nil {
		t.Fatalf("confirm: %v", got.err)
	}
	m, _ := got.v.(map[string]any)
	if m["choice"] != "positive" {
		t.Errorf("choice = %v, want positive", m["choice"])
	}
	if line := h.waitPush(t); line != "hideUpdatePrompt" {
		t.Errorf("push after answer = %q, want hideUpdatePrompt", line)
	}
}

func TestPromptCancelAnswersNegative(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"title":"Upstream changed the same files","positive":"Continue","negative":"Don't move"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	id, _ := card["id"].(string)

	if _, err := h.s.cancel(json.RawMessage(`{"id":"` + id + `"}`)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	got := <-res
	m, _ := got.v.(map[string]any)
	if m["choice"] != "negative" {
		t.Errorf("choice = %v, want negative", m["choice"])
	}
	h.waitPush(t) // hide
}

func TestPromptStaleAnswerCannotAnswerTheNextCard(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"title":"first","positive":"Yes","negative":"No"}`)
	first := payloadOf(t, h.waitPush(t), "updatePrompt")

	// A click that belongs to an older card arrives while this one is open.
	if _, err := h.s.answer(json.RawMessage(`{"id":"999","choice":"positive"}`)); err != nil {
		t.Fatalf("stale answer: %v", err)
	}
	select {
	case got := <-res:
		t.Fatalf("stale answer resolved the card: %+v", got)
	case <-time.After(100 * time.Millisecond):
	}

	if _, err := h.s.answer(json.RawMessage(`{"id":"` + first["id"].(string) + `","choice":"negative"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	got := <-res
	m, _ := got.v.(map[string]any)
	if m["choice"] != "negative" {
		t.Errorf("choice = %v, want negative from the matching id", m["choice"])
	}
	h.waitPush(t)
}

func TestPromptRefusesASecondCard(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"title":"first","positive":"Yes","negative":"No"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")

	if _, err := h.s.confirm(json.RawMessage(`{"title":"second","positive":"Yes","negative":"No"}`)); err == nil {
		t.Fatal("second confirm: err=nil, want a refusal while one is open")
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"negative"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	<-res
	h.waitPush(t)
}

func TestPromptDaemonStopAnswersNegative(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"title":"waiting","positive":"Yes","negative":"No"}`)
	h.waitPush(t)
	close(h.s.d.quit)

	select {
	case got := <-res:
		m, _ := got.v.(map[string]any)
		if m["choice"] != "negative" {
			t.Errorf("choice = %v, want negative when the daemon stops", m["choice"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("confirm did not return when the daemon stopped")
	}
	h.waitPush(t) // hide
}

func TestPromptWithoutAShellFallsBack(t *testing.T) {
	h := newPromptHarness(t, "err qs ipc shell/updatePrompt: no shell")
	if _, err := h.s.confirm(json.RawMessage(`{"title":"no shell","positive":"Yes","negative":"No"}`)); err == nil {
		t.Fatal("confirm: err=nil, want an error when no shell draws the card")
	}
	h.waitPush(t) // the attempted push
	// The failed card released the slot: the next caller is not refused.
	h.s.mu.Lock()
	active := h.s.active
	h.s.mu.Unlock()
	if active != nil {
		t.Fatalf("active = %+v after a failed push, want none", active)
	}
}

func TestPromptTimeoutClamps(t *testing.T) {
	cases := []struct {
		ms   int
		want time.Duration
	}{
		{0, promptDefaultTimeout},
		{1000, promptMinTimeout},
		{int((3 * time.Minute) / time.Millisecond), 3 * time.Minute},
		{int((time.Hour) / time.Millisecond), promptMaxTimeout},
	}
	for _, c := range cases {
		if got := promptTimeout(c.ms); got != c.want {
			t.Errorf("promptTimeout(%d) = %s, want %s", c.ms, got, c.want)
		}
	}
}

func TestPromptHoldsSlotUntilHidden(t *testing.T) {
	h := newPromptHarness(t, "ok")
	hideStarted, finishHide := make(chan struct{}), make(chan struct{})
	original := shellIpc
	shellIpc = func(fn string, args ...string) string {
		if fn == "hideUpdatePrompt" {
			close(hideStarted)
			<-finishHide
		}
		return original(fn, args...)
	}
	done := startConfirm(h.s, `{"title":"first"}`)
	payload := payloadOf(t, h.waitPush(t), "updatePrompt")
	h.s.deliver(payload["id"].(string), "negative")
	select {
	case <-hideStarted:
	case <-time.After(3 * time.Second):
		close(finishHide)
		t.Fatal("the daemon never requested a hide")
	}
	h.s.mu.Lock()
	held := h.s.active != nil
	h.s.mu.Unlock()
	close(finishHide)
	<-done
	if !held {
		t.Fatal("released the prompt before its card was hidden")
	}
}

func TestPromptShellExitDeclinesPendingQuestion(t *testing.T) {
	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	h.waitPush(t)
	h.s.shellExited()
	select {
	case got := <-done:
		if got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
			t.Fatalf("lost shell must decline the question: %+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("waiting for a card that disappeared with the shell")
	}
	h.waitPush(t)
	h.s.shellExited()
}
