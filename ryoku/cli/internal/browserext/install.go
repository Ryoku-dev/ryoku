package browserext

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"syscall"
)

// BrowserStatus reports the palette extension's state in one browser.
type BrowserStatus struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Family is "firefox" or "chromium": which developer-mode steps apply.
	Family string `json:"family"`
	// Installed is true when the extension is set up for this browser.
	Installed bool `json:"installed"`
	Connected bool `json:"connected"`
	// Auto is true when Ryoku can add the extension to this browser itself.
	Auto bool `json:"auto"`
	// Manual is the path to add it by hand in developer mode.
	Manual string `json:"manual"`
	// State is connected, installed (set up, waiting for the browser),
	// available (Install adds it) or manual (by hand only).
	State string `json:"state"`
	// Reason says, in a sentence, why the browser is in this state.
	Reason string `json:"reason,omitempty"`
	// Next is the one thing the person does next ("" when connected).
	Next string `json:"next,omitempty"`
}

// Status is the whole report.
type Status struct {
	Browsers []BrowserStatus `json:"browsers"`
	Package  struct {
		CRX     bool   `json:"crx"`
		XPI     bool   `json:"xpi"`
		Version string `json:"version,omitempty"`
	} `json:"package"`
}

// Status reports every browser present here.
func (e Env) Status() Status {
	var s Status
	s.Package.CRX = exists(e.CRX())
	s.Package.XPI = exists(e.XPI())
	if v, err := CRXVersion(e.CRX()); err == nil {
		s.Package.Version = v
	}
	s.Browsers = []BrowserStatus{}
	for _, b := range Browsers {
		if e.Present(b) {
			s.Browsers = append(s.Browsers, e.BrowserStatus(b))
		}
	}
	return s
}

// BrowserStatus reports one browser.
func (e Env) BrowserStatus(b Browser) BrowserStatus {
	plan := e.Plan(b)
	family := "chromium"
	if b.Gecko {
		family = "firefox"
	}
	st := BrowserStatus{
		ID: b.ID, Name: b.Name, Family: family,
		Installed: e.installedFor(b, plan), Connected: e.Connected(b),
		Auto: plan.Method != MethodNone, Manual: e.Manual(b),
	}
	st.State, st.Reason, st.Next = e.describe(b, plan, st.Installed, st.Connected)
	return st
}

// Auto reports whether the extension can be added to b without the person,
// and why not.
func (e Env) Auto(b Browser) (bool, string) {
	p := e.Plan(b)
	return p.Method != MethodNone, p.Reason
}

// Installed reports whether b is set up to load the extension: everything
// its method writes is in place and current.
func (e Env) Installed(b Browser) bool {
	return e.installedFor(b, e.Plan(b))
}

func (e Env) installedFor(b Browser, p Plan) bool {
	if p.Method == MethodNone {
		return false
	}
	ts, err := e.targets(b, p)
	if err != nil || len(ts) == 0 {
		return false
	}
	for _, t := range ts {
		if !e.current(t) {
			return false
		}
	}
	return true
}

// target is one file a method writes.
type target struct {
	Kind     string // external, policy, appscope, xpi
	Path     string // the file, as written
	URL      string // policy: what it installs
	Pref     bool   // policy: the signature check goes off
	Personal bool   // the person writes it; otherwise root does
	// Theme marks Zen's signed entry, which the theme feature owns: added
	// when missing, never recorded, never removed here.
	Theme bool
}

func (e Env) targets(b Browser, p Plan) ([]target, error) {
	var out []target
	switch p.Method {
	case MethodExternal:
		if u := e.userExternalPath(b); u != "" {
			out = append(out, target{Kind: "external", Path: u, Personal: true})
		}
		if s := e.systemExternalPath(b); s != "" {
			out = append(out, target{Kind: "external", Path: s})
		}
	case MethodPolicy:
		for _, path := range e.PolicyTargets(b) {
			out = append(out, target{Kind: "policy", Path: path, URL: e.xpiURL(), Personal: e.personal(path), Theme: b.ThemePolicy})
		}
	case MethodUnsigned:
		xpi, err := e.UnsignedXPI(b)
		if err != nil {
			return nil, err
		}
		file := e.xpiFile(xpi)
		out = append(out, target{Kind: "xpi", Path: file, Personal: file == xpi})
		for _, path := range e.PolicyTargets(b) {
			out = append(out, target{Kind: "policy", Path: path, URL: "file://" + xpi, Pref: true, Personal: e.personal(path)})
		}
	case MethodAppScope:
		for _, root := range p.Roots {
			path := appScopePath(root)
			out = append(out, target{Kind: "appscope", Path: path, Personal: e.personal(path)})
		}
	}
	return out, nil
}

func (e Env) current(t target) bool {
	switch t.Kind {
	case "external":
		return e.externalCurrent(t.Path)
	case "policy":
		return policyEntryURL(t.Path) == t.URL && (!t.Pref || policySignaturesOff(t.Path))
	case "appscope":
		return e.appScopeCurrent(t.Path)
	case "xpi":
		return e.xpiCurrent(t.Path)
	}
	return false
}

// apply writes t and notes in rec what it added.
func (e Env) apply(b Browser, t target, rec *record) error {
	switch t.Kind {
	case "external":
		body, err := e.externalBody()
		if err != nil {
			return err
		}
		if err := writeJSON(t.Path, body, 0o644); err != nil {
			return err
		}
		if !t.Personal {
			rec.add(recordEntry{Browser: b.ID, Kind: "external", Path: t.Path, Created: true})
		}
	case "policy":
		created, had, prefAdded, err := addPolicy(t.Path, t.URL, t.Pref)
		if err != nil {
			return err
		}
		// Only what this added is recorded, so removal never takes out an
		// admin's entry or a preference the person set.
		if (!had || prefAdded) && !t.Theme {
			rec.add(recordEntry{Browser: b.ID, Kind: "policy", Path: t.Path, Created: created, Pref: prefAdded})
		}
	case "appscope":
		dir := filepath.Dir(t.Path)
		if !exists(dir) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			rec.add(recordEntry{Browser: b.ID, Kind: "dir", Path: dir, Created: true})
		}
		if err := writeFile(t.Path, []byte(e.unsignedSourceURL()+"\n"), 0o644); err != nil {
			return err
		}
		rec.add(recordEntry{Browser: b.ID, Kind: "appscope", Path: t.Path, Created: true})
	case "xpi":
		if _, err := e.ensureXPI(t.Path); err != nil {
			return err
		}
		pruneXPIs(t.Path)
		rec.add(recordEntry{Browser: b.ID, Kind: "xpi", Path: t.Path, Created: true})
	}
	return nil
}

func (e Env) userExternalPath(b Browser) string {
	if b.UserExternal == "" || e.ConfigHome == "" {
		return ""
	}
	return filepath.Join(e.ConfigHome, b.UserExternal, ChromiumID+".json")
}

func (e Env) systemExternalPath(b Browser) string {
	if b.SystemExternal == "" {
		return ""
	}
	return filepath.Join(e.Sys(b.SystemExternal), ChromiumID+".json")
}

// externalBody is Chromium's external-extension file: the packaged CRX and
// its version, which Chromium compares to decide on an update.
func (e Env) externalBody() (map[string]any, error) {
	v, err := CRXVersion(e.CRX())
	if err != nil {
		return nil, err
	}
	return map[string]any{"external_crx": e.crxURL(), "external_version": v}, nil
}

func (e Env) externalCurrent(path string) bool {
	want, err := e.externalBody()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var got map[string]any
	return json.Unmarshal(b, &got) == nil && got["external_crx"] == want["external_crx"] && got["external_version"] == want["external_version"]
}

// NeedsSystem reports whether adding the extension to b takes root.
func (e Env) NeedsSystem(b Browser) bool {
	ts, _ := e.targets(b, e.Plan(b))
	for _, t := range ts {
		if !t.Personal {
			return true
		}
	}
	return false
}

// InstallUser does the person's part for b: the native host, and every file
// of b's method that is the person's (Chromium's external-extension file, a
// browser unpacked into their home). It reports whether a system part is
// still to do.
func (e Env) InstallUser(b Browser) (system bool, err error) {
	if _, err := e.EnsureHost(b); err != nil {
		return false, fmt.Errorf("native host for %s: %w", b.Name, err)
	}
	p := e.Plan(b)
	if p.Method == MethodNone {
		return false, errors.New(p.Reason)
	}
	ts, err := e.targets(b, p)
	if err != nil {
		return false, err
	}
	rec, err := readRecord(e.userRecord())
	if err != nil {
		return false, err
	}
	for _, t := range ts {
		if e.current(t) {
			continue
		}
		if !t.Personal {
			system = true
			continue
		}
		if err := e.apply(b, t, &rec); err != nil {
			return false, fmt.Errorf("add the extension to %s at %s: %w", b.Name, t.Path, err)
		}
	}
	return system, writeRecord(e.userRecord(), rec)
}

// RemoveUser takes back the person's part for b. The native host stays: the
// palette feature uses it too.
func (e Env) RemoveUser(b Browser) error {
	if p := e.userExternalPath(b); p != "" {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove the extension from %s: %w", b.Name, err)
		}
	}
	return revert(e.userRecord(), b.ID)
}

// recordEntry is one thing Ryoku added.
type recordEntry struct {
	Browser string `json:"browser"`
	Kind    string `json:"kind"` // policy, external, appscope, xpi, dir
	Path    string `json:"path"`
	Created bool   `json:"created,omitempty"`
	// Pref marks a policy entry that also turned the signature check off.
	Pref bool `json:"pref,omitempty"`
}

type record struct {
	Entries []recordEntry `json:"entries"`
}

// userRecord notes what the person's part added outside Chromium's own
// external-extension file.
func (e Env) userRecord() string {
	return filepath.Join(e.DataHome, "ryoku", "browser.json")
}

func readRecord(path string) (record, error) {
	var r record
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	return parseRecord(b)
}

func parseRecord(body []byte) (record, error) {
	var r record
	if err := json.Unmarshal(body, &r); err != nil {
		return record{}, fmt.Errorf("read the browser record: %w", err)
	}
	return r, nil
}

// RecordSystemPolicy returns the system record with a policy entry for browser
// noted, for a writer that is not root (the doctor's migrated Zen policy). It
// reports whether the entry was new, so a repeat run writes nothing.
func RecordSystemPolicy(body []byte, browser, path string) ([]byte, bool, error) {
	r := record{}
	if len(bytes.TrimSpace(body)) > 0 {
		var err error
		if r, err = parseRecord(body); err != nil {
			return nil, false, err
		}
	}
	before, err := json.Marshal(r)
	if err != nil {
		return nil, false, err
	}
	r.add(recordEntry{Browser: browser, Kind: "policy", Path: path})
	next, err := json.Marshal(r)
	if err != nil {
		return nil, false, err
	}
	return next, !bytes.Equal(before, next), nil
}

func writeRecord(path string, r record) error {
	if len(r.Entries) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	sort.Slice(r.Entries, func(i, j int) bool {
		if r.Entries[i].Browser != r.Entries[j].Browser {
			return r.Entries[i].Browser < r.Entries[j].Browser
		}
		return r.Entries[i].Path < r.Entries[j].Path
	})
	return writeJSON(path, r, 0o644)
}

func (r *record) add(ent recordEntry) {
	for i, x := range r.Entries {
		if x.Browser == ent.Browser && x.Path == ent.Path && x.Kind == ent.Kind {
			r.Entries[i].Pref = x.Pref || ent.Pref
			return
		}
	}
	r.Entries = append(r.Entries, ent)
}

// revert takes back what the record at path holds for browser, files before
// the directories Ryoku made for them, and keeps what it could not remove.
func revert(path, browser string) error {
	rec, err := readRecord(path)
	if err != nil {
		return err
	}
	var keep, dirs []recordEntry
	var firstErr error
	undo := func(ent recordEntry) {
		var err error
		switch ent.Kind {
		case "policy":
			err = removePolicy(ent.Path, ent.Created, ent.Pref)
		case "external", "appscope", "xpi":
			if err = os.Remove(ent.Path); os.IsNotExist(err) {
				err = nil
			}
		case "dir":
			// Only an empty directory goes; anything else in it is not ours.
			if rerr := os.Remove(ent.Path); rerr != nil && !os.IsNotExist(rerr) && !errors.Is(rerr, syscall.ENOTEMPTY) && !errors.Is(rerr, syscall.EEXIST) {
				err = rerr
			}
		}
		if err != nil {
			keep = append(keep, ent)
			if firstErr == nil {
				firstErr = fmt.Errorf("remove %s: %w", ent.Path, err)
			}
		}
	}
	for _, ent := range rec.Entries {
		switch {
		case ent.Browser != browser:
			keep = append(keep, ent)
		case ent.Kind == "dir":
			dirs = append(dirs, ent)
		default:
			undo(ent)
		}
	}
	for _, ent := range dirs {
		undo(ent)
	}
	rec.Entries = keep
	if err := writeRecord(path, rec); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// InstallSystem does the root part for b: every file of b's method that is
// root's (a Firefox-family policy, a pointer in a system install's add-on
// folder, the xpi Ryoku packs for it, Google Chrome's external-extension
// file). Everything it adds is recorded, and kept recorded when it runs
// again. It never writes a file the person owns.
func (e Env) InstallSystem(b Browser) error {
	p := e.Plan(b)
	if p.Method == MethodNone {
		return errors.New(p.Reason)
	}
	ts, err := e.targets(b, p)
	if err != nil {
		return err
	}
	rec, err := readRecord(e.Sys(e.Record))
	if err != nil {
		return err
	}
	for _, t := range ts {
		if t.Personal {
			continue
		}
		if e.current(t) {
			// Keep it recorded when this added it earlier; an entry found in
			// place (an admin's) stays unrecorded.
			continue
		}
		// A policy is noted before it lands: a kill between the rename and the
		// record would otherwise leave a file removal never takes back. revert()
		// ignores an entry whose file is missing, so a note for a write that
		// never happened costs nothing.
		if t.Kind == "policy" && !t.Theme {
			rec.add(recordEntry{Browser: b.ID, Kind: "policy", Path: t.Path,
				Created: !exists(t.Path), Pref: t.Pref && !policySignaturesOff(t.Path)})
			if err := writeRecord(e.Sys(e.Record), rec); err != nil {
				return err
			}
		}
		if err := e.apply(b, t, &rec); err != nil {
			return fmt.Errorf("add the %s extension at %s: %w", b.Name, t.Path, err)
		}
	}
	return writeRecord(e.Sys(e.Record), rec)
}

// RemoveSystem takes back what InstallSystem recorded for b, and only that.
func (e Env) RemoveSystem(b Browser) error {
	return revert(e.Sys(e.Record), b.ID)
}

// RecordedBrowsers lists the browsers the system part holds entries for.
func (e Env) RecordedBrowsers() []string {
	return recordedBrowsers(e.Sys(e.Record))
}

// UserRecordedBrowsers lists the browsers the person's part holds entries for.
func (e Env) UserRecordedBrowsers() []string {
	return recordedBrowsers(e.userRecord())
}

func recordedBrowsers(path string) []string {
	rec, err := readRecord(path)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, ent := range rec.Entries {
		if !seen[ent.Browser] {
			seen[ent.Browser] = true
			out = append(out, ent.Browser)
		}
	}
	return out
}

// CRXVersion reads the version from the manifest inside a CRX3 file.
func CRXVersion(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return "", err
	}
	if string(head[:4]) != "Cr24" || binary.LittleEndian.Uint32(head[4:8]) != 3 {
		return "", errors.New("not a CRX3 file")
	}
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	start := int64(12) + int64(binary.LittleEndian.Uint32(head[8:12]))
	if start > fi.Size() || fi.Size()-start > 64<<20 {
		return "", errors.New("bad CRX header")
	}
	body := make([]byte, fi.Size()-start)
	if _, err := f.ReadAt(body, start); err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return "", err
	}
	for _, zf := range zr.File {
		if zf.Name != "manifest.json" {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		var m struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&m); err != nil {
			return "", err
		}
		if m.Version == "" {
			return "", errors.New("CRX manifest has no version")
		}
		return m.Version, nil
	}
	return "", errors.New("CRX has no manifest.json")
}
