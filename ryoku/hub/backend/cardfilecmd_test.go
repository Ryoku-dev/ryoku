package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	if len(args) > 0 && args[0] == "accept" && !slices.Contains(args, "--hash") {
		// the sheet passes the hash its check printed; tests that are not about that pass it here
		args = append([]string{"accept", "--hash", cfHashOf(t, args[len(args)-1])}, args[1:]...)
	}
	return cfRunRaw(t, stdin, args...)
}

func cfHashOf(t *testing.T, path string) string {
	t.Helper()
	raw, e := os.ReadFile(path)
	if e != nil {
		return "missing"
	}
	return cardfileHash(raw)
}

func cfRunRaw(t *testing.T, stdin string, args ...string) (map[string]any, error) {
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
	if e != nil || acc["ok"] != true || acc["cardId"] != cardfileStoreID(a.id, "Ember Card") {
		t.Fatal(e, acc)
	}
	dir2, _ := cardfileCardsDir()
	stored, e := os.ReadFile(filepath.Join(dir2, cardfileStoreID(a.id, "Ember Card"), "card.ryocard"))
	if e != nil || !bytes.Equal(stored, sealed) {
		t.Fatal("sealed file not stored", e)
	}
	if q, _ := os.ReadFile(filepath.Join(dir2, cardfileStoreID(a.id, "Ember Card"), "card.qr")); strings.TrimSpace(string(q)) != qr {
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
	if _, e := os.Stat(filepath.Join(dir, cardfileStoreID(a.id, "Ember Card"))); e == nil {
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

func TestCardfileAcceptGuards(t *testing.T) {
	a := cfEnv(t)
	put := func(z []byte) (string, string) {
		sealed, qr := cfSeal(t, a, z)
		f := filepath.Join(t.TempDir(), "c.ryocard")
		os.WriteFile(f, sealed, 0600)
		return f, qr
	}
	mk := func(seq int) []byte {
		return cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, seq, "Ember Card")}, cfFile{name: "Card.qml", body: cfQML})
	}
	f5, q5 := put(mk(5))
	if _, e := cfRun(t, q5, "accept", f5); e != nil {
		t.Fatal(e)
	}
	f1, q1 := put(mk(1))
	if _, e := cfRun(t, q1, "accept", f1); e == nil {
		t.Fatal("older card replaced a newer one without a flag")
	}
	dir, _ := cardfileCardsDir()
	stored, _ := os.ReadFile(filepath.Join(dir, cardfileStoreID(a.id, "Ember Card"), "card.ryocard"))
	f5b, _ := os.ReadFile(f5)
	if !bytes.Equal(stored, f5b) {
		t.Fatal("refused accept still overwrote the stored card")
	}
	if _, e := cfRun(t, q1, "accept", "--allow-older", f1); e != nil {
		t.Fatal(e)
	}

	b := cfNewAuthor()
	zb := cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, 9, "Ember Card")}, cfFile{name: "Card.qml", body: cfQML})
	sb, qb, _ := cardfileSeal(zb, b.seed)
	fb := filepath.Join(t.TempDir(), "b.ryocard")
	os.WriteFile(fb, sb, 0600)
	if _, e := cfRun(t, qb, "accept", fb); e == nil {
		t.Fatal("another author replaced a pinned card")
	}
	known, _ := cardfileLoadAuthors()
	if known[a.id].Key == base64.RawURLEncoding.EncodeToString(b.pub) {
		t.Fatal("author re-pinned by a refused accept")
	}
}

func TestCardfileLoadReturnsCheckedBytes(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	f := filepath.Join(t.TempDir(), "c.ryocard")
	os.WriteFile(f, sealed, 0600)
	r, got := cardfileLoad(f, qr)
	if !r.OK || !bytes.Equal(got, sealed) {
		t.Fatal("load must hand back the verified bytes")
	}
}
