package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestOniImageHandoff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	path := filepath.Join(dir, "oni-shot-test.png")
	if err := os.WriteFile(path, []byte("synthetic image"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := oniReadImage(path)
	if err != nil || got != base64.StdEncoding.EncodeToString([]byte("synthetic image")) {
		t.Fatalf("handoff %q: %v", got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("temporary image was not removed")
	}
	foreign := filepath.Join(dir, "other.png")
	if err := os.WriteFile(foreign, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "oni-shot-link.png")
	if err := os.Symlink(foreign, link); err != nil {
		t.Fatal(err)
	}
	for _, unsafe := range []string{foreign, link, "/etc/passwd"} {
		if _, err := oniReadImage(unsafe); err == nil {
			t.Fatalf("accepted unsafe path %q", unsafe)
		}
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "private" {
		t.Fatal("unrelated file was changed")
	}
}
