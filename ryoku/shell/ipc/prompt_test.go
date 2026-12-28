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

func TestPromptConfirmCarriesItems(t *testing.T) {
	h := newPromptHarness(t, "ok")
	res := startConfirm(h.s, `{"title":"Back up untracked files?","detail":"2 files","items":["app/new.qml","ignored.bin"],"positive":"Back up and move","negative":"Stay here"}`)

	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	items, _ := card["items"].([]any)
	if len(items) != 2 || items[0] != "app/new.qml" || items[1] != "ignored.bin" {
		t.Errorf("card items = %v, want the two paths", card["items"])
	}
	state, err := h.s.state(nil)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	pending, _ := state.(map[string]any)
	encoded, _ := json.Marshal(pending["items"])
	var pendingItems []string
	_ = json.Unmarshal(encoded, &pendingItems)
	if len(pendingItems) != 2 || pendingItems[0] != "app/new.qml" || pendingItems[1] != "ignored.bin" {
		t.Errorf("state items = %v, want the card's items", pending["items"])
	}
	if _, err := h.s.answer(json.RawMessage(`{"id":"` + card["id"].(string) + `","choice":"negative"}`)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	got := <-res
	if got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
		t.Fatalf("confirm = %+v", got)
	}
	h.waitPush(t) // hide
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

func TestPromptTimedOutPushIsHiddenBeforeFallback(t *testing.T) {
	h := newPromptHarness(t, "err qs ipc shell/updatePrompt: timeout")
	if _, err := h.s.confirm(json.RawMessage(`{"title":"delayed"}`)); err == nil {
		t.Fatal("an unconfirmed push must fall back")
	}
	h.waitPush(t)
	select {
	case call := <-h.push:
		if call != "hideUpdatePrompt" {
			t.Fatalf("unexpected follow-up: %q", call)
		}
	default:
		t.Fatal("the timed-out command could still draw a stale card")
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
	state, err := h.s.state(nil)
	if err != nil || state.(map[string]any)["active"] != false {
		t.Errorf("state during hide = %v, %v", state, err)
	}
	h.s.replay()
	if len(h.push) > 0 {
		t.Error("replayed a question while it was being hidden")
	}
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
	h := newPromptHarness(t, "ok")
	h.s.redrawGrace = 200 * time.Millisecond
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
	h := newPromptHarness(t, "ok")
	h.s.redrawGrace = 40 * time.Millisecond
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

// Hold a replay inside shell IPC while the client answers or the replacement
// process fails. The state lock must remain available throughout the push.
func holdReplay() (started <-chan struct{}, finish func()) {
	ready, blocking := make(chan struct{}), make(chan struct{})
	original := shellIpc
	draws := 0
	shellIpc = func(fn string, args ...string) string {
		if fn == "updatePrompt" {
			draws++
			if draws == 2 {
				close(ready)
				<-blocking
			}
		}
		return original(fn, args...)
	}
	return ready, func() { close(blocking) }
}

func TestPromptReplayCannotOvertakeAnAnswerOrHide(t *testing.T) {
	h := newPromptHarness(t, "ok")
	ready, finish := holdReplay()
	done := startConfirm(h.s, `{"title":"review"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	id := card["id"].(string)
	h.s.shellExited()
	replayed := make(chan struct{})
	go func() { h.s.replay(); close(replayed) }()
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		finish()
		t.Fatal("redraw did not start")
	}
	h.s.deliver(id, "positive")
	h.s.deliver(id, "negative")
	state, err := h.s.state(nil)
	if err != nil || state.(map[string]any)["active"] != false {
		t.Errorf("answered question still available: %v, %v", state, err)
	}
	select {
	case <-done:
		finish()
		<-replayed
		t.Fatal("answered before the in-flight redraw was hidden")
	case <-time.After(25 * time.Millisecond):
	}
	finish()
	<-replayed
	again := payloadOf(t, h.waitPush(t), "updatePrompt")
	if again["id"] != id {
		t.Fatalf("different question replayed: %v", again)
	}
	if call := h.waitPush(t); call != "hideUpdatePrompt" {
		t.Fatalf("last call = %q", call)
	}
	if got := <-done; got.err != nil || got.v.(map[string]any)["choice"] != "positive" {
		t.Fatalf("first reply was lost: %+v", got)
	}
	h.s.replay()
	if len(h.push) != 0 {
		t.Fatal("pushed again after the terminal hide")
	}
}

func TestPromptRedrawInFlightIsNotDeclined(t *testing.T) {
	h := newPromptHarness(t, "ok")
	h.s.redrawGrace = 40 * time.Millisecond
	ready, finish := holdReplay()
	done := startConfirm(h.s, `{"title":"review edits"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	h.s.shellExited()
	replayed := make(chan struct{})
	go func() { h.s.replay(); close(replayed) }()
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		finish()
		t.Fatal("redraw did not start")
	}
	// Hold the shell call across the deadline, then let it succeed.
	time.Sleep(3 * h.s.redrawGrace)
	finish()
	<-replayed
	h.s.deliver(card["id"].(string), "positive")
	if got := <-done; got.err != nil || got.v.(map[string]any)["choice"] != "positive" {
		t.Fatalf("grace declined an in-flight redraw: %+v", got)
	}
}

func TestPromptStaleRedrawCannotAcknowledgeAnotherExit(t *testing.T) {
	h := newPromptHarness(t, "ok")
	h.s.redrawGrace = 150 * time.Millisecond
	ready, finish := holdReplay()
	done := startConfirm(h.s, `{"title":"review"}`)
	h.waitPush(t)
	h.s.shellExited()
	replayed := make(chan struct{})
	go func() { h.s.replay(); close(replayed) }()
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		finish()
		t.Fatal("redraw did not start")
	}
	h.s.shellExited()
	finish()
	<-replayed
	select {
	case got := <-done:
		if got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
			t.Fatalf("must decline after a second exit: %+v", got)
		}
	case <-time.After(time.Second):
		close(h.s.d.quit)
		<-done
		t.Fatal("stale replay acknowledged a shell that had already exited")
	}
}

func TestPromptReloadPullCancelsGraceButShutdownStillDeclines(t *testing.T) {
	h := newPromptHarness(t, "ok")
	h.s.redrawGrace = 60 * time.Millisecond
	done := startConfirm(h.s, `{"title":"review"}`)
	card := payloadOf(t, h.waitPush(t), "updatePrompt")
	h.s.shellExited()
	state, err := h.s.state(nil)
	current := state.(map[string]any)
	if err != nil || current["id"] != card["id"] || current["active"] != true {
		t.Fatalf("pull returned %v, %v", current, err)
	}
	h.s.replay()
	select {
	case <-done:
		t.Fatal("a pull did not cancel the redraw grace")
	case <-time.After(130 * time.Millisecond):
	}
	if len(h.push) != 0 {
		t.Fatal("duplicate push after the new shell had pulled the card")
	}
	close(h.s.d.quit)
	if got := <-done; got.err != nil || got.v.(map[string]any)["choice"] != "negative" {
		t.Fatalf("daemon shutdown did not decline: %+v", got)
	}
}
