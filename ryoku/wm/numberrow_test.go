package wm

import (
	"slices"
	"strings"
	"testing"
)

func TestNumberRow(t *testing.T) {
	for _, c := range []struct {
		layout, variant, chord, main string
		aliases                      []string
	}{
		{"us", "", "SUPER + 1", "SUPER + 1", nil},
		{"fr", "", "SUPER + 1", "SUPER + ampersand", []string{"SUPER + ampersand"}},
		{"fr", "oss", "SUPER + SHIFT + 2", "SUPER + SHIFT + eacute", []string{"SUPER + SHIFT + eacute"}},
		{"fr", "us", "SUPER + 2", "SUPER + 2", nil},
		{"us,fr", ",", "SUPER + ALT + 0", "SUPER + ALT + 0", []string{"SUPER + ALT + agrave"}},
		{"fr,cz", "", "SUPER + 2", "SUPER + eacute", []string{"SUPER + eacute", "SUPER + ecaron"}},
		{"cz,fr", "", "SUPER + 2", "SUPER + ecaron", []string{"SUPER + ecaron"}},
		{"hu", "", "SUPER + 0", "SUPER + 0", nil},
		{"fr", "", "SUPER + KP_1", "SUPER + KP_1", nil},
		{"fr", "", "SUPER + F1", "SUPER + F1", nil},
		{"fr", "", "SUPER + {n}", "SUPER + {n}", nil},
		{"", "", "SUPER + 1", "SUPER + 1", nil},
	} {
		r := NumberRowFor(c.layout, c.variant)
		if got := r.Main(c.chord); got != c.main {
			t.Errorf("%s/%s %s: main %q, want %q", c.layout, c.variant, c.chord, got, c.main)
		}
		if got := r.Aliases(c.chord); !slices.Equal(got, c.aliases) {
			t.Errorf("%s/%s %s: aliases %q, want %q", c.layout, c.variant, c.chord, got, c.aliases)
		}
	}
	if got := NumberRowFor("fr", "").Shipped("SUPER + minus"); got != "SUPER + parenright" {
		t.Errorf("AZERTY shrink = %q", got)
	}
	if got := NumberRowFor("be", "").Shipped("SUPER + minus"); got != "SUPER + minus" {
		t.Errorf("Belgian shrink = %q", got)
	}
}

// A row shorter than ten keys would hand a workspace the wrong symbol, and a
// moved minus must not land on another shipped default.
func TestNumberRowTable(t *testing.T) {
	shipped := map[string]bool{}
	for _, b := range ShippedBinds() {
		shipped[NormChord(b.Chord)] = true
	}
	for _, line := range strings.Split(strings.TrimSpace(numberRows), "\n") {
		keys, layouts, ok := strings.Cut(line, " < ")
		n := len(strings.Fields(keys))
		if !ok || layouts == "" || n < 10 || n > 11 {
			t.Errorf("malformed row %q", line)
		}
		if n == 11 && shipped["SUPER + "+strings.Fields(keys)[10]] {
			t.Errorf("minus moves onto a shipped chord in %q", line)
		}
	}
}
