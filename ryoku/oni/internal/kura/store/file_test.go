package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWritesNeverFollowAPlantedTempLink(t *testing.T) {
	path, v, _ := newStore(t)
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{path, backupPath(path)} {
		if err := os.Symlink(victim, target+".tmp"); err != nil {
			t.Fatal(err)
		}
	}
	putKey(t, v, "FIRST_KEY", "first-value")
	putKey(t, v, "SECOND_KEY", "second-value")
	if got, _ := os.ReadFile(victim); string(got) != "keep me" {
		t.Fatal("a write went through a link planted beside the store")
	}
	for _, p := range []string{path, backupPath(path)} {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("%s is not a plain file after the writes: %v", filepath.Base(p), err)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".tmp") && name != "kura.db.tmp" && name != "kura.db.bak.tmp" {
			t.Errorf("a temp file was left behind: %s", name)
		}
	}
	_ = v.Lock()
	v = unlock(t, path)
	if got := secretValue(t, v, "SECOND_KEY"); got != "second-value" {
		t.Fatalf("value after the writes %q", got)
	}
}

func TestTempNamesAreFreshAndBesideTheStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kura.db")
	a, b := tempPath(path), tempPath(path)
	if a == b || filepath.Dir(a) != filepath.Dir(path) || !strings.HasPrefix(filepath.Base(a), "kura.db.") {
		t.Fatalf("temp names %s and %s", a, b)
	}
}
