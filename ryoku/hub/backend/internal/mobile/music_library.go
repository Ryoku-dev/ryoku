package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	musicPageSize = 40
	musicLifetime = 20 * time.Minute
)

type tunesTrack struct {
	VideoID   string `json:"video_id"`
	Title     string `json:"title"`
	Artists   string `json:"artists"`
	Duration  string `json:"duration,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	IsUpload  bool   `json:"is_upload,omitempty"`
	IsVideo   bool   `json:"is_video,omitempty"`

	IsCommunityVideo bool `json:"is_community_video,omitempty"`
}

type musicItem struct {
	YouTubeID  string `json:"youtubeId,omitempty"`
	CopyID     string `json:"copyId,omitempty"`
	Bytes      int64  `json:"bytes,omitempty"`
	Extension  string `json:"extension,omitempty"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Art        string `json:"art"`
	DurationMS int64  `json:"durationMs"`
	Count      int    `json:"count"`
}

type musicRef struct {
	owner, kind string
	item        tunesTrack
	pageKey     string
	expires     time.Time
}

type musicPage struct {
	Title        string
	Items        []tunesTrack
	Continuation string
	key          string
	start        int
	expires      time.Time
}

func (p musicPage) queue(selected string) json.RawMessage {
	if len(p.Items) < 2 || time.Now().After(p.expires) {
		return nil
	}
	for i, track := range p.Items {
		if track.VideoID != selected {
			continue
		}
		params := map[string]any{"items": p.Items, "start": i, "sourceName": p.Title}
		if p.Continuation != "" {
			params["continuation"] = p.Continuation
		}
		data, err := json.Marshal(params)
		if err == nil && len(data) < (8<<20)-1024 {
			return data
		}
		break
	}
	return nil
}

// IDs are short-lived handles to daemon results. The phone cannot supply a
// track URL, filesystem path or playlist continuation to the player.
func (m *musicBridge) handle(owner, kind, id string) string {
	return hash(m.salt + owner + kind + "\x00" + id)[:32]
}

func (m *musicBridge) remember(owner, kind string, t tunesTrack, pageKey string) string {
	key := m.handle(owner, kind, t.VideoID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.refs[key]; !ok && len(m.refs) >= 4096 {
		var victim string
		for k, ref := range m.refs {
			if victim == "" || ref.expires.Before(m.refs[victim].expires) {
				victim = k
			}
		}
		delete(m.refs, victim)
	}
	m.refs[key] = musicRef{owner, kind, t, pageKey, time.Now().Add(musicLifetime)}
	return key
}

func (m *musicBridge) lookup(owner, kind, key string) (musicRef, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ref, ok := m.refs[key]
	return ref, ok && ref.owner == owner && ref.kind == kind && time.Now().Before(ref.expires)
}

func trackDuration(label string) int64 {
	parts := strings.Split(label, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := 0
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 9999 || (i > 0 && n >= 60) {
			return 0
		}
		total = 60*total + n
	}
	return int64(total) * 1000
}

func (m *musicBridge) browse(w http.ResponseWriter, r *http.Request, st state, id string) {
	section := r.PathValue("section")
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if (err != nil && r.URL.Query().Has("offset")) || offset < 0 || offset >= 100000 {
		fail(w, 400, "Invalid library offset")
		return
	}
	owner := st.Keys[id]
	playlist := ""
	kind := "track"
	switch section {
	case "playlist":
		p, ok := m.lookup(owner, "playlist", r.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, "Refresh your playlists")
			return
		}
		playlist = p.item.VideoID
	case "playlists":
		kind = "playlist"
	case "liked", "downloads":
	default:
		fail(w, 404, "Unknown music section")
		return
	}
	page, err := m.page(r.Context(), owner, section, playlist, offset)
	if errors.Is(err, errMusicExpired) {
		fail(w, 409, "Refresh your library")
		return
	}
	if err != nil {
		fail(w, 503, "Open RyoTunes and check your library")
		return
	}
	start := offset - page.start
	end := min(start+musicPageSize, len(page.Items))
	items := make([]musicItem, 0, end-start)
	for _, t := range page.Items[start:end] {
		item := musicItem{
			ID: m.remember(owner, kind, t, page.key), Kind: kind, Count: -1,
			Title: musicLabel(t.Title, "RyoTunes"), Artist: musicLabel(t.Artists, ""),
			DurationMS: trackDuration(t.Duration),
		}
		if kind == "track" && !t.IsUpload && youtubeID.MatchString(t.VideoID) {
			item.YouTubeID = t.VideoID
		}
		videoID := ""
		if kind == "track" {
			videoID = t.VideoID
		}
		item.Art = m.artRef(owner, t.Thumbnail, videoID, t.IsUpload, t.IsCommunityVideo)
		if section == "downloads" && st.Files {
			if audio, err := openDownload(owner, t); err == nil {
				item.CopyID, item.Bytes, item.Extension = audio.id, audio.size, audio.ext
				audio.Close()
			}
		}
		if kind == "playlist" {
			parts := strings.Fields(item.Artist)
			if len(parts) > 1 && (parts[1] == "track" || parts[1] == "tracks" || parts[1] == "songs") {
				if count, err := strconv.Atoi(parts[0]); err == nil && count >= 0 {
					item.Count = count
				}
			}
		}
		items = append(items, item)
	}
	if !m.lockActionAllowed(r, music, lockedMusicRoute(r)) {
		fail(w, 403, "Music sharing unavailable")
		return
	}
	send(w, 200, map[string]any{
		"title": musicLabel(page.Title, "RyoTunes"), "items": items,
		"more": len(items) > 0 && (end < len(page.Items) || page.Continuation != ""),
	})
}

var errMusicExpired = errors.New("library page expired")

func (m *musicBridge) page(ctx context.Context, owner, section, playlist string, offset int) (musicPage, error) {
	key := owner + ":" + section + ":" + playlist
	var page musicPage
	if offset > 0 {
		m.mu.Lock()
		prev := m.pages[key]
		m.mu.Unlock()
		end := prev.start + len(prev.Items)
		if time.Now().After(prev.expires) || offset < prev.start || offset > end {
			return page, errMusicExpired
		}
		if offset < end || prev.Continuation == "" {
			return prev, nil
		}
		page.Title, page.start = prev.Title, offset
		if err := tunesCall(ctx, "get_playlist_more", map[string]string{"token": prev.Continuation}, &page); err != nil {
			return page, err
		}
	} else if err := page.load(ctx, section, playlist); err != nil {
		return page, err
	}
	page.Items = filterTracks(page.Items)
	page.key = key
	page.expires = time.Now().Add(musicLifetime)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.pages[key]; !ok && len(m.pages) >= 8 {
		var oldest string
		for k, p := range m.pages {
			if oldest == "" || p.expires.Before(m.pages[oldest].expires) {
				oldest = k
			}
		}
		delete(m.pages, oldest)
	}
	m.pages[key] = page
	return page, nil
}

func filterTracks(rows []tunesTrack) []tunesTrack {
	result := rows[:0]
	for _, row := range rows {
		if row.VideoID == "" || len(row.VideoID) > 4096 || len(row.Title) > 1024 || len(row.Artists) > 1024 {
			continue
		}
		if len(row.Thumbnail) > 4096 {
			row.Thumbnail = ""
		}
		if len(row.Duration) > 24 {
			row.Duration = ""
		}
		result = append(result, row)
	}
	clear(rows[len(result):])
	return result
}

func (page *musicPage) load(ctx context.Context, section, playlist string) error {
	switch section {
	case "playlists":
		page.Title = "Playlists"
		var cards []struct{ Kind, ID, Title, Subtitle, Thumbnail string }
		if err := tunesCall(ctx, "get_library", nil, &cards); err != nil {
			return err
		}
		for _, c := range cards {
			if c.Kind != "playlist" {
				continue
			}
			switch c.ID {
			case "VLLM", "LM", "spotify:playlist:liked", "liked", "RYOTUNES_LOCAL_PLAYLIST:liked":
				continue
			}
			page.Items = append(page.Items, tunesTrack{VideoID: c.ID, Title: c.Title, Artists: c.Subtitle, Thumbnail: c.Thumbnail})
		}
		return nil
	case "downloads":
		page.Title = "Downloads"
		var dl struct {
			Jobs []struct{ Status, FilePath, Title, Artists, Thumbnail, VideoID string }
		}
		if err := tunesCall(ctx, "get_downloads", nil, &dl); err != nil {
			return err
		}
		for _, job := range dl.Jobs {
			if job.Status != "completed" {
				continue
			}
			videoID := job.VideoID
			if filepath.IsAbs(job.FilePath) && filepath.Clean(job.FilePath) == job.FilePath {
				videoID = "LOCAL:" + job.FilePath
			} else if strings.HasPrefix(videoID, "LOCAL:") {
				continue
			}
			page.Items = append(page.Items, tunesTrack{VideoID: videoID, Title: job.Title, Artists: job.Artists, Thumbnail: job.Thumbnail})
		}
		return nil
	case "liked":
		page.Title = "Liked songs"
		var status struct{ Provider string }
		if err := tunesCall(ctx, "get_provider", nil, &status); err != nil {
			return err
		}
		switch status.Provider {
		case "youtube":
			playlist = "VLLM"
		case "spotify":
			playlist = "spotify:playlist:liked"
		case "local":
			playlist = "RYOTUNES_LOCAL_PLAYLIST:liked"
		default:
			return nil
		}
	}
	return tunesCall(ctx, "get_playlist", map[string]string{"id": playlist}, page)
}
