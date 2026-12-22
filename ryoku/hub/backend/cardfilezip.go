package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Absolute caps only: they protect the receiver's machine, not anyone's taste.
var (
	cardfileMaxEntries       = 2000
	cardfileMaxUnpacked      = int64(512 << 20)
	cardfileAllowedExt       = map[string]bool{}
	cardfileManifestMax      = 16 << 10
	cardfileTextScanMax      = int64(4 << 20)
	cardfileQmldirMax        = int64(64 << 10)
	cardfileNativeName       = regexp.MustCompile(`\.(so|dll|node|dylib)(\.|$)`)
	cardfileImportLine       = regexp.MustCompile(`(?m)(?:^|;)\s*import\s+([A-Za-z_][A-Za-z0-9_.]*)`)
	cardfileDrawingImports   = map[string]bool{"QtQuick": true, "QtQuick.Shapes": true, "QtQuick.Effects": true, "QtQuick.Particles": true, "QtQuick3D": true, "QtMultimedia": true, "Qt5Compat.GraphicalEffects": true}
	cardfileRiskyWords       = []string{"XMLHttpRequest", "WebSocket", "Qt.openUrlExternally", "Process", "FileView", "Qt.createQmlObject", "http:", "https:", "file:"}
	cardfileRiskyPatterns    []*regexp.Regexp
	cardfileManifestRequired = []string{"v", "name", "cardId", "seq", "created", "qt", "entry"}
	cardfileMusicExt         = map[string]bool{".ogg": true, ".opus": true, ".mp3": true, ".flac": true, ".wav": true}
)

func init() {
	for _, e := range strings.Fields("qml js mjs qsb png jpg jpeg webp gif svg ogg opus mp3 flac wav mp4 webm ttf otf json txt") {
		cardfileAllowedExt["."+e] = true
	}
	for _, w := range cardfileRiskyWords {
		q := regexp.QuoteMeta(w)
		if strings.HasSuffix(w, ":") {
			cardfileRiskyPatterns = append(cardfileRiskyPatterns, regexp.MustCompile(`(?:^|[^A-Za-z0-9_])`+q))
		} else {
			cardfileRiskyPatterns = append(cardfileRiskyPatterns, regexp.MustCompile(`\b`+q+`\b`))
		}
	}
}

// cardManifest is for display only. Every string is plain text with control and bidi characters removed.
type cardManifest struct {
	V       int    `json:"v"`
	Name    string `json:"name"`
	CardID  string `json:"cardId"`
	Seq     int64  `json:"seq"`
	Created string `json:"created"`
	Qt      string `json:"qt"`
	Entry   string `json:"entry"`
	Music   string `json:"music,omitempty"` // an audio file in the card; the host plays it, the box has no sound
}

var cardfileCardIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

func cardfileCap(s string, n int) string {
	s = strings.TrimSpace(cleanCardText(s))
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

// cardfileParseManifest reads the manifest strictly: one object, no duplicate or unknown keys, 16 KiB at most.
func cardfileParseManifest(raw []byte) (cardManifest, error) {
	var m cardManifest
	if len(raw) > cardfileManifestMax {
		return m, errors.New("manifest.json is larger than 16 KiB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, e := dec.Token(); e != nil || tok != json.Delim('{') {
		return m, errors.New("manifest.json is not an object")
	}
	fields := map[string]json.RawMessage{}
	for dec.More() {
		kt, e := dec.Token()
		key, ok := kt.(string)
		if e != nil || !ok {
			return m, errors.New("manifest.json is damaged")
		}
		if _, dup := fields[key]; dup {
			return m, fmt.Errorf("manifest.json repeats the key %q", cardfileCap(key, 40))
		}
		var v json.RawMessage
		if e = dec.Decode(&v); e != nil {
			return m, errors.New("manifest.json is damaged")
		}
		fields[key] = v
	}
	if _, e := dec.Token(); e != nil {
		return m, errors.New("manifest.json is damaged")
	}
	if _, e := dec.Token(); e != io.EOF {
		return m, errors.New("manifest.json has data after the object")
	}
	for _, k := range cardfileManifestRequired {
		if _, ok := fields[k]; !ok {
			return m, fmt.Errorf("manifest.json lacks %q", k)
		}
	}
	music, hasMusic := fields["music"]
	if len(fields) != len(cardfileManifestRequired)+btoi(hasMusic) {
		return m, errors.New("manifest.json has a field this Ryoku does not know")
	}
	var name, id, created, qt, entry string
	for k, dst := range map[string]any{"v": &m.V, "name": &name, "cardId": &id, "seq": &m.Seq, "created": &created, "qt": &qt, "entry": &entry} {
		if e := json.Unmarshal(fields[k], dst); e != nil {
			return m, fmt.Errorf("manifest.json has a wrong value for %q", k)
		}
	}
	if m.V != 2 || m.Seq < 0 || !cardfileCardIDPattern.MatchString(id) {
		return m, errors.New("manifest.json has an unsupported version, sequence or card id")
	}
	if e := cardfileValidName(entry); e != nil || path.Ext(strings.ToLower(entry)) != ".qml" {
		return m, errors.New("manifest.json names an entry that is not a QML file inside the card")
	}
	if hasMusic {
		if e := json.Unmarshal(music, &m.Music); e != nil || cardfileValidName(m.Music) != nil || !cardfileMusicExt[path.Ext(strings.ToLower(m.Music))] {
			return m, errors.New("manifest.json names a music track that is not an audio file inside the card")
		}
	}
	m.Name, m.CardID, m.Created, m.Qt, m.Entry = cardfileCap(name, 64), id, cardfileCap(created, 40), cardfileCap(qt, 32), entry
	return m, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// cardfileValidName rejects anything but a plain relative path of clean elements.
func cardfileValidName(name string) error {
	if name == "" || len(name) > 240 || !utf8.ValidString(name) {
		return errors.New("empty, long or not UTF-8")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '\\' || r == ':' || cleanCardText(string(r)) == "" {
			return errors.New("holds a control, backslash or colon character")
		}
	}
	if strings.HasPrefix(name, "/") {
		return errors.New("absolute path")
	}
	for _, el := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if el == "" || el == "." || el == ".." {
			return errors.New("path leaves the card folder")
		}
	}
	return nil
}

type cardfileScan struct {
	bad       map[string][]string
	manifest  cardManifest
	hasMan    bool
	imports   []string
	words     []string
	qsb       bool
	unscanned int
	files     int
	size      int64
}

func (s *cardfileScan) fail(id, detail string) {
	if len(s.bad[id]) < 3 {
		s.bad[id] = append(s.bad[id], detail)
	}
}

type cardfileCapture struct {
	buf bytes.Buffer
	max int64
}

func (c *cardfileCapture) Write(p []byte) (int, error) {
	if room := c.max - int64(c.buf.Len()); room > 0 {
		c.buf.Write(p[:min(int64(len(p)), room)])
	}
	return len(p), nil
}

// cardfileScanZip inflates every entry, counting the bytes it really gets, and applies the hard rules.
func cardfileScanZip(zipb []byte) *cardfileScan {
	s := &cardfileScan{bad: map[string][]string{}}
	zr, e := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if e != nil && !errors.Is(e, zip.ErrInsecurePath) {
		s.fail("zip", "The card's archive cannot be read.")
		return s
	}
	if len(zr.File) > cardfileMaxEntries {
		s.fail("limits", fmt.Sprintf("The card holds %d entries, more than the limit of %d.", len(zr.File), cardfileMaxEntries))
		return s
	}
	remaining := cardfileMaxUnpacked
	seen := map[string]string{}
	var qml, words strings.Builder
	var manifestRaw []byte
	haveManifest := false
	names := []string{}
	for _, f := range zr.File {
		name := f.Name
		if e := cardfileValidName(name); e != nil {
			s.fail("paths", fmt.Sprintf("%q: %s", cardfileCap(name, 60), e))
			continue
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (!mode.IsRegular() && !mode.IsDir()) {
			s.fail("paths", fmt.Sprintf("%q is a link or special file.", cardfileCap(name, 60)))
			continue
		}
		key := cardfileFold(strings.TrimSuffix(name, "/"))
		if prev, dup := seen[key]; dup {
			s.fail("duplicates", fmt.Sprintf("%q and %q are the same name.", cardfileCap(prev, 60), cardfileCap(name, 60)))
			continue
		}
		seen[key] = name
		if mode.IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		base := strings.ToLower(path.Base(name))
		ext := path.Ext(base)
		isQmldir := base == "qmldir"
		if cardfileNativeName.MatchString(base) {
			s.fail("native", fmt.Sprintf("%q is native code.", cardfileCap(name, 60)))
			continue
		}
		if !isQmldir && !cardfileAllowedExt[ext] {
			s.fail("types", fmt.Sprintf("%q is not a file type a card may hold.", cardfileCap(name, 60)))
			continue
		}
		rc, e := f.Open()
		if e != nil {
			s.fail("zip", fmt.Sprintf("%q cannot be read.", cardfileCap(name, 60)))
			continue
		}
		textual := isQmldir || ext == ".qml" || ext == ".js" || ext == ".mjs"
		sink := &cardfileCapture{max: 0}
		switch {
		case name == "manifest.json":
			sink.max = int64(cardfileManifestMax) + 1
		case isQmldir:
			sink.max = cardfileQmldirMax + 1
		case textual:
			sink.max = cardfileTextScanMax
		}
		n, e := io.Copy(sink, io.LimitReader(rc, remaining+1))
		rc.Close()
		if n > remaining {
			s.fail("limits", fmt.Sprintf("The card unpacks to more than %d MiB.", cardfileMaxUnpacked>>20))
			return s
		}
		if e != nil || uint64(n) != f.UncompressedSize64 {
			s.fail("zip", fmt.Sprintf("%q is damaged or its header lies about its size.", cardfileCap(name, 60)))
			continue
		}
		remaining -= n
		s.files++
		s.size += n
		names = append(names, name)
		text := sink.buf.String()
		switch {
		case name == "manifest.json":
			manifestRaw, haveManifest = sink.buf.Bytes(), true
		case isQmldir:
			// A real qmldir is a few lines. A big one may hide a plugin line past the scan.
			if n > cardfileQmldirMax {
				s.fail("native", fmt.Sprintf("%q is too large for a qmldir.", cardfileCap(name, 60)))
			}
			for _, line := range strings.Split(text, "\n") {
				if slices.Contains(strings.Fields(line), "plugin") {
					s.fail("native", fmt.Sprintf("%q loads a native plugin.", cardfileCap(name, 60)))
				}
			}
		case textual:
			if n > cardfileTextScanMax {
				s.unscanned++
			}
			words.WriteString(text + "\n")
			if ext == ".qml" {
				qml.WriteString(text + "\n")
			}
		case ext == ".qsb":
			s.qsb = true
		}
	}
	fileKeys := map[string]bool{}
	for _, name := range names {
		fileKeys[cardfileFold(name)] = true
	}
	for _, name := range names {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if fileKeys[cardfileFold(dir)] {
				s.fail("duplicates", fmt.Sprintf("%q is both a file and a folder.", cardfileCap(dir, 60)))
			}
		}
	}
	if !haveManifest {
		s.fail("manifest", "The card has no manifest.json.")
	} else if m, e := cardfileParseManifest(manifestRaw); e != nil {
		s.fail("manifest", e.Error())
	} else {
		s.manifest, s.hasMan = m, true
		if !slices.Contains(names, m.Entry) {
			s.fail("entry", fmt.Sprintf("The entry file %q is not in the card.", cardfileCap(m.Entry, 60)))
		}
		if m.Music != "" && !slices.Contains(names, m.Music) {
			s.fail("music", fmt.Sprintf("The music track %q is not in the card.", cardfileCap(m.Music, 60)))
		}
	}
	mods := map[string]bool{}
	for _, m := range cardfileImportLine.FindAllStringSubmatch(qml.String(), -1) {
		if !cardfileDrawingImports[m[1]] {
			mods[m[1]] = true
		}
	}
	for m := range mods {
		s.imports = append(s.imports, m)
	}
	sort.Strings(s.imports)
	for i, re := range cardfileRiskyPatterns {
		if re.MatchString(words.String()) {
			s.words = append(s.words, cardfileRiskyWords[i])
		}
	}
	return s
}

// cardfileFold maps names that look alike to one key: compatibility forms, then lower case.
func cardfileFold(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

// cardfileExtract writes the card into a fresh directory with os.Root, never following a name out of it.
// The caller has already passed the card through cardfileScanZip.
func cardfileExtract(zipb []byte, dest string) error {
	if e := os.Mkdir(dest, 0700); e != nil {
		return e
	}
	root, e := os.OpenRoot(dest)
	if e != nil {
		return e
	}
	defer root.Close()
	zr, e := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if e != nil && !errors.Is(e, zip.ErrInsecurePath) {
		return e
	}
	remaining := cardfileMaxUnpacked
	for _, f := range zr.File {
		if cardfileValidName(f.Name) != nil {
			return fmt.Errorf("refusing name %q", f.Name)
		}
		if f.Mode().IsDir() || strings.HasSuffix(f.Name, "/") {
			if e = root.MkdirAll(strings.TrimSuffix(f.Name, "/"), 0700); e != nil {
				return e
			}
			continue
		}
		if dir := path.Dir(f.Name); dir != "." {
			if e = root.MkdirAll(dir, 0700); e != nil {
				return e
			}
		}
		out, e := root.OpenFile(f.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0444)
		if e != nil {
			return e
		}
		rc, e := f.Open()
		if e != nil {
			out.Close()
			return e
		}
		n, e := io.Copy(out, io.LimitReader(rc, remaining+1))
		rc.Close()
		if ce := out.Close(); e == nil {
			e = ce
		}
		if e != nil {
			return e
		}
		if n > remaining {
			return errors.New("card unpacks past the size limit")
		}
		remaining -= n
	}
	return nil
}

// cardfileZipFile returns a root file of the card up to limit bytes, or nil.
func cardfileZipFile(zipb []byte, name string, limit int64) []byte {
	zr, _ := zip.NewReader(bytes.NewReader(zipb), int64(len(zipb)))
	if zr == nil {
		return nil
	}
	for _, f := range zr.File {
		if f.Name != name || !f.Mode().IsRegular() {
			continue
		}
		rc, e := f.Open()
		if e != nil {
			return nil
		}
		defer rc.Close()
		raw, e := io.ReadAll(io.LimitReader(rc, limit+1))
		if e != nil || int64(len(raw)) > limit {
			return nil
		}
		return raw
	}
	return nil
}
