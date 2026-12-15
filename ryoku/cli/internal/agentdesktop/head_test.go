package agentdesktop

import (
	"context"
	"testing"
)

// The pointer mirrors the nose around where it rested, and stops at the edges.
func TestHeadPointMirrorsAndClamps(t *testing.T) {
	center := [2]float64{0.5, 0.5}
	for _, c := range []struct {
		nose [2]float64
		x, y int
	}{
		{[2]float64{0.5, 0.5}, 500, 400},
		{[2]float64{0.45, 0.55}, 800, 640},
		{[2]float64{0.6, 0.3}, 0, 0},
		{[2]float64{0.2, 0.9}, 999, 799},
	} {
		if x, y := headPoint(center, c.nose, 6, 1000, 800); x != c.x || y != c.y {
			t.Errorf("nose %v: got %d,%d, want %d,%d", c.nose, x, y, c.x, c.y)
		}
	}
}

func TestHeadTrackingWordsReachTheTracker(t *testing.T) {
	var got string
	saved := headControl
	headControl = func(action, _ string) (string, error) { got = action; return action, nil }
	defer func() { headControl = saved }()
	for said, want := range map[string]string{
		"start tracking": "start", "head tracking on": "start", "track my head": "start",
		"stop tracking": "stop", "tracking off": "stop", "stop track": "stop",
		"freeze": "freeze", "go": "go", "recalibrate": "recalibrate", "calibrate": "recalibrate",
	} {
		got = ""
		rule, m, ok := findVoiceRule(said)
		if !ok || rule.run == nil {
			t.Errorf("%q found no rule", said)
			continue
		}
		if _, err := rule.run(context.Background(), &voiceRun{}, m); err != nil || got != want {
			t.Errorf("%q ran %q (%v), want %q", said, got, err, want)
		}
	}
}
