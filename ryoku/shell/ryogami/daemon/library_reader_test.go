package main

import (
	"bytes"
	"runtime"
	"testing"
	"time"
)

// A reader left behind by a replaced watch reads whatever reuses its descriptor
// number: the new watch's events, or a client's request.
func TestWatchReaderEndsWithItsWatch(t *testing.T) {
	d := scanDaemon(t)
	fd, wds, err := d.inotifyWatchAll()
	if err != nil {
		t.Skip(err)
	}
	libraryWatch.signalRewatch()
	if got := d.inotifyLoop(fd, wds, nil); got != "rewatch" {
		t.Fatalf("left the loop for %q", got)
	}
	buf := make([]byte, 1<<20)
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if !bytes.Contains(buf[:runtime.Stack(buf, true)], []byte("inotifyLoop.func")) {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the reader outlived its watch")
		}
	}
}
