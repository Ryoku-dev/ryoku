package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A new account has no matugen.json, so its first switch to light or dark creates the file.
func TestWatchFileHearsAFileThatAppears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "matugen.json")
	d := &daemon{quit: make(chan struct{})}
	defer close(d.quit)
	heard := make(chan struct{}, 8)
	go d.watchFile(path, func() { heard <- struct{}{} })
	time.Sleep(200 * time.Millisecond) // until the folder is watched

	for _, mode := range []string{"light", "dark"} {
		next := path + ".tmp"
		if err := os.WriteFile(next, []byte(`{"mode":"`+mode+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(next, path); err != nil {
			t.Fatal(err)
		}
		select {
		case <-heard:
		case <-time.After(3 * time.Second):
			t.Fatalf("the switch to %s was not heard", mode)
		}
		time.Sleep(20 * time.Millisecond) // a different modification time
	}
}

func TestWatchFileIsQuietAboutTheFileItStartsWith(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stage.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &daemon{quit: make(chan struct{})}
	defer close(d.quit)
	heard := make(chan struct{}, 1)
	go d.watchFile(path, func() { heard <- struct{}{} })
	select {
	case <-heard:
		t.Fatal("the file as it was at the start counted as a change")
	case <-time.After(300 * time.Millisecond):
	}
}
