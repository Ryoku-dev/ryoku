package savers

import (
	"fmt"
	"strings"
)

// runMin is the shortest run of alike lines worth folding.
const runMin = 4

// digitRun stands in for a run of digits when lines are compared. It is a byte
// valid UTF-8 never contains, so it cannot collide with the text itself.
const digitRun = 0xff

// collapse folds runs of lines that differ only in their numbers into the first
// line and one count line, when that is shorter.
func collapse(text string) string {
	body, end := text, ""
	if strings.HasSuffix(body, "\n") {
		body, end = body[:len(body)-1], "\n"
	}
	lines := strings.Split(body, "\n")
	keys := make([]string, len(lines))
	for i, line := range lines {
		keys[i] = normalDigits(line)
	}
	out := make([]string, 0, len(lines))
	folded := false
	for i := 0; i < len(lines); {
		j := i + 1
		for j < len(lines) && keys[j] == keys[i] {
			j++
		}
		if j-i >= runMin {
			if note := countLine(lines[i:j]); droppedBytes(lines[i+1:j]) > len(note)+1 {
				out = append(out, lines[i], note)
				folded = true
				i = j
				continue
			}
		}
		out = append(out, lines[i:j]...)
		i = j
	}
	if !folded {
		return text
	}
	return strings.Join(out, "\n") + end
}

func normalDigits(line string) string {
	if !strings.ContainsAny(line, "0123456789") {
		return line
	}
	b := make([]byte, 0, len(line))
	for i := 0; i < len(line); i++ {
		if !isDigit(line[i]) {
			b = append(b, line[i])
			continue
		}
		b = append(b, digitRun)
		for i+1 < len(line) && isDigit(line[i+1]) {
			i++
		}
	}
	return string(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func droppedBytes(lines []string) int {
	n := 0
	for _, line := range lines {
		n += len(line) + 1
	}
	return n
}

func countLine(run []string) string {
	more := len(run) - 1
	for _, line := range run[1:] {
		if line != run[0] {
			return fmt.Sprintf("[Oni: %d more lines like the one above, differing only in numbers, were left out.]", more)
		}
	}
	return fmt.Sprintf("[Oni: the line above repeats %d more times.]", more)
}
