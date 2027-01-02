package main

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type updatesHarness struct {
	s        *updatesState
	clk      *fakeClock
	runs     *fakeRuns
	interval atomic.Int64
}

// the check only counts so no ryoku status ever spawns
func newUpdatesHarness(t *testing.T) *updatesHarness {
	t.Helper()
	h := &updatesHarness{clk: newFakeClock(), runs: newFakeRuns()}
	h.interval.Store(int64(24 * time.Hour))
	quit := make(chan struct{})
	t.Cleanup(func() { close(quit) })
	h.s = newUpdatesState(newStateTopic(), quit)
	h.s.now, h.s.after = h.clk.now, h.clk.after
	h.s.interval = func() time.Duration { return time.Duration(h.interval.Load()) }
	h.s.check = h.runs.hit
	go h.s.run()
	return h
}

// a manual check must add exactly one on top, that proves the loop is idle
func (h *updatesHarness) sync(t *testing.T, want int) {
	t.Helper()
	h.s.wake <- struct{}{}
	h.runs.wait(t)
	if got := h.runs.count(); got != want+1 {
		t.Fatalf("checks = %d, want %d before the manual check", got-1, want)
	}
}

func TestUpdatesNoSubscriberNoSpawnForADay(t *testing.T) {
	h := newUpdatesHarness(t)
	for range 24 * 60 {
		h.clk.advance(time.Minute)
	}
	if n := h.clk.created(); n != 0 {
		t.Fatalf("armed %d timers with no subscriber", n)
	}
	h.sync(t, 0)
}

func TestUpdatesFirstSubscriberChecksAtOnce(t *testing.T) {
	h := newUpdatesHarness(t)
	h.s.setActive(true)
	h.runs.wait(t)
	if d := h.clk.waitArmed(t); d != 24*time.Hour {
		t.Fatalf("next check in %s, want 24h", d)
	}
}

func TestUpdatesStatusPublishesOneLine(t *testing.T) {
	bin, cache := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\nprintf '{\\n  \"available\": true,\\n  \"updates\": [{\"name\": \"a b\"}]\\n}\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "ryoku"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", cache)
	s := newUpdatesState(newStateTopic(), make(chan struct{}))
	s.runStatus()
	const want = `{"available":true,"updates":[{"name":"a b"}]}`
	s.topic.mu.Lock()
	got := string(s.topic.last)
	s.topic.mu.Unlock()
	if got != want {
		t.Fatalf("published %q, want %q on one line", got, want)
	}
	cached, err := os.ReadFile(filepath.Join(cache, "ryoku", "update-status.json"))
	if err != nil || string(cached) != want {
		t.Fatalf("cache = %q (%v), want %q", cached, err, want)
	}
}

func TestUpdatesStatusPublishesUnchangedFrame(t *testing.T) {
	bin, cache := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\nprintf '{\"available\":false,\"updates\":[]}\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "ryoku"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", cache)

	topic := newStateTopic()
	sub := topic.subscribe()
	defer topic.unsubscribe(sub)
	s := newUpdatesState(topic, make(chan struct{}))

	s.runStatus()
	select {
	case <-sub.frames:
	case <-time.After(time.Second):
		t.Fatal("first status frame was not delivered")
	}

	s.runStatus()
	select {
	case got := <-sub.frames:
		if string(got) != `{"available":false,"updates":[]}` {
			t.Fatalf("second frame = %q, want identical status JSON", got)
		}
	case <-time.After(time.Second):
		t.Fatal("unchanged status frame was suppressed instead of settling the check")
	}
	topic.mu.Lock()
	rev := topic.rev
	topic.mu.Unlock()
	if rev != 2 {
		t.Fatalf("rev = %d, want 2", rev)
	}
}

func TestUpdatesResubscribeResumesOrChecks(t *testing.T) {
	h := newUpdatesHarness(t)
	h.s.setActive(true)
	h.runs.wait(t)
	h.clk.waitArmed(t)
	h.s.setActive(false)
	h.clk.waitNoLive(t)

	h.clk.advance(6 * time.Hour)
	h.s.setActive(true)
	if d := h.clk.waitArmed(t); d != 18*time.Hour {
		t.Fatalf("resumed check in %s, want the 18h remainder", d)
	}
	if n := h.runs.count(); n != 1 {
		t.Fatalf("checks = %d, want 1", n)
	}
	h.s.setActive(false)
	h.clk.waitNoLive(t)

	h.clk.advance(30 * time.Hour)
	h.s.setActive(true)
	h.runs.wait(t)
	if d := h.clk.waitArmed(t); d != 24*time.Hour {
		t.Fatalf("next check in %s, want 24h", d)
	}
	h.s.setActive(false)
	h.clk.waitNoLive(t)
	h.clk.advance(72 * time.Hour)
	h.sync(t, 2)
}

func TestUpdatesOffKeepsOnlyBaseline(t *testing.T) {
	h := newUpdatesHarness(t)
	h.interval.Store(0)
	h.s.setActive(true)
	h.runs.wait(t)
	for range 7 * 24 {
		h.clk.advance(time.Hour)
	}
	h.sync(t, 1)
	if n := h.clk.created(); n != 0 {
		t.Fatalf("armed %d timers with update_interval off", n)
	}
}

func TestUpdatesDemandFollowsTopicSubscribers(t *testing.T) {
	h := newUpdatesHarness(t)
	h.s.topic.onDemand(h.s.setActive)
	sub := h.s.topic.subscribe()
	h.runs.wait(t)
	h.clk.waitArmed(t)
	h.s.topic.unsubscribe(sub)
	h.clk.waitNoLive(t)
}
