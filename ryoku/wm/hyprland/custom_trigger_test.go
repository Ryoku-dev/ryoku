package main

import (
	"strings"
	"testing"
)

func TestCustomTriggerPhases(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		repeat  *bool
		release bool
		flag    string
	}{{nil, false, ""}, {&no, false, ""}, {&yes, false, "repeating = true"}, {&yes, true, "release = true"}} {
		got := genKeybind(Keybind{Keys: "Control_L", Action: "close", Repeat: tc.repeat, Release: tc.release})
		if !strings.Contains(got, "Control_L") || !strings.Contains(got, tc.flag) || (tc.flag == "" && strings.Contains(got, "true")) || (tc.release && strings.Contains(got, "repeating")) {
			t.Errorf("unexpected bind %s", got)
		}
	}
}
