package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMobileWallpaper(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	fallback := filepath.Join(dir, "committed.jpg")
	if err := os.WriteFile(fallback, []byte("still"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku-wallpaper"), []byte(fallback), 0600); err != nil {
		t.Fatal(err)
	}
	if mobileWallpaper() != fallback {
		t.Fatal("lost committed wallpaper with the daemon offline")
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "ryogami.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	for _, tc := range []struct{ frame, want string }{
		{`{"default":{"path":"/poster.jpg","video":true,"videoPath":"/movie.mp4"}}`, "/poster.jpg"},
		{`{"default":{"path":"/desktop.png"},"outputs":{"B":{"path":"/b.webp"},"A":{"path":"/a.webp"}}}`, "/a.webp"},
		{`{"default":{"path":"/desktop.png"},"outputs":{"A":{"path":"/preview.png","preview":true}}}`, "/desktop.png"},
		{`{"default":{"path":"/preview.jpg","preview":true}}`, fallback},
	} {
		done := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(time.Second))
			line, err := bufio.NewReader(conn).ReadString('\n')
			if err != nil || line != "subscribe wallpaper\n" {
				done <- fmt.Errorf("bad subscription %q: %v", line, err)
				return
			}
			_, err = fmt.Fprintln(conn, tc.frame)
			done <- err
		}()
		if got := mobileWallpaper(); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
