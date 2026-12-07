package shield

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEnvFilesAtAnyDepth(t *testing.T) {
	work := t.TempDir()
	for _, name := range []string{
		".env", ".env.production", ".envrc", "env",
		"app/.env.local", "app/config/deep/.env",
		".git/.env", "node_modules/pkg/.env", "vendor/x/.env", "target/.env", "dist/.env", "build/.env",
	} {
		writeFile(t, filepath.Join(work, name), "x")
	}
	outside := mkdir(t, t.TempDir(), "elsewhere")
	writeFile(t, filepath.Join(outside, ".env"), "x")
	if err := os.Symlink(outside, filepath.Join(work, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, ".env"), filepath.Join(work, "app", ".env.shared")); err != nil {
		t.Fatal(err)
	}

	got, complete := envFiles(work, envWalkDepth, envWalkDirs)
	want := []string{
		filepath.Join(work, ".env"),
		filepath.Join(work, ".env.production"),
		filepath.Join(work, "app", ".env.local"),
		filepath.Join(work, "app", ".env.shared"),
		filepath.Join(work, "app", "config", "deep", ".env"),
	}
	if !complete || !slices.Equal(got, want) {
		t.Fatalf("env files %q (complete %v), want %q", got, complete, want)
	}
}

// A search cut short by depth or by the directory count says so.
func TestEnvFilesSaysWhenItStoppedEarly(t *testing.T) {
	work := t.TempDir()
	writeFile(t, filepath.Join(work, "a", "b", "c", ".env"), "x")
	if got, complete := envFiles(work, 2, 100); complete || len(got) != 0 {
		t.Fatalf("depth 2: %q, complete %v", got, complete)
	}
	if got, complete := envFiles(work, 3, 100); !complete || len(got) != 1 {
		t.Fatalf("depth 3: %q, complete %v", got, complete)
	}
	if _, complete := envFiles(work, 3, 2); complete {
		t.Fatal("a search that read 2 of 4 directories said it was complete")
	}
}

// A run over a workspace the search cannot finish carries the note.
func TestPrepareNotesAnUnfinishedSearch(t *testing.T) {
	f := newFixture(t)
	parts := []string{f.work}
	for range envWalkDepth + 1 {
		parts = append(parts, "d")
	}
	mkdir(t, parts...)
	run, err := build(f.profile, f.self, []string{"true"}, fullLevel, fakeHost(t, f.root))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(run.Notes, envWalkNote) {
		t.Fatalf("notes %q", run.Notes)
	}
}
