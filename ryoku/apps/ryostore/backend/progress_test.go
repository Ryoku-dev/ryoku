package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestProgressReporterFormatsAndThrottles(t *testing.T) {
	var output bytes.Buffer
	now := time.Unix(100, 0)
	reporter := newProgressReporter(&output)
	reporter.now = func() time.Time { return now }

	reporter.report("download", 16, 100, false)
	now = now.Add(20 * time.Millisecond)
	reporter.report("download", 32, 100, false)
	now = now.Add(80 * time.Millisecond)
	reporter.report("download", 64, 100, false)
	reporter.report("extract", 1, 2, false)
	reporter.report("apply", 1, 1, true)

	got := strings.Split(strings.TrimSpace(output.String()), "\n")
	want := []string{
		"RYOSTORE-PROGRESS download 16 100",
		"RYOSTORE-PROGRESS download 64 100",
		"RYOSTORE-PROGRESS extract 1 2",
		"RYOSTORE-PROGRESS apply 1 1",
	}
	if len(got) != len(want) {
		t.Fatalf("progress lines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("progress line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// Parallel downloads report from a shared base; a slower file's lower count
// must not move the bar back. A forced report still goes through.
func TestProgressReporterNeverStepsBack(t *testing.T) {
	var output bytes.Buffer
	now := time.Unix(100, 0)
	reporter := newProgressReporter(&output)
	reporter.now = func() time.Time { return now }

	reporter.report("download", 50, 100, false)
	now = now.Add(time.Second)
	reporter.report("download", 30, 100, false)
	now = now.Add(time.Second)
	reporter.report("download", 60, 100, false)
	reporter.report("download", 40, 100, true)

	got := strings.Split(strings.TrimSpace(output.String()), "\n")
	want := []string{
		"RYOSTORE-PROGRESS download 50 100",
		"RYOSTORE-PROGRESS download 60 100",
		"RYOSTORE-PROGRESS download 40 100",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("progress lines = %q, want %q", got, want)
	}
}
