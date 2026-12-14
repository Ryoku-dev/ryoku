package anim

import (
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/op"
)

// springRun moves a 0 -> 1 spring at hz after an idle minute and returns its value at 100 ms,
// its peak and the time it lands.
func springRun(t *testing.T, hz float64, damping, stiffness float32) (at100, peak float32, landed time.Duration) {
	t.Helper()
	var router input.Router
	var ops op.Ops
	start := time.Unix(1000, 0)
	spring := Spring{Damping: damping, Stiffness: stiffness, Rest: 0.002}
	spring.Set(0)
	spring.Value(frame(&router, &ops, start))
	if _, wake := woke(&router); wake {
		t.Fatal("a spring at rest asked for a frame")
	}
	start = start.Add(time.Minute)
	spring.Set(1)
	if got := spring.Value(frame(&router, &ops, start)); got != 0 {
		t.Fatalf("the first frame after a rest already stands at %v", got)
	}
	for i := 1; i < 10000; i++ {
		at := time.Duration(float64(i) * float64(time.Second) / hz)
		value := spring.Value(frame(&router, &ops, start.Add(at)))
		peak = max(peak, value)
		if at <= 100*time.Millisecond {
			at100 = value
		}
		if _, wake := woke(&router); !wake {
			if value != 1 {
				t.Fatalf("landed at %v, want the target", value)
			}
			return at100, peak, at
		}
	}
	t.Fatal("the spring never landed")
	return
}

// The exact step gives one path at any frame rate, with the overshoot its damping says.
func TestSpringStepIsExact(t *testing.T) {
	for _, test := range []struct{ damping, stiffness, peak float32 }{{0.6, 800, 1.0948}, {0.8, 380, 1.0152}, {1, 1600, 1}} {
		a, slow, _ := springRun(t, 60, test.damping, test.stiffness)
		b, fast, landed := springRun(t, 240, test.damping, test.stiffness)
		if math.Abs(float64(a-b)) > 1e-3 {
			t.Errorf("damping %v: %v at 60 Hz, %v at 240 Hz", test.damping, a, b)
		}
		if math.Abs(float64(fast-test.peak)) > 0.003 || slow > test.peak+0.003 {
			t.Errorf("damping %v: peaks %v and %v, want %v", test.damping, slow, fast, test.peak)
		}
		if landed > time.Second {
			t.Errorf("damping %v: still moving after %v", test.damping, landed)
		}
	}
}
