package ui

import (
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
)

func TestHubNavMotionReachesTargetWithoutIdleWakeups(t *testing.T) {
	var motion hubNavMotion
	var router input.Router
	start := time.Now()
	frame := func(at time.Time, target bool) (float32, time.Time, bool) {
		t.Helper()
		value := motion.Value(layout.Context{Now: at, Source: router.Source()}, "row", target, 120*time.Millisecond, false)
		wake, scheduled := router.WakeupTime()
		return value, wake, scheduled
	}

	if value, _, wake := frame(start, false); value != 0 || wake {
		t.Fatalf("initial value = %v, wakeup = %v; want 0 and no wakeup", value, wake)
	}
	if value, wake, scheduled := frame(start, true); value != 0 || !scheduled || !wake.After(start) {
		t.Fatalf("transition start: value = %v, wakeup = %v at %v", value, scheduled, wake)
	}
	if value, _, scheduled := frame(start.Add(60*time.Millisecond), true); math.Abs(float64(value-0.875)) > 0.00001 || !scheduled {
		t.Fatalf("halfway value = %v, wakeup = %v; want 0.875 and wakeup", value, scheduled)
	}
	if value, _, wake := frame(start.Add(120*time.Millisecond), true); value != 1 || wake {
		t.Fatalf("finished value = %v, wakeup = %v; want 1 and no wakeup", value, wake)
	}
	if value, _, wake := frame(start.Add(time.Second), true); value != 1 || wake {
		t.Fatalf("idle value = %v, wakeup = %v; want 1 and no wakeup", value, wake)
	}
}

func TestHubNavMotionReversalIsContinuous(t *testing.T) {
	var motion hubNavMotion
	var router input.Router
	start := time.Now()
	frame := func(at time.Time, target bool) float32 {
		t.Helper()
		return motion.Value(layout.Context{Now: at, Source: router.Source()}, "folder", target, 240*time.Millisecond, false)
	}
	frame(start, false)
	frame(start, true)
	at := start.Add(80 * time.Millisecond)
	before := frame(at, true)
	reversed := frame(at, false)
	if reversed != before || before <= 0 || before >= 1 {
		t.Fatalf("reversal jumped: before %v, after %v", before, reversed)
	}
	mid := frame(at.Add(120*time.Millisecond), false)
	if math.Abs(float64(mid-before/8)) > 0.00001 {
		t.Fatalf("reversed halfway value = %v, want %v", mid, before/8)
	}
	if value := frame(at.Add(240*time.Millisecond), false); value != 0 {
		t.Fatalf("reversed final value = %v, want 0", value)
	}
}

func TestHubNavMotionReducedMotionSnaps(t *testing.T) {
	var motion hubNavMotion
	var router input.Router
	start := time.Now()
	context := func(at time.Time) layout.Context { return layout.Context{Now: at, Source: router.Source()} }
	motion.Value(context(start), "row", false, 260*time.Millisecond, false)
	motion.Value(context(start), "row", true, 260*time.Millisecond, false)
	router.WakeupTime() // Consume the previously scheduled animation frame.
	if value := motion.Value(context(start.Add(20*time.Millisecond)), "row", true, 260*time.Millisecond, true); value != 1 {
		t.Fatalf("reduced motion value = %v, want 1", value)
	}
	if _, wake := router.WakeupTime(); wake {
		t.Fatal("reduced motion scheduled a wakeup")
	}
	if value := motion.Value(context(start.Add(30*time.Millisecond)), "row", false, 0, false); value != 0 {
		t.Fatalf("zero-duration value = %v, want 0", value)
	}
	if _, wake := router.WakeupTime(); wake {
		t.Fatal("zero-duration transition scheduled a wakeup")
	}
}
