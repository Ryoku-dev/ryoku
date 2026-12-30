package updater

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func backupFolders(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// publishTestBackup leaves the state of a crash right after the atomic rename:
// the published folder and journal exist, and the originals are still there.
func publishTestBackup(t *testing.T, repo string, paths []string) (root, final string, entries []backupEntry) {
	t.Helper()
	repoAbs, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	entries, err = inspectBlockers(repoAbs, paths)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Original < entries[j].Original })
	root = backupRootDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	staging, err := os.MkdirTemp(root, ".staging-")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := copyBackupEntry(repoAbs, staging, e); err != nil {
			t.Fatal(err)
		}
	}
	created := time.Now().Format(time.RFC3339)
	manifest := backupManifest(repoAbs, created, entries)
	if err := writeNewFile(filepath.Join(staging, "manifest.yaml"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	finalName, err := uniqueBackupName(root, checkoutBackupName(repoAbs)+"-20261228-120000")
	if err != nil {
		t.Fatal(err)
	}
	j := backupJournal{
		Version: backupJournalVersion,
		Repo:    repoAbs,
		Created: created,
		Staging: filepath.Base(staging),
		Final:   finalName,
		Entries: entries,
	}
	data, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(backupJournalPath(root), append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	final = filepath.Join(root, finalName)
	if err := os.Rename(staging, final); err != nil {
		t.Fatal(err)
	}
	return root, final, entries
}

func TestSyncChannelBacksUpEveryCollidingUntrackedKind(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{
		"app/new.qml": "upstream\n",
		"ignored.bin": "upstream ignored\n",
		"link":        "upstream link\n",
		"empty":       "upstream empty\n",
	})
	writeFile(t, filepath.Join(work, ".git/info/exclude"), "ignored.bin\n")
	writeFile(t, filepath.Join(work, "note"), "local edit\n")
	writeFile(t, filepath.Join(work, "app/new.qml"), "mine\n")
	writeFile(t, filepath.Join(work, "ignored.bin"), "mine ignored\n")
	writeFile(t, filepath.Join(work, "keep.txt"), "unrelated\n")
	if err := os.Symlink("app/new.qml", filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	seen := acceptUntrackedConsentRecording(t)
	wantHead := strings.TrimSpace(mustGit(t, work, "rev-parse", "refs/remotes/origin/main"))

	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatalf("syncChannel: %v", err)
	}
	wantListed := []string{"app/new.qml", "empty", "ignored.bin", "link"}
	if strings.Join(*seen, ",") != strings.Join(wantListed, ",") {
		t.Errorf("consent listed %q, want %q", *seen, wantListed)
	}
	if head := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD")); head != wantHead {
		t.Errorf("HEAD = %s, want %s", head, wantHead)
	}
	for path, want := range map[string]string{
		"app/new.qml": "upstream\n",
		"ignored.bin": "upstream ignored\n",
		"link":        "upstream link\n",
		"empty":       "upstream empty\n",
		"keep.txt":    "unrelated\n",
		"note":        "local edit\n",
	} {
		if body, err := os.ReadFile(filepath.Join(work, path)); err != nil || string(body) != want {
			t.Errorf("%s = %q, %v; want %q", path, body, err, want)
		}
	}
	if info, err := os.Lstat(filepath.Join(work, "link")); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Errorf("upstream link is not a regular file: %v, %v", info, err)
	}

	root := backupRootDir()
	folders := backupFolders(t, root)
	if len(folders) != 1 {
		t.Fatalf("backup folders = %v, want one", folders)
	}
	pattern := `^` + regexp.QuoteMeta(filepath.Base(work)) + `-\d{8}-\d{6}$`
	if !regexp.MustCompile(pattern).MatchString(folders[0]) {
		t.Errorf("backup folder %q does not match %s", folders[0], pattern)
	}
	backupDir := filepath.Join(root, folders[0])
	workAbs, err := filepath.Abs(work)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(backupDir, "files", "app", "new.qml")); err != nil || string(body) != "mine\n" {
		t.Errorf("backup app/new.qml = %q, %v", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(backupDir, "files", "ignored.bin")); err != nil || string(body) != "mine ignored\n" {
		t.Errorf("backup ignored.bin = %q, %v", body, err)
	}
	if target, err := os.Readlink(filepath.Join(backupDir, "files", "link")); err != nil || target != "app/new.qml" {
		t.Errorf("backup link = %q, %v", target, err)
	}
	if info, err := os.Lstat(filepath.Join(backupDir, "files", "empty")); err != nil || !info.IsDir() {
		t.Errorf("backup empty = %v, %v; want a directory", info, err)
	}
	for _, path := range []string{"keep.txt", "note"} {
		if _, err := os.Lstat(filepath.Join(backupDir, "files", path)); !os.IsNotExist(err) {
			t.Errorf("backup contains %s that was not in the way: %v", path, err)
		}
	}
	sum, err := hashFile(filepath.Join(backupDir, "files", "app", "new.qml"))
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(backupDir, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := string(manifestBytes)
	for _, want := range []string{
		"version: 1\n",
		"repo: " + strconv.Quote(workAbs) + "\n",
		"original: " + strconv.Quote(filepath.Join(workAbs, "app", "new.qml")) + "\n",
		"backup: " + strconv.Quote("files/app/new.qml") + "\n",
		"type: " + strconv.Quote("file") + "\n",
		"sha256: " + strconv.Quote(sum) + "\n",
		"type: " + strconv.Quote("symlink") + "\n",
		"link: " + strconv.Quote("app/new.qml") + "\n",
		"type: " + strconv.Quote("directory") + "\n",
	} {
		if !strings.Contains(manifest, want) {
			t.Errorf("manifest missing %q:\n%s", want, manifest)
		}
	}
	if strings.Contains(manifest, "keep.txt") || strings.Contains(manifest, "note") {
		t.Errorf("manifest lists a path that stayed behind:\n%s", manifest)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal left behind after a completed backup: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".staging-") || strings.HasPrefix(e.Name(), ".journal.tmp-") {
			t.Errorf("leftover transaction file %s", e.Name())
		}
	}
}

func TestBackupPreservesUnusualFilename(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	name := "odd \"name\"\n雪"
	writeFile(t, filepath.Join(repo, name), "local\n")
	entries, err := inspectBlockers(repo, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	final, err := backupCheckoutFiles(repo, entries)
	if err != nil {
		t.Fatalf("backupCheckoutFiles: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", name)); err != nil || string(body) != "local\n" {
		t.Errorf("backup file = %q, %v", body, err)
	}
	manifest, err := os.ReadFile(filepath.Join(final, "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	repoAbs, _ := filepath.Abs(repo)
	if !strings.Contains(string(manifest), "original: "+strconv.Quote(filepath.Join(repoAbs, name))+"\n") {
		t.Errorf("manifest did not quote the unusual path:\n%s", manifest)
	}
	if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
		t.Errorf("original still exists after backup: %v", err)
	}
	if _, err := os.Lstat(backupJournalPath(backupRootDir())); !os.IsNotExist(err) {
		t.Errorf("journal left behind: %v", err)
	}
}

func TestBackupRefusesChangedOriginalBeforePublishing(t *testing.T) {
	for _, kind := range []string{"file", "directory"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo := t.TempDir()
			path := "thing"
			if kind == "file" {
				writeFile(t, filepath.Join(repo, path), "approved\n")
			} else if err := os.MkdirAll(filepath.Join(repo, path), 0o755); err != nil {
				t.Fatal(err)
			}
			entries, err := inspectBlockers(repo, []string{path})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "file" {
				writeFile(t, filepath.Join(repo, path), "changed later\n")
			} else {
				writeFile(t, filepath.Join(repo, path, "new"), "changed later\n")
			}
			final, err := backupCheckoutFiles(repo, entries)
			if !errors.Is(err, errBackupChanged) || final != "" {
				t.Fatalf("backupCheckoutFiles = %q, %v; want errBackupChanged and no backup", final, err)
			}
			if got := backupFolders(t, backupRootDir()); len(got) != 0 {
				t.Errorf("backup folders = %v, want none published", got)
			}
			if _, err := os.Lstat(backupJournalPath(backupRootDir())); !os.IsNotExist(err) {
				t.Errorf("journal left behind: %v", err)
			}
		})
	}
}

func TestInspectBlockersRefusesUnsafeAndSpecialPaths(t *testing.T) {
	repo := t.TempDir()
	for _, path := range []string{".git/config", "../outside", "/tmp/outside", "a/../b", ""} {
		if _, err := inspectBlockers(repo, []string{path}); err == nil {
			t.Errorf("inspectBlockers(%q) accepted an unsafe path", path)
		}
	}
	fifo := filepath.Join(repo, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err == nil {
		if _, err := inspectBlockers(repo, []string{"pipe"}); err == nil {
			t.Error("inspectBlockers accepted a FIFO")
		}
	}
	writeFile(t, filepath.Join(repo, "dir", "file"), "x\n")
	if _, err := inspectBlockers(repo, []string{"dir"}); err == nil {
		t.Error("inspectBlockers accepted a non-empty directory")
	}
}

func TestInspectBlockersRefusesSymlinkedParent(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(outside, "file"), "outside\n")
	if err := os.Symlink(outside, filepath.Join(repo, "dir")); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectBlockers(repo, []string{"dir/file"}); err == nil {
		t.Fatal("inspection followed a symlinked parent")
	}
	entries, err := inspectBlockers(repo, []string{"dir"})
	if err != nil || len(entries) != 1 || entries[0].Type != "symlink" || entries[0].Link != outside {
		t.Fatalf("leaf symlink inspection = %+v, %v", entries, err)
	}
}

func TestCopyRegularFileRefusesSymlinkSource(t *testing.T) {
	dir := t.TempDir()
	target, src, dst := filepath.Join(dir, "target"), filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	writeFile(t, target, "not the approved source\n")
	if err := os.Symlink(target, src); err != nil {
		t.Fatal(err)
	}
	if err := copyRegularFile(src, dst, 0o600, time.Now()); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("copyRegularFile = %v; want ELOOP", err)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Errorf("copy created a destination: %v", err)
	}
	if _, err := hashFile(src); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("hashFile = %v; want ELOOP", err)
	}
}

func TestRecoveryFinishesPublishedBackupAndSkipsChangedFiles(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "unchanged\n")
	writeFile(t, filepath.Join(repo, "b"), "original b\n")
	if err := os.Symlink("a", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, final, _ := publishTestBackup(t, repo, []string{"a", "b", "empty", "link"})
	writeFile(t, filepath.Join(repo, "b"), "edited after backup\n")
	stale := filepath.Join(root, ".staging-crashed")
	writeFile(t, filepath.Join(stale, "files", "junk"), "stale\n")
	writeFile(t, filepath.Join(root, ".journal.tmp-crashed"), "stale\n")

	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	for _, path := range []string{"a", "empty", "link"} {
		if _, err := os.Lstat(filepath.Join(repo, path)); !os.IsNotExist(err) {
			t.Errorf("%s still in checkout after recovery: %v", path, err)
		}
	}
	if body, err := os.ReadFile(filepath.Join(repo, "b")); err != nil || string(body) != "edited after backup\n" {
		t.Errorf("changed b = %q, %v; want it left in the checkout", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "a")); err != nil || string(body) != "unchanged\n" {
		t.Errorf("published backup a = %q, %v", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "b")); err != nil || string(body) != "original b\n" {
		t.Errorf("published backup b = %q, %v", body, err)
	}
	if _, err := os.Lstat(filepath.Join(final, "manifest.yaml")); err != nil {
		t.Errorf("published manifest missing: %v", err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal not cleared: %v", err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Errorf("stale staging not removed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".journal.tmp-crashed")); !os.IsNotExist(err) {
		t.Errorf("stale journal temp not removed: %v", err)
	}
}

func TestRecoveryFinishesOtherMovesAndAllowsUpdatePastReadOnlyBlocker(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can rename files in a read-only directory")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"note": "updated"})
	locked := filepath.Join(repo, "a-locked")
	blocker := filepath.Join(locked, "local.txt")
	writeFile(t, blocker, "local")
	writeFile(t, filepath.Join(repo, "z-movable"), "movable")
	root, final, _ := publishTestBackup(t, repo, []string{"a-locked/local.txt", "z-movable"})
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	var err error
	log := captureUpdaterOutput(t, func() { err = syncChannel(repo, "main", "origin/main") })
	if err != nil {
		t.Fatalf("unrelated update stopped: %v", err)
	}
	if !strings.Contains(log, blocker) || !strings.Contains(log, "move it out of the checkout manually") {
		t.Errorf("missing path or instructions in log: %s", log)
	}
	for name, want := range map[string]string{
		blocker: "local", filepath.Join(repo, "note"): "updated", filepath.Join(final, "originals", "z-movable"): "movable",
	} {
		if body, err := os.ReadFile(name); err != nil || string(body) != want {
			t.Errorf("%s = %q, %v; want %q", name, body, err, want)
		}
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("completed journal not cleared: %v", err)
	}
}

// a folder we can't look into must not wedge every later update
func TestRecoveryAllowsUpdatePastUnsearchableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can search any directory")
	}
	for _, locked := range []string{"a", "a/b"} {
		t.Run(locked, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"note": "updated"})
			blocker := filepath.Join(repo, "a", "b", "local.txt")
			writeFile(t, blocker, "local")
			root, _, _ := publishTestBackup(t, repo, []string{"a/b/local.txt"})
			dir := filepath.Join(repo, locked)
			if err := os.Chmod(dir, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			var err error
			log := captureUpdaterOutput(t, func() { err = syncChannel(repo, "main", "origin/main") })
			if err != nil {
				t.Fatalf("unrelated update stopped: %v", err)
			}
			if !strings.Contains(log, blocker) {
				t.Errorf("missing path in log: %s", log)
			}
			if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
				t.Errorf("journal not cleared: %v", err)
			}
			_ = os.Chmod(dir, 0o755)
			if body, err := os.ReadFile(blocker); err != nil || string(body) != "local" {
				t.Errorf("blocker = %q, %v", body, err)
			}
		})
	}
}

func TestRecoveryRefusesCorruptPublishedBackup(t *testing.T) {
	for _, mode := range []string{"changed backup", "missing manifest", "changed manifest"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo := t.TempDir()
			writeFile(t, filepath.Join(repo, "a"), "original\n")
			root, final, _ := publishTestBackup(t, repo, []string{"a"})
			switch mode {
			case "changed backup":
				writeFile(t, filepath.Join(final, "files", "a"), "tampered\n")
			case "missing manifest":
				if err := os.Remove(filepath.Join(final, "manifest.yaml")); err != nil {
					t.Fatal(err)
				}
			case "changed manifest":
				writeFile(t, filepath.Join(final, "manifest.yaml"), "version: 1\nrepo: elsewhere\n")
			}
			if err := recoverCheckoutBackup(); err != nil {
				t.Fatalf("recoverCheckoutBackup: %v", err)
			}
			if body, err := os.ReadFile(filepath.Join(repo, "a")); err != nil || string(body) != "original\n" {
				t.Errorf("original = %q, %v; a corrupt backup must not delete it", body, err)
			}
			if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
				t.Errorf("journal not quarantined: %v", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			quarantined := false
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".journal.corrupt-") {
					quarantined = true
				}
			}
			if !quarantined {
				t.Errorf("no quarantined journal in %v", entries)
			}
		})
	}
}

func TestRecoveryDropsUnpublishedStagingAndKeepsOriginals(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "original\n")
	root := backupRootDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	staging, err := os.MkdirTemp(root, ".staging-")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(staging, "files", "a"), "original\n")
	entries, err := inspectBlockers(repo, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	j := backupJournal{
		Version: backupJournalVersion,
		Repo:    repo,
		Created: "2026-12-28T12:00:00Z",
		Staging: filepath.Base(staging),
		Final:   checkoutBackupName(repo) + "-20261228-120000",
		Entries: entries,
	}
	data, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(backupJournalPath(root), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(repo, "a")); err != nil || string(body) != "original\n" {
		t.Errorf("original = %q, %v; unpublished backup must leave it", body, err)
	}
	if _, err := os.Lstat(staging); !os.IsNotExist(err) {
		t.Errorf("unpublished staging not removed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, j.Final)); !os.IsNotExist(err) {
		t.Errorf("unpublished backup folder appeared: %v", err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal not cleared: %v", err)
	}
}

func TestRecoveryQuarantinesMalformedJournal(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := backupRootDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupJournalPath(root), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("malformed journal not moved aside: %v", err)
	}
}

func TestBackupLockRejectsConcurrentTransaction(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := backupRootDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(root, backupLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
	})
	if err := os.MkdirAll(filepath.Join(root, ".staging-busy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := recoverCheckoutBackup(); err == nil || !strings.Contains(err.Error(), "Another update") {
		t.Errorf("recover under lock = %v, want lock refusal", err)
	}
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "local\n")
	entries, err := inspectBlockers(repo, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backupCheckoutFiles(repo, entries); err == nil || !strings.Contains(err.Error(), "Another update") {
		t.Errorf("backup under lock = %v, want lock refusal", err)
	}
	if body, err := os.ReadFile(filepath.Join(repo, "a")); err != nil || string(body) != "local\n" {
		t.Errorf("locked backup changed the original: %q, %v", body, err)
	}
}

func TestSyncChannelRecoveryAvoidsDuplicateBackup(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"blocked": "upstream\n"})
	writeFile(t, filepath.Join(work, "blocked"), "local\n")
	root, final, _ := publishTestBackup(t, work, []string{"blocked"})
	wantHead := strings.TrimSpace(mustGit(t, work, "rev-parse", "refs/remotes/origin/main"))
	prev := consentUntracked
	consentUntracked = func(string, string, []string) bool {
		t.Error("asked to back up a file recovery already backed up")
		return false
	}
	t.Cleanup(func() { consentUntracked = prev })

	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatalf("syncChannel: %v", err)
	}
	if head := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD")); head != wantHead {
		t.Errorf("HEAD = %s, want %s", head, wantHead)
	}
	if body, err := os.ReadFile(filepath.Join(work, "blocked")); err != nil || string(body) != "upstream\n" {
		t.Errorf("blocked in checkout = %q, %v; want the upstream copy", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "blocked")); err != nil || string(body) != "local\n" {
		t.Errorf("recovered backup = %q, %v", body, err)
	}
	if folders := backupFolders(t, root); len(folders) != 1 {
		t.Errorf("backup folders = %v, want only the recovered one", folders)
	}
}

func TestSyncChannelRecoveryLeavesChangedBlockerForFreshConsent(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"blocked": "upstream\n"})
	writeFile(t, filepath.Join(work, "blocked"), "local\n")
	root, final, _ := publishTestBackup(t, work, []string{"blocked"})
	before := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(work, "blocked"), "changed after backup\n")
	var listed []string
	prevUntracked, prevStash := consentUntracked, consentStash
	consentUntracked = func(_ string, _ string, files []string) bool {
		listed = append([]string(nil), files...)
		return false
	}
	consentStash = func(string, string, []string) bool {
		t.Error("stash consent asked without untracked consent")
		return false
	}
	t.Cleanup(func() { consentUntracked, consentStash = prevUntracked, prevStash })

	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatalf("syncChannel: %v", err)
	}
	if len(listed) != 1 || listed[0] != "blocked" {
		t.Errorf("fresh consent listed %q, want [blocked]", listed)
	}
	if body, err := os.ReadFile(filepath.Join(work, "blocked")); err != nil || string(body) != "changed after backup\n" {
		t.Errorf("changed blocker = %q, %v; want it left for fresh consent", body, err)
	}
	if head := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD")); head != before {
		t.Errorf("HEAD moved to %s without fresh consent for %s", head, before)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "blocked")); err != nil || string(body) != "local\n" {
		t.Errorf("published backup = %q, %v", body, err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal not cleared: %v", err)
	}
}

func TestDisplayItemsQuotesUnsafeNames(t *testing.T) {
	got := displayItems([]string{"plain", "with space", "bad\nline", " leading"})
	want := "plain\nwith space\n\"bad\\nline\"\n\" leading\""
	if got != want {
		t.Errorf("displayItems = %q, want %q", got, want)
	}
}

func TestSyncChannelBlockerChangeWhileWaitingStopsBeforeBackup(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"blocked": "upstream\n"})
	writeFile(t, filepath.Join(work, "blocked"), "approved\n")
	before := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD"))
	prev := consentUntracked
	consentUntracked = func(string, string, []string) bool {
		writeFile(t, filepath.Join(work, "blocked"), "changed while waiting\n")
		return true
	}
	t.Cleanup(func() { consentUntracked = prev })

	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatalf("syncChannel: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(work, "blocked")); err != nil || string(body) != "changed while waiting\n" {
		t.Errorf("blocked = %q, %v; want the later content left in place", body, err)
	}
	if head := strings.TrimSpace(mustGit(t, work, "rev-parse", "HEAD")); head != before {
		t.Errorf("HEAD moved to %s without a fresh review", head)
	}
	if folders := backupFolders(t, backupRootDir()); len(folders) != 0 {
		t.Errorf("backup folders = %v, want none before consent covers current content", folders)
	}
}

func TestBackupNameRetriesWithNumericSuffix(t *testing.T) {
	root := t.TempDir()
	base := "repo-20261228-120000"
	for _, name := range []string{base, base + "-1"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, err := uniqueBackupName(root, base)
	if err != nil {
		t.Fatal(err)
	}
	if got != base+"-2" {
		t.Errorf("uniqueBackupName = %q, want %q", got, base+"-2")
	}
}

func TestBackupPreservesFileModeAndModTime(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	src := filepath.Join(repo, "script.sh")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o751); err != nil {
		t.Fatal(err)
	}
	wantTime := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	if err := os.Chtimes(src, wantTime, wantTime); err != nil {
		t.Fatal(err)
	}
	entries, err := inspectBlockers(repo, []string{"script.sh"})
	if err != nil {
		t.Fatal(err)
	}
	final, err := backupCheckoutFiles(repo, entries)
	if err != nil {
		t.Fatalf("backupCheckoutFiles: %v", err)
	}
	info, err := os.Stat(filepath.Join(final, "files", "script.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o751 {
		t.Errorf("mode = %o, want 751", info.Mode().Perm())
	}
	if !info.ModTime().Equal(wantTime) {
		t.Errorf("mtime = %v, want %v", info.ModTime(), wantTime)
	}
}

func TestValidJournalRequiresEntryFingerprint(t *testing.T) {
	good := func() *backupJournal {
		return &backupJournal{
			Version: backupJournalVersion,
			Repo:    filepath.Join(t.TempDir(), "repo"),
			Created: "2026-12-28T12:00:00Z",
			Staging: ".staging-test",
			Final:   "repo-20261228-120000",
			Entries: []backupEntry{{
				Original: "a", Backup: "files/a", Type: "file", SHA256: strings.Repeat("a", 64),
			}},
		}
	}
	if !validJournal(good()) {
		t.Fatal("valid file journal was rejected")
	}
	cases := map[string]func(*backupJournal){
		"file without digest": func(j *backupJournal) { j.Entries[0].SHA256 = "" },
		"file short digest":   func(j *backupJournal) { j.Entries[0].SHA256 = strings.Repeat("a", 63) },
		"file uppercase":      func(j *backupJournal) { j.Entries[0].SHA256 = strings.Repeat("A", 64) },
		"file bad hex":        func(j *backupJournal) { j.Entries[0].SHA256 = strings.Repeat("z", 64) },
		"file with link":      func(j *backupJournal) { j.Entries[0].Link = "a" },
		"symlink without link": func(j *backupJournal) {
			j.Entries[0] = backupEntry{Original: "l", Backup: "files/l", Type: "symlink"}
		},
		"symlink with digest": func(j *backupJournal) {
			j.Entries[0] = backupEntry{Original: "l", Backup: "files/l", Type: "symlink", Link: "a", SHA256: strings.Repeat("a", 64)}
		},
		"directory with link": func(j *backupJournal) {
			j.Entries[0] = backupEntry{Original: "d", Backup: "files/d", Type: "directory", Link: "a"}
		},
		"duplicate entry": func(j *backupJournal) {
			j.Entries = append(j.Entries, j.Entries[0])
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			j := good()
			mutate(j)
			if validJournal(j) {
				t.Errorf("validJournal accepted %+v", j.Entries)
			}
		})
	}
}

func TestRecoveryRefusesSymlinkedCheckoutOrParent(t *testing.T) {
	t.Run("checkout", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		parent := t.TempDir()
		repo := filepath.Join(parent, "repo")
		writeFile(t, filepath.Join(repo, "a"), "local\n")
		_, final, _ := publishTestBackup(t, repo, []string{"a"})
		moved := filepath.Join(parent, "moved")
		if err := os.Rename(repo, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, repo); err != nil {
			t.Fatal(err)
		}
		if err := recoverCheckoutBackup(); err == nil {
			t.Fatal("recovery followed a symlinked checkout")
		}
		if body, err := os.ReadFile(filepath.Join(moved, "a")); err != nil || string(body) != "local\n" {
			t.Fatalf("moved file = %q, %v; want it untouched", body, err)
		}
		if body, err := os.ReadFile(filepath.Join(final, "files", "a")); err != nil || string(body) != "local\n" {
			t.Fatalf("backup file = %q, %v", body, err)
		}
	})
	t.Run("parent", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		parent := t.TempDir()
		repo := filepath.Join(parent, "repo")
		writeFile(t, filepath.Join(repo, "dir", "file"), "local\n")
		_, _, _ = publishTestBackup(t, repo, []string{"dir/file"})
		moved := filepath.Join(parent, "moved")
		if err := os.Rename(filepath.Join(repo, "dir"), moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, filepath.Join(repo, "dir")); err != nil {
			t.Fatal(err)
		}
		if err := recoverCheckoutBackup(); err == nil {
			t.Fatal("recovery followed a symlinked parent")
		}
		if body, err := os.ReadFile(filepath.Join(moved, "file")); err != nil || string(body) != "local\n" {
			t.Fatalf("moved file = %q, %v; want it untouched", body, err)
		}
	})
}

func TestRecoveryArchivesVerifiedClaimButKeepsNewOriginal(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "original\n")
	root, final, _ := publishTestBackup(t, repo, []string{"a"})
	var j backupJournal
	data, err := os.ReadFile(backupJournalPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &j); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(repo, "a")
	claim := claimPath(abs, j.Staging, 0)
	if err := os.Rename(abs, claim); err != nil {
		t.Fatal(err)
	}
	writeFile(t, abs, "new save\n")

	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	if body, err := os.ReadFile(abs); err != nil || string(body) != "new save\n" {
		t.Fatalf("new save = %q, %v; want it kept", body, err)
	}
	if _, err := os.Lstat(claim); !os.IsNotExist(err) {
		t.Errorf("claim left behind: %v", err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "a")); err != nil || string(body) != "original\n" {
		t.Errorf("backup = %q, %v", body, err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal left behind: %v", err)
	}
}

func TestRecoveryRetainsOriginalForOpenWriter(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "original\n")
	root, final, _ := publishTestBackup(t, repo, []string{"a"})
	var j backupJournal
	data, err := os.ReadFile(backupJournalPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &j); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(repo, "a")
	claim := claimPath(abs, j.Staging, 0)
	if err := os.Rename(abs, claim); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(claim, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	if _, err := os.Lstat(abs); !os.IsNotExist(err) {
		t.Fatalf("checkout blocker still present: %v", err)
	}
	if _, err := os.Lstat(claim); !os.IsNotExist(err) {
		t.Errorf("claim left behind: %v", err)
	}
	if err := writer.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteString("saved later\n"); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "originals", "a")); err != nil || string(body) != "saved later\n" {
		t.Fatalf("open writer save = %q, %v; want the original inode kept", body, err)
	}
	if body, err := os.ReadFile(filepath.Join(final, "files", "a")); err != nil || string(body) != "original\n" {
		t.Fatalf("verified snapshot = %q, %v; want the approved bytes", body, err)
	}
}

func TestRecoveryDoesNotReclaimAlreadyArchivedPath(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	abs := filepath.Join(repo, "a")
	writeFile(t, abs, "original\n")
	root, final, _ := publishTestBackup(t, repo, []string{"a"})
	retained := filepath.Join(final, "originals", "a")
	if err := os.Mkdir(filepath.Dir(retained), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(abs, retained); err != nil {
		t.Fatal(err)
	}
	writeFile(t, abs, "original\n") // An independent save with the same fingerprint.
	if err := recoverCheckoutBackup(); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(abs); err != nil || string(body) != "original\n" {
		t.Fatalf("replacement = %q, %v; want it left in the checkout", body, err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal left behind: %v", err)
	}
}

func TestRenameNoReplacePreservesBothPaths(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	writeFile(t, src, "claim")
	writeFile(t, dst, "new save")
	if err := renameNoReplace(src, dst); !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("renameNoReplace = %v; want EEXIST", err)
	}
	for name, want := range map[string]string{src: "claim", dst: "new save"} {
		if body, err := os.ReadFile(name); err != nil || string(body) != want {
			t.Errorf("%s = %q, %v; want %q", name, body, err, want)
		}
	}
}

func TestDeferBackupMoveRecognizesUnsupportedRename(t *testing.T) {
	for _, err := range []error{
		syscall.EINVAL, syscall.ENOSYS, syscall.ENOTSUP, syscall.EXDEV, syscall.EROFS, os.ErrPermission,
	} {
		var deferred *backupMoveDeferred
		if got := deferBackupMove(err); !errors.As(got, &deferred) {
			t.Errorf("deferBackupMove(%v) = %v; want deferred", err, got)
		}
	}
}

func TestRecoveryUpgradesLegacyJournalBeforeResuming(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	abs := filepath.Join(repo, "a")
	writeFile(t, abs, "original\n")
	root, _, _ := publishTestBackup(t, repo, []string{"a"})
	var j backupJournal
	data, err := os.ReadFile(backupJournalPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &j); err != nil {
		t.Fatal(err)
	}
	j.Version = 1
	if err := writeBackupJournal(root, j); err != nil {
		t.Fatal(err)
	}
	claim := claimPath(abs, j.Staging, 0)
	writeFile(t, claim, "modified claim\n")
	if err := recoverCheckoutBackup(); !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("recovery = %v; want it to leave both conflicting files", err)
	}
	data, err = os.ReadFile(backupJournalPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &j); err != nil || j.Version != backupJournalVersion {
		t.Fatalf("resumable journal version = %d, %v; want %d", j.Version, err, backupJournalVersion)
	}
}

func TestRecoveryRestoresChangedClaim(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "a"), "original\n")
	root, _, _ := publishTestBackup(t, repo, []string{"a"})
	var j backupJournal
	data, err := os.ReadFile(backupJournalPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &j); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(repo, "a")
	claim := claimPath(abs, j.Staging, 0)
	if err := os.Rename(abs, claim); err != nil {
		t.Fatal(err)
	}
	writeFile(t, claim, "edited after claim\n")

	if err := recoverCheckoutBackup(); err != nil {
		t.Fatalf("recoverCheckoutBackup: %v", err)
	}
	if body, err := os.ReadFile(abs); err != nil || string(body) != "edited after claim\n" {
		t.Fatalf("restored file = %q, %v; want the later content kept", body, err)
	}
	if _, err := os.Lstat(claim); !os.IsNotExist(err) {
		t.Errorf("claim left behind: %v", err)
	}
	if _, err := os.Lstat(backupJournalPath(root)); !os.IsNotExist(err) {
		t.Errorf("journal left behind: %v", err)
	}
}
