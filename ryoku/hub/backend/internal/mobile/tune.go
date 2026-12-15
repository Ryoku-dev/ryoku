package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const maxSong = 128 << 20

type song struct {
	YouTubeID  string `json:"youtubeId,omitempty"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	PositionMS int64  `json:"positionMs"`
}

type tuneOffer struct {
	Item    transfer `json:"item"`
	Track   string   `json:"track"`
	Expires int64    `json:"expires"`
	Used    bool     `json:"used,omitempty"`
}

func canPlayTune(p permissions) bool { return p.Files && p.Controls }

func (st state) tune(id string) (tuneOffer, bool) {
	offer, ok := st.Tunes[id]
	return offer, ok && offer.Item.Tune != nil && (offer.Item.Tune.YouTubeID == "" || st.Music) && canPlayTune(st.permissions) && time.Now().Unix() < offer.Expires
}

func (s Service) tunePath(id, key string) string {
	return filepath.Join(s.outbox(id), ".song-"+key)
}

func (s Service) clearTune(st *state, id string) {
	if offer, ok := st.Tunes[id]; ok {
		delete(st.Tunes, id)
		if validID(id) && validID(offer.Item.ID) {
			_ = os.Remove(s.tunePath(id, offer.Item.ID))
		}
	}
}

func (s Service) expireOffers(stop <-chan struct{}) {
	ticks := time.NewTicker(time.Minute)
	defer ticks.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticks.C:
			s.pruneOffers(now.Unix())
		}
	}
}

func (s Service) pruneOffers(now int64) {
	current, err := s.read()
	if err != nil || (len(current.Tunes) == 0 && len(current.Captures) == 0 && current.Latest == nil) {
		return
	}
	_ = s.change(func(st *state) error {
		changed := false
		if st.Latest != nil && st.Latest.Expires <= now {
			st.Latest = nil
			changed = true
		}
		for id, offer := range st.Tunes {
			if offer.Expires <= now {
				s.clearTune(st, id)
				changed = true
			}
		}
		for id, offer := range st.Captures {
			if offer.Expires <= now {
				delete(st.Captures, id)
				changed = true
			}
		}
		if !changed {
			return os.ErrNotExist
		}
		return nil
	})
}

var (
	noPlayableSong = errors.New("play a local or YouTube song in RyoTunes first")
	songChanged    = errors.New("the song changed or stopped")
)

type playingSong struct {
	song
	path   string
	paused bool
}

func (s Service) playback(ctx context.Context) (playingSong, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := s.Output(exec.CommandContext(ctx, "ryotunes-cli", "get_playback"), 64<<10)
	var playback struct {
		Now struct {
			VideoID, Title, Artists, StreamClient string
			IsUpload                              bool
		}
		Paused   *bool
		Position float64
	}
	if err != nil || json.Unmarshal(data, &playback) != nil || playback.Paused == nil || playback.Now.IsUpload || playback.Position < 0 || playback.Position > 1e8 {
		return playingSong{}, noPlayableSong
	}
	if playback.Now.StreamClient == "youtube" && youtubeID.MatchString(playback.Now.VideoID) {
		return playingSong{song: song{
			YouTubeID: playback.Now.VideoID, Title: musicLabel(playback.Now.Title, "RyoTunes"),
			Artist: musicLabel(playback.Now.Artists, ""), PositionMS: millis(playback.Position),
		}, path: playback.Now.VideoID, paused: *playback.Paused}, nil
	}
	path, ok := strings.CutPrefix(playback.Now.VideoID, "LOCAL:")
	if playback.Now.StreamClient != "local" || !ok || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return playingSong{}, noPlayableSong
	}
	label := func(text, fallback string) string {
		text = strings.TrimSpace(text)
		if text == "" || len(text) > 512 || strings.Contains(text, "LOCAL:") || strings.Contains(text, path) || filepath.IsAbs(text) {
			return fallback
		}
		return text
	}
	return playingSong{song: song{
		Title:      label(playback.Now.Title, "RyoTunes"),
		Artist:     label(playback.Now.Artists, ""),
		PositionMS: int64(math.Round(playback.Position * 1000)),
	}, path: path, paused: *playback.Paused}, nil
}

func audioHeader(f *os.File, ext string) bool {
	var b [12]byte
	if _, err := f.ReadAt(b[:], 0); err != nil {
		return false
	}
	switch ext {
	case ".mp3":
		return string(b[:3]) == "ID3" || b[0] == 0xff && b[1]&0xe0 == 0xe0
	case ".aac":
		return b[0] == 0xff && b[1]&0xf6 == 0xf0
	case ".m4a", ".m4b":
		return string(b[4:8]) == "ftyp"
	case ".ogg", ".oga", ".opus":
		return string(b[:4]) == "OggS"
	case ".flac":
		return string(b[:4]) == "fLaC"
	case ".wav":
		return string(b[:4]) == "RIFF" && string(b[8:]) == "WAVE"
	}
	return false
}

func (s Service) sendTune(st state, id string) (transfer, error) {
	ctx := context.Background()
	if !st.Controls || !s.running() || !s.unlocked(ctx) {
		return transfer{}, errors.New("unlock this desktop and enable desktop controls")
	}
	if len(s.pending(st, id)) >= maxPending && st.Tunes[id].Item.ID == "" {
		return transfer{}, errors.New("this phone has too many pending files")
	}
	current, err := s.playback(ctx)
	if err != nil || current.paused {
		return transfer{}, noPlayableSong
	}
	if current.YouTubeID != "" {
		return s.offerTune(st, id, current, transfer{ID: newID(), Name: "RyoTunes"})
	}
	ext := strings.ToLower(filepath.Ext(current.path))
	f, err := os.OpenFile(current.path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return transfer{}, noPlayableSong
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !audioHeader(f, ext) {
		return transfer{}, errors.New("this audio format cannot play on your phone")
	}
	if info.Size() > maxSong {
		return transfer{}, errors.New("choose a song under 128 MiB")
	}
	dir := s.outbox(id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return transfer{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return transfer{}, err
	}
	defer root.Close()
	key := newID()
	item, err := saveIn(root, ".song-"+key, f, maxSong, func(_ *os.File, n int64) error {
		check, err := os.Lstat(current.path)
		if err != nil || !os.SameFile(info, check) || n != info.Size() || !check.ModTime().Equal(info.ModTime()) {
			return songChanged
		}
		return nil
	})
	if err != nil {
		return transfer{}, errors.New("could not prepare this song")
	}
	item.ID = key
	item.Name = "RyoTunes" + ext
	return s.offerTune(st, id, current, item)
}

func (s Service) offerTune(st state, id string, current playingSong, item transfer) (transfer, error) {
	ctx := context.Background()
	err := s.change(func(next *state) error {
		if (current.YouTubeID != "" && !next.Music) || !canPlayTune(next.permissions) || next.Keys[id] != st.Keys[id] || !s.unlocked(ctx) {
			return os.ErrPermission
		}
		latest, err := s.playback(ctx)
		if err != nil || latest.paused || latest.path != current.path {
			return songChanged
		}
		if next.Tunes == nil {
			next.Tunes = make(map[string]tuneOffer)
		}
		s.clearTune(next, id)
		item.Tune = &latest.song
		next.Tunes[id] = tuneOffer{Item: item, Track: hash(current.path), Expires: time.Now().Add(5 * time.Minute).Unix()}
		return nil
	})
	if err != nil {
		_ = os.Remove(s.tunePath(id, item.ID))
		return transfer{}, err
	}
	return item, nil
}

func (s Service) pauseTune(w http.ResponseWriter, r *http.Request, _ state, id string) {
	var req struct{ Action string }
	if !decode(w, r, 256, &req) {
		return
	}
	if req.Action != "pause" {
		fail(w, 400, "Choose pause")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	var track string
	err := s.change(func(st *state) error {
		if st.authorized(r) != id || !canPlayTune(st.permissions) || !s.unlocked(ctx) {
			return os.ErrPermission
		}
		offer, ok := st.tune(id)
		if !ok || offer.Item.ID != r.PathValue("id") || offer.Used {
			return os.ErrNotExist
		}
		current, err := s.playback(ctx)
		if err != nil || hash(current.path) != offer.Track || current.paused {
			return songChanged
		}
		if exec.CommandContext(ctx, "playerctl", "--player=ryotunes", "pause").Run() != nil {
			return errors.New("player unavailable")
		}
		track = offer.Track
		offer.Used = true
		st.Tunes[id] = offer
		return nil
	})
	switch {
	case errors.Is(err, os.ErrPermission):
		fail(w, 403, "Song handoff disabled")
	case errors.Is(err, os.ErrNotExist):
		fail(w, 404, "Song no longer available")
	case errors.Is(err, songChanged):
		fail(w, 409, "Song changed or stopped")
	case err != nil:
		fail(w, 503, "Could not pause RyoTunes")
	default:
		// RyoTunes publishes the position on the player event following MPRIS Pause.
		for attempt := 0; attempt < 5; attempt++ {
			latest, err := s.playback(ctx)
			if err != nil || hash(latest.path) != track {
				break
			}
			if latest.paused {
				send(w, 200, map[string]int64{"positionMs": latest.PositionMS})
				return
			}
			select {
			case <-ctx.Done():
				fail(w, 503, "Could not confirm playback")
				return
			case <-time.After(60 * time.Millisecond):
			}
		}
		fail(w, 409, "Song changed or stopped")
	}
}
