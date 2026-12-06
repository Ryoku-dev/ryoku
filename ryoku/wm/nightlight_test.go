package wm

import "testing"

// The colour temperature is clamped to the range the gamma client accepts and a
// missing or unparseable argument falls back to the default, so a stray keybind
// argument can never ask a backend for a value it would reject or for 0 K.
func TestNightlightTempClamps(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 4000},
		{[]string{""}, 4000},
		{[]string{"not-a-temp"}, 4000},
		{[]string{"4500"}, 4500},
		{[]string{"500"}, 1000},
		{[]string{"99999"}, 25000},
	} {
		if got := NightlightTemp(tc.args); got != tc.want {
			t.Errorf("NightlightTemp(%q) = %d, want %d", tc.args, got, tc.want)
		}
	}
}
