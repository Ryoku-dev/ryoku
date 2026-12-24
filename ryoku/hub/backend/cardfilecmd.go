package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const cardfileUsage = "usage: ryoku-hub cardfile make <folder> <out.ryocard> | check <file> | accept --hash <sha256> [--allow-older] <file> | qr <out.png> | qr-read <picture> | render <cardId> | play <cardId>  (QR text on stdin for check, accept and qr)"

// cardfileCommand runs ryoku-hub cardfile. The QR text always comes from stdin, never from argv.
func cardfileCommand(args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(cardfileUsage)
	}
	switch {
	case args[0] == "make" && len(args) == 3:
		return cardfileMake(args[1], args[2], out)
	case args[0] == "check" && len(args) == 2:
		return cardfileRead(stdin, func(qr string) error { return cardfileCheck(args[1], qr, out) })
	case (args[0] == "render" || args[0] == "play") && len(args) == 2:
		return cardfileBoxCommand(args[0], args[1], out)
	case args[0] == "qr" && len(args) == 2:
		return cardfileRead(stdin, func(qr string) error {
			if e := cardfileQRDraw(args[1], qr); e != nil {
				return e
			}
			return cardfilePrint(out, map[string]any{"ok": true, "path": args[1]})
		})
	case args[0] == "qr-read" && len(args) == 2:
		text, e := cardfileQRRead(args[1])
		if e != nil {
			return e
		}
		return cardfilePrint(out, map[string]any{"ok": true, "text": text})
	case args[0] == "accept":
		older, hash := false, ""
		var files []string
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--allow-older":
				older = true
			case args[i] == "--hash" && i+1 < len(args):
				i++
				hash = args[i]
			default:
				files = append(files, args[i])
			}
		}
		if len(files) != 1 || hash == "" {
			return errors.New(cardfileUsage)
		}
		return cardfileRead(stdin, func(qr string) error { return cardfileAccept(files[0], qr, hash, older, out) })
	}
	return errors.New(cardfileUsage)
}

func cardfileRead(stdin io.Reader, run func(qr string) error) error {
	qr, e := readBounded(stdin, 1024)
	if e != nil {
		return errors.New("QR text is too long")
	}
	return run(string(qr))
}

func cardfilePrint(out io.Writer, v any) error {
	return json.NewEncoder(out).Encode(v)
}

// cardfileLoad returns the report and the exact bytes it checked, so accept stores what was verified.
func cardfileLoad(path, qr string) (cardfileReport, []byte) {
	sealed, e := readBoundedFile(path, cardfileMaxSealed+1)
	if e != nil && !errors.Is(e, errPictureTooLarge) {
		return cardfileReport{Checks: []cardCheck{{"file", "File", "fail", "The file cannot be read."}}}, nil
	}
	if e != nil {
		return cardfileReport{Checks: []cardCheck{{"limits", "File size", "fail", fmt.Sprintf("The file is larger than the %d MiB limit.", cardfileMaxSealed>>20)}}}, nil
	}
	return cardfileInspect(sealed, qr), sealed
}

func cardfileHash(sealed []byte) string {
	sum := sha256.Sum256(sealed)
	return hex.EncodeToString(sum[:])
}

func cardfileCheck(path, qr string, out io.Writer) error {
	r, sealed := cardfileLoad(path, qr)
	if sealed != nil {
		r.SHA256 = cardfileHash(sealed)
	}
	return cardfilePrint(out, r)
}

// cardfileAccept stores a card only when the file is the one the person saw the report for: hash is
// the sha256 the check printed.
func cardfileAccept(path, qr, hash string, allowOlder bool, out io.Writer) error {
	r, sealed := cardfileLoad(path, qr)
	if sealed == nil || cardfileHash(sealed) != strings.ToLower(strings.TrimSpace(hash)) {
		return errors.New("the file changed since it was checked; check it again before adding")
	}
	reply := map[string]any{"ok": r.OK, "manifest": r.Manifest, "checks": r.Checks}
	if !r.OK {
		cardfilePrint(out, reply)
		return errors.New("the card did not pass its checks and was not added")
	}
	if r.Older && !allowOlder {
		cardfilePrint(out, reply)
		return errors.New("you already have a newer version of this card; add --allow-older to replace it")
	}
	dir, e := cardfileCardsDir()
	if e != nil {
		return e
	}
	id := cardfileStoreID(r.Manifest.CardID, r.Manifest.Name)
	card := filepath.Join(dir, id)
	if e = os.MkdirAll(card, 0700); e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(card, "card.ryocard"), sealed, 0600); e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(card, "card.qr"), []byte(strings.TrimSpace(qr)+"\n"), 0600); e != nil {
		return e
	}
	// the pictures of the version it replaces are not this card's
	for _, name := range []string{"poster.png", "loop.webp", "render.json"} {
		if e = os.Remove(filepath.Join(card, name)); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	if e = studioDiscard(filepath.Join(card, cardDesignDir)); e != nil {
		return e
	}
	// A design that cannot be rebuilt leaves a card that still plays from its baked planes.
	if r.Design {
		if d, e := cardfileDesign(r.zip, r.Manifest); e == nil {
			e = cardfileKeepDesign(card, d)
			if r.Design = e == nil; e != nil {
				reply["designError"] = e.Error()
			}
		}
	}
	reply["design"] = r.Design
	if e = cardfileWriteMeta(card, r); e != nil {
		return e
	}
	if e = cardfileRecordAuthor(r); e != nil {
		return e
	}
	reply["cardId"] = id
	reply["dir"] = card
	// A card that cannot be drawn is still added; the binder shows the flag from render.json.
	err := cardboxRenderCard(id)
	reply["rendered"] = err == nil
	if err != nil {
		reply["renderError"] = err.Error()
	}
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
	if !slices.Contains(names, m.Entry) {
		return nil, fmt.Errorf("the folder has no %s", m.Entry)
	}
	if slices.Contains(names, "manifest.json") {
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

// cardfileMake builds the card from a folder, signs and seals it, and runs the receiver's checks on the result.
func cardfileMake(folder, outPath string, out io.Writer) error {
	return cardfileMakeNamed(folder, filepath.Base(filepath.Clean(folder)), outPath, out)
}

func cardfileMakeNamed(folder, name, outPath string, out io.Writer) error {
	seed, e := badgeDeviceSeed()
	if e != nil {
		return e
	}
	defer clear(seed)
	m := cardManifest{
		V: 2, Name: cardfileCap(name, 64), CardID: cardIDText(badgeDevicePublic(seed)),
		Seq: time.Now().Unix(), Created: time.Now().UTC().Format(time.RFC3339), Qt: cardfileQtVersion(), Entry: "Card.qml",
	}
	for ext := range cardfileMusicExt {
		if st, e := os.Lstat(filepath.Join(folder, "music"+ext)); e == nil && st.Mode().IsRegular() {
			m.Music = "music" + ext
		}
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
	if !r.Design {
		r.By = studioMaker() // code travels without a design to sign, so the file's name and the key's picture say who sent it
	}
	reply := map[string]any{"ok": r.OK, "path": "", "qr": "", "checks": r.Checks, "program": r.Program, "design": r.Design, "by": r.By, "from": r.From}
	if !r.OK {
		reply["error"] = "the card did not pass its checks and was not written"
		cardfilePrint(out, reply)
		return errors.New("the card did not pass its checks and was not written")
	}
	if e = atomicWrite(outPath, sealed, 0644); e != nil {
		return e
	}
	reply["path"], reply["qr"] = outPath, qr
	return cardfilePrint(out, reply)
}
