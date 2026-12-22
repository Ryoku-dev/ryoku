package mobile

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func musicDaemon(t *testing.T, reply func(string, string) any) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.Mkdir(filepath.Join(dir, "ryotunes"), 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "ryotunes", "ryotunesd.sock"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { listener.Close(); <-done })
	go func() {
		defer close(done)
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			var req struct {
				Method string
				Params json.RawMessage
			}
			if err := json.NewDecoder(c).Decode(&req); err == nil {
				result := reply(req.Method, string(req.Params))
				json.NewEncoder(c).Encode(map[string]any{"id": 1, "result": result})
			}
			c.Close()
		}
	}()
}

func TestMusicRequiresConsentAndUnlock(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	f.expect(401, "", "GET", "music/liked", "")
	f.command("allow", "music", "off")
	f.expect(403, token, "GET", "music/liked", "")
	f.command("allow", "music", "on")
	f.expect(503, token, "GET", "music/now", "")
	f.expect(503, token, "GET", "music/downloads", "")
	f.expect(404, token, "GET", "music/playlist?id=LOCAL:/etc/passwd", "")
	f.expect(404, token, "POST", "music/play", `{"id":"LOCAL:/etc/passwd"}`)
	f.expect(400, token, "POST", "music/control", `{"action":"open_external"}`)
	f.expect(400, token, "POST", "music/control", `{"action":"seek","value":-50}`)
	f.expect(400, token, "GET", "music/liked?offset=-1", "")
	f.expect(409, token, "GET", "music/liked?offset=25", "")
	f.command("allow", "controls", "off")
	f.expect(403, token, "POST", "music/play", `{"id":"anything"}`)
	f.expect(403, token, "POST", "music/control", `{"action":"next"}`)
	f.command("allow", "controls", "on")
	t.Setenv("LOCK", "locked")
	for _, path := range []string{"liked", "art/any", "levels", "now", "playlists", "downloads"} {
		f.expect(403, token, "GET", "music/"+path, "")
	}
	f.expect(403, token, "POST", "music/control", `{"action":"next"}`)
}

func TestMusicRechecksAfterDaemonReply(t *testing.T) {
	exerciseMusicRecheck(t, false)
}

func TestLockedMusicRechecksGrant(t *testing.T) {
	exerciseMusicRecheck(t, true)
}

func exerciseMusicRecheck(t *testing.T, locked bool) {
	t.Helper()
	f := setup(t)
	token, id := f.pair()
	f.command("allow", "music", "on")
	if locked {
		f.command("allow", "lockedControls", "on", id)
		t.Setenv("LOCK", "locked")
	}
	called := make(chan struct{})
	musicDaemon(t, func(method, params string) any {
		if err := f.change(func(st *state) error {
			if locked {
				for i := range st.Devices {
					st.Devices[i].LockedControls = false
				}
			} else {
				st.Music = false
			}
			return nil
		}); err != nil {
			t.Error(err)
		}
		close(called)
		return []any{map[string]string{"kind": "playlist", "id": "private", "title": "Personal"}}
	})
	body := f.expect(403, token, "GET", "music/playlists", "")
	select {
	case <-called:
	default:
		t.Fatal("request was denied before the daemon could reply")
	}
	if strings.Contains(body, "Personal") {
		t.Fatal("library escaped after access was revoked")
	}
}

func TestMusicBrowseAndPlay(t *testing.T) { exerciseMusicBrowseAndPlay(t, false) }
func TestLockedMusic(t *testing.T)        { exerciseMusicBrowseAndPlay(t, true) }

func exerciseMusicBrowseAndPlay(t *testing.T, locked bool) {
	t.Helper()
	f := setup(t)
	token, id := f.pair()
	other, second := f.pair()
	f.command("allow", "music", "on")
	if locked {
		f.command("allow", "lockedControls", "on", id)
		t.Setenv("LOCK", "locked")
		f.expect(403, other, "GET", "music/playlists", "")
		f.expect(403, token, "POST", "music/continue", `{}`)
		for _, path := range []string{"levels", "downloads", "download/any"} {
			f.expect(403, token, "GET", "music/"+path, "")
		}
		t.Setenv("LOCK", "unknown")
		f.expect(403, token, "GET", "music/now", "")
		f.expect(403, token, "POST", "music/control", `{"action":"next"}`)
		t.Setenv("LOCK", "unlocked")
		f.command("allow", "lockedControls", "on", second)
		t.Setenv("LOCK", "locked")
	}
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	dir := filepath.Join(cache, "dev.ryoku.ryotunes", "audio", "local")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "art.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 10, 12))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	const songID = "LOCAL:/home/private/music/a.mp3"
	wantCalls := "get_library,get_playlist,get_playback,play,seek,set_volume"
	if locked {
		wantCalls += ",toggle_pause,next_track,prev_track,get_provider,get_playlist"
	}
	var calls []string
	t.Cleanup(func() {
		if strings.Join(calls, ",") != wantCalls {
			t.Errorf("unexpected calls: %v", calls)
		}
	})
	musicDaemon(t, func(method, params string) any {
		calls = append(calls, method)
		switch method {
		case "get_library":
			return []any{map[string]any{"kind": "playlist", "id": "private", "title": "Late night", "subtitle": "1 track · On this device", "thumbnail": path}}
		case "get_provider":
			return map[string]string{"provider": "local"}
		case "get_playlist":
			if params == `{"id":"RYOTUNES_LOCAL_PLAYLIST:liked"}` {
				return map[string]any{"items": []tunesTrack{{VideoID: songID, Title: "Water"}}}
			}
			if params != `{"id":"private"}` {
				t.Errorf("unexpected playlist: %s", params)
			}
			return map[string]any{"title": "Late night", "items": []tunesTrack{{VideoID: songID, Title: "Water", Artists: "The Sunroom", Duration: "3:25", Thumbnail: path}}}
		case "get_playback":
			return map[string]any{"now": map[string]string{"videoId": songID, "title": "Water", "artists": "The Sunroom", "thumbnail": path}, "paused": false, "position": 3.5, "duration": 205, "volume": 0}
		case "play":
			var selection struct{ Item tunesTrack }
			if json.Unmarshal([]byte(params), &selection) != nil || selection.Item.VideoID != songID {
				t.Error("lost track")
			}
		case "seek":
			if params != `{"position":2.5}` {
				t.Errorf("wrong seek: %s", params)
			}
		case "set_volume":
			if params != `{"volume":35}` {
				t.Errorf("wrong volume: %s", params)
			}
		case "toggle_pause", "next_track", "prev_track":
			if params != "null" {
				t.Errorf("unexpected transport params: %s", params)
			}
		default:
			t.Errorf("unexpected call: %s", method)
		}
		return nil
	})
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	get := func(path string, out any) {
		t.Helper()
		raw := f.expect(200, token, "GET", "music/"+path, "")
		if strings.Contains(raw, "private") || strings.Contains(raw, "LOCAL:") || strings.Contains(raw, cache) {
			t.Fatal("private data escaped")
		}
		if err := json.Unmarshal([]byte(raw), out); err != nil {
			t.Fatal(err)
		}
	}
	var page struct{ Items []musicItem }
	get("playlists", &page)
	if len(page.Items) != 1 || page.Items[0].Kind != "playlist" || page.Items[0].Count != 1 {
		t.Fatal("wrong playlist")
	}
	key := page.Items[0].ID
	f.expect(404, other, "GET", "music/playlist?id="+key, "")
	f.expect(404, token, "POST", "music/play", `{"id":"`+key+`"}`)
	get("playlist?id="+key, &page)
	if len(page.Items) != 1 || page.Items[0].DurationMS != 205000 || page.Items[0].Kind != "track" {
		t.Fatal("wrong track")
	}
	item := page.Items[0]
	var now musicPlaying
	get("now", &now)
	if !now.Playing || now.PositionMS != 3500 || now.ID != item.ID || now.Art != item.Art || !validID(now.Art) {
		t.Fatal("wrong playback")
	}
	if now.Volume == nil || *now.Volume != 0 {
		t.Fatal("missing mute")
	}
	if locked && len(now.Levels) != 0 {
		t.Fatal("locked status included spectrum")
	}
	data := f.expect(200, token, "GET", "music/art/"+item.Art, "")
	if _, err := jpeg.Decode(strings.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	f.expect(404, other, "GET", "music/art/"+item.Art, "")
	body := `{"id":"` + item.ID + `"}`
	f.expect(404, other, "POST", "music/play", body)
	f.expect(200, token, "POST", "music/play", body)
	f.expect(200, token, "POST", "music/control", `{"action":"seek","value":2500}`)
	for _, body := range []string{`{"action":"volume"}`, `{"action":"volume","value":-1}`, `{"action":"volume","value":101}`, `{"action":"volume","value":2.5}`} {
		f.expect(400, token, "POST", "music/control", body)
	}
	const volume = `{"action":"volume","value":35}`
	f.expect(200, token, "POST", "music/control", volume)
	if locked {
		for _, action := range []string{"playPause", "next", "previous"} {
			f.expect(200, token, "POST", "music/control", `{"action":"`+action+`"}`)
		}
		get("liked", &page)
		if len(page.Items) != 1 || page.Items[0].ID != item.ID {
			t.Fatal("wrong liked track")
		}
		f.command("allow", "lockedControls", "off", id)
		f.expect(403, token, "POST", "music/control", volume)
		f.expect(403, token, "GET", "music/now", "")
	}
	f.command("allow", "music", "off")
	if locked {
		token = other // Still opted in; the library's parent grant alone denies access.
	}
	f.expect(403, token, "POST", "music/control", volume)
	f.expect(403, token, "GET", "music/art/"+item.Art, "")
	f.expect(403, token, "POST", "music/play", body)
}

func TestMusicPagingAndDownloads(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	f.command("allow", "music", "on")
	musicDaemon(t, func(method, params string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "spotify"}
		case "get_playlist":
			if params != `{"id":"spotify:playlist:liked"}` {
				t.Error("wrong provider")
			}
			items := make([]tunesTrack, musicPageSize+1)
			for i := range items {
				items[i] = tunesTrack{VideoID: strconv.Itoa(i), Title: "Song"}
			}
			return map[string]any{"items": items, "continuation": "private"}
		case "get_playlist_more":
			if params != `{"token":"private"}` {
				t.Error("lost continuation")
			}
			return map[string]any{"items": []tunesTrack{{VideoID: "last", Title: "Last song"}}}
		case "play_playlist":
			var q struct {
				Start        int
				Items        []tunesTrack
				Continuation string
			}
			if json.Unmarshal([]byte(params), &q) != nil || len(q.Items) != 41 || q.Start != 40 || q.Continuation != "private" {
				t.Error("lost queue context")
			}
			return nil
		case "get_downloads":
			return map[string]any{"jobs": []any{
				map[string]string{"status": "downloading", "videoId": "unfinished", "title": "Waiting"},
				map[string]string{"status": "completed", "filePath": "/private/track.flac", "title": "Song", "artists": "LOCAL:/private/artist", "thumbnail": "/private/photo.png"},
			}}
		}
		t.Errorf("unexpected method: %s", method)
		return nil
	})
	for _, test := range []struct {
		path  string
		count int
		more  bool
	}{
		{"liked", musicPageSize, true}, {"liked?offset=40", 1, true}, {"liked?offset=41", 1, false}, {"downloads", 1, false},
	} {
		raw := f.expect(200, token, "GET", "music/"+test.path, "")
		var page struct {
			Items []musicItem
			More  bool
		}
		if strings.Contains(raw, "private") || strings.Contains(raw, "Waiting") || json.Unmarshal([]byte(raw), &page) != nil || len(page.Items) != test.count || page.More != test.more {
			t.Fatalf("wrong page: %s", test.path)
		}
		if test.path == "liked?offset=40" {
			f.expect(200, token, "POST", "music/play", `{"id":"`+page.Items[0].ID+`"}`)
		}
	}
}

type coverTransport func(*http.Request) (*http.Response, error)

func (transport coverTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

func TestMusicPublicCoverSources(t *testing.T) {
	const id = "123456789ab"
	const album = "https://lh3.googleusercontent.com/album=w544-h544"
	if got := publicCoverSource(album, id, false); got != album {
		t.Error("did not preserve the public album cover")
	}
	if publicCoverSource(album, id, true) != "" {
		t.Error("accepted an unrelated CDN cover for a community upload")
	}
	for _, source := range []string{
		album + "?key=private", "https://covers.invalid/example.jpg", "http://i.ytimg.com/vi/123456789ab/hqdefault.jpg",
		"https://i.ytimg.com:444/vi/123456789ab/hqdefault.jpg", "https://i.ytimg.com/vi/123456789az/hqdefault.jpg",
	} {
		if publicCoverSource(source, id, false) != "" {
			t.Error("accepted a cover outside the public artwork policy")
		}
	}
}

func TestMusicColdCover(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	other, _ := f.pair()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const id = "123456789ab"
	const cover = "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	items := make([]tunesTrack, 13)
	for i := range items {
		items[i] = tunesTrack{VideoID: strconv.Itoa(i), Title: "Song"}
	}
	items[10] = tunesTrack{VideoID: id, Title: "Community video", Thumbnail: cover + "?size=small", IsUpload: true, IsCommunityVideo: true}
	items[11] = tunesTrack{VideoID: "123456789ac", Title: "Upload", Thumbnail: "https://i.ytimg.com/vi/123456789ac/hqdefault.jpg", IsUpload: true}
	items[12] = tunesTrack{VideoID: "123456789ad", Title: "Untrusted cover", Thumbnail: "https://covers.invalid/example.jpg"}
	musicDaemon(t, func(method, _ string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "youtube"}
		case "get_playlist":
			return map[string]any{"items": items}
		case "get_playback":
			return map[string]any{"paused": true, "now": map[string]any{"videoId": id, "title": "Community video", "thumbnail": items[10].Thumbnail, "isUpload": true, "isCommunityVideo": true}}
		}
		t.Errorf("unexpected method: %s", method)
		return nil
	})
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 48, 48))); err != nil {
		t.Fatal(err)
	}
	oldTransport := publicArtClient.Transport
	t.Cleanup(func() { publicArtClient.Transport = oldTransport })
	fetches := 0
	publicArtClient.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.String() != cover || r.Header.Get("Authorization") != "" || len(r.Cookies()) != 0 {
			t.Error("expected only the unsigned public cover request")
		}
		fetches++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(fixture.Bytes()))}, nil
	})
	raw := f.expect(200, token, "GET", "music/liked", "")
	var page struct{ Items []musicItem }
	if err := json.Unmarshal([]byte(raw), &page); err != nil || len(page.Items) != len(items) {
		t.Fatalf("unexpected Liked response: %s", raw)
	}
	art := page.Items[10].Art
	if art == "" || page.Items[10].YouTubeID != "" || page.Items[11].Art != "" || page.Items[12].Art != "" || strings.Contains(raw, cover) {
		t.Fatal("expected an opaque community cover without exposing a playback ID or enabling private upload covers")
	}
	raw = f.expect(200, token, "GET", "music/now", "")
	var now musicPlaying
	if err := json.Unmarshal([]byte(raw), &now); err != nil || now.Art != art {
		t.Fatal("the playing song did not share its cover handle with the Liked row")
	}
	if _, err := jpeg.Decode(strings.NewReader(f.expect(200, token, "GET", "music/art/"+art, ""))); err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(strings.NewReader(f.expect(200, token, "GET", "music/art/"+art, ""))); err != nil {
		t.Fatal(err)
	}
	if fetches != 1 {
		t.Fatalf("public cover fetched %d times, want 1", fetches)
	}
	f.expect(404, other, "GET", "music/art/"+art, "")
	f.command("allow", "music", "off")
	f.expect(403, token, "GET", "music/art/"+art, "")
}

func TestLockedMusicPublicCover(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	f.command("allow", "lockedControls", "on", id)
	t.Setenv("LOCK", "locked")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const video = "123456789ab"
	const cover = "https://i.ytimg.com/vi/" + video + "/hqdefault.jpg"
	musicDaemon(t, func(method, _ string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "youtube"}
		case "get_playlist":
			return map[string]any{"items": []tunesTrack{{VideoID: video, Title: "Community video", Thumbnail: cover, IsUpload: true, IsCommunityVideo: true}}}
		case "get_playback":
			return map[string]any{"paused": true}
		}
		t.Errorf("unexpected method: %s", method)
		return nil
	})
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 48, 48))); err != nil {
		t.Fatal(err)
	}
	oldTransport := publicArtClient.Transport
	t.Cleanup(func() { publicArtClient.Transport = oldTransport })
	publicArtClient.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(fixture.Bytes()))}, nil
	})
	raw := f.expect(200, token, "GET", "music/liked", "")
	var page struct{ Items []musicItem }
	if err := json.Unmarshal([]byte(raw), &page); err != nil || len(page.Items) != 1 || page.Items[0].Art == "" {
		t.Fatalf("unexpected Liked response: %s", raw)
	}
	if _, err := jpeg.Decode(strings.NewReader(f.expect(200, token, "GET", "music/art/"+page.Items[0].Art, ""))); err != nil {
		t.Fatal(err)
	}
	f.command("allow", "lockedControls", "off", id)
	f.expect(403, token, "GET", "music/art/"+page.Items[0].Art, "")
}

func TestMusicCoverRechecksPermission(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const id = "123456789ab"
	const cover = "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	musicDaemon(t, func(method, _ string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "youtube"}
		case "get_playlist":
			return map[string]any{"items": []tunesTrack{{VideoID: id, Title: "Community video", Thumbnail: cover, IsUpload: true, IsCommunityVideo: true}}}
		case "get_playback":
			return map[string]any{"paused": true}
		}
		t.Errorf("unexpected method: %s", method)
		return nil
	})
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 48, 48))); err != nil {
		t.Fatal(err)
	}
	oldTransport := publicArtClient.Transport
	t.Cleanup(func() { publicArtClient.Transport = oldTransport })
	publicArtClient.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
		f.command("allow", "music", "off")
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(fixture.Bytes()))}, nil
	})
	raw := f.expect(200, token, "GET", "music/liked", "")
	var page struct{ Items []musicItem }
	if err := json.Unmarshal([]byte(raw), &page); err != nil || len(page.Items) != 1 || page.Items[0].Art == "" {
		t.Fatalf("unexpected Liked response: %s", raw)
	}
	f.expect(403, token, "GET", "music/art/"+page.Items[0].Art, "")
}

func TestMusicFailedCoverCached(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const id = "123456789ab"
	const cover = "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	musicDaemon(t, func(method, _ string) any {
		switch method {
		case "get_provider":
			return map[string]string{"provider": "youtube"}
		case "get_playlist":
			return map[string]any{"items": []tunesTrack{{VideoID: id, Title: "Community video", Thumbnail: cover, IsUpload: true, IsCommunityVideo: true}}}
		case "get_playback":
			return map[string]any{"paused": true}
		}
		t.Errorf("unexpected method: %s", method)
		return nil
	})
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	oldTransport := publicArtClient.Transport
	t.Cleanup(func() { publicArtClient.Transport = oldTransport })
	fetches := 0
	publicArtClient.Transport = coverTransport(func(r *http.Request) (*http.Response, error) {
		fetches++
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	raw := f.expect(200, token, "GET", "music/liked", "")
	var page struct{ Items []musicItem }
	if err := json.Unmarshal([]byte(raw), &page); err != nil || len(page.Items) != 1 || page.Items[0].Art == "" {
		t.Fatalf("unexpected Liked response: %s", raw)
	}
	f.expect(404, token, "GET", "music/art/"+page.Items[0].Art, "")
	f.expect(404, token, "GET", "music/art/"+page.Items[0].Art, "")
	if fetches != 1 {
		t.Fatalf("failed public cover fetched %d times, want 1", fetches)
	}
}

func TestMusicArtworkOnlyFromCache(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	dir := filepath.Join(cache, "ryotunes", "art")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const source = "https://covers.invalid/example.png"
	target := filepath.Join(dir, hash(source+"\x00\x00\x00\x00\x00\x00\x00\x02\x00")+".jpg")
	other := filepath.Join(cache, "photo.jpg")
	if err := os.WriteFile(other, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, target); err != nil {
		t.Fatal(err)
	}
	if tunesArtwork(source) != "" || tunesArtwork(other) != "" || tunesArtwork("file://"+other) != "" {
		t.Fatal("accepted unrelated image")
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, target); err != nil {
		t.Fatal(err)
	}
	if tunesArtwork(source) != target || readArtwork(target) != nil {
		t.Fatal("unexpected cache resolution or invalid image served")
	}
}

func TestMusicSinkIsPlaybackOnly(t *testing.T) {
	const graph = `[{"id":1,"info":{"props":{"media.class":"Stream/Output/Audio","application.process.binary":"ryotunesd"}}},
	{"id":2,"info":{"props":{"media.class":"Audio/Sink","node.name":"speakers"}}},
	{"info":{"output-node-id":1,"input-node-id":2}}]`
	if tunesSink([]byte(graph)) != "speakers" {
		t.Error("no music sink")
	}
	for _, invalid := range []string{strings.ReplaceAll(graph, "Audio/Sink", "Audio/Source"), strings.ReplaceAll(graph, "ryotunesd", "unknown")} {
		if tunesSink([]byte(invalid)) != "" {
			t.Error("not a RyoTunes sink")
		}
	}
}
