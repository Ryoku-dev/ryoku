package main

import (
	"strings"
	"testing"
	"time"
)

func TestVolumeSinkAndClientLines(t *testing.T) {
	id, ok := volumeSinkLine("Event 'change' on sink #53761")
	if !ok || id != "53761" {
		t.Fatalf("sink line = %q, %v", id, ok)
	}
	if _, ok := volumeSinkLine("Event 'change' on sink-input #61164"); ok {
		t.Fatal("sink-input is not a device sink")
	}
	if _, ok := volumeSinkLine("Event 'new' on sink #53761"); ok {
		t.Fatal("a new sink is not a volume change")
	}
	if !volumeClientLine("Event 'new' on client #12") || !volumeClientLine("Event 'change' on client #12") {
		t.Fatal("client lines should mark an explicit writer")
	}
	if volumeClientLine("Event 'remove' on client #12") || volumeClientLine("Event 'change' on sink #1") {
		t.Fatal("remove and sink lines are not client writers")
	}
}

func TestVolumeGridTarget(t *testing.T) {
	cases := []struct {
		name  string
		base  float64
		now   float64
		step  int
		boost bool
		want  int
		ok    bool
	}{
		{"headset tap up", 0.60, 0.63, 5, false, 65, true},
		{"headset tap down", 0.75, 0.72, 5, false, 70, true},
		{"second tap up", 0.65, 0.68, 5, false, 70, true},
		{"key press is a full step", 0.60, 0.65, 5, false, 0, false},
		{"two point move still has a grid point", 0.60, 0.62, 5, false, 65, true},
		{"step 3 leaves the tap alone", 0.60, 0.63, 3, false, 0, false},
		{"on-grid result needs nothing", 0.62, 0.65, 5, false, 0, false},
		{"boost headroom", 1.44, 1.47, 5, true, 150, true},
		{"no boost means no headroom", 1.44, 1.47, 5, false, 0, false},
		{"floor of the range", 0.03, 0.00, 5, false, 0, false},
	}
	for _, c := range cases {
		got, ok := volumeGridTarget(c.base, c.now, c.step, c.boost)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: volumeGridTarget(%v, %v, %d, %v) = %d, %v; want %d, %v",
				c.name, c.base, c.now, c.step, c.boost, got, ok, c.want, c.ok)
		}
	}
}

func TestGridEchoIgnoresOwnWrite(t *testing.T) {
	g := &volumeGrid{
		levels:      map[string]float64{},
		expectSink:  "bluez_output.AA.1",
		expect:      65,
		expectUntil: time.Now().Add(time.Second),
	}
	g.observe("bluez_output.AA.1", 0.66)
	if g.events != 0 {
		t.Fatalf("a readback one point off the write is an echo, events = %d", g.events)
	}
	if g.levels["bluez_output.AA.1"] != 0.66 {
		t.Fatalf("echo should keep the readback, levels = %v", g.levels)
	}
}

func TestObserveForeignClientKeepsTheLevel(t *testing.T) {
	g := &volumeGrid{
		levels:       map[string]float64{"bluez_output.AA.1": 0.60},
		foreignUntil: time.Now().Add(time.Second),
		step:         func() int { return 5 },
	}
	g.observe("bluez_output.AA.1", 0.62)
	if g.events != 0 {
		t.Fatalf("a pulse client in the window is an explicit set, events = %d", g.events)
	}
	if g.levels["bluez_output.AA.1"] != 0.62 {
		t.Fatalf("explicit 62%% was overwritten, levels = %v", g.levels)
	}
}

func TestSettleWritesTheNamedSink(t *testing.T) {
	var calls []string
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "info" {
			return "Default Sink: bluez_output.AA.1\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels: map[string]float64{},
		step:   func() int { return 5 },
		events: 1,
		sink:   "bluez_output.AA.1",
		base:   0.60,
		baseOK: true,
		now:    0.63,
	}
	g.settle()
	want := "set-sink-volume bluez_output.AA.1 65%"
	for _, c := range calls {
		if c == want {
			return
		}
	}
	t.Fatalf("settle did not write the named sink; calls: %v", calls)
}

func TestSettleLeavesAnotherDefaultAlone(t *testing.T) {
	var sets int
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "set-sink-volume" {
			sets++
		}
		if args[0] == "info" {
			return "Default Sink: alsa_output.pci-0000_65_00.6.analog-stereo\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels: map[string]float64{},
		step:   func() int { return 5 },
		events: 1,
		sink:   "bluez_output.AA.1",
		base:   0.60,
		baseOK: true,
		now:    0.63,
	}
	g.settle()
	if sets != 0 {
		t.Fatalf("default changed before the write, set calls = %d", sets)
	}
}

func TestSettleBurstIsNotATap(t *testing.T) {
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "set-sink-volume" {
			t.Fatalf("a burst must not write, args %v", args)
		}
		return "", nil
	}
	g := &volumeGrid{
		levels: map[string]float64{},
		step:   func() int { return 5 },
		events: 3,
		sink:   "bluez_output.AA.1",
		base:   0.60,
		baseOK: true,
		now:    0.63,
		skip:   true,
	}
	g.settle()
}
