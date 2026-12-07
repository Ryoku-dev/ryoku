package speak

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// slice16 is text from start to end in UTF-16 units, as QML would cut it.
func slice16(text string, start, end int) string {
	u := utf16.Encode([]rune(text))
	return string(utf16.Decode(u[start:end]))
}

func TestSplitFindsSentencesAndTheirSpans(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"plain", "Hello there. How are you? Fine!", []string{"Hello there.", "How are you?", "Fine!"}},
		{"abbreviations and initials", "Dr. Smith met J. R. R. Tolkien. It went well, e.g. at tea.", []string{"Dr. Smith met J. R. R. Tolkien.", "It went well, e.g. at tea."}},
		{"numbers and addresses", "Pi is 3.14 today. See example.com now.", []string{"Pi is 3.14 today.", "See example.com now."}},
		{"quotes close the sentence", `He said "stop." Then he left.`, []string{`He said "stop."`, "Then he left."}},
		{"ellipsis inside", "Wait... what happened? Nothing.", []string{"Wait... what happened?", "Nothing."}},
		{"wide stops", "你好。今天很好！再见。", []string{"你好。", "今天很好！", "再见。"}},
		{"paragraphs", "First line\nstill first.\n\nSecond paragraph", []string{"First line\nstill first.", "Second paragraph"}},
		{"list items", "Shopping:\n- milk\n- eggs\n1. bread", []string{"Shopping:", "- milk", "- eggs", "1. bread"}},
		{"nothing to say", "... --- !!!\n\n  Real words.", []string{"Real words."}},
		{"astral characters", "😀 Hi there. Bye 😀 now.", []string{"😀 Hi there.", "Bye 😀 now."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Split(tc.text)
			var texts []string
			for _, s := range got {
				texts = append(texts, s.Text)
				if cut := slice16(tc.text, s.Start, s.End); cut != s.Text {
					t.Errorf("span %d..%d cuts %q, want %q", s.Start, s.End, cut, s.Text)
				}
			}
			if strings.Join(texts, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("Split(%q)\n got %q\nwant %q", tc.text, texts, tc.want)
			}
		})
	}
}

func TestSplitCutsALongSentenceAtAPause(t *testing.T) {
	clause := strings.Repeat("word ", 40) // 200 runes
	text := "  " + clause + ", " + clause + "end."
	got := Split(text)
	if len(got) < 2 {
		t.Fatalf("a %d-rune sentence came back whole", len([]rune(text)))
	}
	for _, s := range got {
		if n := len([]rune(s.Text)); n > sentenceMax {
			t.Errorf("a piece has %d runes, more than %d", n, sentenceMax)
		}
		if cut := slice16(text, s.Start, s.End); cut != s.Text {
			t.Errorf("span %d..%d cuts %q, want %q", s.Start, s.End, cut, s.Text)
		}
	}
	if !strings.HasSuffix(got[0].Text, ",") {
		t.Errorf("the first piece %q was not cut at the comma", got[0].Text)
	}
}
