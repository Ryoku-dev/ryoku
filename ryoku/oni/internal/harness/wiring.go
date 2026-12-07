package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"

	"ryoku/oni/wire"
)

// Every edit Oni makes inside a file a harness owns (its prompt hook, its
// Gate wiring) is a part: a splice whose drop gives the bytes back exactly.
// Beside the file Oni keeps a receipt (whose part it is, its digest, the
// file as Oni last wrote it, the folders Oni created) and a backup of the
// file before the part went in. Undo puts the backup back when the file is
// still exactly what Oni wrote, and otherwise removes only the part.

// Change is one file a wiring operation touched.
type Change struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Change actions.
const (
	ChangeCreated   = "created"
	ChangeUpdated   = "updated"
	ChangeRestored  = "restored"
	ChangeRemoved   = "removed"
	ChangeUnchanged = "unchanged"
)

// editFile is one file and the format of Oni's part in it. A hook part is
// Oni's by its content; a Gate part only by its receipt, because its
// content is the user's to change. They keep separate receipts so each can
// be undone on its own.
type editFile struct {
	path   string
	format partFormat
	hook   bool
}

func (e editFile) receiptPath() string {
	if e.hook {
		return e.path + ".oni-hook-receipt"
	}
	return e.path + ".oni-receipt"
}

func (e editFile) backupPath() string {
	if e.hook {
		return e.path + ".oni-hook-backup"
	}
	return e.path + ".oni-backup"
}

// ownValue is a format whose place can hold a person's own value, such as
// their own ANTHROPIC_BASE_URL. Oni keeps that value in its receipt while
// the place is wired and puts it back, byte for byte, on undo.
type ownValue interface {
	raw(content []byte) ([]byte, bool, error)
	setRaw(content, raw []byte) ([]byte, error)
}

// partFormat finds, writes and removes Oni's part of one file format.
type partFormat interface {
	// find returns Oni's part of content when it is there.
	find(content []byte) (part []byte, found bool, err error)
	// foreign names an entry where Oni would write that is not inside
	// Oni's part, or is empty when there is none.
	foreign(content []byte) string
	// put returns content with Oni's part set for g, replacing the part in
	// place when content holds one, with the part as written and how many
	// parent objects it created.
	put(content []byte, g Endpoint, harness string) (out, part []byte, parents int, err error)
	// drop removes the part, and the parents Oni created when they are empty.
	drop(content []byte, parents int) ([]byte, error)
	// empty reports content that holds nothing at all.
	empty(content []byte) bool
}

type receipt struct {
	Harness string   `json:"harness"`
	Part    string   `json:"part"`
	File    string   `json:"file"`
	Backup  string   `json:"backup,omitempty"`
	Absent  bool     `json:"absent"`
	Parents int      `json:"parents"`
	Dirs    []string `json:"dirs,omitempty"`
	// Prior is the person's own value Oni wired over, when HasPrior.
	Prior    []byte `json:"prior,omitempty"`
	HasPrior bool   `json:"hasPrior,omitempty"`
}

func readReceipt(e editFile) (receipt, bool, error) {
	st, err := readState(e.receiptPath())
	if err != nil || !st.exists {
		return receipt{}, false, err
	}
	var rc receipt
	if err := json.Unmarshal(st.data, &rc); err != nil || rc.Part == "" {
		return receipt{}, false, conflictf("%s is not a receipt Oni wrote, so Oni leaves %s alone.", e.receiptPath(), e.path)
	}
	return rc, true, nil
}

// writeSide replaces a receipt or backup beside the config file.
func writeSide(path string, data []byte) error {
	st, err := readState(path)
	if err != nil {
		return err
	}
	if st.exists && bytes.Equal(st.data, data) {
		return nil
	}
	return publishFile(path, st, data)
}

func removeSide(path string) error {
	st, err := readState(path)
	if err != nil {
		return err
	}
	return removeFile(path, st)
}

func (e editFile) forget() error {
	return errors.Join(removeSide(e.receiptPath()), removeSide(e.backupPath()))
}

func readError(e editFile, err error) error {
	if errors.Is(err, ErrConflict) {
		return err
	}
	return conflictf("%s cannot be read (%v), so Oni leaves it alone.", e.path, err)
}

// applyEdit writes Oni's part for harness id. A second call with the same
// endpoint changes nothing.
func applyEdit(id string, e editFile, g Endpoint) (Change, error) {
	cur, err := readState(e.path)
	if err != nil {
		return Change{}, err
	}
	rc, hasReceipt, err := readReceipt(e)
	if err != nil {
		return Change{}, err
	}
	part, found, err := e.format.find(cur.data)
	if err != nil {
		return Change{}, readError(e, err)
	}
	base := cur.data
	var prior []byte
	takeover := false
	if found && !e.hook && !hasReceipt {
		// Without a receipt the value is the person's. A format that can
		// hold it aside wires over it; one that cannot leaves it alone.
		own, ok := e.format.(ownValue)
		if !ok {
			return Change{}, conflictf("%s already has its own entry where Oni writes its Gate wiring, between Oni's markers; Oni did not write it, so remove that block and connect again.", e.path)
		}
		if prior, _, err = own.raw(cur.data); err != nil {
			return Change{}, readError(e, err)
		}
		found, takeover = false, true
	}
	if found {
		if !e.hook {
			switch {
			case rc.Harness != id:
				return Change{}, conflictf("%s is already wired for the harness %q.", e.path, rc.Harness)
			case digest(part) != rc.Part:
				return Change{}, conflictf("Oni's entry in %s was edited by hand, so Oni leaves it alone.", e.path)
			}
		}
		if base, err = e.format.drop(cur.data, 0); err != nil {
			return Change{}, readError(e, err)
		}
	}
	if name := e.format.foreign(base); name != "" {
		return Change{}, conflictf("%s already has its own %s, which Oni does not write over; rename or remove %s there and connect again.", e.path, name, name)
	}
	out, newPart, parents, err := e.format.put(cur.data, g, id)
	if err != nil {
		return Change{}, conflictf("Oni cannot add its entry to %s: %v.", e.path, err)
	}
	if found && bytes.Equal(out, cur.data) {
		return Change{Path: e.path, Action: ChangeUnchanged}, nil
	}
	next := receipt{Harness: id, Part: digest(newPart), File: digest(out), Absent: !cur.exists, Parents: parents, Prior: prior, HasPrior: takeover}
	var made []string
	switch {
	case found && hasReceipt:
		// The backup still holds the file before Oni's first change.
		next.Absent, next.Parents, next.Backup, next.Dirs = rc.Absent, rc.Parents, rc.Backup, rc.Dirs
		next.Prior, next.HasPrior = rc.Prior, rc.HasPrior
	case found:
		// An older release's entry without a receipt: no backup to keep.
		next.Absent, next.Parents = false, 0
	case cur.exists:
		if err := writeSide(e.backupPath(), cur.data); err != nil {
			return Change{}, err
		}
		next.Backup = digest(cur.data)
	default:
		if made, err = ensureDir(e.path); err != nil {
			return Change{}, err
		}
		next.Dirs = made
		if err := removeSide(e.backupPath()); err != nil {
			return Change{}, err
		}
	}
	encoded, _ := json.Marshal(next)
	if err := writeSide(e.receiptPath(), append(encoded, '\n')); err != nil {
		return Change{}, err
	}
	if err := publishFile(e.path, cur, out); err != nil {
		if hasReceipt {
			old, _ := json.Marshal(rc)
			_ = writeSide(e.receiptPath(), append(old, '\n'))
		} else {
			_ = e.forget()
			removeDirs(made)
		}
		return Change{}, err
	}
	action := ChangeUpdated
	if !cur.exists {
		action = ChangeCreated
	}
	return Change{Path: e.path, Action: action}, nil
}

// undoEdit removes Oni's part. When the file is byte for byte what Oni
// wrote, the file comes back as it was before; otherwise only the part goes.
func undoEdit(e editFile) (Change, error) {
	cur, err := readState(e.path)
	if err != nil {
		return Change{}, err
	}
	rc, hasReceipt, err := readReceipt(e)
	if err != nil {
		return Change{}, err
	}
	part, found, err := e.format.find(cur.data)
	if err != nil {
		return Change{}, readError(e, err)
	}
	if found && !e.hook && !hasReceipt {
		// Oni never wrote this value: it is the person's, and stays.
		if err := e.forget(); err != nil {
			return Change{}, err
		}
		return Change{Path: e.path, Action: ChangeUnchanged}, nil
	}
	if !found {
		if hasReceipt && e.format.foreign(cur.data) != "" {
			return Change{}, conflictf("Oni's markers in %s were removed but its provider is still there; remove it by hand.", e.path)
		}
		if err := e.forget(); err != nil {
			return Change{}, err
		}
		return Change{Path: e.path, Action: ChangeUnchanged}, nil
	}
	if !e.hook {
		if digest(part) != rc.Part {
			return Change{}, conflictf("Oni's entry in %s was edited by hand, so Oni leaves it alone.", e.path)
		}
	}
	unchanged := hasReceipt && digest(cur.data) == rc.File
	action := ChangeUpdated
	removed := false
	switch {
	case unchanged && rc.Absent:
		err, action, removed = removeFile(e.path, cur), ChangeRemoved, true
	case unchanged && restorable(e, rc):
		backup, _ := readState(e.backupPath())
		err, action = publishFile(e.path, cur, backup.data), ChangeRestored
	case rc.HasPrior:
		own, ok := e.format.(ownValue)
		if !ok {
			return Change{}, conflictf("%s holds a value Oni cannot put back in this format, so Oni leaves it alone.", e.path)
		}
		var out []byte
		if out, err = own.setRaw(cur.data, rc.Prior); err != nil {
			return Change{}, readError(e, err)
		}
		err = publishFile(e.path, cur, out)
	default:
		var out []byte
		if out, err = e.format.drop(cur.data, rc.Parents); err != nil {
			return Change{}, readError(e, err)
		}
		if rc.Absent && e.format.empty(out) {
			err, action, removed = removeFile(e.path, cur), ChangeRemoved, true
		} else {
			err = publishFile(e.path, cur, out)
		}
	}
	if err != nil {
		return Change{}, err
	}
	if err := e.forget(); err != nil {
		return Change{}, err
	}
	if removed {
		removeDirs(rc.Dirs)
	}
	return Change{Path: e.path, Action: action}, nil
}

// editDirs are the folders Oni created for the file's part.
func editDirs(e editFile) []string {
	rc, ok, err := readReceipt(e)
	if err != nil || !ok {
		return nil
	}
	return rc.Dirs
}

// restorable reports a backup that is still the one the receipt names.
func restorable(e editFile, rc receipt) bool {
	backup, err := readState(e.backupPath())
	return err == nil && backup.exists && rc.Backup != "" && digest(backup.data) == rc.Backup
}

// fileWireState is one file's Gate wiring as the wire protocol names it.
func fileWireState(id string, e editFile) string {
	cur, err := readState(e.path)
	if err != nil {
		return wire.WireConflict
	}
	rc, hasReceipt, err := readReceipt(e)
	if err != nil {
		return wire.WireConflict
	}
	part, found, err := e.format.find(cur.data)
	switch {
	case err != nil:
		return wire.WireConflict
	case !found:
		return wire.WireOff
	case !hasReceipt:
		// A value Oni never wrote is the person's: not wired, no conflict.
		return wire.WireOff
	case rc.Harness != id || digest(part) != rc.Part:
		return wire.WireConflict
	}
	return wire.WireOn
}

var tokenPattern = regexp.MustCompile(`/s/(oni-[A-Za-z2-7]+)`)

// wiredToken is the Gate token in Oni's part of the file, so rewiring keeps
// the token the harness already uses instead of minting a new one.
func wiredToken(id string, e editFile) string {
	if fileWireState(id, e) != wire.WireOn {
		return ""
	}
	cur, err := readState(e.path)
	if err != nil {
		return ""
	}
	part, _, _ := e.format.find(cur.data)
	if m := tokenPattern.FindSubmatch(part); m != nil {
		return string(m[1])
	}
	return ""
}
