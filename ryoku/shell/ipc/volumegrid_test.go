package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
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
		{"step 3 leaves a full step alone", 0.60, 0.63, 3, false, 0, false},
		{"step 3 corrects a shorter tap", 0.60, 0.62, 3, false, 63, true},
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
		expectSink:  "bluez_output.AA.1",
		expect:      65,
		expectUntil: time.Now().Add(time.Second),
	}
	if !g.echoLocked("bluez_output.AA.1", 0.66) {
		t.Fatal("a readback one point off the write is an echo")
	}
	if g.echoLocked("bluez_output.AA.1", 0.63) {
		t.Fatal("a three point move is not the echo of a write to 65")
	}
}

func TestTransportVolumeSignal(t *testing.T) {
	sig := &dbus.Signal{
		Name: propertiesInterface + ".PropertiesChanged",
		Body: []any{"org.bluez.MediaTransport1", map[string]dbus.Variant{
			"Volume": dbus.MakeVariant(uint16(40)),
		}, []string{}},
	}
	if !transportVolumeChanged(sig) {
		t.Fatal("a transport Volume change is the headset signal")
	}
	sig.Body[1] = map[string]dbus.Variant{"State": dbus.MakeVariant("active")}
	if transportVolumeChanged(sig) {
		t.Fatal("a transport state change is not a volume tap")
	}
}

func TestSettleWritesTheNamedSink(t *testing.T) {
	var calls []string
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "info":
			return "Default Sink: bluez_output.AA.1\n", nil
		case "list":
			return "4\tbluez_output.AA.1\tPipeWire\ts16le 2ch 48000Hz\n", nil
		case "get-sink-volume":
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels:  map[string]float64{"bluez_output.AA.1": 0.60},
		step:    func() int { return 5 },
		events:  1,
		sinkID:  "4",
		trusted: true,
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
		switch args[0] {
		case "info":
			return "Default Sink: alsa_output.pci-0000_65_00.6.analog-stereo\n", nil
		case "list":
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels:  map[string]float64{"bluez_output.AA.1": 0.60},
		step:    func() int { return 5 },
		events:  1,
		sinkID:  "4",
		trusted: true,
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
		if args[0] == "list" {
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		}
		if args[0] == "info" {
			return "Default Sink: bluez_output.AA.1\n", nil
		}
		if args[0] == "get-sink-volume" {
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels:  map[string]float64{"bluez_output.AA.1": 0.60},
		step:    func() int { return 5 },
		events:  3,
		sinkID:  "4",
		trusted: true,
	}
	g.settle()
}

func TestUntrustedSinkIsNotSnapped(t *testing.T) {
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "set-sink-volume" {
			t.Fatalf("a sink change with no headset signal must not write, args %v", args)
		}
		if args[0] == "list" {
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		}
		if args[0] == "info" {
			return "Default Sink: bluez_output.AA.1\n", nil
		}
		if args[0] == "get-sink-volume" {
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels: map[string]float64{"bluez_output.AA.1": 0.60},
		step:   func() int { return 5 },
		events: 1,
		sinkID: "4",
	}
	g.settle()
	if g.levels["bluez_output.AA.1"] != 0.63 {
		t.Fatalf("untrusted level should be kept for the next tap, levels = %v", g.levels)
	}
}

func stopGridTimer(g *volumeGrid) {
	g.mu.Lock()
	if g.timer != nil {
		g.timer.Stop()
	}
	g.deadline = time.Time{}
	g.mu.Unlock()
}

func TestDiscoverySeedsTheNewDefault(t *testing.T) {
	var sets int
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "set-sink-volume" {
			sets++
		}
		if args[0] == "info" {
			return "Default Sink: bluez_output.AA.1\n", nil
		}
		if args[0] == "get-sink-volume" {
			return "Volume: front-left: 39321 /  60% / -13.31 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{levels: map[string]float64{}}
	g.noteLine("Event 'new' on sink #4")
	stopGridTimer(g)
	g.settle()
	if sets != 0 {
		t.Fatalf("seeding a new sink wrote a volume, sets = %d", sets)
	}
	if g.levels["bluez_output.AA.1"] != 0.60 {
		t.Fatalf("a headset that becomes default should be seeded, levels = %v", g.levels)
	}
}

func TestDiscoveryWithAChangeDoesNotUseThatChangeAsTheBaseline(t *testing.T) {
	var sets int
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "set-sink-volume" {
			sets++
		}
		switch args[0] {
		case "info":
			return "Default Sink: bluez_output.AA.1\n", nil
		case "list":
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		case "get-sink-volume":
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{levels: map[string]float64{}}
	g.mu.Lock()
	g.deviceUntil = time.Now().Add(time.Second)
	g.mu.Unlock()
	g.noteLine("Event 'new' on sink #4")
	g.noteLine("Event 'change' on sink #4")
	stopGridTimer(g)
	g.settle()
	if sets != 0 {
		t.Fatalf("the first reading of a new sink was snapped, sets = %d", sets)
	}
	if g.levels["bluez_output.AA.1"] != 0.63 {
		t.Fatalf("the first reading is the next baseline, levels = %v", g.levels)
	}
}

func TestOwnVolumeReadDoesNotCancelTheTap(t *testing.T) {
	var wrote string
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	g := &volumeGrid{
		levels:  map[string]float64{"bluez_output.AA.1": 0.60},
		step:    func() int { return 5 },
		events:  1,
		sinkID:  "4",
		trusted: true,
	}
	runVolumePactl = func(args ...string) (string, error) {
		if args[0] == "get-sink-volume" {
			g.noteLine("Event 'new' on client #9")
			stopGridTimer(g)
		}
		if args[0] == "set-sink-volume" {
			wrote = strings.Join(args, " ")
		}
		switch args[0] {
		case "info":
			return "Default Sink: bluez_output.AA.1\n", nil
		case "list":
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		case "get-sink-volume":
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g.settle()
	if wrote != "set-sink-volume bluez_output.AA.1 65%" {
		t.Fatalf("our own pactl client cancelled the tap, wrote %q", wrote)
	}
}

func TestNextTapStillCountsDuringTheEchoWindow(t *testing.T) {
	g := &volumeGrid{expectUntil: time.Now().Add(time.Second)}
	g.noteDevice()
	if !time.Now().Before(g.deviceUntil) {
		t.Fatal("a headset signal during the echo window is the next tap")
	}
	g.mu.Lock()
	g.deviceIgnoreUntil = time.Now().Add(time.Second)
	g.deviceUntil = time.Time{}
	g.mu.Unlock()
	g.noteDevice()
	if !g.deviceUntil.IsZero() {
		t.Fatal("the confirmation of our own write is not a new tap")
	}
}

func TestSetNodeVolumeCancelsAPendingTap(t *testing.T) {
	var calls []string
	old := runVolumePactl
	t.Cleanup(func() { runVolumePactl = old })
	runVolumePactl = func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "info":
			return "Default Sink: bluez_output.AA.1\n", nil
		case "list":
			return "4\tbluez_output.AA.1\tPipeWire\n", nil
		case "get-sink-volume":
			return "Volume: front-left: 41287 /  63% / -12.00 dB\n", nil
		}
		return "", nil
	}
	g := &volumeGrid{
		levels:  map[string]float64{"bluez_output.AA.1": 0.60},
		step:    func() int { return 5 },
		events:  1,
		sinkID:  "4",
		trusted: true,
	}
	if _, err := g.setNodeVolume(json.RawMessage(`{"name":"bluez_output.AA.1","volume":0.62}`)); err != nil {
		t.Fatal(err)
	}
	g.settle()
	for _, c := range calls {
		if c == "set-sink-volume bluez_output.AA.1 65%" {
			t.Fatalf("the pending tap wrote after the slider, calls: %v", calls)
		}
	}
	for _, c := range calls {
		if c == "set-sink-volume bluez_output.AA.1 62%" {
			return
		}
	}
	t.Fatalf("the slider write did not happen, calls: %v", calls)
}
