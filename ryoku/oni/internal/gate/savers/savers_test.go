package savers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

type memStore struct {
	texts map[string]string
	puts  int
}

func newMemStore() *memStore { return &memStore{texts: map[string]string{}} }

func (m *memStore) Hold(text string) (string, error) {
	m.puts++
	id := idOf(text)
	m.texts[id] = text
	return id, nil
}

func (m *memStore) Keep() error { return nil }
func (m *memStore) Drop()       {}

func (m *memStore) Get(id string) (string, error) {
	text, ok := m.texts[id]
	if !ok {
		return "", ErrNotFound
	}
	return text, nil
}

type brokenStore struct{}

func (brokenStore) Hold(string) (string, error) { return "", errors.New("disk full") }
func (brokenStore) Keep() error                 { return nil }
func (brokenStore) Drop()                       {}
func (brokenStore) Get(string) (string, error)  { return "", ErrNotFound }

var markerRe = regexp.MustCompile("\\[Oni: (\\d+) bytes of this tool result were left out here\\. Run `ryoni saved ([0-9a-f]{16})` to read the complete original\\.\\]\n")

func ninjaLog(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "[%d/%d] Building CXX object src/core/CMakeFiles/core.dir/unit%d.cpp.o\n", i, n, i)
	}
	b.WriteString("Linking CXX executable oni\n")
	return b.String()
}

// variedLog has no two neighbouring lines alike, so only the cut can shrink it.
func variedLog(lines int) string {
	var b strings.Builder
	for i := range lines {
		name := string(rune('a'+i%26)) + string(rune('a'+(i/26)%26))
		fmt.Fprintf(&b, "compiled ryoku/oni/internal/%s/%s.go in %dms\n", name, name, i%97)
	}
	return b.String()
}

func sourceFile() string {
	var b strings.Builder
	b.WriteString("package parse\n\nimport \"strings\"\n\n")
	for i := range 40 {
		fmt.Fprintf(&b, "// field%d is read from the header.\nfunc field%d(s string) string { return strings.TrimSpace(s) }\n\n", i, i)
	}
	return b.String()
}

func bigJSON() string {
	var b strings.Builder
	b.WriteString("[\n")
	for i := range 600 {
		if i > 0 {
			b.WriteString(",\n")
		}
		fmt.Fprintf(&b, "  {\"id\": %d, \"name\": \"item\", \"tags\": [\"a\", \"b\"]}", i)
	}
	b.WriteString("\n]\n")
	return b.String()
}

func binaryish() string {
	b := make([]byte, 0, 20<<10)
	for i := range 20 << 10 {
		b = append(b, byte(i*31+7))
	}
	return "\x1b[31m" + string(b) + "\n\n\n\n\n"
}

func conversation() []string {
	file := sourceFile()
	return []string{
		"\x1b[32mok\x1b[0m  \tryoku/oni/wire\t0.012s   \n",
		"Downloading  12%\rDownloading 100%\r\n",
		ninjaLog(200),
		variedLog(700),
		file,
		"short\n",
		file,
		bigJSON(),
		bigJSON(),
		binaryish(),
		"short\n",
	}
}

func TestOffChangesNothing(t *testing.T) {
	for _, level := range []Level{Off, "", "max"} {
		store := newMemStore()
		s := NewSession(level, store)
		for i, in := range conversation() {
			if got := s.ToolResult(in); got != in {
				t.Fatalf("level %q changed result %d", level, i)
			}
		}
		if s.SavedBytes() != 0 || store.puts != 0 {
			t.Fatalf("level %q saved %d bytes and stored %d results", level, s.SavedBytes(), store.puts)
		}
	}
}

func TestRepeatPointer(t *testing.T) {
	file := sourceFile()
	for _, level := range []Level{Safe, Strong} {
		s := NewSession(level, newMemStore())
		if got := s.ToolResult(file); got != file {
			t.Fatalf("%s: first read changed", level)
		}
		if got := s.ToolResult("short\n"); got != "short\n" {
			t.Fatalf("%s: short result changed", level)
		}
		if got := s.ToolResult("short\n"); got != "short\n" {
			t.Fatalf("%s: a repeat under 512 bytes was replaced: %q", level, got)
		}
		want := "[Oni: this tool result is identical to tool result 1 of this conversation, so it was left out.]"
		if got := s.ToolResult(file); got != want {
			t.Fatalf("%s: repeated read gave %q", level, got)
		}
		if got := s.ToolResult(file); got != want {
			t.Fatalf("%s: third read must still point at the first, got %q", level, got)
		}
	}
}

func TestJSONAndBinaryLeftAlone(t *testing.T) {
	s := NewSession(Strong, newMemStore())
	blob := bigJSON()
	if got := s.ToolResult(blob); got != blob {
		t.Fatal("a JSON result was rewritten")
	}
	bin := binaryish()
	if got := s.ToolResult(bin); got != bin {
		t.Fatal("a result that is not UTF-8 was rewritten")
	}
	if got := s.ToolResult(blob); !strings.HasPrefix(got, "[Oni: this tool result is identical to tool result 1 ") {
		t.Fatalf("a repeated JSON result was not replaced: %.80q", got)
	}
}

func TestStrongCollapsesAlikeLines(t *testing.T) {
	log := ninjaLog(200)
	if got := NewSession(Safe, nil).ToolResult(log); got != log {
		t.Fatal("safe folded lines")
	}
	want := "[1/200] Building CXX object src/core/CMakeFiles/core.dir/unit1.cpp.o\n" +
		"[Oni: 199 more lines like the one above, differing only in numbers, were left out.]\n" +
		"Linking CXX executable oni\n"
	if got := NewSession(Strong, nil).ToolResult(log); got != want {
		t.Fatalf("got\n%s", got)
	}

	warn := "src/main.c:12: warning: unused variable 'x'\n"
	in := "cc -c src/main.c\n" + strings.Repeat(warn, 5) + "done"
	want = "cc -c src/main.c\n" + warn + "[Oni: the line above repeats 4 more times.]\ndone"
	if got := NewSession(Strong, nil).ToolResult(in); got != want {
		t.Fatalf("got\n%q", got)
	}

	// Folding four tiny lines would make the result longer.
	tiny := "ok 1\nok 2\nok 3\nok 4\n"
	if got := NewSession(Strong, nil).ToolResult(tiny); got != tiny {
		t.Fatalf("tiny run was folded into %q", got)
	}
}

func TestStrongCutsLongResultAndRecalls(t *testing.T) {
	in := variedLog(700)
	store := ownerStoreAt(t, t.TempDir(), "c-test")
	s := NewSession(Strong, store)
	out := s.ToolResult(in)
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}

	loc := markerRe.FindStringSubmatchIndex(out)
	if loc == nil {
		t.Fatalf("no marker in a %d byte result", len(in))
	}
	head, tail := out[:loc[0]], out[loc[1]:]
	if !strings.HasPrefix(in, head) || !strings.HasSuffix(head, "\n") || len(head) > keepHead || len(head) < keepHead-200 {
		t.Fatalf("head of %d bytes is not the first lines of the original", len(head))
	}
	if !strings.HasSuffix(in, tail) || len(tail) > keepTail || len(tail) < keepTail-200 || in[len(in)-len(tail)-1] != '\n' {
		t.Fatalf("tail of %d bytes is not the last whole lines of the original", len(tail))
	}
	left, _ := strconv.Atoi(out[loc[2]:loc[3]])
	if left != len(in)-len(head)-len(tail) {
		t.Fatalf("marker says %d bytes left out, %d were", left, len(in)-len(head)-len(tail))
	}
	id := out[loc[4]:loc[5]]
	sum := sha256.Sum256([]byte(in))
	if id != hex.EncodeToString(sum[:])[:16] {
		t.Fatalf("id %s is not the start of the original's SHA-256", id)
	}
	got, err := store.Get(id)
	if err != nil || got != in {
		t.Fatalf("recall failed: %v", err)
	}
}

func TestStrongCutsSingleLongLineOnCharacters(t *testing.T) {
	in := strings.Repeat("日本語のログ", 2000)
	out := NewSession(Strong, newMemStore()).ToolResult(in)
	if !utf8.ValidString(out) {
		t.Fatal("cut split a character")
	}
	loc := markerRe.FindStringIndex(out)
	if loc == nil || len(out) >= len(in) {
		t.Fatal("a long single line was not cut")
	}
	if !strings.HasPrefix(in, strings.TrimSuffix(out[:loc[0]], "\n")) || !strings.HasSuffix(in, out[loc[1]:]) {
		t.Fatal("kept parts are not the start and end of the original")
	}
}

func TestStrongKeepsResultWhenStoreFails(t *testing.T) {
	in := variedLog(700)
	if got := NewSession(Strong, brokenStore{}).ToolResult(in); got != in {
		t.Fatal("a result was cut although its original could not be kept")
	}
	if got := NewSession(Strong, nil).ToolResult(in); got != in {
		t.Fatal("a result was cut without a store")
	}
}

func TestDeterministicAcrossSessions(t *testing.T) {
	for _, level := range []Level{Safe, Strong} {
		a := NewSession(level, ownerStoreAt(t, t.TempDir(), "c-a"))
		b := NewSession(level, ownerStoreAt(t, t.TempDir(), "c-b"))
		for i, in := range conversation() {
			if x, y := a.ToolResult(in), b.ToolResult(in); x != y {
				t.Fatalf("%s: result %d differs between sessions", level, i)
			}
		}
	}
}

func TestSavedBytesIsBytesInMinusBytesOut(t *testing.T) {
	for _, level := range []Level{Safe, Strong} {
		s := NewSession(level, newMemStore())
		in, out := 0, 0
		for _, text := range conversation() {
			in += len(text)
			out += len(s.ToolResult(text))
		}
		if s.SavedBytes() != in-out || s.SavedBytes() <= 0 {
			t.Fatalf("%s: SavedBytes %d, bytes in minus out %d", level, s.SavedBytes(), in-out)
		}
	}
}
