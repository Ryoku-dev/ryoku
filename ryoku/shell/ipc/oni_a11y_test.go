package main

import (
	"testing"
	"time"
)

func TestOniAccessibilityTurnedBackOffAfterReadsStop(t *testing.T) {
	reverted := make(chan struct{}, 4)
	origRevert, origIdle, origLease := oniA11yRevert, oniA11yIdle, oniA11y
	oniA11yRevert = func() { reverted <- struct{}{} }
	oniA11yIdle = 30 * time.Millisecond
	oniA11y = &oniA11yLease{}
	t.Cleanup(func() { oniA11yRevert, oniA11yIdle, oniA11y = origRevert, origIdle, origLease })

	// On already (a screen reader): never turned off.
	if err := oniEnsureAccessibility(func() (bool, error) { return true, nil }, func(bool) error { t.Fatal("set"); return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reverted:
		t.Fatal("reverted accessibility the daemon did not turn on")
	case <-time.After(80 * time.Millisecond):
	}

	// Turned on here: off again after the reads stop, and only once.
	enabled := false
	if err := oniEnsureAccessibility(func() (bool, error) { return enabled, nil }, func(v bool) error { enabled = v; return nil }); err != nil || !enabled {
		t.Fatalf("enable: %v", err)
	}
	// A read inside the window extends it.
	time.Sleep(15 * time.Millisecond)
	oniEnsureAccessibility(func() (bool, error) { return true, nil }, nil)
	select {
	case <-reverted:
		t.Fatal("reverted while reads continue")
	case <-time.After(20 * time.Millisecond):
	}
	select {
	case <-reverted:
	case <-time.After(time.Second):
		t.Fatal("accessibility never turned back off")
	}
	select {
	case <-reverted:
		t.Fatal("reverted twice")
	case <-time.After(60 * time.Millisecond):
	}
}
