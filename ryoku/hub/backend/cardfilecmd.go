package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const cardfileUsage = "usage: ryoku-hub cardfile make <folder> <out.ryocard> | check <file> | accept <file>  (QR text on stdin for check and accept)"

// cardfileCommand runs ryoku-hub cardfile. The QR text always comes from stdin, never from argv.
func cardfileCommand(args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(cardfileUsage)
	}
	switch {
	case args[0] == "make" && len(args) == 3:
		return cardfileMake(args[1], args[2], out)
	case (args[0] == "check" || args[0] == "accept") && len(args) == 2:
		qr, e := readBounded(stdin, 1024)
		if e != nil {
			return errors.New("QR text is too long")
		}
		return cardfileCheckOrAccept(args[0] == "accept", args[1], string(qr), out)
	}
	return errors.New(cardfileUsage)
}

func cardfilePrint(out io.Writer, v any) error {
	return json.NewEncoder(out).Encode(v)
}

func cardfileLoad(path, qr string) cardfileReport {
	sealed, e := readBoundedFile(path, cardfileMaxSealed+1)
	if e != nil && !errors.Is(e, errPictureTooLarge) {
		return cardfileReport{Checks: []cardCheck{{"file", "File", "fail", "The file cannot be read."}}}
	}
	if e != nil {
		return cardfileReport{Checks: []cardCheck{{"limits", "File size", "fail", fmt.Sprintf("The file is larger than the %d MiB limit.", cardfileMaxSealed>>20)}}}
	}
	return cardfileInspect(sealed, qr)
}

func cardfileCheckOrAccept(accept bool, path, qr string, out io.Writer) error {
	r := cardfileLoad(path, qr)
	if !accept {
		return cardfilePrint(out, r)
	}
	reply := map[string]any{"ok": r.OK, "manifest": r.Manifest, "checks": r.Checks}
	if !r.OK {
		cardfilePrint(out, reply)
		return errors.New("the card did not pass its checks and was not added")
	}
	dir, e := cardfileCardsDir()
	if e != nil {
		return e
	}
	sealed, e := readBoundedFile(path, cardfileMaxSealed)
	if e != nil {
		return e
	}
	card := filepath.Join(dir, r.Manifest.CardID)
	if e = os.MkdirAll(card, 0700); e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(card, "card.ryocard"), sealed, 0600); e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(card, "card.qr"), []byte(strings.TrimSpace(qr)+"\n"), 0600); e != nil {
		return e
	}
	if e = cardfileRecordAuthor(r); e != nil {
		return e
	}
	reply["cardId"] = r.Manifest.CardID
	reply["dir"] = card
	return cardfilePrint(out, reply)
}

// cardfileFolderZip zips a folder deterministically: sorted names, no timestamps, the manifest first.
func cardfileFolderZip(dir string, m cardManifest) ([]byte, error) {
	var names []string
	e := filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a link or special file", p)
		}
		rel, e := filepath.Rel(dir, p)
		names = append(names, filepath.ToSlash(rel))
		return e
	})
	if e != nil {
		return nil, e
	}
	sort.Strings(names)
	if !slicesHas(names, m.Entry) {
		return nil, fmt.Errorf("the folder has no %s", m.Entry)
	}
	if slicesHas(names, "manifest.json") {
		return nil, errors.New("the folder has its own manifest.json; make writes it")
	}
	manifest, e := json.Marshal(m)
	if e != nil {
		return nil, e
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	add := func(name string, body []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0644)
		fw, e := w.CreateHeader(h)
		if e == nil {
			_, e = fw.Write(body)
		}
		return e
	}
	if e = add("manifest.json", manifest); e != nil {
		return nil, e
	}
	for _, n := range names {
		raw, e := readBoundedFile(filepath.Join(dir, filepath.FromSlash(n)), cardfileMaxUnpacked)
		if e != nil {
			return nil, e
		}
		if e = add(n, raw); e != nil {
			return nil, e
		}
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}

func slicesHas(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// cardfileMake builds the card from a folder, signs and seals it, and runs the receiver's checks on the result.
func cardfileMake(folder, outPath string, out io.Writer) error {
	seed, e := badgeDeviceSeed()
	if e != nil {
		return e
	}
	defer clear(seed)
	m := cardManifest{
		V: 2, Name: cardfileCap(filepath.Base(filepath.Clean(folder)), 64), CardID: cardIDText(badgeDevicePublic(seed)),
		Seq: time.Now().Unix(), Created: time.Now().UTC().Format(time.RFC3339), Qt: cardfileQtVersion(), Entry: "Card.qml",
	}
	zipb, e := cardfileFolderZip(folder, m)
	if e != nil {
		return e
	}
	sealed, qr, e := cardfileSeal(zipb, seed)
	if e != nil {
		return e
	}
	r := cardfileInspect(sealed, qr)
	reply := map[string]any{"ok": r.OK, "path": "", "qr": "", "checks": r.Checks}
	if !r.OK {
		cardfilePrint(out, reply)
		return errors.New("the card did not pass its checks and was not written")
	}
	if e = atomicWrite(outPath, sealed, 0644); e != nil {
		return e
	}
	reply["path"], reply["qr"] = outPath, qr
	return cardfilePrint(out, reply)
}
