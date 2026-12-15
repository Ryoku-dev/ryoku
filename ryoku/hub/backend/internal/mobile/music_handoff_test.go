package mobile

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestYouTubeHandoff(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	other, _ := f.pair()
	fakePlayer(t)
	t.Setenv("CURRENT", "abc123_DEF-")
	t.Setenv("PROVIDER", "youtube")
	f.command("allow", "music", "off")
	if f.Run([]string{"tune", id}, io.Discard) == nil {
		t.Fatal("YouTube offered while Music off")
	}
	f.command("allow", "music", "on")
	key := f.command("tune", id)["id"].(string)
	data := f.expect(200, token, "GET", "events", "")
	var event activity
	if json.Unmarshal([]byte(data), &event) != nil || len(event.Inbox) != 1 || event.Inbox[0].Size != 0 || event.Inbox[0].Tune == nil || event.Inbox[0].Tune.YouTubeID != "abc123_DEF-" {
		t.Fatal("missing stream handoff")
	}
	f.expect(404, token, "GET", "files/"+key, "")
	f.expect(404, other, "POST", "tune/"+key, pauseRequest)
	t.Setenv("CURRENT", "yyy123_DEF-")
	f.expect(409, token, "POST", "tune/"+key, pauseRequest)
	t.Setenv("CURRENT", "abc123_DEF-")
	if got := f.expect(200, token, "POST", "tune/"+key, pauseRequest); !strings.Contains(got, "4500") {
		t.Fatal("missing pause position")
	}
	f.expect(404, token, "POST", "tune/"+key, pauseRequest)
	f.expect(200, token, "DELETE", "files/"+key, "")
}

func TestMusicResumeValidatesTrack(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	const route = "music/continue"
	const payload = `{"youtubeId":"abc123_DEF-","title":"Dance","positionMs":37654}`
	f.command("allow", "controls", "off")
	f.expect(403, token, "POST", route, payload)
	f.command("allow", "controls", "on")
	f.command("allow", "music", "on")
	for _, body := range []string{`{"youtubeId":"../playlist"}`, `{"youtubeId":"LOCAL:/file"}`, `{"youtubeId":"https://host/"}`, `{"youtubeId":"abc123_DEF-","positionMs":-1}`, `{"youtubeId":"abc123_DEF-","copyId":"another"}`} {
		f.expect(400, token, "POST", route, body)
	}
	musicDaemon(t, func(method, params string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "youtube"}
		case "get_playlist":
			return musicPage{Items: []tunesTrack{{VideoID: "abc123_DEF-"}, {VideoID: "xxx123_DEF-", IsUpload: true}, {VideoID: "LOCAL:/private/music.mp3"}}}
		case "play_at":
			var p struct {
				Item     tunesTrack
				Position float64
			}
			if json.Unmarshal([]byte(params), &p) != nil || p.Item.VideoID != "abc123_DEF-" || p.Item.Title != "Dance" || p.Position != 37.654 {
				t.Errorf("wrong handoff: %s", params)
			}
		default:
			t.Errorf("unexpected method %s", method)
		}
		return nil
	})
	data := f.expect(200, token, "GET", "music/liked", "")
	if !strings.Contains(data, `"youtubeId":"abc123_DEF-"`) || strings.Contains(data, "xxx123") || strings.Contains(data, "/private") {
		t.Fatal("wrong YouTube IDs")
	}
	f.expect(200, token, "POST", route, payload)
	if launch, err := os.ReadFile(os.Getenv("HOME") + "/launch"); err != nil || strings.TrimSpace(string(launch)) != "ryotunes" {
		t.Fatal("RyoTunes window did not open")
	}
}

func TestMusicDownloadIsScopedToCompletedAudio(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	other, _ := f.pair()
	f.command("allow", "music", "on")
	path := fakePlayer(t)
	link := path + "-link.wav"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	musicDaemon(t, func(method, params string) any {
		switch method {
		case "get_downloads":
			return map[string]any{"jobs": []any{
				map[string]string{"title": "Song", "status": "completed", "filePath": path},
				map[string]string{"title": "Linked", "status": "completed", "filePath": link},
				map[string]string{"title": "Pending", "status": "downloading", "filePath": path},
			}}
		case "play_at":
			var p struct {
				Item     tunesTrack
				Position float64
			}
			if json.Unmarshal([]byte(params), &p) != nil || p.Item.VideoID != "LOCAL:"+path || p.Position != 20.75 {
				t.Errorf("wrong download %s", params)
			}
		default:
			t.Errorf("unexpected method %s", method)
		}
		return nil
	})
	data := f.expect(200, token, "GET", "music/downloads", "")
	var page struct{ Items []musicItem }
	if strings.Contains(data, path) || json.Unmarshal([]byte(data), &page) != nil || len(page.Items) != 2 || page.Items[1].CopyID != "" {
		t.Fatal("bad catalogue")
	}
	item := page.Items[0]
	if !validID(item.CopyID) || item.Extension != ".wav" || item.Bytes != 16 {
		t.Fatalf("bad metadata %+v", item)
	}
	pathAPI := "music/download/" + item.CopyID
	f.expect(404, other, "GET", pathAPI, "")
	f.command("allow", "files", "off")
	f.expect(403, token, "GET", pathAPI, "")
	f.command("allow", "files", "on")
	if f.expect(200, token, "GET", pathAPI, "") != "RIFF1234WAVEtest" {
		t.Fatal("wrong bytes")
	}
	if code, data := f.request(token, "GET", pathAPI, nil, map[string]string{"Range": "bytes=8-11"}); code != 206 || data != "WAVE" {
		t.Fatalf("seek returned %d %q", code, data)
	}
	if code, _ := f.request(token, "GET", pathAPI, nil, map[string]string{"Range": "bytes=29-"}); code != 416 {
		t.Fatalf("out of range seek returned %d", code)
	}
	body := `{"copyId":"` + item.CopyID + `","positionMs":20750}`
	f.expect(404, other, "POST", "music/continue", body)
	f.expect(200, token, "POST", "music/continue", body)
	if err := os.WriteFile(path, []byte("RIFF1234WAVEchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	f.expect(404, token, "GET", pathAPI, "")
	f.expect(404, token, "POST", "music/continue", body)
}
