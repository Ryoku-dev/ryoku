package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cfFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Ember Card")
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0700)
		if e := os.WriteFile(p, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return dir
}

func cfRun(t *testing.T, stdin string, args ...string) (map[string]any, error) {
	t.Helper()
	var out bytes.Buffer
	e := cardfileCommand(args, strings.NewReader(stdin), &out)
	var j map[string]any
	if out.Len() > 0 {
		if je := json.Unmarshal(out.Bytes(), &j); je != nil {
			t.Fatalf("output is not JSON: %q", out.String())
		}
	}
	return j, e
}

func TestCardfileMakeCheckAccept(t *testing.T) {
	a := cfEnv(t)
	dir := cfFolder(t, map[string]string{"Card.qml": cfQML, "art/a.png": "png"})
	outFile := filepath.Join(t.TempDir(), "x.ryocard")
	made, e := cfRun(t, "", "make", dir, outFile)
	if e != nil || made["path"] != outFile || made["ok"] != true {
		t.Fatal(e, made)
	}
	qr, _ := made["qr"].(string)
	if !strings.HasPrefix(qr, "ryocard:2:") || len(made["checks"].([]any)) < 10 {
		t.Fatal(made)
	}
	sealed, _ := os.ReadFile(outFile)
	r := cardfileInspect(sealed, qr)
	if !r.OK || r.Manifest.CardID != a.id || r.Manifest.Name != "Ember Card" || r.Manifest.Entry != "Card.qml" || r.Manifest.Seq <= 0 {
		t.Fatalf("made card %+v", r)
	}

	// check reads the QR from stdin, prints the report and writes nothing.
	got, e := cfRun(t, qr+"\n", "check", outFile)
	if e != nil || got["ok"] != true || got["manifest"] == nil {
		t.Fatal(e, got)
	}
	if _, e := os.Stat(filepath.Dir(cardfileAuthorsPath())); e == nil {
		t.Fatal("check created the cards store")
	}
	bad, e := cfRun(t, "ryocard:2:AAAA", "check", outFile)
	if e != nil || bad["ok"] != false {
		t.Fatal("a failing check still prints its report", e, bad)
	}

	acc, e := cfRun(t, qr, "accept", outFile)
	if e != nil || acc["ok"] != true || acc["cardId"] != a.id {
		t.Fatal(e, acc)
	}
	dir2, _ := cardfileCardsDir()
	stored, e := os.ReadFile(filepath.Join(dir2, a.id, "card.ryocard"))
	if e != nil || !bytes.Equal(stored, sealed) {
		t.Fatal("sealed file not stored", e)
	}
	if q, _ := os.ReadFile(filepath.Join(dir2, a.id, "card.qr")); strings.TrimSpace(string(q)) != qr {
		t.Fatal("qr not stored")
	}
	if _, e := os.Stat(cardfileAuthorsPath()); e != nil {
		t.Fatal("author not recorded")
	}
	again, _ := cfRun(t, qr, "check", outFile)
	found := false
	for _, c := range again["checks"].([]any) {
		found = found || c.(map[string]any)["id"] == "author-same"
	}
	if !found {
		t.Fatal("second check does not know the author", again)
	}
}

func TestCardfileAcceptRefusesFailures(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a, cfFile{name: "x.sh", body: "#!/bin/sh"}))
	f := filepath.Join(t.TempDir(), "bad.ryocard")
	os.WriteFile(f, sealed, 0600)
	j, e := cfRun(t, qr, "accept", f)
	if e == nil || j["ok"] != false {
		t.Fatal("accepted a failing card", j)
	}
	dir, _ := cardfileCardsDir()
	if _, e := os.Stat(filepath.Join(dir, a.id)); e == nil {
		t.Fatal("stored a failing card")
	}
	if _, e := os.Stat(cardfileAuthorsPath()); e == nil {
		t.Fatal("recorded the author of a failing card")
	}
}

func TestCardfileMakeRefusals(t *testing.T) {
	cfEnv(t)
	out := filepath.Join(t.TempDir(), "o.ryocard")
	for name, files := range map[string]map[string]string{
		"no entry":      {"Other.qml": cfQML},
		"unknown type":  {"Card.qml": cfQML, "run.sh": "x"},
		"own manifest":  {"Card.qml": cfQML, "manifest.json": "{}"},
		"native plugin": {"Card.qml": cfQML, "qmldir": "plugin evil\n"},
	} {
		j, e := cfRun(t, "", "make", cfFolder(t, files), out)
		if e == nil {
			t.Fatal(name, "built", j)
		}
		if _, e := os.Stat(out); e == nil {
			t.Fatal(name, "wrote a file")
		}
	}
	if _, e := cfRun(t, "", "make", filepath.Join(t.TempDir(), "missing"), out); e == nil {
		t.Fatal("missing folder")
	}
	link := cfFolder(t, map[string]string{"Card.qml": cfQML})
	os.Symlink("/etc/passwd", filepath.Join(link, "p.txt"))
	if _, e := cfRun(t, "", "make", link, out); e == nil {
		t.Fatal("symlink in folder")
	}
}

func TestCardfileMakeIsDeterministicZip(t *testing.T) {
	cfEnv(t)
	dir := cfFolder(t, map[string]string{"Card.qml": cfQML, "b.txt": "b", "a/c.txt": "c"})
	z1, e1 := cardfileFolderZip(dir, cardManifest{V: 2, Name: "n", CardID: "0123456789abcdef", Seq: 1, Created: "c", Qt: "6", Entry: "Card.qml"})
	z2, e2 := cardfileFolderZip(dir, cardManifest{V: 2, Name: "n", CardID: "0123456789abcdef", Seq: 1, Created: "c", Qt: "6", Entry: "Card.qml"})
	if e1 != nil || e2 != nil || !bytes.Equal(z1, z2) {
		t.Fatal("zip is not deterministic", e1, e2)
	}
}

func TestCardfileUsage(t *testing.T) {
	cfEnv(t)
	for _, args := range [][]string{{}, {"nope"}, {"make"}, {"make", "a"}, {"check"}, {"accept", "a", "b"}} {
		if _, e := cfRun(t, "", args...); e == nil {
			t.Fatal("usage accepted", args)
		}
	}
}

func TestCardfileExtract(t *testing.T) {
	a := cfEnv(t)
	z := cfGood(t, a, cfFile{name: "art/", mode: os.ModeDir | 0755}, cfFile{name: "art/a.png", body: "png"})
	dest := filepath.Join(t.TempDir(), "box")
	if e := cardfileExtract(z, dest); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(filepath.Join(dest, "art", "a.png"))
	if e != nil || st.Mode().Perm() != 0444 {
		t.Fatal("file mode", e, st)
	}
	if cardfileExtract(z, dest) == nil {
		t.Fatal("extracted into an existing directory")
	}
	evil := cfZip(t, cfFile{name: "../escape.txt", body: "x"})
	d2 := filepath.Join(t.TempDir(), "box")
	if cardfileExtract(evil, d2) == nil {
		t.Fatal("extracted a traversal name")
	}
	if _, e := os.Stat(filepath.Join(filepath.Dir(d2), "escape.txt")); e == nil {
		t.Fatal("file escaped the folder")
	}
}
