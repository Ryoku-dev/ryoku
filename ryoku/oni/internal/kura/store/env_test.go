package store

import (
	"errors"
	"strings"
	"testing"
)

func TestParseEnv(t *testing.T) {
	text := strings.Join([]string{
		"# a comment",
		"",
		"   ",
		"PLAIN=value",
		"export EXPORTED=yes",
		"SPACED = padded value   # trailing comment",
		"HASH_INSIDE=a#b",
		"EMPTY=",
		`SINGLE='it is $HOME \n raw'`,
		`DOUBLE="tab\there \"quoted\" \\ \$HOME"`,
		`MULTI="first`,
		`second"`,
		`PEM='-----BEGIN-----`,
		`body`,
		`-----END-----'  # key`,
		"WINDOWS=crlf\r",
		"AFTER=1",
	}, "\n")
	pairs, err := ParseEnv(text)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PLAIN":       "value",
		"EXPORTED":    "yes",
		"SPACED":      "padded value",
		"HASH_INSIDE": "a#b",
		"EMPTY":       "",
		"SINGLE":      `it is $HOME \n raw`,
		"DOUBLE":      "tab\there \"quoted\" \\ $HOME",
		"MULTI":       "first\nsecond",
		"PEM":         "-----BEGIN-----\nbody\n-----END-----",
		"WINDOWS":     "crlf",
		"AFTER":       "1",
	}
	if len(pairs) != len(want) {
		t.Fatalf("%d pairs, want %d: %+v", len(pairs), len(want), pairs)
	}
	for _, p := range pairs {
		if got, ok := want[p.Name]; !ok || got != string(p.Value) {
			t.Errorf("%s = %q, want %q", p.Name, p.Value, got)
		}
	}
	if pairs[len(pairs)-1].Line != 17 {
		t.Errorf("AFTER is on line %d, want 17", pairs[len(pairs)-1].Line)
	}
}

func TestParseEnvRefusals(t *testing.T) {
	cases := map[string]string{
		"lower-case name":       "A=1\nlower=2",
		"no equals sign":        "A_ONE=1\nJUSTTEXT",
		"one-letter name":       "A=1",
		"repeated name":         "AB=1\nCD=2\nAB=3",
		"unclosed double quote": "AB=\"open\nCD=2",
		"unclosed single quote": "AB='open",
		"text after quote":      `AB="x" y`,
		"export without name":   "export =1",
	}
	for name, text := range cases {
		_, err := ParseEnv(text)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
			continue
		}
		if !strings.Contains(err.Error(), "Line ") {
			t.Errorf("%s: %q gives no line", name, err)
		}
	}
	_, err := ParseEnv("AB=1\nCD=secret-value\nlower=2")
	if err == nil || !strings.Contains(err.Error(), "Line 3") || strings.Contains(err.Error(), "secret-value") {
		t.Fatalf("error %v", err)
	}
	_, err = ParseEnv("AB=\"secret-value\" trailing")
	if err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Fatalf("an error quoted a value: %v", err)
	}
}

func TestExportRefs(t *testing.T) {
	got := ExportRefs("web", []string{"DATABASE_URL", "PORT"})
	want := "DATABASE_URL=oni://set/web/DATABASE_URL\nPORT=oni://set/web/PORT\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	pairs, err := ParseEnv(got)
	if err != nil || len(pairs) != 2 || string(pairs[0].Value) != "oni://set/web/DATABASE_URL" {
		t.Fatalf("exported refs do not read back: %+v %v", pairs, err)
	}
}
