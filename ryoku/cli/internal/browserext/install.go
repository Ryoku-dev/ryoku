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
)

// BrowserStatus is one browser as `ryoku-host oni-helper status` reports it.
type BrowserStatus struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Family is "firefox" or "chromium": which developer-mode steps apply.
	Family    string `json:"family"`
	Installed bool   `json:"installed"`
	Connected bool   `json:"connected"`
	// Auto is true when Ryoku can add the extension to this browser itself.
	Auto bool `json:"auto"`
	// Manual is the path to add it by hand in developer mode.
	Manual string `json:"manual"`
	// Reason says why Auto is false, in words.
	Reason string `json:"reason,omitempty"`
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
		if !e.Present(b) {
			continue
		}
		auto, reason := e.Auto(b)
		family := "chromium"
		if b.Gecko {
			family = "firefox"
		}
		s.Browsers = append(s.Browsers, BrowserStatus{
			ID: b.ID, Name: b.Name, Family: family,
			Installed: e.Installed(b), Connected: e.Connected(b),
			Auto: auto, Reason: reason, Manual: e.Manual(b),
		})
	}
	return s
}

// Auto reports whether the extension can be added to b without the person,
// and why not.
func (e Env) Auto(b Browser) (bool, string) {
	switch {
	case b.Gecko:
		if !exists(e.XPI()) {
			return false, "this build of Ryoku has no signed Firefox extension"
		}
		if len(e.PolicyTargets(b)) == 0 {
			return false, b.Name + " is not installed from a package Ryoku can find"
		}
		return true, ""
	case b.UserExternal != "" || b.SystemExternal != "":
		if !exists(e.CRX()) {
			return false, "this build of Ryoku has no signed Chromium extension"
		}
		if _, err := CRXVersion(e.CRX()); err != nil {
			return false, "the packaged Chromium extension cannot be read"
		}
		return true, ""
	default:
		return false, b.Name + " only takes the extension in developer mode"
	}
}

// Installed reports whether b is set to install the extension: its policy
// names the package file, or an external-extension file points at it.
func (e Env) Installed(b Browser) bool {
	if b.Gecko {
		for _, p := range e.PolicyTargets(b) {
			if e.policyHasEntry(p) {
				return true
			}
		}
		return false
	}
	for _, p := range e.externalPaths(b) {
		if e.externalCurrent(p) {
			return true
		}
	}
	return false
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

func (e Env) externalPaths(b Browser) []string {
	var out []string
	for _, p := range []string{e.userExternalPath(b), e.systemExternalPath(b)} {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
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
	return b.Gecko || (b.SystemExternal != "" && b.UserExternal == "")
}

// InstallUser does the person's part for b: the native host, and Chromium's
// per-user external-extension file. It reports whether a system part is
// still to do.
func (e Env) InstallUser(b Browser) (system bool, err error) {
	if _, err := e.EnsureHost(b); err != nil {
		return false, fmt.Errorf("native host for %s: %w", b.Name, err)
	}
	if ok, reason := e.Auto(b); !ok {
		return false, errors.New(reason)
	}
	if p := e.userExternalPath(b); p != "" {
		if !e.externalCurrent(p) {
			body, err := e.externalBody()
			if err != nil {
				return false, err
			}
			if err := writeJSON(p, body, 0o644); err != nil {
				return false, fmt.Errorf("add the extension to %s: %w", b.Name, err)
			}
		}
		return false, nil
	}
	return e.NeedsSystem(b) && !e.Installed(b), nil
}

// RemoveUser takes back the person's part for b. The native host stays: the
// palette feature uses it too.
func (e Env) RemoveUser(b Browser) error {
	p := e.userExternalPath(b)
	if p == "" {
		return nil
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove the extension from %s: %w", b.Name, err)
	}
	return nil
}

// recordEntry is one thing the system part added.
type recordEntry struct {
	Browser string `json:"browser"`
	Kind    string `json:"kind"` // "policy" or "external"
	Path    string `json:"path"`
	Created bool   `json:"created,omitempty"`
}

type record struct {
	Entries []recordEntry `json:"entries"`
}

func (e Env) readRecord() (record, error) {
	var r record
	b, err := os.ReadFile(e.Sys(e.Record))
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return record{}, fmt.Errorf("read %s: %w", e.Record, err)
	}
	return r, nil
}

func (e Env) writeRecord(r record) error {
	path := e.Sys(e.Record)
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
	for _, x := range r.Entries {
		if x.Browser == ent.Browser && x.Path == ent.Path && x.Kind == ent.Kind {
			return
		}
	}
	r.Entries = append(r.Entries, ent)
}

// InstallSystem does the root part for b: the policy entry for the Firefox
// family, Google Chrome's external-extension file. Everything it adds is
// recorded, and kept recorded when it runs again.
func (e Env) InstallSystem(b Browser) error {
	if ok, reason := e.Auto(b); !ok {
		return errors.New(reason)
	}
	rec, err := e.readRecord()
	if err != nil {
		return err
	}
	if b.Gecko {
		for _, p := range e.PolicyTargets(b) {
			created, had, err := e.addPolicy(p)
			if err != nil {
				return fmt.Errorf("add the %s policy at %s: %w", b.Name, p, err)
			}
			// Only what this added is recorded, so removal never takes out an
			// admin's entry. Zen's entry belongs to the theme feature, which
			// keeps it installed: never recorded, never removed here.
			if !had && !b.ThemePolicy {
				rec.add(recordEntry{Browser: b.ID, Kind: "policy", Path: p, Created: created})
			}
		}
	} else if p := e.systemExternalPath(b); p != "" {
		body, err := e.externalBody()
		if err != nil {
			return err
		}
		if !e.externalCurrent(p) {
			if err := writeJSON(p, body, 0o644); err != nil {
				return fmt.Errorf("add the extension to %s: %w", b.Name, err)
			}
		}
		rec.add(recordEntry{Browser: b.ID, Kind: "external", Path: p, Created: true})
	}
	return e.writeRecord(rec)
}

// RemoveSystem takes back what InstallSystem recorded for b, and only that.
func (e Env) RemoveSystem(b Browser) error {
	rec, err := e.readRecord()
	if err != nil {
		return err
	}
	var keep []recordEntry
	var firstErr error
	for _, ent := range rec.Entries {
		if ent.Browser != b.ID {
			keep = append(keep, ent)
			continue
		}
		var err error
		switch ent.Kind {
		case "policy":
			err = removePolicy(ent.Path, ent.Created)
		case "external":
			if err = os.Remove(ent.Path); os.IsNotExist(err) {
				err = nil
			}
		}
		if err != nil {
			keep = append(keep, ent)
			if firstErr == nil {
				firstErr = fmt.Errorf("remove %s: %w", ent.Path, err)
			}
		}
	}
	rec.Entries = keep
	if err := e.writeRecord(rec); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// RecordedBrowsers lists the browsers the system part holds entries for.
func (e Env) RecordedBrowsers() []string {
	rec, err := e.readRecord()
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
