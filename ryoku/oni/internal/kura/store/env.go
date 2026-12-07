package store

import (
	"strings"
)

// Pair is one NAME=value line of a .env file.
type Pair struct {
	Name  string
	Value []byte
	Line  int
}

// ParseEnv reads a .env file: blank lines, # comments, an optional export
// before a name, unquoted values (a # after a space starts a comment),
// single-quoted values taken as written, and double-quoted values with
// \n, \r, \t, \", \\ and \$ escapes. Quoted values may span lines. An error
// gives the line number and the rule, never the text of the line.
func ParseEnv(text string) ([]Pair, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var pairs []Pair
	seen := map[string]int{}
	for i := 0; i < len(lines); i++ {
		number := i + 1
		line := strings.TrimLeft(lines[i], " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimLeft(rest, " \t")
		}
		name, rest, ok := strings.Cut(line, "=")
		name = strings.TrimRight(name, " \t")
		if !ok {
			return nil, invalid("Line %d is not NAME=value.", number)
		}
		if err := CheckName(name); err != nil {
			return nil, invalid("Line %d: %s", number, nameRuleText)
		}
		if first, dup := seen[name]; dup {
			return nil, invalid("Line %d sets a name that line %d already set.", number, first)
		}
		value, consumed, err := envValue(strings.TrimLeft(rest, " \t"), lines[i+1:])
		if err != nil {
			return nil, invalid("Line %d: %s", number, err)
		}
		seen[name] = number
		pairs = append(pairs, Pair{Name: name, Value: value, Line: number})
		i += consumed
	}
	return pairs, nil
}

// envValue reads one value starting at rest, taking further lines from more
// while a quote is open. It returns how many of those lines it used.
func envValue(rest string, more []string) ([]byte, int, error) {
	if rest == "" {
		return []byte{}, 0, nil
	}
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		if i := strings.Index(rest, " #"); i >= 0 {
			rest = rest[:i]
		}
		if i := strings.Index(rest, "\t#"); i >= 0 {
			rest = rest[:i]
		}
		return []byte(strings.TrimRight(rest, " \t")), 0, nil
	}
	var value []byte
	text := rest[1:]
	used := 0
	for {
		for j := 0; j < len(text); j++ {
			c := text[j]
			if c == quote {
				tail := strings.TrimLeft(text[j+1:], " \t")
				if tail != "" && !strings.HasPrefix(tail, "#") {
					clear(value)
					return nil, 0, invalid("Text follows the value's closing quote.")
				}
				return value, used, nil
			}
			if c == '\\' && quote == '"' && j+1 < len(text) {
				if unescaped, ok := envEscape(text[j+1]); ok {
					value = append(value, unescaped)
					j++
					continue
				}
			}
			value = append(value, c)
		}
		if used == len(more) {
			clear(value)
			return nil, 0, invalid("The value's quote is never closed.")
		}
		value = append(value, '\n')
		text = more[used]
		used++
	}
}

func envEscape(c byte) (byte, bool) {
	switch c {
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	case '"', '\\', '$':
		return c, true
	}
	return 0, false
}

// ExportRefs writes a .env that points at a set's variables instead of
// holding them: NAME=oni://set/<set>/NAME, one line each.
func ExportRefs(setName string, names []string) string {
	var out strings.Builder
	for _, name := range names {
		out.WriteString(name)
		out.WriteString("=oni://set/")
		out.WriteString(setName)
		out.WriteByte('/')
		out.WriteString(name)
		out.WriteByte('\n')
	}
	return out.String()
}
