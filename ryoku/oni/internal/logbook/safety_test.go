package logbook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

func TestLongSecretIsRedactedWhole(t *testing.T) {
	l := openLog(t, Options{})
	// a token far longer than a few KiB at the start of the text
	jwt := "eyJ" + strings.Repeat("A", 5000) + ".eyJzdWIiOiJ4In0.c2lnbmF0dXJl"
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Request: jwt + " and then some words", OK: true})
	ln := onlyLine(t, l)
	if strings.Contains(ln.Request, "eyJ") || strings.Contains(ln.Request, "AAAA") {
		t.Fatalf("long secret escaped redaction: %q", ln.Request[:min(len(ln.Request), 60)])
	}
}

func TestTextPastTheWholeLimitDropsTheCutToken(t *testing.T) {
	l := openLog(t, Options{})
	// one token runs past the redaction window and cannot be judged whole
	long := "hello " + "eyJ" + strings.Repeat("B", whole+100) + ".eyJ.sig"
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Request: long, OK: true})
	if got := onlyLine(t, l).Request; got != "hello" {
		t.Fatalf("request %q", got[:min(len(got), 60)])
	}

	l = openLog(t, Options{})
	words := strings.Repeat("abcdefghij ", whole/11+100)
	l.Record(Record{Time: epoch, Op: wire.OpAsk, Request: words, OK: true})
	got := onlyLine(t, l).Request
	for _, w := range strings.Fields(got) {
		if w != "abcdefghij" {
			t.Fatalf("snippet ends on a cut token %q", w)
		}
	}
	if len(got) > Snippet || len(got) < Snippet-11 {
		t.Fatalf("snippet length %d", len(got))
	}
}

func TestOpenRefusesALinkInPlaceOfTheLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(victim, 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "requests.jsonl")
	if err := os.Symlink(victim, path); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Options{Path: path, LogText: func() bool { return true }}); err == nil {
		t.Fatal("a link in place of the log was accepted")
	}
	info, err := os.Stat(victim)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("the link's target was changed to %o", info.Mode().Perm())
	}
}

func TestPruneWritesNothingThroughALink(t *testing.T) {
	l := openLog(t, Options{})
	l.maxBytes = 300
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, l.Path()+".tmp"); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		l.Record(Record{Time: epoch, Op: wire.OpContext, Model: "some-model-name", OK: true})
	}
	if b, _ := os.ReadFile(victim); string(b) != "mine" {
		t.Fatalf("prune wrote through a link: %q", b)
	}
	if data := fileText(t, l); len(data) > 300 || !strings.Contains(data, "some-model-name") {
		t.Fatalf("prune did not run: %d bytes", len(data))
	}
	entries, _ := os.ReadDir(filepath.Dir(l.Path()))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") && e.Name() != filepath.Base(l.Path())+".tmp" {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}
}
