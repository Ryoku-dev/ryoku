package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

func music(p permissions) bool         { return p.Music }
func musicControls(p permissions) bool { return p.Music && p.Controls }

func lockedMusicRoute(r *http.Request) bool {
	switch r.Pattern {
	case "GET /v1/music/now", "GET /v1/music/art/{id}", "POST /v1/music/play", "POST /v1/music/control":
		return true
	case "GET /v1/music/{section}":
		switch r.PathValue("section") {
		case "liked", "playlists", "playlist":
			return true
		}
	}
	return false
}

type musicBridge struct {
	Service
	spectrum musicSpectrum
	salt     string
	mu       sync.Mutex
	refs     map[string]musicRef
	pages    map[string]musicPage
	covers   map[string]musicCover
}

type musicCover struct {
	data    []byte
	expires time.Time
}

func newMusicBridge(s Service) *musicBridge {
	return &musicBridge{Service: s, salt: secret(), refs: make(map[string]musicRef), pages: make(map[string]musicPage), covers: make(map[string]musicCover)}
}

var errMusicUnavailable = errors.New("RyoTunes unavailable")

func tunesSocket() string {
	dir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "ryotunes")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join("/tmp", "ryotunes-"+strconv.Itoa(os.Getuid()))
	}
	return filepath.Join(dir, "ryotunesd.sock")
}

// Speak the same NDJSON protocol as ryotunes-cli without putting file paths
// or playlist continuation tokens in process arguments.
func tunesCall(ctx context.Context, method string, params, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	conn, err := tunesConnect(ctx, method)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	req := map[string]any{"id": 1, "method": method, "params": params}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	var reply struct {
		ID     int
		Error  json.RawMessage
		Result json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(conn, 8<<20)).Decode(&reply); err != nil || reply.ID != 1 || len(reply.Error) != 0 || len(reply.Result) == 0 {
		return errMusicUnavailable
	}
	if result != nil {
		return json.Unmarshal(reply.Result, result)
	}
	return nil
}

func musicLabel(text, fallback string) string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 512 || strings.Contains(text, "LOCAL:") || strings.Contains(text, "://") ||
		filepath.IsAbs(text) || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return fallback
	}
	for _, word := range strings.Fields(text) {
		if strings.HasPrefix(word, "/") && len(word) > 1 {
			return fallback
		}
	}
	return text
}

func millis(seconds float64) int64 {
	if seconds <= 0 || seconds > 1e8 {
		return 0
	}
	return int64(math.Round(seconds * 1000))
}

type musicPlaying struct {
	song
	ID         string    `json:"id"`
	Playing    bool      `json:"playing"`
	DurationMS int64     `json:"durationMs"`
	Art        string    `json:"art"`
	Levels     []float32 `json:"levels"`
	Volume     *int      `json:"volume,omitempty"`
}

func (m *musicBridge) now(w http.ResponseWriter, r *http.Request, st state, id string) {
	var p struct {
		Now *struct {
			VideoID, Title, Artists, Thumbnail, Duration string
			IsUpload, IsCommunityVideo                   bool
		}
		Paused             *bool
		Position, Duration float64
		Volume             *int
	}
	if tunesCall(r.Context(), "get_playback", nil, &p) != nil || p.Paused == nil {
		m.spectrum.playback(false)
		fail(w, 503, "Open RyoTunes on your desktop")
		return
	}
	var result musicPlaying
	if t := p.Now; t != nil && t.VideoID != "" {
		result.ID = m.handle(st.Keys[id], "track", t.VideoID)
		result.Playing = !*p.Paused
		result.Title = musicLabel(t.Title, "RyoTunes")
		result.Artist = musicLabel(t.Artists, "")
		result.PositionMS = millis(p.Position)
		result.DurationMS = millis(p.Duration)
		if result.DurationMS == 0 {
			result.DurationMS = trackDuration(t.Duration)
		}
		result.Art = m.artRef(st.Keys[id], t.Thumbnail, t.VideoID, t.IsUpload, t.IsCommunityVideo)
	}
	if p.Volume != nil && *p.Volume >= 0 && *p.Volume <= 100 {
		result.Volume = p.Volume
	}
	if m.unlocked(r.Context()) {
		result.Levels = m.spectrum.playback(result.Playing)
	}
	access, locked := m.controlAccess(r)
	if !access.Music {
		fail(w, 403, "Music sharing unavailable")
		return
	}
	if locked {
		result.Levels = nil
	}
	send(w, 200, result)
}

func (m *musicBridge) play(w http.ResponseWriter, r *http.Request, st state, id string) {
	var request struct{ ID string }
	if !decode(w, r, 256, &request) {
		return
	}
	ref, ok := m.lookup(st.Keys[id], "track", request.ID)
	if !ok {
		fail(w, 404, "Refresh your library to play this song")
		return
	}
	m.mu.Lock()
	page := m.pages[ref.pageKey]
	m.mu.Unlock()
	if queue := page.queue(ref.item.VideoID); queue != nil {
		m.perform(w, r, "play_playlist", queue)
		return
	}
	m.perform(w, r, "play", map[string]tunesTrack{"item": ref.item})
}

func (m *musicBridge) control(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	var req struct {
		Action string
		Value  *int64
	}
	if !decode(w, r, 256, &req) {
		return
	}
	switch req.Action {
	case "playPause":
		m.perform(w, r, "toggle_pause", nil)
	case "next":
		m.perform(w, r, "next_track", nil)
	case "previous":
		m.perform(w, r, "prev_track", nil)
	case "seek":
		if req.Value == nil || *req.Value < 0 || *req.Value > 1e11 {
			fail(w, 400, "Invalid position")
			return
		}
		m.perform(w, r, "seek", map[string]float64{"position": float64(*req.Value) / 1000})
	case "volume":
		if req.Value == nil || *req.Value < 0 || *req.Value > 100 {
			fail(w, 400, "Invalid volume")
			return
		}
		m.perform(w, r, "set_volume", map[string]int64{"volume": *req.Value})
	default:
		fail(w, 400, "Unknown playback control")
	}
}

func (m *musicBridge) perform(w http.ResponseWriter, r *http.Request, method string, params any) {
	eligible := false
	switch method {
	case "toggle_pause", "next_track", "prev_track", "seek", "set_volume", "play", "play_playlist":
		eligible = lockedMusicRoute(r)
	}
	if !m.lockActionAllowed(r, musicControls, eligible) {
		fail(w, 403, "Desktop controls unavailable")
		return
	}
	if tunesCall(r.Context(), method, params, nil) != nil {
		fail(w, 503, "RyoTunes could not play this song")
		return
	}
	send(w, 200, map[string]bool{"ok": true})
}
