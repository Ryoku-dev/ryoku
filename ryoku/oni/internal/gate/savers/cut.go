package savers

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	cutOver  = 16 << 10
	keepHead = 8 << 10
	keepTail = 4 << 10
)

// cut keeps the start and end of a long result, where commands report what
// they did and how they ended, and holds the original for recall.
func (s *Session) cut(original, text string) string {
	if len(text) <= cutOver || s.store == nil {
		return text
	}
	id, err := s.store.Hold(original)
	if err != nil {
		// A marker that promises a recall which would fail is worse than the
		// cost, and above a cap the result goes whole rather than lost.
		return text
	}
	head, tail := headPart(text), tailPart(text)
	var b strings.Builder
	b.Grow(len(head) + len(tail) + 160)
	b.WriteString(head)
	if !strings.HasSuffix(head, "\n") {
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "[Oni: %d bytes of this tool result were left out here. Run `ryoni saved %s` to read the complete original.]\n",
		len(text)-len(head)-len(tail), id)
	b.WriteString(tail)
	return b.String()
}

// headPart ends on the last line break in the head window, or on a character
// boundary when the window holds a single line.
func headPart(text string) string {
	if i := strings.LastIndexByte(text[:keepHead], '\n'); i >= 0 {
		return text[:i+1]
	}
	k := keepHead
	for k > 0 && !utf8.RuneStart(text[k]) {
		k--
	}
	return text[:k]
}

// tailPart starts on the first whole line in the tail window, or on a character
// boundary when the window holds part of a single line.
func tailPart(text string) string {
	start := len(text) - keepTail
	if text[start-1] == '\n' {
		return text[start:]
	}
	window := text[start:]
	if j := strings.IndexByte(window, '\n'); j >= 0 && j+1 < len(window) {
		return window[j+1:]
	}
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}
