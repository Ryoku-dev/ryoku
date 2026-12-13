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
	if line := h.waitPush(t); !strings.HasPrefix(line, "hideUpdatePrompt ") {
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

func TestPromptStateReturnsThePendingCard(t *testing.T) {
	h := newPromptHarness(t, "ok")
	before, err := h.s.state(nil)
	if err != nil || before.(map[string]any)["active"] != false {
		t.Fatalf("state before a question = %v, %v; want inactive", before, err)
	}
	done := startConfirm(h.s, `{"title":"Stash your local edits?","detail":"3 files"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	got, err := h.s.state(nil)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	pending, _ := got.(map[string]any)
	if pending["active"] != true || pending["title"] != "Stash your local edits?" || pending["id"] != card["id"] {
		t.Fatalf("state = %v, want the pending card", pending)
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"negative"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	<-done
	h.waitPush(t)
	after, err := h.s.state(nil)
	if err != nil || after.(map[string]any)["active"] != false {
		t.Fatalf("state after the answer = %v, %v; want inactive", after, err)
	}
}

func TestPromptRedrawCancelsTheShellExitDecline(t *testing.T) {
	prev := promptRedrawGrace
	promptRedrawGrace = 200 * time.Millisecond
	t.Cleanup(func() { promptRedrawGrace = prev })

	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	h.s.shellExited()
	h.s.replay()
	again := payloadOf(t, h.waitPush(t), "updatePrompt")
	if again["id"] != card["id"] || again["title"] != "review edits" {
		t.Fatalf("replay = %v, want the same card", again)
	}
	time.Sleep(400 * time.Millisecond)
	select {
	case got := <-done:
		t.Fatalf("redrawn question ended: %+v", got)
	default:
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"positive"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	got := <-done
	if got.err != nil || got.v.(map[string]any)["choice"] != "positive" {
		t.Fatalf("answer after redraw = %+v", got)
	}
}

func TestPromptShellExitDeclinesWhenTheShellStaysDown(t *testing.T) {
	prev := promptRedrawGrace
	promptRedrawGrace = 40 * time.Millisecond
	t.Cleanup(func() { promptRedrawGrace = prev })

	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	h.waitPush(t)
	h.s.shellExited()
	select {
	case got := <-done:
		if got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
			t.Fatalf("a shell that stays down must decline: %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the redraw grace did not decline the question")
	}
	h.waitPush(t)
	h.s.shellExited()
}

func TestPromptReplayAfterReleaseDoesNotPush(t *testing.T) {
	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"negative"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	<-done
	if line := h.waitPush(t); !strings.HasPrefix(line, "hideUpdatePrompt ") {
		t.Fatalf("push after answer = %q, want hide", line)
	}
	h.s.replay()
	select {
	case line := <-h.push:
		t.Fatalf("replay after release pushed %q", line)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestPromptHideWaitsUntilReplayFinishes(t *testing.T) {
	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")

	inPush := make(chan struct{})
	unblock := make(chan struct{})
	orig := shellIpc
	shellIpc = func(fn string, args ...string) string {
		if fn == "updatePrompt" {
			close(inPush)
			<-unblock
		}
		return orig(fn, args...)
	}
	go h.s.replay()
	select {
	case <-inPush:
	case <-time.After(3 * time.Second):
		t.Fatal("replay did not reach the shell")
	}
	h.s.deliver(card["id"].(string), "negative")
	select {
	case line := <-h.push:
		close(unblock)
		t.Fatalf("shell call %q ran while the redraw was still in flight", line)
	case <-time.After(150 * time.Millisecond):
	}
	close(unblock)
	if line := h.waitPush(t); !strings.HasPrefix(line, "updatePrompt ") {
		t.Fatalf("after the redraw = %q, want the card push", line)
	}
	if line := h.waitPush(t); !strings.HasPrefix(line, "hideUpdatePrompt ") {
		t.Fatalf("after the redraw = %q, want hide", line)
	}
	got := <-done
	if got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
		t.Fatalf("confirm = %+v", got)
	}
}

func TestPromptRedrawInFlightIsNotDeclined(t *testing.T) {
	prev := promptRedrawGrace
	promptRedrawGrace = 40 * time.Millisecond
	t.Cleanup(func() { promptRedrawGrace = prev })

	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")

	inPush := make(chan struct{})
	unblock := make(chan struct{})
	orig := shellIpc
	shellIpc = func(fn string, args ...string) string {
		if fn == "updatePrompt" {
			close(inPush)
			<-unblock
		}
		return orig(fn, args...)
	}
	h.s.shellExited()
	go h.s.replay()
	select {
	case <-inPush:
	case <-time.After(3 * time.Second):
		close(unblock)
		t.Fatal("replay did not reach the shell")
	}
	time.Sleep(120 * time.Millisecond)
	select {
	case got := <-done:
		close(unblock)
		t.Fatalf("the exit grace declined a redraw that was still in flight: %+v", got)
	default:
	}
	close(unblock)
	h.waitPush(t)
	time.Sleep(80 * time.Millisecond)
	select {
	case got := <-done:
		t.Fatalf("the exit grace declined after the redraw: %+v", got)
	default:
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"positive"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	got := <-done
	if got.err != nil || got.v.(map[string]any)["choice"] != "positive" {
		t.Fatalf("answer after redraw = %+v", got)
	}
}

func TestPromptStateBlocksTheExitDecline(t *testing.T) {
	prev := promptRedrawGrace
	promptRedrawGrace = time.Hour
	t.Cleanup(func() { promptRedrawGrace = prev })

	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	h.s.shellExited()
	h.s.mu.Lock()
	w := h.s.active
	epoch := w.epoch
	h.s.mu.Unlock()
	got, err := h.s.state(nil)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if got.(map[string]any)["active"] != true {
		t.Fatalf("state = %v, want the pending card", got)
	}
	h.s.declineIfUnseen(w, epoch)
	select {
	case result := <-done:
		t.Fatalf("a redrawn question was declined: %+v", result)
	case <-time.After(80 * time.Millisecond):
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"positive"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	result := <-done
	if result.err != nil || result.v.(map[string]any)["choice"] != "positive" {
		t.Fatalf("answer = %+v", result)
	}
}

func TestPromptDeclinedQuestionIsNotRedrawnWhileTheSlotIsHeld(t *testing.T) {
	prev := promptRedrawGrace
	promptRedrawGrace = 30 * time.Millisecond
	t.Cleanup(func() { promptRedrawGrace = prev })

	h := newPromptHarness(t, "ok")
	done := startConfirm(h.s, `{"title":"review edits"}`)
	h.waitPush(t)

	hideStarted, finishHide := make(chan struct{}), make(chan struct{})
	orig := shellIpc
	shellIpc = func(fn string, args ...string) string {
		if fn == "hideUpdatePrompt" {
			close(hideStarted)
			<-finishHide
		}
		return orig(fn, args...)
	}
	h.s.shellExited()
	select {
	case <-hideStarted:
	case <-time.After(2 * time.Second):
		close(finishHide)
		t.Fatal("the exit grace did not finish the question")
	}
	got, err := h.s.state(nil)
	if err != nil {
		close(finishHide)
		t.Fatalf("state: %v", err)
	}
	pending, _ := got.(map[string]any)
	if pending["active"] != false {
		close(finishHide)
		t.Fatalf("state while the declined slot is still held = %v, want inactive", pending)
	}
	close(finishHide)
	result := <-done
	if result.err != nil || result.v.(map[string]any)["choice"] != "negative" {
		t.Fatalf("confirm = %+v", result)
	}
}
