package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func checkoutForUpdate(t *testing.T, base, upstream map[string]string) string {
	t.Helper()
	work := t.TempDir()
	mustGit(t, work, "init", "-b", "main")
	for name, body := range base {
		writeFile(t, filepath.Join(work, name), body)
	}
	mustGit(t, work, "add", "-A")
	mustGit(t, work, "commit", "-m", "base")
	mustGit(t, work, "checkout", "-b", "upstream")
	for name, body := range upstream {
		if body == "" {
			if err := os.Remove(filepath.Join(work, name)); err != nil {
				t.Fatal(err)
			}
		} else {
			writeFile(t, filepath.Join(work, name), body)
		}
	}
	mustGit(t, work, "add", "-A")
	mustGit(t, work, "commit", "-m", "upstream")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", "HEAD")
	mustGit(t, work, "checkout", "main")
	return work
}

func TestSyncChannelDoesNotFlattenIndex(t *testing.T) {
	for _, body := range []string{"base", "working"} {
		t.Run(body, func(t *testing.T) {
			work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"other": "incoming"})
			writeFile(t, filepath.Join(work, "note"), "staged")
			mustGit(t, work, "add", "note")
			writeFile(t, filepath.Join(work, "note"), body)
			head := mustGit(t, work, "rev-parse", "HEAD")
			acceptConsent(t)
			if err := syncChannel(work, "main", "origin/main"); err != nil {
				t.Fatal(err)
			}
			if got := mustGit(t, work, "show", ":note"); got != "staged" {
				t.Errorf("index = %q, staged version lost", got)
			}
			if data, _ := os.ReadFile(filepath.Join(work, "note")); string(data) != body {
				t.Errorf("working copy = %q, want %q", data, body)
			}
			if mustGit(t, work, "rev-parse", "HEAD") != head || mustGit(t, work, "stash", "list") != "" {
				t.Fatal("ambiguous checkout was moved or stashed")
			}
		})
	}
}

func TestSyncChannelConsentExpiresWithEdits(t *testing.T) {
	for _, mode := range []string{"same path", "new path", "second prompt"} {
		t.Run(mode, func(t *testing.T) {
			work := checkoutForUpdate(t, map[string]string{"note": "base", "other": "base"}, map[string]string{"note": "incoming"})
			writeFile(t, filepath.Join(work, "note"), "first edit")
			head := mustGit(t, work, "rev-parse", "HEAD")
			acceptConsent(t)
			path := "note"
			if mode == "new path" {
				path = "other"
			}
			change := func(string, string, []string) bool {
				writeFile(t, filepath.Join(work, path), "later edit")
				return true
			}
			if mode == "second prompt" {
				consentOverlap = change
			} else {
				consentStash = change
			}
			if err := syncChannel(work, "main", "origin/main"); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(filepath.Join(work, path)); string(data) != "later edit" {
				t.Errorf("later edit = %q", data)
			}
			if mustGit(t, work, "rev-parse", "HEAD") != head || mustGit(t, work, "stash", "list") != "" {
				t.Fatal("the question did not cover the changes that were moved")
			}
		})
	}
}

func TestSyncChannelLiteralPathsAndDeletedFiles(t *testing.T) {
	name := " :(glob)*\n雪 "
	magic := ":(glob)*"
	work := checkoutForUpdate(t, map[string]string{name: "base", magic: "base", "gone": "base", "keep": "base", "local": "base"},
		map[string]string{name: "incoming", magic: "incoming", "gone": ""})
	writeFile(t, filepath.Join(work, "keep"), "earlier")
	mustGit(t, work, "stash", "push", "-m", "own work")
	prior := mustGit(t, work, "rev-parse", "refs/stash")
	for _, path := range []string{name, magic, "gone", "keep"} {
		writeFile(t, filepath.Join(work, path), "local")
	}
	if err := os.Remove(filepath.Join(work, "local")); err != nil {
		t.Fatal(err)
	}
	_, named := acceptConsentRecording(t)
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*named, []string{name, magic, "gone"}) {
		t.Errorf("overlaps = %q", *named)
	}
	for _, path := range []string{name, magic} {
		if body, _ := os.ReadFile(filepath.Join(work, path)); string(body) != "incoming" {
			t.Errorf("%q = %q, want upstream", path, body)
		}
		if got := mustGit(t, work, "show", "stash@{0}:"+path); got != "local" {
			t.Errorf("lost %q in stash", path)
		}
	}
	for _, path := range []string{"gone", "local"} {
		if _, err := os.Lstat(filepath.Join(work, path)); !os.IsNotExist(err) {
			t.Errorf("deletion of %q not preserved", path)
		}
	}
	if body, _ := os.ReadFile(filepath.Join(work, "keep")); string(body) != "local" {
		t.Errorf("unrelated work lost: %q", body)
	}
	if mustGit(t, work, "rev-parse", "stash@{1}") != prior || mustGit(t, work, "ls-files", "-u") != "" {
		t.Fatal("previous stash changed or unmerged index left behind")
	}
	if strings.ContainsAny(previewPaths(*named, 4), "\n\r") {
		t.Fatal("filename injected a line into the prompt")
	}
}

func TestSyncChannelDivergenceProtectsUntracked(t *testing.T) {
	for _, path := range []string{"new", "new/file", "blocked"} {
		t.Run(path, func(t *testing.T) {
			work := checkoutForUpdate(t, map[string]string{"base": "base"}, map[string]string{"new": "upstream", "blocked/file": "upstream"})
			writeFile(t, filepath.Join(work, "local"), "local")
			mustGit(t, work, "add", "local")
			mustGit(t, work, "commit", "-m", "local change")
			writeFile(t, filepath.Join(work, path), "keep")
			if path != "new" {
				writeFile(t, filepath.Join(work, ".git/info/exclude"), "new/\nblocked\n")
			}
			before := mustGit(t, work, "rev-parse", "HEAD")
			prev := consentUntracked
			consentUntracked = func(string, string, []string) bool { return false }
			t.Cleanup(func() { consentUntracked = prev })
			if err := syncChannel(work, "main", "origin/main"); err != nil {
				t.Fatalf("syncChannel: %v", err)
			}
			if b, _ := os.ReadFile(filepath.Join(work, path)); string(b) != "keep" || before != mustGit(t, work, "rev-parse", "HEAD") {
				t.Errorf("untracked file lost or checkout changed: %q", b)
			}
		})
	}
}

func TestSyncChannelUntrackedConsentListsEveryBlocker(t *testing.T) {
	// The prompt is the only notice before files move, so no path may be
	// traded for a count.
	for _, count := range []int{1, 5} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			inTheWay := make([]string, count)
			upstream := map[string]string{}
			for i := range inTheWay {
				inTheWay[i] = fmt.Sprintf("way%d", i+1)
				upstream[inTheWay[i]] = "upstream"
			}
			work := checkoutForUpdate(t, map[string]string{"note": "base"}, upstream)
			writeFile(t, filepath.Join(work, "note"), "local edit")
			for _, path := range inTheWay {
				writeFile(t, filepath.Join(work, path), "local untracked")
			}
			writeFile(t, filepath.Join(work, "keep.txt"), "unrelated")
			before := mustGit(t, work, "rev-parse", "HEAD")
			var listed []string
			prevUntracked, prevStash := consentUntracked, consentStash
			consentUntracked = func(_ string, _ string, files []string) bool {
				listed = append([]string(nil), files...)
				return false
			}
			consentStash = func(string, string, []string) bool {
				t.Error("asked to stash after declining the untracked backup")
				return false
			}
			t.Cleanup(func() { consentUntracked, consentStash = prevUntracked, prevStash })
			var err error
			log := captureUpdaterOutput(t, func() { err = syncChannel(work, "main", "origin/main") })
			if err != nil {
				t.Fatalf("syncChannel: %v", err)
			}
			for _, path := range inTheWay {
				if !strings.Contains(log, path) {
					t.Errorf("keeping the checkout did not log %q: %s", path, log)
				}
			}
			if !slices.Equal(listed, inTheWay) {
				t.Errorf("consent listed %q, want %q", listed, inTheWay)
			}
			if mustGit(t, work, "rev-parse", "HEAD") != before || mustGit(t, work, "stash", "list") != "" {
				t.Fatal("declined checkout moved or created a stash")
			}
			if b, _ := os.ReadFile(filepath.Join(work, "note")); string(b) != "local edit" {
				t.Errorf("note = %q, want the local edit", b)
			}
			for _, path := range append(append([]string(nil), inTheWay...), "keep.txt") {
				want := "local untracked"
				if path == "keep.txt" {
					want = "unrelated"
				}
				if b, err := os.ReadFile(filepath.Join(work, path)); err != nil || string(b) != want {
					t.Errorf("%s = %q, %v; want %q", path, b, err, want)
				}
			}
			if b, _ := os.ReadFile(filepath.Join(work, "note")); string(b) != "local edit" {
				t.Errorf("note = %q, want the local edit", b)
			}
		})
	}
}

func TestSyncChannelStagedOverlapsAndLocalDeletion(t *testing.T) {
	work := checkoutForUpdate(t, map[string]string{"deleted": "base", "note": "base"},
		map[string]string{"added": "upstream", "deleted": "updated"})
	writeFile(t, filepath.Join(work, "added"), "my addition")
	mustGit(t, work, "rm", "deleted", "note")
	mustGit(t, work, "add", "added")
	acceptConsent(t)
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(work, "added")); string(body) != "upstream" {
		t.Errorf("added = %q, want upstream", body)
	}
	if body, _ := os.ReadFile(filepath.Join(work, "deleted")); string(body) != "updated" {
		t.Errorf("deleted = %q, want upstream", body)
	}
	if got := mustGit(t, work, "show", "stash@{0}:added"); got != "my addition" {
		t.Errorf("missing staged addition in stash: %q", got)
	}
	if got := mustGit(t, work, "ls-tree", "--name-only", "stash@{0}", "--", "deleted"); got != "" {
		t.Errorf("missing deletion in stash: %q", got)
	}
	if got := mustGit(t, work, "status", "--porcelain"); got != " D note\n" {
		t.Errorf("unrelated deletion not preserved: %q", got)
	}
}

func TestSyncChannelNoStashDoesNotPopOlderWork(t *testing.T) {
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"other": "upstream"})
	writeFile(t, filepath.Join(work, "note"), "prior")
	mustGit(t, work, "stash", "push", "-m", "earlier work")
	prior := mustGit(t, work, "rev-parse", "refs/stash")
	mustGit(t, work, "config", "merge.autostash", "true")
	writeFile(t, filepath.Join(work, "note"), "new")
	acceptConsent(t)
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(work, "note")); string(body) != "new" || mustGit(t, work, "rev-parse", "refs/stash") != prior {
		t.Fatalf("existing stash or current work changed: %q", body)
	}
}

func TestSyncChannelRecreatedFileAfterStagedDeletion(t *testing.T) {
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"other": "upstream"})
	mustGit(t, work, "rm", "note")
	writeFile(t, filepath.Join(work, "note"), "new local file")
	before := mustGit(t, work, "rev-parse", "HEAD")
	prev := consentUntracked
	consentUntracked = func(string, string, []string) bool { return false }
	t.Cleanup(func() { consentUntracked = prev })
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatalf("syncChannel: %v", err)
	}
	if mustGit(t, work, "rev-parse", "HEAD") != before || mustGit(t, work, "status", "--porcelain") != "D  note\n?? note\n" {
		t.Fatal("staged deletion was flattened")
	}
	if body, _ := os.ReadFile(filepath.Join(work, "note")); string(body) != "new local file" {
		t.Errorf("new local file changed: %q", body)
	}
}

func TestSyncChannelRechecksAfterSavingStash(t *testing.T) {
	work := checkoutForUpdate(t, map[string]string{"note": "base"}, map[string]string{"note": "upstream"})
	writeFile(t, filepath.Join(work, "note"), "approved")
	before := mustGit(t, work, "rev-parse", "HEAD")
	hook := filepath.Join(work, ".git/hooks/reference-transaction")
	writeFile(t, hook, "#!/bin/sh\nif test \"$1\" = committed && grep -q ' refs/stash$'; then printf newer > note; fi\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	acceptConsent(t)
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(work, "note")); string(body) != "newer" || mustGit(t, work, "rev-parse", "HEAD") != before {
		t.Fatalf("edit made during stash was lost or checkout moved: %q", body)
	}
	if body := mustGit(t, work, "show", "stash@{0}:note"); body != "approved" {
		t.Errorf("stash captured a later edit: %q", body)
	}
}

func TestSyncChannelNamesOldPathAfterRename(t *testing.T) {
	work := checkoutForUpdate(t, map[string]string{"old": "base"}, map[string]string{"old": "", "new": "base"})
	writeFile(t, filepath.Join(work, "old"), "local")
	_, named := acceptConsentRecording(t)
	if err := syncChannel(work, "main", "origin/main"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*named, []string{"old"}) || mustGit(t, work, "show", "stash@{0}:old") != "local" {
		t.Fatalf("rename hid the overlap or lost the edit: %q", *named)
	}
	if data, err := os.ReadFile(filepath.Join(work, "new")); err != nil || string(data) != "base" {
		t.Fatalf("missing upstream file: %q, %v", data, err)
	}
}
