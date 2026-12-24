package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type cardfileReport struct {
	OK       bool          `json:"ok"`
	Manifest *cardManifest `json:"manifest"`
	Checks   []cardCheck   `json:"checks"`
	SHA256   string        `json:"sha256,omitempty"`
	Program  bool          `json:"program"`        // code of the maker's own
	Design   bool          `json:"design"`         // the design travels with the card
	By       string        `json:"by,omitempty"`   // the maker's name, as they wrote it
	From     string        `json:"from,omitempty"` // who passed it on, when that is someone else
	Older    bool          `json:"-"`
	zip      []byte
	author   []byte
}

var (
	// Both are replaced in tests.
	cardfileQtVersion = func() string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, "qmake6", "-query", "QT_VERSION").Output()
		if v := strings.TrimSpace(string(out)); e == nil && v != "" {
			return v
		}
		return "unknown"
	}
	cardfileTeamList = func() (teamVerifiedList, error) { return teamList(false) }
)

func (r *cardfileReport) add(id, title, state, detail string) {
	r.Checks = append(r.Checks, cardCheck{id, title, state, detail})
}

func cardfileMinor(v string) string {
	p := strings.SplitN(v, ".", 3)
	if len(p) < 2 {
		return v
	}
	return p[0] + "." + p[1]
}

func cardfileSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// cardfileInspect runs every check on a sealed file and its QR text. It writes nothing to disk.
func cardfileInspect(sealed []byte, qrText string) cardfileReport {
	var r cardfileReport
	rows, zipb, pub := cardfileOpenStages(sealed, qrText)
	r.Checks = rows
	if zipb != nil {
		r.zip, r.author = zipb, pub
		cardfileZipRows(&r, zipb, pub)
	}
	r.OK = true
	for _, c := range r.Checks {
		if c.State == "fail" {
			r.OK = false
		}
	}
	if !r.OK {
		r.zip, r.author = nil, nil
	}
	return r
}

func cardfileZipRows(r *cardfileReport, zipb, pub []byte) {
	s := cardfileScanZip(zipb)
	rule := func(id, title, ok string) {
		if d := s.bad[id]; len(d) > 0 {
			r.add(id, title, "fail", strings.Join(d, " "))
		} else {
			r.add(id, title, "pass", ok)
		}
	}
	rule("zip", "Archive", "The archive reads cleanly.")
	rule("limits", "Size limits", "Within the size limits.")
	rule("paths", "File paths", "Every path stays inside the card.")
	rule("duplicates", "Names", "No two names collide.")
	rule("native", "Native code", "No native code or plugins.")
	rule("types", "File types", "Only picture, sound, video, font, shader, data and QML files.")
	rule("manifest", "Manifest", "The manifest reads strictly.")
	if s.hasMan {
		rule("entry", "Entry file", "The entry file is in the card.")
		if s.manifest.Music != "" {
			rule("music", "Music track", "The music track is in the card. The host plays it; the box has no sound.")
		}
	}
	if len(s.bad["zip"])+len(s.bad["limits"]) > 0 {
		return
	}
	if s.hasMan {
		m := s.manifest
		r.Manifest = &m
		// The id is derived from the key, so nobody can sign a card that claims someone else's.
		if m.CardID != cardIDText(pub) {
			r.add("card-id", "Card id", "fail", "The card id does not belong to the key that signed this card.")
		} else {
			r.add("card-id", "Card id", "pass", "The card id belongs to the key that signed this card.")
		}
	}
	local := cardfileQtVersion()
	if len(s.imports) > 0 {
		r.add("imports", "QML imports", "warn", "Not in the drawing set: "+strings.Join(s.imports, ", ")+". These imports will not load in the locked box.")
	} else {
		r.add("imports", "QML imports", "pass", "Only drawing imports.")
	}
	if len(s.words) > 0 {
		r.add("words", "Risky words found", "warn", "These words were found in the card's code: "+strings.Join(s.words, ", ")+". They are common in code that reaches outside the card.")
	} else {
		r.add("words", "Risky words", "pass", "No known risky words found. This is a word scan, not a guarantee.")
	}
	if s.unscanned > 0 {
		r.add("scan", "Code scan", "warn", fmt.Sprintf("%d code files are larger than %d MiB. Only the start of each was scanned for imports and risky words.", s.unscanned, cardfileTextScanMax>>20))
	}
	switch {
	case !s.qsb:
		r.add("shader", "Shaders", "pass", "The card holds no compiled shaders.")
	case s.hasMan && local != "unknown" && cardfileMinor(s.manifest.Qt) != cardfileMinor(local):
		r.add("shader", "Shaders", "warn", fmt.Sprintf("Shaders were built with Qt %s and this machine has Qt %s. They may not load.", s.manifest.Qt, local))
	default:
		r.add("shader", "Shaders", "pass", "Shaders were built for this Qt version.")
	}
	g := hex.EncodeToString(pub[:16])
	r.add("author-key", "Author key", "pass", strings.Join([]string{g[0:4], g[4:8], g[8:12], g[12:16], g[16:20], g[20:24], g[24:28], g[28:32]}, " "))
	r.add("files", "Contents", "pass", fmt.Sprintf("%d files, %s unpacked", s.files, cardfileSize(s.size)))
	if s.hasMan {
		cardfileDesignRows(r, zipb)
		r.add("qt", "Qt version", "pass", fmt.Sprintf("Built with Qt %s. This machine has Qt %s.", s.manifest.Qt, local))
	}
	cardfileBadgeRow(r, zipb, pub)
	if s.hasMan {
		cardfileAuthorRows(r, s.manifest, pub)
	}
}

// cardfileBadgeRow reads the optional badge.txt. Only a verified, unrevoked code for the author's own key counts.
func cardfileBadgeRow(r *cardfileReport, zipb, pub []byte) {
	raw := cardfileZipFile(zipb, "badge.txt", 600)
	if raw == nil {
		return
	}
	info, e := badgeParse(string(raw))
	switch {
	case e != nil:
		r.add("badge", "Badge code is not valid", "warn", "The card holds a badge code that does not verify. No badge is shown.")
		return
	case !bytes.Equal(info.device, pub):
		r.add("badge", "Badge is for another key", "warn", "The badge in this card was issued to a different key than the author's. No badge is shown.")
		return
	}
	list, e := cardfileTeamList()
	if e != nil {
		r.add("badge", "Badge not checked", "warn", "The badge code verifies, but the team list could not be reached to see whether it was revoked.")
		return
	}
	for _, rv := range list.Revoked {
		if rv.Target == info.ID {
			r.add("badge", "Badge revoked", "warn", "The author's badge was revoked by the Ryoku team.")
			return
		}
	}
	r.add("badge", "Ryoku team member", "pass", fmt.Sprintf("%s, %s. The badge verifies for the author's key and is not revoked.", info.Login, info.Role))
}

type cardfileAuthor struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Accepted string `json:"accepted"`
}

func cardfileCardsDir() (string, error) {
	base, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		base = x
	} else {
		base = filepath.Join(base, ".local", "share")
	}
	return filepath.Join(base, "ryoku", "cards"), nil
}

func cardfileAuthorsPath() string {
	dir, e := cardfileCardsDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "authors.json")
}

func cardfileLoadAuthors() (map[string]cardfileAuthor, error) {
	out := map[string]cardfileAuthor{}
	p := cardfileAuthorsPath()
	if p == "" {
		return out, errors.New("no data directory")
	}
	raw, e := readBoundedFile(p, 4<<20)
	if os.IsNotExist(e) {
		return out, nil
	}
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}

func cardfileAuthorRows(r *cardfileReport, m cardManifest, pub []byte) {
	known, e := cardfileLoadAuthors()
	if e != nil {
		r.add("author-store", "Known authors", "warn", "The list of authors you added before could not be read, so this author is treated as new.")
		known = map[string]cardfileAuthor{}
	}
	key := base64.RawURLEncoding.EncodeToString(pub)
	prev, ok := known[m.CardID]
	switch {
	case !ok:
		r.add("author-first", "First card from this author", "pass", "You have not added a card with this card id before.")
	case prev.Key != key:
		// Two keys can only share an id if someone ground one out to match.
		r.add("author-changed", "Different author than the card you have", "fail", fmt.Sprintf("The card you added before as %q has this card id and another key. This one is a forgery.", prev.Name))
	default:
		r.add("author-same", "Known author", "pass", fmt.Sprintf("Same author as %q, added earlier.", prev.Name))
		dir, _ := cardfileCardsDir()
		have, _, found := cardfileStoredMeta(dir, cardfileStoreID(m.CardID, m.Name))
		switch {
		case found && m.Seq < have.Seq:
			r.Older = true
			r.add("seq-older", "Older than the one you have", "warn", "You already added a newer version of this card.")
		case found:
			r.add("replaces", "Replaces a card you have", "pass", fmt.Sprintf("You already have %q from this author. This one takes its place.", have.Name))
		}
	}
}

// cardfileRecordAuthor pins the author of an accepted card. Only accept calls it.
func cardfileRecordAuthor(r cardfileReport) error {
	if !r.OK || r.Manifest == nil {
		return errors.New("card did not pass")
	}
	known, e := cardfileLoadAuthors()
	if e != nil {
		known = map[string]cardfileAuthor{}
	}
	known[r.Manifest.CardID] = cardfileAuthor{
		Key: base64.RawURLEncoding.EncodeToString(r.author), Name: r.Manifest.Name,
		Accepted: time.Now().UTC().Format(time.RFC3339),
	}
	raw, e := json.MarshalIndent(known, "", "  ")
	if e != nil {
		return e
	}
	p := cardfileAuthorsPath()
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	return atomicWrite(p, raw, 0600)
}
