package updater

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Blocking untracked files are copied to a timestamped folder under the user's
// data directory before the checkout moves. A journal in that folder records
// an in-flight copy, so an interrupted update resumes on the next run instead
// of backing the same files up twice. The lock makes stale staging folders
// safe to remove: no other update can own one while it is held.

const backupJournalVersion = 2
const backupJournalName = ".journal.json"
const backupLockName = ".lock"

var backupRootDir = func() string {
	return filepath.Join(sys.Xdg("XDG_DATA_HOME", ".local/share"), "ryoku", "checkout-backups")
}

var backupNow = time.Now

var errBackupChanged = errors.New("the checkout changed before the backup started")

type backupEntry struct {
	Original string `json:"original"` // slash-separated path inside the checkout
	Backup   string `json:"backup"`   // slash-separated path inside the backup folder
	Type     string `json:"type"`     // file | symlink | directory
	SHA256   string `json:"sha256,omitempty"`
	Link     string `json:"link,omitempty"`
}

type backupJournal struct {
	Version int           `json:"version"`
	Repo    string        `json:"repo"`
	Created string        `json:"created"`
	Staging string        `json:"staging"`
	Final   string        `json:"final"`
	Entries []backupEntry `json:"entries"`
}

func checkoutBackupName(repo string) string {
	base := strings.TrimLeft(filepath.Base(filepath.Clean(repo)), ".")
	if base == "" || base == string(filepath.Separator) {
		base = "repo"
	}
	return base
}

func backupJournalPath(root string) string {
	return filepath.Join(root, backupJournalName)
}

func withBackupLock(root string, fn func() error) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, backupLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return fmt.Errorf(i18n.T("Another update is already backing up checkout files"))
		}
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return fn()
}

func backupNeedsRecovery(root string) (bool, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		name := e.Name()
		if name == backupJournalName || strings.HasPrefix(name, ".staging-") || strings.HasPrefix(name, ".journal.tmp-") {
			return true, nil
		}
	}
	return false, nil
}

// recoverCheckoutBackup finishes a backup transaction left by an interrupted
// update and removes staging folders from crashes before publish. It does
// nothing when the backup root has no unfinished work.
func recoverCheckoutBackup() error {
	root := backupRootDir()
	need, err := backupNeedsRecovery(root)
	if err != nil || !need {
		return err
	}
	return withBackupLock(root, func() error {
		need, err := backupNeedsRecovery(root)
		if err != nil || !need {
			return err
		}
		return recoverBackupLocked(root)
	})
}

func recoverBackupLocked(root string) error {
	journalPath := backupJournalPath(root)
	data, err := os.ReadFile(journalPath)
	if os.IsNotExist(err) {
		_, err := cleanupStaleBackupWork(root)
		return err
	}
	if err != nil {
		return err
	}
	var j backupJournal
	if err := json.Unmarshal(data, &j); err != nil {
		return quarantineBackupJournal(root, journalPath, i18n.T("The update backup journal was unreadable; the backup was kept for inspection"))
	}
	if j.Version > backupJournalVersion {
		return fmt.Errorf(i18n.T("The update backup journal at %s was written by a newer version"), journalPath)
	}
	if j.Version < 1 || !validJournal(&j) {
		return quarantineBackupJournal(root, journalPath, i18n.T("The update backup journal was malformed; the backup was kept for inspection"))
	}

	final := filepath.Join(root, j.Final)
	staging := filepath.Join(root, j.Staging)
	info, statErr := os.Lstat(final)
	switch {
	case os.IsNotExist(statErr):
		// Originals are only removed after the final folder is published.
		if _, err := os.Lstat(staging); err == nil {
			if err := removeBackupWork(staging); err != nil {
				return err
			}
		}
		if err := removeJournal(root); err != nil {
			return err
		}
		_, err := cleanupStaleBackupWork(root)
		return err
	case statErr != nil:
		return statErr
	case !info.IsDir():
		return quarantineBackupJournal(root, journalPath, i18n.T("The update backup folder was missing; the files in the checkout were left alone"))
	}
	if err := validateBackupFolder(final, j.Repo, j.Created, j.Entries); err != nil {
		return quarantineBackupJournal(root, journalPath, i18n.T("The update backup folder did not match its record; the files in the checkout were left alone"))
	}
	if j.Version < backupJournalVersion {
		j.Version = backupJournalVersion
		if err := writeBackupJournal(root, j); err != nil {
			return err
		}
	}

	return finishBackupMoves(root, final, j, true)
}

func finishBackupMoves(root, final string, j backupJournal, recovering bool) error {
	removed, changed := 0, []string{}
	var blocked error
	for i, e := range j.Entries {
		didRemove, wasChanged, err := settleOriginal(j.Repo, final, e, j.Staging, i)
		var deferred *backupMoveDeferred
		if errors.As(err, &deferred) {
			original := filepath.Join(j.Repo, filepath.FromSlash(e.Original))
			err = fmt.Errorf(i18n.T("Could not move %s to the backup at %s: %w. If the file still blocks the update, move it out of the checkout manually and retry."), strconv.Quote(original), final, err)
			blocked = errors.Join(blocked, err)
			continue
		}
		if err != nil {
			return errors.Join(blocked, fmt.Errorf(i18n.T("Could not finish the backup of %s at %s: %w. Inspect the checkout and backup before retrying."), previewPaths([]string{e.Original}, 1), final, err))
		}
		if wasChanged {
			changed = append(changed, e.Original)
			continue
		}
		if didRemove {
			removed++
		}
	}
	if err := removeJournal(root); err != nil {
		return err
	}
	if _, err := cleanupStaleBackupWork(root); err != nil {
		return err
	}
	if !recovering {
		if len(changed) > 0 {
			return errors.Join(blocked, fmt.Errorf(i18n.T("Kept %s because it changed after the backup; the backup is at %s"), previewPaths(changed, len(changed)), final))
		}
		return blocked
	}
	if blocked != nil {
		progress.logf("%s", blocked)
	}
	if removed > 0 {
		progress.logf(i18n.T("Finished the interrupted backup move of %d file(s) to %s"), removed, final)
	} else {
		progress.logf(i18n.T("The backup is at %s"), final)
	}
	if len(changed) > 0 {
		progress.logf(i18n.T("Kept %s because it changed after the backup; it will be asked about again"), previewPaths(changed, len(changed)))
	}
	return nil
}

func quarantineBackupJournal(root, journalPath, message string) error {
	target, err := uniqueBackupName(root, ".journal.corrupt-"+backupNow().Format("20060102-150405"))
	if err != nil {
		return err
	}
	if err := os.Rename(journalPath, filepath.Join(root, target)); err != nil {
		return err
	}
	_ = syncDir(root)
	if _, err := cleanupStaleBackupWork(root); err != nil {
		return err
	}
	progress.logf("%s", message)
	return nil
}

func validJournal(j *backupJournal) bool {
	if j.Repo == "" || !filepath.IsAbs(j.Repo) || j.Created == "" || len(j.Entries) == 0 {
		return false
	}
	if !validBackupBase(j.Final) || !validStagingBase(j.Staging) {
		return false
	}
	seen := map[string]bool{}
	for _, e := range j.Entries {
		if !safeRelativePath(e.Original) || seen[e.Original] || e.Backup != path.Join("files", e.Original) {
			return false
		}
		seen[e.Original] = true
		switch e.Type {
		case "file":
			if len(e.SHA256) != sha256.Size*2 || e.SHA256 != strings.ToLower(e.SHA256) || e.Link != "" {
				return false
			}
			if _, err := hex.DecodeString(e.SHA256); err != nil {
				return false
			}
		case "symlink":
			if e.SHA256 != "" || e.Link == "" || strings.ContainsRune(e.Link, '\x00') {
				return false
			}
		case "directory":
			if e.SHA256 != "" || e.Link != "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validBackupBase(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name &&
		!strings.HasPrefix(name, ".")
}

func validStagingBase(name string) bool {
	return filepath.Base(name) == name && strings.HasPrefix(name, ".staging-") && len(name) > len(".staging-")
}

func removeJournal(root string) error {
	err := os.Remove(backupJournalPath(root))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return syncDir(root)
}

func cleanupStaleBackupWork(root string) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, ".staging-") && !strings.HasPrefix(name, ".journal.tmp-") {
			continue
		}
		if err := removeBackupWork(filepath.Join(root, name)); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func removeBackupWork(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return os.Remove(path)
	}
	return os.RemoveAll(path)
}

func validateBackupFolder(final, repo, created string, entries []backupEntry) error {
	manifest, err := os.ReadFile(filepath.Join(final, "manifest.yaml"))
	if err != nil {
		return err
	}
	if !bytes.Equal(manifest, backupManifest(repo, created, entries)) {
		return fmt.Errorf("backup manifest does not match its record")
	}
	for _, e := range entries {
		if err := validateBackupEntry(final, e); err != nil {
			return err
		}
	}
	return nil
}

func validateBackupEntry(final string, e backupEntry) error {
	abs := filepath.Join(final, filepath.FromSlash(e.Backup))
	if !insideDir(final, abs) {
		return fmt.Errorf("backup path outside folder: %s", e.Backup)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return err
	}
	switch e.Type {
	case "file":
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup is not a file: %s", e.Backup)
		}
		sum, err := hashFile(abs)
		if err != nil {
			return err
		}
		if sum != e.SHA256 {
			return fmt.Errorf("backup content changed: %s", e.Backup)
		}
	case "symlink":
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("backup is not a symlink: %s", e.Backup)
		}
		target, err := os.Readlink(abs)
		if err != nil || target != e.Link {
			return fmt.Errorf("backup link changed: %s", e.Backup)
		}
	case "directory":
		if !info.IsDir() {
			return fmt.Errorf("backup is not a directory: %s", e.Backup)
		}
	default:
		return fmt.Errorf("unknown backup entry type: %s", e.Type)
	}
	return nil
}

// originalPath resolves a checkout entry after checking that the checkout and
// every parent inside it are real directories. A checkout replaced by a
// symlink after a crash must never lead recovery outside the checkout.
func originalPath(repo, rel string) (string, error) {
	if !safeRelativePath(rel) {
		return "", fmt.Errorf(i18n.T("Refusing to move a path outside the checkout: %s"), strconv.Quote(rel))
	}
	repo = filepath.Clean(repo)
	info, err := os.Lstat(repo)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("checkout path %s is not a real directory", repo)
	}
	parent := repo
	for _, part := range strings.Split(rel, "/")[:strings.Count(rel, "/")] {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("checkout parent %s is not a real directory", parent)
		}
	}
	abs := filepath.Join(repo, filepath.FromSlash(rel))
	if !insideDir(repo, abs) {
		return "", fmt.Errorf("path outside checkout: %s", rel)
	}
	return abs, nil
}

func entryMatchesOriginal(repo string, e backupEntry) (exists, match bool, err error) {
	abs, err := originalPath(repo, e.Original)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false, nil
		}
		return false, false, err
	}
	return entryMatchesPath(abs, e)
}

func entryMatchesPath(abs string, e backupEntry) (exists, match bool, err error) {
	info, err := os.Lstat(abs)
	if os.IsNotExist(err) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	switch e.Type {
	case "file":
		if !info.Mode().IsRegular() {
			return true, false, nil
		}
		sum, err := hashFile(abs)
		if err != nil {
			return true, false, err
		}
		return true, sum == e.SHA256, nil
	case "symlink":
		if info.Mode()&os.ModeSymlink == 0 {
			return true, false, nil
		}
		target, err := os.Readlink(abs)
		if err != nil {
			return true, false, err
		}
		return true, target == e.Link, nil
	case "directory":
		if !info.IsDir() {
			return true, false, nil
		}
		children, err := os.ReadDir(abs)
		if err != nil {
			return true, false, err
		}
		return true, len(children) == 0, nil
	}
	return true, false, nil
}

func insideDir(base, candidate string) bool {
	rel, err := filepath.Rel(filepath.Clean(base), filepath.Clean(candidate))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func safeRelativePath(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || strings.ContainsRune(rel, '\x00') {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." || part == ".git" {
			return false
		}
	}
	return true
}

func openBackupRegularFile(path string) (*os.File, error) {
	// A FIFO substituted before open must not block before the type check.
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("backup path is not a regular file: %s", strconv.Quote(path))
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func hashFile(path string) (string, error) {
	f, err := openBackupRegularFile(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// inspectBlockers records what the person is agreeing to move. The same
// content check runs again before the copy and before the original is removed.
func inspectBlockers(repo string, paths []string) ([]backupEntry, error) {
	out := make([]backupEntry, 0, len(paths))
	seen := map[string]bool{}
	for _, rel := range paths {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		abs, err := originalPath(repo, rel)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		e := backupEntry{Original: rel, Backup: path.Join("files", rel)}
		switch {
		case info.Mode().IsRegular():
			e.Type = "file"
			e.SHA256, err = hashFile(abs)
		case info.Mode()&os.ModeSymlink != 0:
			e.Type = "symlink"
			e.Link, err = os.Readlink(abs)
		case info.IsDir():
			e.Type = "directory"
			var children []os.DirEntry
			children, err = os.ReadDir(abs)
			if err == nil && len(children) != 0 {
				err = fmt.Errorf(i18n.T("The directory %s is not empty"), previewPaths([]string{rel}, 1))
			}
		default:
			err = fmt.Errorf(i18n.T("Cannot back up the special file %s"), previewPaths([]string{rel}, 1))
		}
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func sameBackupEntries(a, b []backupEntry) bool {
	if len(a) != len(b) {
		return false
	}
	byPath := make(map[string]backupEntry, len(b))
	for _, e := range b {
		byPath[e.Original] = e
	}
	for _, e := range a {
		other, ok := byPath[e.Original]
		if !ok || other != e {
			return false
		}
	}
	return true
}

// backupCheckoutFiles copies every approved blocker into a new timestamped
// folder, publishes it atomically, then removes the originals. A journal left
// by a crash is resumed by the next update instead of creating a second copy.
func backupCheckoutFiles(repo string, entries []backupEntry) (string, error) {
	if len(entries) == 0 {
		return "", nil
	}
	repoAbs, err := filepath.Abs(repo)
	if err != nil {
		return "", err
	}
	entries = append([]backupEntry(nil), entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Original < entries[j].Original })
	root := backupRootDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	var finalDir string
	err = withBackupLock(root, func() error {
		if err := recoverBackupLocked(root); err != nil {
			return err
		}
		for _, e := range entries {
			exists, match, err := entryMatchesOriginal(repoAbs, e)
			if err != nil {
				return err
			}
			if !exists || !match {
				return errBackupChanged
			}
		}
		now := backupNow()
		finalName, err := uniqueBackupName(root, checkoutBackupName(repoAbs)+"-"+now.Format("20060102-150405"))
		if err != nil {
			return err
		}
		finalDir = filepath.Join(root, finalName)
		staging, err := os.MkdirTemp(root, ".staging-")
		if err != nil {
			return err
		}
		published := false
		journalWritten := false
		defer func() {
			if !published {
				_ = removeBackupWork(staging)
			}
			if journalWritten && !published {
				_ = removeJournal(root)
			}
		}()

		filesDir := filepath.Join(staging, "files")
		if err := os.Mkdir(filesDir, 0o700); err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyBackupEntry(repoAbs, staging, e); err != nil {
				return err
			}
		}
		created := now.Format(time.RFC3339)
		manifest := backupManifest(repoAbs, created, entries)
		if err := writeNewFile(filepath.Join(staging, "manifest.yaml"), manifest, 0o600); err != nil {
			return err
		}
		if err := validateBackupFolder(staging, repoAbs, created, entries); err != nil {
			return err
		}
		if err := syncTree(staging); err != nil {
			return err
		}
		j := backupJournal{
			Version: backupJournalVersion,
			Repo:    repoAbs,
			Created: created,
			Staging: filepath.Base(staging),
			Final:   finalName,
			Entries: entries,
		}
		if err := writeBackupJournal(root, j); err != nil {
			return err
		}
		journalWritten = true
		if err := renameNoReplace(staging, finalDir); err != nil {
			return err
		}
		published = true
		if err := syncDir(root); err != nil {
			return err
		}

		return finishBackupMoves(root, finalDir, j, false)
	})
	if err != nil {
		if errors.Is(err, errBackupChanged) {
			return "", err
		}
		if finalDir != "" && backupExists(finalDir) {
			return finalDir, err
		}
		return "", err
	}
	return finalDir, nil
}

func writeBackupJournal(root string, j backupJournal) error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicFile(backupJournalPath(root), append(data, '\n'), 0o600)
}

func backupExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func copyBackupEntry(repo, staging string, e backupEntry) error {
	src, err := originalPath(repo, e.Original)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errBackupChanged
		}
		return err
	}
	dst := filepath.Join(staging, filepath.FromSlash(e.Backup))
	if !insideDir(staging, dst) {
		return fmt.Errorf("backup path outside folder: %s", e.Original)
	}
	info, err := os.Lstat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return errBackupChanged
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	switch e.Type {
	case "file":
		if !info.Mode().IsRegular() {
			return errBackupChanged
		}
		if err := copyRegularFile(src, dst, info.Mode().Perm(), info.ModTime()); err != nil {
			return err
		}
		sum, err := hashFile(dst)
		if err != nil {
			return err
		}
		if sum != e.SHA256 {
			return errBackupChanged
		}
	case "symlink":
		if info.Mode()&os.ModeSymlink == 0 {
			return errBackupChanged
		}
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if target != e.Link {
			return errBackupChanged
		}
		if err := os.Symlink(target, dst); err != nil {
			return err
		}
	case "directory":
		if !info.IsDir() {
			return errBackupChanged
		}
		children, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		if len(children) != 0 {
			return errBackupChanged
		}
		if err := os.Mkdir(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown backup entry type: %s", e.Type)
	}
	return nil
}

func copyRegularFile(src, dst string, mode os.FileMode, mtime time.Time) error {
	in, err := openBackupRegularFile(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		return errors.Join(err, out.Close())
	}
	cloned := false
	if _, err := in.Seek(0, io.SeekStart); err == nil {
		if err := unix.IoctlSetInt(int(out.Fd()), unix.FICLONE, int(in.Fd())); err == nil {
			cloned = true
		}
	}
	if !cloned {
		if _, err := in.Seek(0, io.SeekStart); err != nil {
			return fail(err)
		}
		if _, err := io.Copy(out, in); err != nil {
			return fail(err)
		}
	}
	if err := out.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, mtime, mtime)
	return nil
}

func backupManifest(repo, created string, entries []backupEntry) []byte {
	var b strings.Builder
	b.WriteString("version: 1\n")
	fmt.Fprintf(&b, "repo: %s\n", strconv.Quote(repo))
	fmt.Fprintf(&b, "created: %s\n", strconv.Quote(created))
	b.WriteString("files:\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "  - original: %s\n", strconv.Quote(filepath.Join(repo, filepath.FromSlash(e.Original))))
		fmt.Fprintf(&b, "    backup: %s\n", strconv.Quote(e.Backup))
		fmt.Fprintf(&b, "    type: %s\n", strconv.Quote(e.Type))
		if e.SHA256 != "" {
			fmt.Fprintf(&b, "    sha256: %s\n", strconv.Quote(e.SHA256))
		}
		if e.Link != "" {
			fmt.Fprintf(&b, "    link: %s\n", strconv.Quote(e.Link))
		}
	}
	return []byte(b.String())
}

func writeNewFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeAtomicFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".journal.tmp-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return syncDir(dir)
}

func syncTree(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		if d.Type().IsRegular() {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			err = f.Sync()
			closeErr := f.Close()
			if err != nil {
				return err
			}
			return closeErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, dir := range dirs {
		if err := syncDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	err = d.Sync()
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP) {
		return nil
	}
	return err
}

func uniqueBackupName(root, base string) (string, error) {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		_, err := os.Lstat(filepath.Join(root, name))
		if os.IsNotExist(err) {
			return name, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func claimPath(abs, staging string, index int) string {
	tag := strings.TrimPrefix(filepath.Base(staging), ".staging-")
	return filepath.Join(filepath.Dir(abs), fmt.Sprintf(".ryoku-backup-%s-%d", tag, index))
}

func renameNoReplace(old, new string) error {
	err := unix.Renameat2(unix.AT_FDCWD, old, unix.AT_FDCWD, new, unix.RENAME_NOREPLACE)
	if err == nil {
		return nil
	}
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.ENOTSUP) {
		return fmt.Errorf("safe rename without replacement is not supported: %w", err)
	}
	return err
}

func pruneSettledParents(repo, parent string) error {
	repo = filepath.Clean(repo)
	for dir := filepath.Clean(parent); dir != repo && insideDir(repo, dir); dir = filepath.Dir(dir) {
		if err := unix.Rmdir(dir); err != nil {
			break
		}
		if err := syncDir(filepath.Dir(dir)); err != nil {
			return err
		}
	}
	return nil
}

// restoreClaim puts a claimed entry back where it was, never over a newer one.
func restoreClaim(claim, abs string) error {
	if err := renameNoReplace(claim, abs); err != nil {
		return fmt.Errorf("the original changed after the backup; kept it at %s: %w", claim, err)
	}
	return syncDir(filepath.Dir(abs))
}

type backupMoveDeferred struct{ error }

func (e *backupMoveDeferred) Unwrap() error { return e.error }

// Only skip an environmental move failure when we never claimed the original
// or we successfully restored it. A stranded claim still needs the journal.
func deferBackupMove(err error) error {
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.EXDEV) ||
		errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.ENOSYS) {
		return &backupMoveDeferred{err}
	}
	return err
}

// settleOriginal checks the claim, then archives it without unlinking it: an
// in-place save after the check can still write to the original inode.
func settleOriginal(repo, final string, e backupEntry, staging string, index int) (removed, changed bool, err error) {
	abs, err := originalPath(repo, e.Original)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false, nil
		}
		return false, false, deferBackupMove(err)
	}
	claim := claimPath(abs, staging, index)
	retainedRel := path.Join("originals", e.Original)
	retained := filepath.Join(final, filepath.FromSlash(retainedRel))
	if _, err := originalPath(final, retainedRel); err == nil {
		if _, err := os.Lstat(retained); err == nil {
			// An interrupted run already moved this entry. Do not claim a new
			// checkout file, even if it has the same fingerprint.
			if _, err := os.Lstat(claim); !os.IsNotExist(err) {
				return false, false, fmt.Errorf("the backup already contains %s; inspect the checkout claim at %s", retained, claim)
			}
			return false, false, syncSettledMove(repo, abs, retained)
		} else if !os.IsNotExist(err) {
			return false, false, err
		}
	} else if !os.IsNotExist(err) {
		return false, false, err
	}
	if _, err := os.Lstat(claim); os.IsNotExist(err) {
		if err := renameNoReplace(abs, claim); os.IsNotExist(err) {
			return false, false, nil
		} else if err != nil {
			return false, false, deferBackupMove(err)
		}
	} else if err != nil {
		return false, false, deferBackupMove(err)
	}
	_, match, err := entryMatchesPath(claim, e)
	if err != nil || !match {
		err = errors.Join(err, restoreClaim(claim, abs))
		return false, err == nil, err
	}
	if err := retainClaim(final, retained, retainedRel, claim); err != nil {
		if restoreErr := restoreClaim(claim, abs); restoreErr != nil {
			return false, false, errors.Join(err, restoreErr)
		}
		return false, false, deferBackupMove(err)
	}
	return true, false, syncSettledMove(repo, abs, retained)
}

func syncSettledMove(repo, abs, retained string) error {
	parent := filepath.Dir(abs)
	if err := errors.Join(syncDir(filepath.Dir(retained)), syncDir(parent)); err != nil {
		return err
	}
	return pruneSettledParents(repo, parent)
}

func retainClaim(final, retained, retainedRel, claim string) error {
	parent := filepath.Dir(retained)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	if _, err := originalPath(final, retainedRel); err != nil {
		return err
	}
	for dir := parent; dir != final; dir = filepath.Dir(dir) {
		if err := syncDir(filepath.Dir(dir)); err != nil {
			return err
		}
	}
	if err := renameNoReplace(claim, retained); errors.Is(err, syscall.EXDEV) {
		return fmt.Errorf("checkout and backup are on different mounts: %w", err)
	} else {
		return err
	}
}

func displayItems(items []string) string {
	if len(items) == 0 {
		return ""
	}
	quoted := make([]string, len(items))
	for i, item := range items {
		q := strconv.Quote(item)
		if q[1:len(q)-1] != item || strings.TrimSpace(item) != item {
			item = q
		}
		quoted[i] = item
	}
	return strings.Join(quoted, "\n")
}
