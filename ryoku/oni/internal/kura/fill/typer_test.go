package fill

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHelper writes a stand-in onid-keyboard that appends each call's argv
// and stdin to a record file.
func fakeHelper(t *testing.T, body string) (Typer, string) {
	t.Helper()
	dir := t.TempDir()
	record := filepath.Join(dir, "record")
	script := "#!/bin/sh\n{ printf 'argv:'; printf '[%s]' \"$@\"; printf '\\nstdin:'; cat; printf '\\n'; } >> '" + record + "'\n" + body
	helper := filepath.Join(dir, "onid-keyboard")
	if err := os.WriteFile(helper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return Typer{Helper: helper}, record
}

func readRecord(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTypeSendsTextOnlyOnStdin(t *testing.T) {
	typer, record := fakeHelper(t, "")
	password := []byte("pa$$ word\twith tab\n")
	if err := typer.Type(context.Background(), password); err != nil {
		t.Fatal(err)
	}
	got := readRecord(t, record)
	want := "argv:[type][-]\nstdin:pa$$ word\twith tab\n\n\n"
	if got != want {
		t.Fatalf("record %q, want %q", got, want)
	}
}

func TestFillBothTypesUsernameTabPassword(t *testing.T) {
	typer, record := fakeHelper(t, "")
	steps, err := Sequence("both", []byte("alice"), []byte("s3cret"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := typer.Fill(context.Background(), steps); err != nil {
		t.Fatal(err)
	}
	want := "argv:[type][-]\nstdin:alice\n\nargv:[key][Tab]\nstdin:\nargv:[type][-]\nstdin:s3cret\n\n"
	if got := readRecord(t, record); got != want {
		t.Fatalf("record %q, want %q", got, want)
	}
}

func TestTypeReportsHelperFailureWithoutText(t *testing.T) {
	typer, _ := fakeHelper(t, "echo 'the compositor does not offer the virtual-keyboard protocol' >&2\nexit 1\n")
	err := typer.Type(context.Background(), []byte("hidden-value"))
	if err == nil || !strings.Contains(err.Error(), "virtual-keyboard protocol") || strings.Contains(err.Error(), "hidden-value") {
		t.Fatalf("error %v", err)
	}
}

func TestTypeRefusesWhatTheHelperCannotType(t *testing.T) {
	typer, record := fakeHelper(t, "")
	for _, text := range [][]byte{nil, []byte("a\x00b"), []byte{0xff, 0xfe}, bytes.Repeat([]byte("x"), MaxText+1)} {
		if err := typer.Type(context.Background(), text); err == nil {
			t.Errorf("Type accepted %d bytes", len(text))
		}
	}
	if err := typer.Key(context.Background(), "--help"); err == nil {
		t.Error("Key accepted an option as a key name")
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatalf("the helper ran for refused input: %v", err)
	}
	if err := (Typer{Helper: "onid-keyboard"}).Type(context.Background(), []byte("x")); err == nil {
		t.Error("a helper found on PATH was accepted")
	}
}

func TestSequenceForEveryField(t *testing.T) {
	user, pass, code := []byte("alice"), []byte("s3cret"), []byte("123456")
	cases := map[string][]Step{
		"username": {{Text: user}},
		"password": {{Text: pass}},
		"code":     {{Text: code}},
		"both":     {{Text: user}, {Key: "Tab"}, {Text: pass}},
	}
	for field, want := range cases {
		got, err := Sequence(field, user, pass, code)
		if err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %+v", field, got)
		}
		for i := range got {
			if !bytes.Equal(got[i].Text, want[i].Text) || got[i].Key != want[i].Key {
				t.Fatalf("%s step %d = %+v, want %+v", field, i, got[i], want[i])
			}
		}
	}
	for _, c := range []struct {
		field                string
		user, pass, codeText []byte
	}{
		{"username", nil, pass, code},
		{"password", user, nil, code},
		{"code", user, pass, nil},
		{"both", user, nil, code},
		{"both", nil, pass, code},
		{"email", user, pass, code},
	} {
		if steps, err := Sequence(c.field, c.user, c.pass, c.codeText); err == nil {
			t.Errorf("Sequence(%q) with a missing part = %+v", c.field, steps)
		}
	}
}
