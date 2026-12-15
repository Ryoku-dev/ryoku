package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestMusicIdleActivation(t *testing.T) {
	for _, actor := range []string{"systemctl", "ryotunesd"} {
		t.Run(actor, func(t *testing.T) {
			f := setup(t)
			token, _ := f.pair()
			f.command("allow", "music", "on")
			f.command("allow", "files", "on")
			home := os.Getenv("HOME")
			path := filepath.Join(home, "song.wav")
			if err := os.WriteFile(path, []byte("RIFF1234WAVEtest"), 0600); err != nil {
				t.Fatal(err)
			}
			musicDaemon(t, func(method, params string) any {
				if method != "get_downloads" {
					t.Errorf("unexpected daemon call %s", method)
				}
				return map[string]any{"jobs": []any{map[string]string{"title": "Song", "status": "completed", "filePath": path}}}
			})
			sock := tunesSocket()
			sleep := func() {
				if err := os.Rename(sock, sock+".idle"); err != nil {
					t.Fatal(err)
				}
			}
			sleep()
			script := `#!/bin/sh
echo "$0 $@" >> "$HOME/start"
sock="$XDG_RUNTIME_DIR/ryotunes/ryotunesd.sock"
/usr/bin/mv "$sock.idle" "$sock"
`
			if err := os.WriteFile(filepath.Join(home, actor), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			f.expect(401, "", "GET", "music/downloads", "")
			f.command("allow", "music", "off")
			f.expect(403, token, "GET", "music/downloads", "")
			f.command("allow", "music", "on")
			t.Setenv("LOCK", "locked")
			f.expect(403, token, "GET", "music/liked", "")
			t.Setenv("LOCK", "unlocked")
			f.expect(503, token, "GET", "music/now", "")
			f.expect(404, token, "GET", "music/download/invalid", "")
			if _, err := os.Stat(filepath.Join(home, "start")); !os.IsNotExist(err) {
				t.Fatal("woke player without library request")
			}
			var wg sync.WaitGroup
			for i := 0; i < 4; i++ {
				wg.Go(func() {
					if code, _ := f.request(token, "GET", "music/downloads", nil, nil); code != 200 {
						t.Errorf("idle library unavailable: %d", code)
					}
				})
			}
			wg.Wait()
			var page struct{ Items []musicItem }
			if json.Unmarshal([]byte(f.expect(200, token, "GET", "music/downloads", "")), &page) != nil || len(page.Items) != 1 {
				t.Fatal("missing download")
			}
			sleep()
			if code, body := f.request(token, "GET", "music/download/"+page.Items[0].CopyID, nil, map[string]string{"Range": "bytes=8-11"}); code != 206 || body != "WAVE" {
				t.Errorf("preview after idle: %d", code)
			}
			calls, _ := os.ReadFile(filepath.Join(home, "start"))
			if strings.Count(string(calls), "\n") != 2 || actor == "systemctl" && strings.Count(string(calls), "--user start ryotunesd.socket") != 2 {
				t.Errorf("unexpected launches %q", calls)
			}
			if _, err := os.Stat(filepath.Join(home, "launch")); !os.IsNotExist(err) {
				t.Error("opened a window")
			}
		})
	}
}

func TestMusicPollDoesNotActivateListeningUnit(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	f.command("allow", "music", "on")
	musicDaemon(t, func(method, params string) any {
		if method != "get_library" {
			t.Errorf("poll woke RyoTunes with %s", method)
		}
		return []any{}
	})
	if err := os.WriteFile(tunesSocket()+".lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	f.expect(503, token, "GET", "music/now", "")
	f.expect(200, token, "GET", "music/playlists", "")
}
