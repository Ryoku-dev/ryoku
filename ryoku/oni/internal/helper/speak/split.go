package speak

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sentence is one piece of a text read in one go. Start and End count
// UTF-16 code units of the whole text, as JavaScript and QML index it.
type Sentence struct {
	Text  string
	Start int
	End   int
}

// sentenceMax is the longest piece read in one go, in runes: a longer
// sentence is cut at a pause near the limit, so the first sound never waits
// on a whole paragraph.
const sentenceMax = 280

// abbreviations end in a period without ending a sentence.
var abbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "sr": true, "jr": true,
	"st": true, "vs": true, "etc": true, "e.g": true, "i.e": true, "cf": true, "no": true,
	"fig": true, "approx": true, "dept": true, "est": true, "inc": true, "ltd": true,
	"co": true, "mt": true, "jan": true, "feb": true, "mar": true, "apr": true, "jun": true,
	"jul": true, "aug": true, "sep": true, "sept": true, "oct": true, "nov": true, "dec": true,
}

// Split cuts text into the sentences read one after another, leaving out
// pieces with nothing to say (no letter or digit).
func Split(text string) []Sentence {
	var out []Sentence
	at16 := 0 // UTF-16 length of text[:from]
	from := 0
	emit := func(to int) {
		piece := text[from:to]
		lead := len(piece) - len(strings.TrimLeftFunc(piece, unicode.IsSpace))
		body := strings.TrimSpace(piece)
		start := at16 + utf16Len(piece[:lead])
		at16 += utf16Len(piece)
		from = to
		if !speakable(body) {
			return
		}
		for _, part := range cutLong(body) {
			out = append(out, Sentence{Text: part.text, Start: start + part.start, End: start + part.start + utf16Len(part.text)})
		}
	}
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		next := i + size
		switch {
		case r == '\n':
			if end, ok := lineBreak(text, next); ok {
				emit(end)
				next = end
			}
		case terminal(r):
			end := closing(text, next)
			if endsSentence(text, from, i, r, end) {
				emit(end)
			}
			next = end
		}
		i = next
	}
	if from < len(text) {
		emit(len(text))
	}
	return out
}

func terminal(r rune) bool {
	switch r {
	case '.', '!', '?', '…', '。', '！', '？', '؟', '।', '‼', '⁇', '⁈', '⁉':
		return true
	}
	return false
}

// wide terminals end a sentence with no space after them.
func wide(r rune) bool {
	switch r {
	case '。', '！', '？':
		return true
	}
	return false
}

// closing moves past more terminals and the quotes and brackets that close
// a sentence after its terminal.
func closing(text string, i int) int {
	for i < len(text) {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !terminal(r) && !strings.ContainsRune(`"')]}»”’」』）`, r) {
			break
		}
		i += size
	}
	return i
}

// endsSentence decides whether the terminal r at i, whose closers run to
// end, ends the sentence that began at from.
func endsSentence(text string, from, i int, r rune, end int) bool {
	if end >= len(text) {
		return true
	}
	if wide(r) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(text[end:])
	if !unicode.IsSpace(next) {
		// 3.14, example.com, e.g.this
		return false
	}
	if r != '.' {
		return true
	}
	word := lastWord(text[from:i])
	if abbreviations[strings.ToLower(word)] {
		return false
	}
	if w := []rune(word); len(w) == 1 && unicode.IsUpper(w[0]) {
		// an initial: J. R. R. Tolkien
		return false
	}
	// a period followed by a lower-case word is an abbreviation mid sentence
	rest := strings.TrimLeftFunc(text[end:], unicode.IsSpace)
	if first, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(first) {
		return false
	}
	return true
}

// lastWord is the word just before a period, with inner periods kept, as
// "e.g" in "e.g.".
func lastWord(s string) string {
	i := strings.LastIndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && r != '.' })
	return strings.Trim(s[i+1:], ".")
}

// lineBreak reports whether the line break before i ends a piece: a blank
// line does, and so does a line that opens a list item. end is where the
// next piece starts.
func lineBreak(text string, i int) (int, bool) {
	j := i
	for j < len(text) {
		r, size := utf8.DecodeRuneInString(text[j:])
		if r == '\n' {
			return j + size, true
		}
		if !unicode.IsSpace(r) {
			break
		}
		j += size
	}
	if listItem(text[j:]) {
		return i, true
	}
	return i, false
}

func listItem(line string) bool {
	r, size := utf8.DecodeRuneInString(line)
	switch r {
	case '-', '*', '•', '‣', '◦', '·', '\u2013', '\u2014':
		n, _ := utf8.DecodeRuneInString(line[size:])
		return unicode.IsSpace(n)
	}
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	return digits > 0 && digits < len(line) && (line[digits] == '.' || line[digits] == ')')
}

func speakable(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

type part struct {
	text  string
	start int // UTF-16 offset in the sentence
}

// cutLong cuts a sentence longer than sentenceMax at the last pause (a
// comma, a semicolon, a colon or a dash) before the limit, else at the last
// space, else at the limit.
func cutLong(s string) []part {
	var out []part
	offset := 0
	for utf8.RuneCountInString(s) > sentenceMax {
		limit := byteOfRune(s, sentenceMax)
		cut := strings.LastIndexAny(s[:limit], ",;:\u2014\u2013")
		if cut > 0 {
			cut++
		} else if cut = strings.LastIndexFunc(s[:limit], unicode.IsSpace); cut <= 0 {
			cut = limit
		}
		head := strings.TrimSpace(s[:cut])
		rest := s[cut:]
		lead := len(rest) - len(strings.TrimLeftFunc(rest, unicode.IsSpace))
		if speakable(head) {
			out = append(out, part{text: head, start: offset})
		}
		offset += utf16Len(s[:cut]) + utf16Len(rest[:lead])
		s = rest[lead:]
	}
	if speakable(s) {
		out = append(out, part{text: s, start: offset})
	}
	return out
}

func byteOfRune(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}
