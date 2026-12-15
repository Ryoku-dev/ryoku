package mobile

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const pauseRequest = `{"action":"pause"}`

func fakePlayer(t *testing.T) string {
	t.Helper()
	home := os.Getenv("HOME")
	path := filepath.Join(home, "private-library.wav")
	for name, body := range map[string]string{
		"ryotunes-cli": `#!/bin/sh
[ "$*" = "get_playback" ] || exit 1
paused=false position=1.25
if [ -e "$HOME/paused" ]; then paused=true; position=4.50; fi
printf '{"now":{"videoId":"%s","streamClient":"%s","title":"Song","artists":"Singer"},"paused":%s,"position":%s}\n' "$CURRENT" "$PROVIDER" "$paused" "$position"
`,
		"playerctl": `#!/bin/sh
[ "$*" = "--player=ryotunes pause" ] || exit 1
echo paused > "$HOME/paused"
`,
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PROVIDER", "local")
	t.Setenv("CURRENT", "LOCAL:"+path)
	if err := os.WriteFile(path, []byte("RIFF1234WAVEtest"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSongHandoff(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	source := fakePlayer(t)
	if f.Run([]string{"tune"}, io.Discard) == nil || f.Run([]string{"tune", source}, io.Discard) == nil {
		t.Fatal("accepted a path or unspecified device")
	}
	item := f.command("tune", id)
	key := item["id"].(string)
	if !validID(key) || item["name"] != "RyoTunes.wav" {
		t.Fatal("unexpected track identity")
	}
	for _, route := range []string{"events", "status"} {
		data := f.expect(200, token, "GET", route, "")
		var event activity
		if json.Unmarshal([]byte(data), &event) != nil || len(event.Inbox) != 1 || event.Inbox[0].ID != key || event.Inbox[0].Tune == nil || *event.Inbox[0].Tune != (song{Title: "Song", Artist: "Singer", PositionMS: 1250}) {
			t.Fatal("missing handoff")
		}
		if strings.Contains(data, "private-library") || strings.Contains(data, "LOCAL:") {
			t.Fatal("source exposed")
		}
		if strings.Contains(f.expect(200, other, "GET", route, ""), "tune") {
			t.Fatal("handoff crossed devices")
		}
	}
	file, path := "files/"+key, "tune/"+key
	f.expect(404, other, "GET", file, "")
	f.expect(404, other, "POST", path, pauseRequest)
	if f.expect(200, token, "GET", file, "") != "RIFF1234WAVEtest" {
		t.Fatal("wrong file")
	}
	f.expect(400, token, "POST", path, `{"action":"stop"}`)
	f.expect(400, token, "POST", path, `{"action":"pause","source":"other"}`)
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "POST", path, pauseRequest)
	t.Setenv("LOCK", "unlocked")
	t.Setenv("CURRENT", "LOCAL:/another/song.wav")
	f.expect(409, token, "POST", path, pauseRequest)
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "paused")); !os.IsNotExist(err) {
		t.Fatal("paused the wrong song")
	}
	t.Setenv("CURRENT", "LOCAL:"+source)
	if data := f.expect(200, token, "POST", path, pauseRequest); !strings.Contains(data, `"positionMs":4500`) {
		t.Fatal("position not refreshed at handoff")
	}
	f.expect(404, token, "POST", path, pauseRequest)
	f.expect(200, token, "DELETE", file, "")
	f.expect(404, token, "GET", file, "")
	st, err := f.read()
	if err != nil || len(st.Tunes) != 0 {
		t.Fatal("metadata survived acknowledgement")
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal("source deleted")
	}
}

func TestRejectUnsupportedMusic(t *testing.T) {
	f := setup(t)
	_, id := f.pair()
	path := fakePlayer(t)
	reject := func() {
		t.Helper()
		if f.Run([]string{"tune", id}, io.Discard) == nil {
			t.Fatal("ineligible track offered")
		}
	}
	t.Setenv("PROVIDER", "youtube")
	reject()
	t.Setenv("PROVIDER", "local")
	for _, source := range []string{"SC:abc", "LOCAL:../../file.mp3", "LOCAL:https://stream", "LOCAL:/tmp/../song.mp3"} {
		t.Setenv("CURRENT", source)
		reject()
	}
	t.Setenv("CURRENT", "LOCAL:"+path)
	link := path + ".wav"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CURRENT", "LOCAL:"+link)
	reject()
	t.Setenv("CURRENT", "LOCAL:"+path)
	if err := os.Truncate(path, maxSong+1); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := os.WriteFile(path, []byte("not a wave file"), 0600); err != nil {
		t.Fatal(err)
	}
	reject()
}

func TestSongExpiryAndControls(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	fakePlayer(t)
	key := f.command("tune")["id"].(string)
	next := f.command("tune")["id"].(string)
	f.expect(404, token, "GET", "files/"+key, "")
	f.command("allow", "controls", "off")
	f.expect(403, token, "POST", "tune/"+next, pauseRequest)
	f.expect(404, token, "GET", "files/"+next, "")
	if f.Run([]string{"tune"}, io.Discard) == nil {
		t.Fatal("offered song with controls disabled")
	}
	f.command("allow", "controls", "on")
	key = f.command("tune")["id"].(string)
	f.pruneOffers(time.Now().Add(6 * time.Minute).Unix())
	f.expect(404, token, "POST", "tune/"+key, pauseRequest)
	f.expect(404, token, "GET", "files/"+key, "")
	if items, err := os.ReadDir(f.outbox(id)); err != nil || len(items) != 0 {
		t.Fatal("expired payload survived")
	}
	f.command("tune")
	f.command("revoke", id)
	if _, err := os.Stat(f.outbox(id)); !os.IsNotExist(err) {
		t.Fatal("payload survived revoke")
	}
}
