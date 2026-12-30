package main

import (
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	wm "ryoku-wm"
)

func TestKeyboardBurstKeepsUserSwitch(t *testing.T) {
	for _, events := range [][]string{
		{"usb", "new"},
		{"new", "usb"},
		{"usb", "gone"},
		{"usb", "builtin", "usb-consumer-control", "new", "new"},
	} {
		t.Run(strings.Join(events, "_"), func(t *testing.T) {
			f := keyboardFixture{keys: []keyboard{board("builtin", true, 0), board("usb", false, 0)}}
			s := f.watch(t)
			s.refresh(refreshKeyboard)
			f.keys[1] = board("usb", false, 1)
			f.keys = append(f.keys, board("new", false, 0))
			var dirty refreshMask
			for _, name := range events {
				active := "English (US)"
				if name == "usb" {
					active = "Russian"
				}
				dirty |= s.event("activelayout>>" + name + "," + active)
			}
			s.refresh(dirty)
			s.refresh(refreshKeyboard)
			if !reflect.DeepEqual(f.calls, []string{"switchxkblayout all 1"}) || !reflect.DeepEqual(f.frames, []string{"English (US)", "Russian"}) {
				t.Fatalf("switches = %v, frames = %q; want one switch to Russian", f.calls, f.frames)
			}
		})
	}
}

func TestKeyboardBurstUsesLatestChangedKnownBoard(t *testing.T) {
	// Three groups let two formerly aligned boards switch to distinct groups.
	key := func(name string, index int) keyboard {
		return keyboard{Name: name, Main: name == "builtin", Layout: "us,ru,de", Active: []string{"English (US)", "Russian", "German"}[index], Index: &index}
	}
	for _, tc := range []struct {
		order []string
		index int
	}{
		{[]string{"builtin", "usb", "new"}, 2},
		{[]string{"usb", "builtin", "new"}, 1},
		{[]string{"builtin", "usb", "builtin", "new"}, 1},
	} {
		t.Run(strings.Join(tc.order, "_"), func(t *testing.T) {
			f := keyboardFixture{keys: []keyboard{key("builtin", 0), key("usb", 0)}}
			s := f.watch(t)
			s.refresh(refreshKeyboard)
			f.keys = []keyboard{key("builtin", 1), key("usb", 2), key("new", 0)}
			f.ignore = true
			active := map[string]string{"builtin": "Russian", "usb": "German", "new": "English (US)"}
			for _, name := range tc.order {
				s.event("activelayout>>" + name + "," + active[name])
			}
			s.refresh(refreshKeyboard)
			want := []string{"", "switchxkblayout all 1", "switchxkblayout all 2"}[tc.index]
			if len(f.calls) != 1 || f.calls[0] != want {
				t.Fatalf("switches = %v, want %s", f.calls, want)
			}
		})
	}
}

func TestKeyboardLateRecoveryWithoutActivity(t *testing.T) {
	var reads, total atomic.Int32
	var epoch atomic.Bool
	var unexpected atomic.Bool
	recovered := []keyboard{board("usb", true, 1)}
	initial := []keyboard{board("usb", true, 0)}
	defer stubCtl(t, func(args ...string) ([]byte, error) {
		if args[0] == "monitors" {
			return []byte("[]"), nil
		}
		if args[0] != "devices" {
			unexpected.Store(true)
			return nil, errors.New("unexpected control request")
		}
		total.Add(1)
		keys := initial
		if epoch.Load() {
			// Require the first three automatic retries to fail. After that
			// the hardware recovers silently, without any socket event.
			switch reads.Add(1) {
			case 1:
				return nil, errors.New("device query not ready")
			case 2:
				return []byte("{"), nil
			case 3:
				keys = nil
			case 4:
				keys = []keyboard{{Name: "usb", Active: "ERROR"}}
			default:
				keys = recovered
			}
		}
		return json.Marshal(map[string]any{"keyboards": keys})
	})()
	frames := make(chan wm.Frame, 10)
	refresh := make(chan struct{}, 1)
	provider, events := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer provider.Close()
		consumeWithGeometryPoll(provider, func(f wm.Frame) { frames <- f }, func(k wm.FrameKind) bool { return k == wm.FrameKeyboard }, geometryPoll, refresh)
	}()
	defer func() { events.Close(); <-done }()
	want := func(kind wm.FrameKind, layout string, timeout time.Duration) {
		t.Helper()
		select {
		case f := <-frames:
			if f.Kind != kind || f.KeyboardLayout != layout {
				t.Fatalf("frame = (%s, %q), want (%s, %q)", f.Kind, f.KeyboardLayout, kind, layout)
			}
		case <-time.After(timeout):
			t.Fatalf("missing (%s, %q) after %d reads since wake", kind, layout, reads.Load())
		}
	}
	want(wm.FrameKeyboard, "English (US)", time.Second)
	want(wm.FrameReady, "", time.Second)
	start := time.Now()
	epoch.Store(true)
	refresh <- struct{}{}
	want(wm.FrameKeyboard, "", time.Second)
	want(wm.FrameKeyboard, "Russian", 5*time.Second)
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Fatalf("retries did not back off: four attempts in %v", elapsed)
	}
	if n := reads.Load(); n != 5 || unexpected.Load() {
		t.Fatalf("device reads = %d; unexpected control = %v", n, unexpected.Load())
	}

	// Another wake can confirm the state before its first retry fires.
	// Nothing should query the idle, healthy device afterward.
	reads.Store(0)
	refresh <- struct{}{}
	want(wm.FrameKeyboard, "", time.Second)
	epoch.Store(false)
	refresh <- struct{}{}
	want(wm.FrameKeyboard, "English (US)", time.Second)
	before := total.Load()
	time.Sleep(220 * time.Millisecond)
	if total.Load() != before {
		t.Fatal("a stale retry queried an already confirmed layout")
	}
}

func TestKeyboardLegacyCycleKeepsIndependentMaps(t *testing.T) {
	for _, tc := range []struct {
		layout, variant string
		want            []string
	}{
		{"us,ru", "", []string{"switchxkblayout all next"}},
		{"us,de", "", []string{"switchxkblayout builtin next", "switchxkblayout usb next"}},
		{"us,ru", "dvorak,", []string{"switchxkblayout builtin next", "switchxkblayout usb next"}},
	} {
		t.Run(tc.layout+tc.variant, func(t *testing.T) {
			f := keyboardFixture{keys: []keyboard{board("builtin", true, 0), board("usb", false, 0), board("other", false, 0)}, ignore: true}
			for i := range f.keys {
				f.keys[i].Index = nil
			}
			f.keys[2].Layout, f.keys[2].Variant = tc.layout, tc.variant
			f.watch(t)
			if err := runAct([]string{"keyboard.cycleLayout"}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.calls, tc.want) {
				t.Fatalf("switches = %v, want %v", f.calls, tc.want)
			}
		})
	}
}

func TestKeyboardBurstAcrossUnavailableSnapshot(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 0), board("usb", false, 0)}}
	s := f.watch(t)
	s.refresh(refreshKeyboard)
	f.keys = nil
	s.refresh(s.event("activelayout>>usb,Russian"))
	f.keys = []keyboard{board("builtin", true, 0), board("usb", false, 1), board("new", false, 0)}
	s.refresh(s.event("activelayout>>new,English (US)"))
	if !reflect.DeepEqual(f.calls, []string{"switchxkblayout all 1"}) || !reflect.DeepEqual(f.frames, []string{"English (US)", "", "Russian"}) {
		t.Fatalf("after transient failure: switches = %v, frames = %q", f.calls, f.frames)
	}
}
