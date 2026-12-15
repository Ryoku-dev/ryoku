package mobile

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCastFrame(t *testing.T) {
	frame := []byte{0, 0, 0, 5, 0, 0, 0, 1, 9}
	for _, bad := range [][]byte{frame[:2], frame[:4], frame[:6], {255, 255, 255, 255}, {0, 0, 0, 4, 1, 2, 3, 4}} {
		if _, err := castFrame(bytes.NewReader(bad), nil); err == nil || err == io.EOF {
			t.Fatalf("accepted bad frame %v", bad)
		}
	}
	reader := bytes.NewReader(append(make([]byte, 4), frame...))
	buf, err := castFrame(reader, nil)
	if err != nil || len(buf) != 0 {
		t.Fatal("invalid heartbeat")
	}
	buf, err = castFrame(reader, buf)
	if err != nil || !bytes.Equal(buf, frame[4:]) {
		t.Fatal("changed AVC bytes")
	}
}

func TestPhoneCast(t *testing.T) {
	f := screenFixture(t)
	token, id := f.pair()
	other, otherID := f.pair()
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "mpv"), []byte("#!/bin/sh\nexec /usr/bin/cat > \"$HOME/view\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	const path = "mirror/cast"
	f.expect(401, "", "GET", path, "")
	f.command("allow", "mirror", "off", id)
	f.expect(403, token, "GET", path, "")
	if err := f.Run([]string{"screen", "invite", id}, io.Discard); err == nil {
		t.Fatal("invited without permission")
	}
	f.command("allow", "mirror", "on", id)
	f.command("allow", "mirror", "on", otherID)
	f.expect(415, token, "POST", path, "")
	f.command("screen", "invite", id)
	f.expect(409, other, "GET", path, "")
	if !strings.Contains(f.expect(200, token, "GET", "status", ""), "invited") || strings.Contains(f.expect(200, other, "GET", "status", ""), "invited") {
		t.Fatal("wrong recipient")
	}
	f.command("allow", "screen", "on")
	f.expect(409, token, "GET", "screen", "")
	f.expect(200, token, "GET", path, "")
	body, write := io.Pipe()
	defer write.Close()
	req, _ := http.NewRequest("POST", f.server.URL+"/v1/"+path, body)
	req.Header.Set("Content-Type", castType)
	req.Header.Set("Authorization", "Bearer "+token)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if r, err := f.server.Client().Do(req); err == nil {
			r.Body.Close()
		}
	}()
	if _, err := write.Write([]byte{0, 0, 0, 5, 0, 0, 0, 1, 9}); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		view, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), "view"))
		if bytes.Equal(view, []byte{0, 0, 0, 1, 9}) {
			break
		}
		if i >= 100 {
			t.Fatal("no video at player")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v := f.view.status(); v == nil || v.Phase != "casting" {
		t.Fatal("phone was not marked live")
	}
	f.expect(409, other, "GET", path, "")
	f.command("screen", "stop", otherID)
	if f.view.status() == nil {
		t.Fatal("wrong phone stopped sharing")
	}
	f.command("allow", "mirror", "off", id)
	for i := 0; f.view.status() != nil; i++ {
		if i > 100 {
			t.Fatal("revoking permission did not stop the cast")
		}
		time.Sleep(10 * time.Millisecond)
	}
	write.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("open request outlived cast")
	}
	f.expect(200, other, "GET", path, "")
}
