package main

import "testing"

// tomlString must stay inside TOML's escape set: strconv.Quote emits \xNN
// for control characters, which TOML rejects outright, and a single bad
// escape in the generated config fails validation for the whole tree.
func TestTomlStringEscapes(t *testing.T) {
	cases := map[string]string{
		"plain":               `"plain"`,
		`with "quotes"`:       `"with \"quotes\""`,
		`back\slash`:          `"back\\slash"`,
		"bell\a":              `"bell\u0007"`,
		"new\nline":           `"new\nline"`,
		"tab\there":           `"tab\there"`,
		"del\x7fchar":         `"del\u007Fchar"`,
		"unicode é stays":     `"unicode é stays"`,
		"emoji \U0001F600 ok": `"emoji 😀 ok"`,
	}
	for in, want := range cases {
		if got := tomlString(in); got != want {
			t.Errorf("tomlString(%q) = %s, want %s", in, got, want)
		}
	}
}
