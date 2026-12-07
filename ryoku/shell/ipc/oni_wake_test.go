package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeWakeClock records every timer armed and lets the test fire it or
// jump the clock under it.
type fakeWakeClock struct {
	mu    sync.Mutex
	now   time.Time
	armed []*fakeWakeTimer
}

type fakeWakeTimer struct {
	at      time.Time
	ch      chan bool
	stopped bool
}

func (c *fakeWakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeWakeClock) Arm(at time.Time) (<-chan bool, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeWakeTimer{at: at, ch: make(chan bool, 1)}
	c.armed = append(c.armed, t)
	return t.ch, func() {
		c.mu.Lock()
		t.stopped = true
		c.mu.Unlock()
	}
}

// live returns the timers not stopped.
func (c *fakeWakeClock) live() []*fakeWakeTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []*fakeWakeTimer
	for _, t := range c.armed {
		if !t.stopped {
			out = append(out, t)
		}
	}
	return out
}

// one waits until exactly one timer is armed, for at, other than those
// given, and returns it.
func (c *fakeWakeClock) one(t *testing.T, at time.Time, not ...*fakeWakeTimer) *fakeWakeTimer {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		live := c.live()
		if len(live) == 1 && live[0].at.Equal(at) && !slices.Contains(not, live[0]) {
			return live[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("armed timers = %d, want one for %v", len(live), at)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (c *fakeWakeClock) none(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(c.live()) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("timers still armed: %d", len(c.live()))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The shell holds exactly one timer for onid's bots: armed for the moment
// onid last named, armed again when the wall clock jumps, firing onid once,
// retrying when onid could not take the fire, and kept across a restart.
func TestOniWakeHoldsOneTimer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ryoku", "oni-wake.json")
	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	clock := &fakeWakeClock{now: base}
	var mu sync.Mutex
	fires := 0
	wait := time.Duration(0)
	fire := func() time.Duration {
		mu.Lock()
		defer mu.Unlock()
		fires++
		return wait
	}
	fired := func() int {
		mu.Lock()
		defer mu.Unlock()
		return fires
	}
	w := newOniWake(clock, path, fire)
	first := base.Add(time.Hour)
	w.set(first)
	clock.none(t) // Oni is not on yet
	w.resume()
	timer := clock.one(t, first)

	second := base.Add(2 * time.Hour)
	w.set(second)
	if !timer.stopped {
		t.Fatal("the old timer still runs beside the new one")
	}
	timer = clock.one(t, second)

	// a resume from suspend or a clock step cancels the timer: armed again
	timer.ch <- false
	timer = clock.one(t, second, timer)
	if fired() != 0 {
		t.Fatal("a clock jump fired onid")
	}

	// it comes: onid is started and fired once, and nothing stays armed
	clock.mu.Lock()
	clock.now = second
	clock.mu.Unlock()
	timer.ch <- true
	deadline := time.Now().Add(5 * time.Second)
	for fired() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("onid was not fired")
		}
		time.Sleep(5 * time.Millisecond)
	}
	clock.none(t)
	if !w.next().IsZero() {
		t.Fatalf("armed after the fire: %v", w.next())
	}

	// onid could not take the fire: one retry timer, until onid names a
	// moment again
	mu.Lock()
	wait = 30 * time.Second
	mu.Unlock()
	third := base.Add(3 * time.Hour)
	w.set(third)
	clock.mu.Lock()
	clock.now = third
	clock.mu.Unlock()
	clock.one(t, third).ch <- true
	retry := clock.one(t, third.Add(30*time.Second))
	if !w.next().Equal(third.Add(30 * time.Second)) {
		t.Fatalf("next while retrying = %v", w.next())
	}
	mu.Lock()
	wait = 0
	mu.Unlock()
	fourth := base.Add(24 * time.Hour)
	w.set(fourth)
	if !retry.stopped {
		t.Fatal("the retry outlived onid's new moment")
	}
	clock.one(t, fourth)

	// the shell restarts: the moment comes back from its file
	w.pause()
	clock.none(t)
	again := newOniWake(clock, path, fire)
	again.resume()
	clock.one(t, fourth)
	again.set(time.Time{})
	clock.none(t)
	if reread := newOniWake(clock, path, fire); !reread.at.IsZero() {
		t.Fatalf("no moment kept as %v", reread.at)
	}
}

// The real clock fires at a wall-clock moment, including one already past.
func TestOniRealClockFires(t *testing.T) {
	var c oniRealClock
	for _, at := range []time.Time{time.Now().Add(-time.Second), time.Now().Add(30 * time.Millisecond)} {
		ch, stop := c.Arm(at)
		select {
		case due := <-ch:
			if !due {
				t.Fatal("the timer reported a clock jump")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the timer did not fire")
		}
		stop()
	}
	ch, stop := c.Arm(time.Now().Add(time.Hour))
	stop()
	select {
	case due, ok := <-ch:
		if ok && due {
			t.Fatal("a stopped timer fired")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a stopped timer's reader did not end")
	}
}

// onid names its next moment on the link; a bad one breaks the link, and
// the shell's fire reaches onid as one line.
func TestOniLinkCarriesWakeAndFire(t *testing.T) {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	conns := make([]net.Conn, 2)
	for i, fd := range pair {
		file := os.NewFile(uintptr(fd), "link")
		conns[i], err = net.FileConn(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan time.Time, 4)
	link := startOniLink(conns[0], nil, nil, nil, func(at time.Time) { got <- at }, nil)
	t.Cleanup(func() {
		link.close()
		_ = conns[1].Close()
	})
	reader := bufio.NewReader(conns[1])
	if hello := oniReadLine(t, conns[1], reader); hello != `{"t":"hello","v":1}` {
		t.Fatalf("greeting = %s", hello)
	}
	oniSendLine(t, conns[1], `{"t":"wake","at":1796648400000}`)
	oniSendLine(t, conns[1], `{"t":"wake","at":0}`)
	for _, want := range []time.Time{time.UnixMilli(1796648400000), {}} {
		select {
		case at := <-got:
			if !at.Equal(want) {
				t.Fatalf("wake = %v, want %v", at, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the wake never arrived")
		}
	}
	if err := link.sendFire(); err != nil {
		t.Fatal(err)
	}
	if line := oniReadLine(t, conns[1], reader); line != `{"t":"fire"}` {
		t.Fatalf("fire line = %s", line)
	}
	oniSendLine(t, conns[1], `{"t":"wake","at":-5}`)
	deadline := time.Now().Add(5 * time.Second)
	for !oniLinkClosed(link) {
		if time.Now().After(deadline) {
			t.Fatal("a negative wake did not break the link")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
