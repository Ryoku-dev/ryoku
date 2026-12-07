package kura

import (
	"slices"
	"strings"
	"testing"
)

func TestEnvNamesReadsWhatTheKeeperWouldImport(t *testing.T) {
	text := "# comment\n\nexport FIRST=1\nSECOND = 'two words' # note\nTHIRD=\"a\nline that goes on\"\nFOURTH=\"an \\\" inside\"\nFIFTH=\n"
	names, err := envNames(text)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"FIRST", "SECOND", "THIRD", "FOURTH", "FIFTH"}; !slices.Equal(names, want) {
		t.Fatalf("names are %v, want %v", names, want)
	}
}

func TestEnvNamesSaysTheLineAndNeverTheValue(t *testing.T) {
	for text, want := range map[string]string{
		"GOOD=1\nbroken line":             "Line 2 is not NAME=value.",
		"lower=hunter2":                   "Line 1: a name uses capitals, digits and underscores, and starts with a capital.",
		"TWICE=hunter2\nTWICE=hunter3":    "Line 2 sets TWICE again; line 1 already set it.",
		"OPEN=\"hunter2\nand no end":      "Line 1 (OPEN): its quote is never closed.",
		"AB=1\r\nOPEN='hunter2\r\nno end": "Line 2 (OPEN): its quote is never closed.",
	} {
		_, err := envNames(text)
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %q", text, err, want)
			continue
		}
		if strings.Contains(err.Error(), "hunter") {
			t.Errorf("%q: the failure repeats a value: %v", text, err)
		}
	}
}

func TestAPassphraseIsJudgedByLengthAndVariety(t *testing.T) {
	short, long := judge("abc"), judge("seven pale lanterns over the river")
	if short.Fraction >= long.Fraction {
		t.Fatalf("a three-letter passphrase reads %v and a long one %v", short.Fraction, long.Fraction)
	}
	if judge("").Fraction != 0 {
		t.Fatal("an empty passphrase has strength")
	}
	if same := judge("aaaaaaaaaaaaaaaa"); same.Fraction >= long.Fraction {
		t.Fatalf("one letter sixteen times reads as strong as a sentence: %v", same.Fraction)
	}
}
