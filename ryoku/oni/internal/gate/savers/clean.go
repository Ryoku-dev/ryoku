package savers

import "strings"

const (
	esc = 0x1b
	bel = 0x07
)

// clean removes what only a terminal needs: escape sequences, progress lines
// that a carriage return overwrote, and trailing blanks.
func clean(text string) string {
	lines := strings.Split(stripEscapes(text), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(finalRewrite(line), " \t")
	}
	return strings.Join(lines, "\n")
}

// finalRewrite keeps what a terminal would last have drawn on a line that
// carriage returns rewrote, preferring the last pass that drew something.
func finalRewrite(line string) string {
	line = strings.TrimRight(line, "\r")
	if !strings.Contains(line, "\r") {
		return line
	}
	parts := strings.Split(line, "\r")
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.TrimSpace(parts[i]) != "" {
			return parts[i]
		}
	}
	return ""
}

func stripEscapes(s string) string {
	i := strings.IndexByte(s, esc)
	if i < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i >= 0 {
		b.WriteString(s[:i])
		s = s[i+escapeLen(s[i:]):]
		i = strings.IndexByte(s, esc)
	}
	b.WriteString(s)
	return b.String()
}

// escapeLen is the length of the escape sequence that starts s. A malformed
// sequence loses only its introducer, so no ordinary text disappears with it.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch c := s[1]; {
	case c == '[':
		return csiLen(s)
	case c == ']' || c == 'P' || c == '_' || c == '^' || c == 'X':
		return stringLen(s)
	case c >= 0x20 && c <= 0x2f:
		j := 2
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
			j++
		}
		if j < len(s) && s[j] >= 0x30 && s[j] <= 0x7e {
			return j + 1
		}
		return j
	case c >= 0x30 && c <= 0x7e:
		return 2
	}
	return 1
}

func csiLen(s string) int {
	j := 2
	for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
		j++
	}
	for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
		j++
	}
	if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
		return j + 1
	}
	return j
}

// stringLen covers OSC and the other string sequences, ended by BEL or ST. A
// new escape or a line break ends one that was never terminated, as a terminal
// would, so a stray introducer cannot swallow the rest of the output.
func stringLen(s string) int {
	for j := 2; j < len(s); j++ {
		switch s[j] {
		case bel:
			return j + 1
		case esc:
			if j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
			return j
		case '\n':
			return 2
		}
	}
	return 2
}
