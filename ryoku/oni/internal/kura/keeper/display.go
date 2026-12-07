package keeper

import (
	"strconv"
	"strings"
	"unicode"
)

// shownText makes text from a caller or a window fit to show a person in
// an approval or the prompt window: line breaks and other control
// characters become spaces, and format characters (bidi controls,
// zero-width characters, the byte order mark) are removed, so nothing can
// fake extra lines or reorder what is read. Longer text keeps its head and
// its tail and says how much was left out between them, so a cut never
// hides the end of a command.
func shownText(text string, limit int) string {
	text = strings.ToValidUTF8(text, "?")
	var b strings.Builder
	for _, r := range text {
		switch {
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			b.WriteByte(' ')
		case unicode.Is(unicode.Cf, r):
		default:
			b.WriteRune(r)
		}
	}
	runes := []rune(b.String())
	if len(runes) <= limit {
		return string(runes)
	}
	head, tail := limit*2/3, limit/4
	left := len(runes) - head - tail
	return string(runes[:head]) + " … (" + strconv.Itoa(left) + " characters left out) … " + string(runes[len(runes)-tail:])
}

// commandText shows a program and its arguments, each cleaned, within
// limit characters in all.
func commandText(program string, args []string, limit int) string {
	words := make([]string, 0, 1+len(args))
	for _, w := range append([]string{program}, args...) {
		words = append(words, shownText(w, limit))
	}
	return shownText(strings.Join(words, " "), limit)
}
