package harness

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ManagedFile is one piece of a harness integration: a whole file Oni owns,
// with a receipt of its digest beside it, or Oni's entry inside a file the
// harness owns (a prompt hook in its settings).
type ManagedFile struct {
	Path    string
	Content string
	entry   entryEdit
}

// entryEdit adds or removes Oni's entry in a file the harness owns.
type entryEdit interface {
	// state reports whether Oni's entry is there and whether it is this
	// release's; an entry someone edited is an error.
	state(path string) (present, current bool, err error)
	set(path string, connect bool) error
	// dirs are the folders Oni made for the file.
	dirs(path string) []string
}

// receiptSuffix names the file holding the digest of what Oni installed.
const receiptSuffix = ".ryoku-receipt"

// errIntegrationUpdate marks an intact integration from an older release.
var errIntegrationUpdate = errors.New("an older Oni integration is installed; refresh the harness to update it")

// integrationState reports whether f is Oni's, by its receipt. A file with
// no receipt, or whose receipt does not match, belongs to someone else.
func integrationState(f ManagedFile) (bool, error) {
	content, exists, err := readIntegrationRegular(f.Path)
	if err != nil {
		return false, err
	}
	receipt, recorded, err := readIntegrationRegular(f.Path + receiptSuffix)
	if err != nil {
		return false, err
	}
	if !exists && !recorded {
		return false, nil
	}
	if !exists || !recorded || !receiptMatches(receipt, content) {
		return false, conflictf("%s or its receipt was changed outside Oni, so Oni leaves it alone.", f.Path)
	}
	return true, nil
}

// integrationCurrent is integrationState plus a check that the installed
// text is this release's.
func integrationCurrent(f ManagedFile) (bool, error) {
	if f.entry != nil {
		present, current, err := f.entry.state(f.Path)
		if err == nil && present && !current {
			err = fmt.Errorf("%s: %w", f.Path, errIntegrationUpdate)
		}
		return present && current, err
	}
	present, err := integrationState(f)
	if err != nil || !present {
		return present, err
	}
	data, _, err := readIntegrationRegular(f.Path)
	if err != nil {
		return false, err
	}
	if string(data) != f.Content {
		return false, fmt.Errorf("%s: %w", f.Path, errIntegrationUpdate)
	}
	return true, nil
}

// installIntegration writes f. kept are folders an earlier install made,
// recorded again so a refresh does not forget them.
func installIntegration(f ManagedFile, present bool, kept []string) error {
	if f.entry != nil {
		return f.entry.set(f.Path, true)
	}
	if present {
		current, _, err := readIntegrationRegular(f.Path)
		if err != nil {
			return err
		}
		if string(current) == f.Content {
			return nil
		}
		return fmt.Errorf("%s: %w", f.Path, errIntegrationUpdate)
	}
	made, err := ensureDir(f.Path)
	if err != nil {
		return err
	}
	if err := createIntegrationFile(f.Path, []byte(f.Content), 0600); err != nil {
		removeDirs(made)
		return err
	}
	if err := createIntegrationFile(f.Path+receiptSuffix, receiptText([]byte(f.Content), append(kept, made...)), 0600); err != nil {
		if rollbackErr := removeIntegrationPath(f.Path, []byte(f.Content)); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("rollback %s: %w", f.Path, rollbackErr))
		}
		removeDirs(made)
		return err
	}
	return nil
}

// A file receipt is the digest of the installed bytes on its first line,
// then one "dir <path>" line per folder Oni made for the file.
func receiptText(content []byte, made []string) []byte {
	text := integrationDigest(content)
	for _, d := range made {
		text += "dir " + d + "\n"
	}
	return []byte(text)
}

func receiptMatches(receipt, content []byte) bool {
	first, _, _ := strings.Cut(string(receipt), "\n")
	return first+"\n" == integrationDigest(content)
}

func receiptDirs(receipt []byte) []string {
	var dirs []string
	for _, line := range strings.Split(string(receipt), "\n")[1:] {
		if d, ok := strings.CutPrefix(line, "dir "); ok && filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// fileDirs are the folders Oni made for f.
func fileDirs(f ManagedFile) []string {
	if f.entry != nil {
		return f.entry.dirs(f.Path)
	}
	receipt, _, err := readIntegrationRegular(f.Path + receiptSuffix)
	if err != nil {
		return nil
	}
	return receiptDirs(receipt)
}

func removeIntegration(f ManagedFile) error {
	if f.entry != nil {
		return f.entry.set(f.Path, false)
	}
	content, exists, err := readIntegrationRegular(f.Path)
	if err != nil || !exists {
		return fmt.Errorf("cannot read integration %s: %w", f.Path, err)
	}
	receipt, recorded, err := readIntegrationRegular(f.Path + receiptSuffix)
	if err != nil || !recorded || !receiptMatches(receipt, content) {
		return conflictf("%s or its receipt was changed outside Oni, so Oni leaves it alone.", f.Path)
	}
	if err := removeIntegrationPath(f.Path, content); err != nil {
		return err
	}
	return removeIntegrationPath(f.Path+receiptSuffix, receipt)
}

// presence is whether each file holds Oni's integration, checked before any
// change so a conflict anywhere stops the whole operation.
func presence(files []ManagedFile) ([]bool, error) {
	present := make([]bool, len(files))
	for i, f := range files {
		var err error
		if f.entry != nil {
			present[i], _, err = f.entry.state(f.Path)
		} else {
			present[i], err = integrationState(f)
		}
		if err != nil {
			return nil, err
		}
	}
	return present, nil
}

// installFiles installs every file in order; a failure removes what this
// call added and leaves what was there before.
func installFiles(files []ManagedFile) error {
	present, err := presence(files)
	if err != nil {
		return err
	}
	for i, f := range files {
		err := installIntegration(f, present[i], nil)
		if err == nil {
			continue
		}
		err = fmt.Errorf("install %s: %w", f.Path, err)
		for j := i - 1; j >= 0; j-- {
			if present[j] {
				continue
			}
			if files[j].entry != nil {
				if rollbackErr := files[j].entry.set(files[j].Path, false); rollbackErr != nil {
					return errors.Join(err, fmt.Errorf("rollback %s: %w", files[j].Path, rollbackErr))
				}
				continue
			}
			owned, stateErr := integrationState(files[j])
			if stateErr != nil {
				return errors.Join(err, fmt.Errorf("rollback %s: %w", files[j].Path, stateErr))
			}
			if owned {
				if rollbackErr := removeIntegration(files[j]); rollbackErr != nil {
					return errors.Join(err, rollbackErr)
				}
			}
		}
		return err
	}
	return nil
}

// removeFiles removes Oni's entries first and then its own files, so a
// harness is never left with a hook that names a missing skill. Last go
// the folders Oni made for them that are empty again, latest file first.
// A file someone changed stays, and its sentence is returned once every
// file that is still Oni's is gone, so one edited file never keeps the
// rest of Oni's files installed.
func removeFiles(files []ManagedFile) error {
	var errs []error
	present := make([]bool, len(files))
	dirs := make([][]string, len(files))
	for i, f := range files {
		var err error
		if f.entry != nil {
			present[i], _, err = f.entry.state(f.Path)
		} else {
			present[i], err = integrationState(f)
		}
		if err != nil {
			errs = append(errs, err)
		}
		if present[i] {
			dirs[i] = fileDirs(f)
		}
	}
	for _, entries := range []bool{true, false} {
		for i, f := range files {
			if present[i] && (f.entry != nil) == entries {
				if err := removeIntegration(f); err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		removeDirs(dirs[i])
	}
	return errors.Join(errs...)
}

// refreshFiles replaces Oni's files and entries from an older release with
// this release's. A file someone edited stays as it is.
func refreshFiles(files []ManagedFile) error {
	for _, f := range files {
		current, err := integrationCurrent(f)
		if current || !errors.Is(err, errIntegrationUpdate) {
			continue
		}
		if f.entry != nil {
			if err := f.entry.set(f.Path, true); err != nil {
				return err
			}
			continue
		}
		installed, _, err := readIntegrationRegular(f.Path)
		if err != nil {
			return err
		}
		made := fileDirs(f)
		if err := removeIntegration(f); err != nil {
			return err
		}
		if err := installIntegration(f, false, made); err != nil {
			// Put the older file back so the harness keeps working.
			return errors.Join(err,
				createIntegrationFile(f.Path, installed, 0600),
				createIntegrationFile(f.Path+receiptSuffix, receiptText(installed, made), 0600))
		}
	}
	return nil
}

// integrationReport sums up the files of one harness.
type integrationReport struct {
	present, current, total int
	err                     error
}

func reportFiles(files []ManagedFile) integrationReport {
	rep := integrationReport{total: len(files)}
	for _, f := range files {
		current, err := integrationCurrent(f)
		switch {
		case current:
			rep.present++
			rep.current++
		case errors.Is(err, errIntegrationUpdate):
			rep.present++
		case err != nil && rep.err == nil:
			rep.err = err
		}
	}
	return rep
}
