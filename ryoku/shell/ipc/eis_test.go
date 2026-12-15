package main

import (
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

// Each libei client is handed to its own server process as fd 3.
func TestEISHandsEachClientToItsOwnServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), eisSocket)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old := eisCommand
	eisCommand = []string{"sh", "-c", "echo served >&3"}
	t.Cleanup(func() { eisCommand = old })
	done := make(chan struct{})
	go func() { serveEIS(ln); close(done) }()
	// the server stops before the command is restored
	t.Cleanup(func() { _ = ln.Close(); <-done })

	for range 2 {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		got, err := io.ReadAll(conn)
		conn.Close()
		if err != nil || string(got) != "served\n" {
			t.Fatalf("client got %q, %v", got, err)
		}
	}
}
