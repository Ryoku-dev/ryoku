package prowl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectRootWalksToManifest(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	proj := filepath.Join(base, "work", "proj")
	sub := filepath.Join(proj, "internal", "cli")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	if got := projectRoot(sub); got != proj {
		t.Errorf("projectRoot(%q) = %q, want %q", sub, got, proj)
	}
	// A bare directory with no manifest, under a temp root, is not a project.
	orphan := filepath.Join(base, "work", "scratch")
	if err := os.MkdirAll(orphan, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := projectRoot(orphan); got != "" {
		t.Errorf("expected no project root for %q, got %q", orphan, got)
	}
}

func TestRecordProwlRootDedupAndCap(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	roots := []string{"/a", "/b", "/c"}
	for _, r := range roots {
		if err := recordProwlRoot(r); err != nil {
			t.Fatal(err)
		}
	}
	// Re-recording an existing root must not duplicate it.
	if err := recordProwlRoot("/b"); err != nil {
		t.Fatal(err)
	}
	got := loadProwlRoots()
	if len(got) != 3 {
		t.Fatalf("expected 3 roots, got %d: %v", len(got), got)
	}
	// Exceeding the cap keeps the newest prowlProjectsCap entries.
	for i := 0; i < prowlProjectsCap+10; i++ {
		if err := recordProwlRoot(string(rune('A'+i%26)) + "/p" + itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if got := loadProwlRoots(); len(got) != prowlProjectsCap {
		t.Errorf("expected cap %d, got %d", prowlProjectsCap, len(got))
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
