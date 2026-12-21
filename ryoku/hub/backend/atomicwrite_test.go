package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicWriteLeavesNoTempFileWhenTheRenameFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "project.json")
	if err := os.Mkdir(target, 0o755); err != nil { // a rename onto a directory fails
		t.Fatal(err)
	}
	if err := atomicWrite(target, []byte("{}"), 0o600); err == nil {
		t.Fatal("rename onto a directory succeeded")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func TestAtomicWriteWritesTheFileWithItsMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "a.json")
	if err := atomicWrite(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 || info.Size() != 1 {
		t.Fatalf("%v %v", info, err)
	}
}
