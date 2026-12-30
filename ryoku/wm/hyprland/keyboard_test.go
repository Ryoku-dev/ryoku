package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	wm "ryoku-wm"
)

func board(name string, main bool, index int) keyboard {
	return keyboard{Name: name, Main: main, Layout: "us,ru", Active: []string{"English (US)", "Russian"}[index], Index: &index}
}

type keyboardFixture struct {
	keys   []keyboard
	calls  []string
	ignore bool
	frames []string
}

func (f *keyboardFixture) watch(t *testing.T) *watchState {
	t.Helper()
	t.Cleanup(stubCtl(t, func(args ...string) ([]byte, error) {
		if args[0] == "devices" {
			return json.Marshal(map[string]any{"keyboards": f.keys})
		}
		f.calls = append(f.calls, strings.Join(args, " "))
		if !f.ignore {
			for i, k := range f.keys {
				if args[1] == "all" || args[1] == k.Name {
					index := 0
					if args[2] == "1" {
						index = 1
					}
					f.keys[i] = board(k.Name, k.Main, index)
				}
			}
		}
		return []byte("ok\n"), nil
	}))
	s := newWatchState(func(frame wm.Frame) { f.frames = append(f.frames, frame.KeyboardLayout) }, func(k wm.FrameKind) bool { return k == wm.FrameKeyboard })
	s.session = true
	return s
}

func TestCycleKeyboardUsesOneGroup(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 1), board("usb", false, 0)}}
	f.watch(t)
	for range 2 {
		if err := runAct([]string{"keyboard.cycleLayout"}); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(f.calls, []string{"switchxkblayout all 0", "switchxkblayout all 1"}) {
		t.Fatal(f.calls)
	}
	f.keys[1].Variant = "dvorak,"
	if err := cycleKeyboard(); err != nil || f.calls[2] != "switchxkblayout builtin 0" {
		t.Fatal(err, f.calls)
	}
}

func TestKeyboardXKBAndHotplug(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 0), board("usb", false, 0)}}
	s := f.watch(t)
	s.refresh(refreshKeyboard)
	f.keys[1] = board("usb", false, 1)
	s.refresh(s.event("activelayout>>usb,Russian"))
	s.refresh(s.event("activelayout>>builtin,Russian"))
	f.keys[0].Main = false
	f.keys = append(f.keys, board("new", true, 0))
	s.refresh(s.event("activelayout>>new,English (US)"))
	f.keys[2] = board("new", true, 0)
	f.keys[2].Address = "reconnected"
	s.refresh(s.event("activelayout>>new,English (US)"))
	if !reflect.DeepEqual(f.frames, []string{"English (US)", "Russian"}) || !reflect.DeepEqual(f.calls, []string{"switchxkblayout all 1", "switchxkblayout all 1", "switchxkblayout all 1"}) {
		t.Fatal(f.frames, f.calls)
	}
}

func TestKeyboardWakeAndFailedRepair(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 1), board("usb", false, 1)}}
	s := f.watch(t)
	s.refresh(refreshKeyboard)
	f.ignore = true
	f.keys[1] = board("usb", false, 0)
	select {
	case <-keyboardRequests(strings.NewReader("keyboard\n")):
		s.refresh(refreshKeyboard)
	case <-time.After(time.Second):
		t.Fatal("wake request missed")
	}
	if !s.keyboardPending || !reflect.DeepEqual(f.frames, []string{"Russian", ""}) {
		t.Fatal(f.frames)
	}
	f.ignore = false
	s.refresh(refreshKeyboard)
	if s.keyboardPending || !reflect.DeepEqual(f.frames, []string{"Russian", "", "Russian"}) {
		t.Fatal(f.frames)
	}
}

func TestKeyboardObserversNeverSwitch(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 1), board("usb", false, 0)}}
	s := f.watch(t)
	s.session = false
	s.refresh(refreshKeyboard)
	readKeyboard()
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}

func TestKeyboardWakeMainReset(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 1), board("usb", false, 1)}}
	s := f.watch(t)
	s.refresh(refreshKeyboard)
	f.keys[0] = board("builtin", true, 0)
	s.refresh(refreshKeyboard)
	if !reflect.DeepEqual(f.calls, []string{"switchxkblayout all 1"}) || !reflect.DeepEqual(f.frames, []string{"Russian"}) {
		t.Fatal(f.calls, f.frames)
	}
}

func TestKeyboardUnconfirmedAndIndependentMaps(t *testing.T) {
	f := keyboardFixture{keys: []keyboard{board("builtin", true, 1), board("usb", false, 0)}}
	s := f.watch(t)
	f.keys[1].Variant = "dvorak,"
	s.refresh(refreshKeyboard)
	f.keys[1].Variant = ""
	f.keys[1].Active = "ERROR"
	s.refresh(refreshKeyboard)
	if len(f.calls) != 0 || !reflect.DeepEqual(f.frames, []string{""}) {
		t.Fatal(f.calls, f.frames)
	}
	f.keys[1] = board("usb", false, 1)
	s.refresh(refreshKeyboard)
	if !reflect.DeepEqual(f.frames, []string{"", "Russian"}) {
		t.Fatal(f.frames)
	}
}
