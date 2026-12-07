package kura

import (
	"math"
	"unicode"
	"unicode/utf8"

	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// passphraseMin is the keeper's least passphrase length, in characters.
const passphraseMin = 8

// strength is a rough reading of a passphrase from its length and variety.
// It is advice, not a measure: the keeper accepts anything of eight
// characters or more.
type strength struct {
	// Fraction fills the meter; Tone inks it.
	Fraction float64
	Tone     palette.Tone
	Words    string
}

// judge reads a passphrase. It looks at how long it is, how many kinds of
// character it draws on and how much of it repeats.
func judge(passphrase string) strength {
	length := utf8.RuneCountInString(passphrase)
	if length == 0 {
		return strength{Words: i18n.T("At least 8 characters. A few unrelated words are strong and easy to type.")}
	}
	if length < passphraseMin {
		return strength{
			Fraction: .2 * float64(length) / passphraseMin, Tone: palette.Failed,
			Words: i18n.Tf("Too short: %d of at least 8 characters.", length),
		}
	}
	pool, seen := 0, map[rune]bool{}
	var lower, upper, digit, other, wide bool
	for _, r := range passphrase {
		seen[r] = true
		switch {
		case r > unicode.MaxASCII:
			wide = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		default:
			other = true
		}
	}
	for class, size := range map[*bool]int{&lower: 26, &upper: 26, &digit: 10, &other: 33, &wide: 100} {
		if *class {
			pool += size
		}
	}
	// a passphrase that repeats itself is worth less than its length says
	variety := max(.4, float64(len(seen))/float64(length))
	bits := float64(length) * math.Log2(float64(pool)) * variety
	switch {
	case bits < 45:
		return strength{Fraction: .4, Tone: palette.Attention, Words: i18n.T("Weak: short or repetitive. Add a few unrelated words.")}
	case bits < 70:
		return strength{Fraction: .65, Tone: palette.Attention, Words: i18n.T("Fair. Longer is stronger than cleverer.")}
	case bits < 95:
		return strength{Fraction: .85, Tone: palette.Alive, Words: i18n.T("Good, judged by its length and variety.")}
	}
	return strength{Fraction: 1, Tone: palette.Alive, Words: i18n.T("Strong, judged by its length and variety.")}
}
