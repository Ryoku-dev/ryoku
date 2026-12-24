package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cfFile struct {
	name string
	body string
	mode os.FileMode
}

func cfZip(t *testing.T, files ...cfFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		if f.mode != 0 {
			h.SetMode(f.mode)
		}
		fw, e := w.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		fw.Write([]byte(f.body))
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func cfManifest(id string, seq int, name string) string {
	return fmt.Sprintf(`{"v":2,"name":%s,"cardId":%q,"seq":%d,"created":"2026-12-21T10:00:00Z","qt":"6.12.1","entry":"Card.qml"}`, cfJSON(name), id, seq)
}

func cfJSON(s string) string { b, _ := json.Marshal(s); return string(b) }

const cfQML = "import QtQuick\nRectangle { color: \"red\" }\n"

type cfAuthor struct {
	seed []byte
	pub  []byte
	id   string
}

func cfNewAuthor() cfAuthor {
	seed := make([]byte, 32)
	rand.Read(seed)
	pub := badgeDevicePublic(seed)
	return cfAuthor{seed, pub, cardIDText(pub)}
}

// cfEnv isolates the data dirs, pins the Qt version and gives an empty team list.
func cfEnv(t *testing.T) cfAuthor {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	oldQt, oldList := cardfileQtVersion, cardfileTeamList
	cardfileQtVersion = func() string { return "6.12.1" }
	cardfileTeamList = func() (teamVerifiedList, error) { return teamVerifiedList{V: 1}, nil }
	oldRender := cardboxRenderCard
	cardboxRenderCard = func(string) error { return nil } // drawing has its own tests
	t.Cleanup(func() { cardfileQtVersion, cardfileTeamList, cardboxRenderCard = oldQt, oldList, oldRender })
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	pub := badgeDevicePublic(seed)
	return cfAuthor{seed, pub, cardIDText(pub)}
}

func cfGood(t *testing.T, a cfAuthor, extra ...cfFile) []byte {
	t.Helper()
	files := []cfFile{{name: "manifest.json", body: cfManifest(a.id, 1, "Ember Card")}, {name: "Card.qml", body: cfQML}}
	return cfZip(t, append(files, extra...)...)
}

// cfSeal seals with a fresh key and returns the file and the QR text.
func cfSeal(t *testing.T, a cfAuthor, zipb []byte) ([]byte, string) {
	t.Helper()
	sealed, qr, e := cardfileSeal(zipb, a.seed)
	if e != nil {
		t.Fatal(e)
	}
	return sealed, qr
}

func cfFind(r cardfileReport, id string) *cardCheck {
	for i := range r.Checks {
		if r.Checks[i].ID == id {
			return &r.Checks[i]
		}
	}
	return nil
}

func cfWantFail(t *testing.T, r cardfileReport, id string) {
	t.Helper()
	c := cfFind(r, id)
	if r.OK || c == nil || c.State != "fail" {
		t.Fatalf("want fail row %q and not ok, got ok=%v checks=%+v", id, r.OK, r.Checks)
	}
}

func cfWantState(t *testing.T, r cardfileReport, id, state string) {
	t.Helper()
	c := cfFind(r, id)
	if c == nil || c.State != state {
		t.Fatalf("want %s row %q, got %+v", state, id, r.Checks)
	}
}

func cfQRParts(qr string) []string { return strings.Split(qr, ":") }

func TestCardfileRoundTrip(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	if !bytes.HasPrefix(sealed, []byte("RYOCARD2\x02")) || len(sealed) < 53 {
		t.Fatal("header", sealed[:12])
	}
	if bytes.Contains(sealed, []byte("Rectangle")) || bytes.Contains(sealed, []byte("manifest.json")) {
		t.Fatal("file is not sealed")
	}
	p := cfQRParts(qr)
	sum := sha256.Sum256(sealed)
	if len(p) != 5 || p[0] != "ryocard" || p[1] != "2" || p[3] != base64.RawURLEncoding.EncodeToString(sum[:]) || p[4] != base64.RawURLEncoding.EncodeToString(a.pub) {
		t.Fatal("qr", qr)
	}
	r := cardfileInspect(sealed, qr)
	if !r.OK || r.Manifest == nil || r.Manifest.Name != "Ember Card" || r.Manifest.CardID != a.id || r.Manifest.Seq != 1 || r.Manifest.Entry != "Card.qml" {
		t.Fatalf("report %+v", r)
	}
	for _, id := range []string{"header", "hash", "commit", "decrypt", "signature", "manifest", "limits", "paths", "native", "types", "entry"} {
		cfWantState(t, r, id, "pass")
	}
	if c := cfFind(r, "author-key"); c == nil || c.State != "pass" || !strings.Contains(c.Detail, " ") || len(strings.Fields(c.Detail)) != 8 {
		t.Fatalf("author key row %+v", c)
	}
	cfWantState(t, r, "author-first", "pass")
	if bytes.Equal(r.author, a.pub) == false || len(r.zip) == 0 {
		t.Fatal("report keeps no author or zip")
	}
	b2, _ := cfSeal(t, a, cfGood(t, a))
	if bytes.Equal(sealed, b2) {
		t.Fatal("two seals of one card are identical: key or nonce reused")
	}
}

func TestCardfileTamperedBytes(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	// The QR pins the file hash, so any changed byte is caught there first.
	cases := []struct {
		name         string
		at           int
		want, rehash string
	}{
		{"magic", 2, "header", "header"}, {"version", 8, "header", "header"},
		{"nonce", 12, "hash", "commit"}, {"commit", 30, "hash", "commit"},
		{"body", 60, "hash", "decrypt"}, {"last byte", len(sealed) - 1, "hash", "decrypt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := bytes.Clone(sealed)
			bad[tc.at] ^= 1
			cfWantFail(t, cardfileInspect(bad, qr), tc.want)
			// With the QR hash fixed up for the tampered file, the commit and the AEAD still refuse it.
			p := cfQRParts(qr)
			sum := sha256.Sum256(bad)
			p[3] = base64.RawURLEncoding.EncodeToString(sum[:])
			r := cardfileInspect(bad, strings.Join(p, ":"))
			cfWantFail(t, r, tc.rehash)
			if r.Manifest != nil {
				t.Fatal("tampered file gave a manifest")
			}
		})
	}
	if r := cardfileInspect(sealed[:40], qr); r.OK {
		t.Fatal("truncated header opened")
	}
}

func TestCardfileSameFileTwoQRs(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	p := cfQRParts(qr)
	other := make([]byte, 32)
	rand.Read(other)
	p[2] = base64.RawURLEncoding.EncodeToString(other)
	cfWantFail(t, cardfileInspect(sealed, strings.Join(p, ":")), "commit")
	// A file built to open under two keys still fails: the commit is bound to one key.
	r := cardfileInspect(sealed, qr)
	if !r.OK {
		t.Fatal("honest QR no longer opens", r.Checks)
	}
}

func TestCardfileWrongAuthorKeyInQR(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	b := cfNewAuthor()
	p := cfQRParts(qr)
	p[4] = base64.RawURLEncoding.EncodeToString(b.pub)
	r := cardfileInspect(sealed, strings.Join(p, ":"))
	cfWantFail(t, r, "signature")
	if r.Manifest != nil && r.OK {
		t.Fatal("opened under swapped author")
	}
}

func TestCardfileAuthorSignsOtherZip(t *testing.T) {
	a := cfEnv(t)
	good := cfGood(t, a)
	evil := cfGood(t, a, cfFile{name: "extra.qml", body: "import QtQuick\nItem{}"})
	key := bytes.Repeat([]byte{7}, 32)
	nonce := bytes.Repeat([]byte{9}, 12)
	sig := signDomain(a.seed, cardfileDomain, func() []byte { s := sha256.Sum256(good); return s[:] }())
	sealed := cardfileSealRaw(append(bytes.Clone(evil), sig...), key, nonce)
	qr := cardfileQR(key, sealed, a.pub)
	cfWantFail(t, cardfileInspect(sealed, qr), "signature")
}

func TestCardfileQRParsing(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	p := cfQRParts(qr)
	bad := map[string]string{
		"version 3":      strings.Join([]string{"ryocard", "3", p[2], p[3], p[4]}, ":"),
		"scheme":         strings.Join([]string{"ryocards", "2", p[2], p[3], p[4]}, ":"),
		"missing field":  strings.Join(p[:4], ":"),
		"extra field":    qr + ":x",
		"padded":         strings.Join([]string{"ryocard", "2", p[2] + "=", p[3], p[4]}, ":"),
		"short key":      strings.Join([]string{"ryocard", "2", p[2][:20], p[3], p[4]}, ":"),
		"not base64":     strings.Join([]string{"ryocard", "2", "!!" + p[2][2:], p[3], p[4]}, ":"),
		"empty":          "",
		"trailing space": "x" + qr,
	}
	for name, q := range bad {
		r := cardfileInspect(sealed, q)
		if r.OK {
			t.Fatal(name, "opened")
		}
		cfWantFail(t, r, "qr")
	}
	if !cardfileInspect(sealed, "  "+qr+"\r\n").OK {
		t.Fatal("surrounding whitespace from stdin must be fine")
	}
	// A header version that differs from the QR version is a downgrade.
	bad2 := bytes.Clone(sealed)
	bad2[8] = 1
	cfWantFail(t, cardfileInspect(bad2, qr), "header")
}

func TestCardfileManifestStrict(t *testing.T) {
	a := cfEnv(t)
	good := fmt.Sprintf(`{"v":2,"name":"N","cardId":%q,"seq":1,"created":"c","qt":"6.12.1","entry":"Card.qml"}`, a.id)
	cases := map[string]string{
		"duplicate key":  fmt.Sprintf(`{"v":2,"name":"N","name":"M","cardId":%q,"seq":1,"created":"c","qt":"6.12.1","entry":"Card.qml"}`, a.id),
		"unknown field":  strings.Replace(good, `"seq":1`, `"seq":1,"checks":["all pass"]`, 1),
		"wrong version":  strings.Replace(good, `"v":2`, `"v":3`, 1),
		"missing field":  strings.Replace(good, `"qt":"6.12.1",`, ``, 1),
		"trailing data":  good + ` {}`,
		"not an object":  `[1]`,
		"bad card id":    strings.Replace(good, a.id, "XYZ", 1),
		"negative seq":   strings.Replace(good, `"seq":1`, `"seq":-1`, 1),
		"huge":           strings.Replace(good, `"name":"N"`, `"name":"`+strings.Repeat("a", 17000)+`"`, 1),
		"entry escapes":  strings.Replace(good, `Card.qml`, `../Card.qml`, 1),
		"entry not qml":  strings.Replace(good, `Card.qml`, `Card.js`, 1),
		"duplicate seq":  strings.Replace(good, `"seq":1`, `"seq":1,"seq":2`, 1),
		"string version": strings.Replace(good, `"v":2`, `"v":"2"`, 1),
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			z := cfZip(t, cfFile{name: "manifest.json", body: m}, cfFile{name: "Card.qml", body: cfQML}, cfFile{name: "Card.js", body: "1"})
			sealed, qr := cfSeal(t, a, z)
			cfWantFail(t, cardfileInspect(sealed, qr), "manifest")
		})
	}
	z := cfZip(t, cfFile{name: "Card.qml", body: cfQML})
	sealed, qr := cfSeal(t, a, z)
	cfWantFail(t, cardfileInspect(sealed, qr), "manifest")
}

func TestCardfileManifestStringsAreCleaned(t *testing.T) {
	a := cfEnv(t)
	name := "Safe\u202eGNP.exe\u200b\x07 " + strings.Repeat("x", 300)
	z := cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, 1, name)}, cfFile{name: "Card.qml", body: cfQML})
	sealed, qr := cfSeal(t, a, z)
	r := cardfileInspect(sealed, qr)
	if !r.OK {
		t.Fatal(r.Checks)
	}
	n := r.Manifest.Name
	if strings.ContainsAny(n, "\u202e\u200b\x07") || len([]rune(n)) > 64 || !strings.HasPrefix(n, "SafeGNP.exe ") {
		t.Fatalf("name %q", n)
	}
}

func TestCardfileZipRefusals(t *testing.T) {
	a := cfEnv(t)
	m := cfFile{name: "manifest.json", body: cfManifest(a.id, 1, "N")}
	q := cfFile{name: "Card.qml", body: cfQML}
	cases := []struct {
		name  string
		extra []cfFile
		want  string
	}{
		{"traversal", []cfFile{{name: "../evil.qml", body: "x"}}, "paths"},
		{"inner traversal", []cfFile{{name: "a/../../evil.qml", body: "x"}}, "paths"},
		{"absolute", []cfFile{{name: "/etc/x.txt", body: "x"}}, "paths"},
		{"backslash", []cfFile{{name: "a\\b.txt", body: "x"}}, "paths"},
		{"nul", []cfFile{{name: "a\x00b.txt", body: "x"}}, "paths"},
		{"drive", []cfFile{{name: "C:/x.txt", body: "x"}}, "paths"},
		{"symlink", []cfFile{{name: "link.txt", body: "/etc/passwd", mode: os.ModeSymlink | 0777}}, "paths"},
		{"case collision", []cfFile{{name: "Art/a.png", body: "x"}, {name: "art/A.png", body: "y"}}, "duplicates"},
		{"exact duplicate", []cfFile{{name: "a.png", body: "x"}, {name: "a.png", body: "y"}}, "duplicates"},
		{"nfc collision", []cfFile{{name: "caf\u00e9.png", body: "x"}, {name: "cafe\u0301.png", body: "y"}}, "duplicates"},
		{"qmldir plugin", []cfFile{{name: "qmldir", body: "module Evil\nplugin evil\n"}}, "native"},
		{"qmldir plugin indented", []cfFile{{name: "sub/qmldir", body: "module Evil\n  plugin  evil 1.0\n"}}, "native"},
		{"qmldir optional plugin", []cfFile{{name: "qmldir", body: "module Evil\noptional plugin evil\n"}}, "native"},
		{"qmldir padded", []cfFile{{name: "qmldir", body: strings.Repeat("# pad\n", 20000) + "plugin evil\n"}}, "native"},
		{"qmldir padded past scan", []cfFile{{name: "qmldir", body: strings.Repeat("#", 5<<20) + "\nplugin evil\n"}}, "native"},
		{"so", []cfFile{{name: "libevil.so", body: "\x7fELF"}}, "native"},
		{"dll", []cfFile{{name: "EVIL.DLL", body: "MZ"}}, "native"},
		{"node", []cfFile{{name: "x.node", body: "x"}}, "native"},
		{"unknown extension", []cfFile{{name: "run.sh", body: "#!/bin/sh"}}, "types"},
		{"no extension", []cfFile{{name: "README", body: "x"}}, "types"},
		{"double extension", []cfFile{{name: "a.png.exe", body: "x"}}, "types"},
		{"dotfile", []cfFile{{name: ".hidden", body: "x"}}, "types"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealed, qr := cfSeal(t, a, cfZip(t, append([]cfFile{m, q}, tc.extra...)...))
			cfWantFail(t, cardfileInspect(sealed, qr), tc.want)
		})
	}
	t.Run("entry missing", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, cfZip(t, m))
		cfWantFail(t, cardfileInspect(sealed, qr), "entry")
	})
	t.Run("qmldir without plugin is fine", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, cfZip(t, m, q, cfFile{name: "qmldir", body: "module Own\nBox 1.0 Box.qml\n"}, cfFile{name: "Box.qml", body: cfQML}))
		if r := cardfileInspect(sealed, qr); !r.OK {
			t.Fatal(r.Checks)
		}
	})
	t.Run("allowed types", func(t *testing.T) {
		var files []cfFile
		for _, e := range strings.Fields("qml js mjs qsb png jpg jpeg webp gif svg ogg opus mp3 flac wav mp4 webm ttf otf json txt") {
			files = append(files, cfFile{name: "f/a." + e, body: "x"})
		}
		sealed, qr := cfSeal(t, a, cfZip(t, append([]cfFile{m, q}, files...)...))
		if r := cardfileInspect(sealed, qr); !r.OK {
			t.Fatal(r.Checks)
		}
	})
}

func cfWithCaps(t *testing.T, entries int, unpacked int64) {
	oe, ou := cardfileMaxEntries, cardfileMaxUnpacked
	cardfileMaxEntries, cardfileMaxUnpacked = entries, unpacked
	t.Cleanup(func() { cardfileMaxEntries, cardfileMaxUnpacked = oe, ou })
}

func TestCardfileCaps(t *testing.T) {
	a := cfEnv(t)
	t.Run("bomb by real bytes", func(t *testing.T) {
		cfWithCaps(t, 2000, 1<<20)
		z := cfGood(t, a, cfFile{name: "big.txt", body: strings.Repeat("\x00", 4<<20)})
		sealed, qr := cfSeal(t, a, z)
		cfWantFail(t, cardfileInspect(sealed, qr), "limits")
	})
	t.Run("lying header", func(t *testing.T) {
		cfWithCaps(t, 2000, 1<<20)
		z := cfGood(t, a, cfFile{name: "big.txt", body: strings.Repeat("\x00", 4<<20)})
		// Central directory records start with PK\x01\x02; the uncompressed size is at +24.
		for i := 0; i+28 < len(z); i++ {
			if bytes.Equal(z[i:i+4], []byte("PK\x01\x02")) && i+46+7 <= len(z) && bytes.Contains(z[i+46:i+46+7], []byte("big.txt")) {
				z[i+24], z[i+25], z[i+26], z[i+27] = 10, 0, 0, 0
			}
		}
		sealed, qr := cfSeal(t, a, z)
		r := cardfileInspect(sealed, qr)
		if r.OK {
			t.Fatal("lying zip header accepted")
		}
		l, zr := cfFind(r, "limits"), cfFind(r, "zip")
		if (l == nil || l.State != "fail") && (zr == nil || zr.State != "fail") {
			t.Fatalf("neither limits nor zip failed %+v", r.Checks)
		}
	})
	t.Run("lying header under the cap", func(t *testing.T) {
		z := cfGood(t, a, cfFile{name: "big.txt", body: strings.Repeat("abcdefghij", 100)})
		for i := 0; i+28 < len(z); i++ {
			if bytes.Equal(z[i:i+4], []byte("PK\x01\x02")) && i+46+7 <= len(z) && bytes.Contains(z[i+46:i+46+7], []byte("big.txt")) {
				z[i+24], z[i+25], z[i+26], z[i+27] = 10, 0, 0, 0
			}
		}
		sealed, qr := cfSeal(t, a, z)
		cfWantFail(t, cardfileInspect(sealed, qr), "zip")
	})
	t.Run("too many entries", func(t *testing.T) {
		cfWithCaps(t, 5, 1<<20)
		var f []cfFile
		for i := range 10 {
			f = append(f, cfFile{name: fmt.Sprintf("a%d.txt", i), body: "x"})
		}
		sealed, qr := cfSeal(t, a, cfGood(t, a, f...))
		cfWantFail(t, cardfileInspect(sealed, qr), "limits")
	})
	t.Run("sealed file too large", func(t *testing.T) {
		old := cardfileMaxSealed
		cardfileMaxSealed = 200
		t.Cleanup(func() { cardfileMaxSealed = old })
		sealed, qr := cfSeal(t, a, cfGood(t, a, cfFile{name: "n.txt", body: strings.Repeat("abcdefg", 5000)}))
		cfWantFail(t, cardfileInspect(sealed, qr), "limits")
	})
	t.Run("not a zip", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, []byte("this is not a zip file at all, only text"))
		cfWantFail(t, cardfileInspect(sealed, qr), "zip")
	})
}

func TestCardfileWarnings(t *testing.T) {
	a := cfEnv(t)
	t.Run("clean card only says it holds a program", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, cfGood(t, a))
		r := cardfileInspect(sealed, qr)
		cfWantState(t, r, "program", "warn")
		for _, c := range r.Checks {
			if c.State == "warn" && c.ID != "program" {
				t.Fatal("unexpected warning", c)
			}
		}
	})
	t.Run("imports outside the drawing set", func(t *testing.T) {
		z := cfGood(t, a, cfFile{name: "B.qml", body: "import QtQuick.Shapes\nimport Quickshell.Io\nimport Qt.labs.platform 1.1\nimport QtWebEngine\nItem {}"})
		sealed, qr := cfSeal(t, a, z)
		r := cardfileInspect(sealed, qr)
		if !r.OK {
			t.Fatal("a warning must not block", r.Checks)
		}
		c := cfFind(r, "imports")
		if c == nil || c.State != "warn" || !strings.Contains(c.Detail, "Quickshell.Io") || !strings.Contains(c.Detail, "Qt.labs.platform") || !strings.Contains(c.Detail, "QtWebEngine") || strings.Contains(c.Detail, "QtQuick.Shapes") || !strings.Contains(c.Detail, "will not load in the locked box") {
			t.Fatalf("imports row %+v", c)
		}
	})
	t.Run("drawing set imports are fine", func(t *testing.T) {
		z := cfGood(t, a, cfFile{name: "B.qml", body: "import QtQuick\nimport QtQuick.Shapes\nimport QtQuick.Effects\nimport QtQuick.Particles\nimport QtQuick3D\nimport QtMultimedia\nimport Qt5Compat.GraphicalEffects\nimport \"sub\"\nimport \"./x.js\" as X\nItem {}"})
		sealed, qr := cfSeal(t, a, z)
		if c := cfFind(cardfileInspect(sealed, qr), "imports"); c.State != "pass" {
			t.Fatal(c)
		}
	})
	words := []string{"XMLHttpRequest", "WebSocket", "Qt.openUrlExternally", "Process", "FileView", "Qt.createQmlObject", "http:", "https:", "file:"}
	for _, w := range words {
		t.Run("word "+w, func(t *testing.T) {
			z := cfGood(t, a, cfFile{name: "w.js", body: "var x = '" + w + "//x';"})
			sealed, qr := cfSeal(t, a, z)
			r := cardfileInspect(sealed, qr)
			c := cfFind(r, "words")
			if !r.OK || c == nil || c.State != "warn" || !strings.Contains(c.Detail, w) || !strings.Contains(c.Detail, "found") || strings.Contains(strings.ToLower(c.Title+c.Detail), "unsafe") {
				t.Fatalf("words row %+v", c)
			}
		})
	}
	t.Run("shader from another Qt", func(t *testing.T) {
		m := strings.Replace(cfManifest(a.id, 1, "N"), `"qt":"6.12.1"`, `"qt":"6.8.2"`, 1)
		z := cfZip(t, cfFile{name: "manifest.json", body: m}, cfFile{name: "Card.qml", body: cfQML}, cfFile{name: "s/a.qsb", body: "qsb"})
		sealed, qr := cfSeal(t, a, z)
		r := cardfileInspect(sealed, qr)
		if c := cfFind(r, "shader"); !r.OK || c == nil || c.State != "warn" || !strings.Contains(c.Detail, "6.8.2") {
			t.Fatalf("shader row %+v", c)
		}
		if c := cfFind(r, "qt"); c == nil || c.State != "pass" || !strings.Contains(c.Detail, "6.8.2") {
			t.Fatalf("qt row %+v", c)
		}
	})
	t.Run("info rows", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, cfGood(t, a))
		r := cardfileInspect(sealed, qr)
		if c := cfFind(r, "files"); c == nil || !strings.HasPrefix(c.Detail, "2 files") {
			t.Fatalf("files row %+v", c)
		}
	})
}

func TestCardfileAuthorPinning(t *testing.T) {
	a := cfEnv(t)
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	r := cardfileInspect(sealed, qr)
	cfWantState(t, r, "author-first", "pass")
	if _, e := os.Stat(cardfileAuthorsPath()); e == nil {
		t.Fatal("check wrote the author store")
	}
	if e := cardfileRecordAuthor(r); e != nil {
		t.Fatal(e)
	}

	again, qr2 := cfSeal(t, a, cfGood(t, a))
	r2 := cardfileInspect(again, qr2)
	if c := cfFind(r2, "author-same"); c == nil || !strings.Contains(c.Detail, "Ember Card") {
		t.Fatalf("same author row %+v", r2.Checks)
	}
	if cfFind(r2, "author-first") != nil || cfFind(r2, "seq-older") != nil {
		t.Fatal("rows for a known author", r2.Checks)
	}

	// A lower seq than the installed one.
	z := cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, 5, "Ember Card")}, cfFile{name: "Card.qml", body: cfQML})
	s5, q5 := cfSeal(t, a, z)
	r5 := cardfileInspect(s5, q5)
	if !r5.OK {
		t.Fatal(r5.Checks)
	}
	dir, _ := cardfileCardsDir()
	card := filepath.Join(dir, cardfileStoreID(a.id, "Ember Card"))
	os.MkdirAll(card, 0700)
	if e := cardfileWriteMeta(card, r5); e != nil {
		t.Fatal(e)
	}
	cfWantState(t, cardfileInspect(sealed, qr), "seq-older", "warn")

	// Someone else's card id under your own key.
	b := cfNewAuthor()
	zb := cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, 9, "Ember Card")}, cfFile{name: "Card.qml", body: cfQML})
	sb, qb := cfSeal(t, b, zb)
	rb := cardfileInspect(sb, qb)
	cfWantState(t, rb, "card-id", "fail")
	cfWantState(t, rb, "author-changed", "fail")
	if rb.OK || cardfileRecordAuthor(rb) == nil {
		t.Fatal("a card id claimed by another key was accepted")
	}

	// A ground-out id: it matches the key, but another key is pinned for it.
	raw, _ := json.Marshal(map[string]cardfileAuthor{b.id: {Key: "someone-else", Name: "Pinned"}})
	if e := os.WriteFile(cardfileAuthorsPath(), raw, 0600); e != nil {
		t.Fatal(e)
	}
	sg, qg := cfSeal(t, b, cfGood(t, b))
	rg := cardfileInspect(sg, qg)
	cfWantState(t, rg, "card-id", "pass")
	cfWantState(t, rg, "author-changed", "fail")
}

func TestCardfileBadge(t *testing.T) {
	a := cfEnv(t)
	owner, _, _ := badgeTestKeys(t)
	code := badgeTestCode(t, 1, 3, owner, a.seed, "carlos")
	withBadge := func(code string) (cardfileReport, string) {
		z := cfGood(t, a, cfFile{name: "badge.txt", body: code})
		sealed, qr := cfSeal(t, a, z)
		return cardfileInspect(sealed, qr), qr
	}
	t.Run("valid and unrevoked", func(t *testing.T) {
		r, _ := withBadge(code)
		c := cfFind(r, "badge")
		if !r.OK || c == nil || c.State != "pass" || !strings.Contains(c.Detail, "carlos") {
			t.Fatalf("badge row %+v", c)
		}
	})
	t.Run("no badge is not a failure", func(t *testing.T) {
		sealed, qr := cfSeal(t, a, cfGood(t, a))
		if c := cfFind(cardfileInspect(sealed, qr), "badge"); c != nil && c.State != "pass" {
			t.Fatal(c)
		}
	})
	t.Run("badge for another key", func(t *testing.T) {
		b := cfNewAuthor()
		r, _ := withBadge(badgeTestCode(t, 1, 3, owner, b.seed, "mallory"))
		c := cfFind(r, "badge")
		if !r.OK || c == nil || c.State != "warn" || strings.Contains(c.Detail, "mallory") && strings.Contains(c.Title, "member") {
			t.Fatalf("badge row %+v", c)
		}
	})
	t.Run("forged code", func(t *testing.T) {
		r, _ := withBadge(code[:len(code)-3] + "AAA")
		if c := cfFind(r, "badge"); c == nil || c.State != "warn" {
			t.Fatalf("badge row %+v", c)
		}
	})
	t.Run("revoked", func(t *testing.T) {
		info, e := badgeParse(code)
		if e != nil {
			t.Fatal(e)
		}
		rev, e := revokeSign(1, owner, info.ID, 319)
		if e != nil {
			t.Fatal(e)
		}
		ri, e := revokeParse(rev)
		if e != nil {
			t.Fatal(e)
		}
		cardfileTeamList = func() (teamVerifiedList, error) {
			return teamVerifiedList{V: 1, Revoked: []revokeInfo{ri}}, nil
		}
		r, _ := withBadge(code)
		if c := cfFind(r, "badge"); !r.OK || c == nil || c.State != "warn" || !strings.Contains(c.Detail, "revoked") {
			t.Fatalf("badge row %+v", c)
		}
	})
	t.Run("list unreachable", func(t *testing.T) {
		cardfileTeamList = func() (teamVerifiedList, error) { return teamVerifiedList{}, fmt.Errorf("offline") }
		r, _ := withBadge(code)
		c := cfFind(r, "badge")
		if !r.OK || c == nil || c.State != "warn" || !strings.Contains(c.Title, "not checked") {
			t.Fatalf("badge row %+v", c)
		}
	})
}

func TestCardfileDomainIsUnique(t *testing.T) {
	// Only the card file code may sign or verify with this domain.
	if cardfileDomain != "ryoku-card-file-v2" {
		t.Fatal(cardfileDomain)
	}
	entries, _ := filepath.Glob("*.go")
	for _, f := range entries {
		if strings.HasPrefix(f, "cardfile") || strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, _ := os.ReadFile(f)
		if bytes.Contains(raw, []byte("ryoku-card-file")) {
			t.Fatal("another file uses the card file domain:", f)
		}
	}
}

func TestCardfileSignatureUsesDeviceKey(t *testing.T) {
	a := cfEnv(t)
	z := cfGood(t, a)
	sealed, qr := cfSeal(t, a, z)
	zipb, author, e := cardfileOpenPayload(sealed, qr)
	if e != nil || !bytes.Equal(author, a.pub) || !bytes.Equal(zipb, z) {
		t.Fatal("payload", e)
	}
	// The same zip signed by a throwaway key must not verify under the device key.
	other := cfNewAuthor()
	sum := sha256.Sum256(z)
	sig := signDomain(other.seed, cardfileDomain, sum[:])
	if ed25519.Verify(a.pub, append(append([]byte(cardfileDomain), 0), sum[:]...), sig) {
		t.Fatal("signature verified under the wrong key")
	}
}

func TestCardfileHeaderIsAuthenticated(t *testing.T) {
	a := cfEnv(t)
	key, nonce := bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 12)
	zipb := cfGood(t, a)
	sum := sha256.Sum256(zipb)
	plain := append(bytes.Clone(zipb), signDomain(a.seed, cardfileDomain, sum[:])...)
	// Same key, nonce and commit as a real file, but sealed without the header as AAD.
	enc, commit, _ := cardfileKeys(key, nonce)
	header := append(append(append([]byte(cardfileMagic), cardfileVersion), nonce...), commit...)
	block, _ := aes.NewCipher(enc)
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(bytes.Clone(header), nonce, plain, nil)
	cfWantFail(t, cardfileInspect(sealed, cardfileQR(key, sealed, a.pub)), "decrypt")
	good := cardfileSealRaw(plain, key, nonce)
	if r := cardfileInspect(good, cardfileQR(key, good, a.pub)); !r.OK {
		t.Fatal(r.Checks)
	}
}

func TestCardfileScanLimits(t *testing.T) {
	a := cfEnv(t)
	t.Run("import after semicolon", func(t *testing.T) {
		q := "import QtQuick; import Evil.Mod\nItem {}\n"
		sealed, qr := cfSeal(t, a, cfGood(t, a, cfFile{name: "B.qml", body: q}))
		c := cfFind(cardfileInspect(sealed, qr), "imports")
		if c == nil || c.State != "warn" || !strings.Contains(c.Detail, "Evil.Mod") {
			t.Fatalf("imports row %+v", c)
		}
	})
	t.Run("big code file warns", func(t *testing.T) {
		body := strings.Repeat("// pad\n", 700000) + "import Evil\n"
		sealed, qr := cfSeal(t, a, cfGood(t, a, cfFile{name: "B.qml", body: body}))
		cfWantState(t, cardfileInspect(sealed, qr), "scan", "warn")
	})
}
