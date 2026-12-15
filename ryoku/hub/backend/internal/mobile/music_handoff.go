package mobile

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func musicFiles(p permissions) bool { return p.Music && p.Files }

type downloadAudio struct {
	*os.File
	track   tunesTrack
	id, ext string
	size    int64
}

func downloadPrefix(owner string, track tunesTrack) string {
	return hash(owner + "\x00" + track.VideoID)[:16]
}

func openDownload(owner string, track tunesTrack) (downloadAudio, error) {
	path, local := strings.CutPrefix(track.VideoID, "LOCAL:")
	if !local || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return downloadAudio{}, os.ErrNotExist
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return downloadAudio{}, err
	}
	info, err := f.Stat()
	ext := strings.ToLower(filepath.Ext(path))
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSong || !audioHeader(f, ext) {
		f.Close()
		return downloadAudio{}, os.ErrNotExist
	}
	revision := strconv.FormatInt(info.Size(), 10) + ":" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
	key := downloadPrefix(owner, track) + hash(owner + "\x00" + path + "\x00" + revision)[:16]
	return downloadAudio{f, track, key, ext, info.Size()}, nil
}

// A copy survives a bridge restart. Recheck the completed jobs and the file
// fingerprint before serving it. The phone never supplies a path.
func findDownload(ctx context.Context, owner, key string) (downloadAudio, error) {
	var page musicPage
	if !validID(key) || page.load(ctx, "downloads", "") != nil {
		return downloadAudio{}, os.ErrNotExist
	}
	for _, track := range page.Items {
		if !strings.HasPrefix(key, downloadPrefix(owner, track)) {
			continue
		}
		audio, err := openDownload(owner, track)
		if err != nil {
			continue
		}
		if audio.id == key {
			return audio, nil
		}
		audio.Close()
	}
	return downloadAudio{}, os.ErrNotExist
}

func (m *musicBridge) download(w http.ResponseWriter, r *http.Request, st state, id string) {
	audio, err := findDownload(r.Context(), st.Keys[id], r.PathValue("id"))
	if err != nil {
		fail(w, 404, "Refresh your downloads")
		return
	}
	defer audio.Close()
	if !m.stillAllowed(r, musicFiles) {
		fail(w, 403, "File sharing unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(audio.size, 10))
	_, _ = io.CopyN(w, audio.File, audio.size)
}

func (m *musicBridge) resume(w http.ResponseWriter, r *http.Request, st state, id string) {
	var req struct {
		YouTubeID, CopyID, Title, Artist string
		PositionMS                       int64
	}
	if !decode(w, r, 4096, &req) {
		return
	}
	if req.PositionMS < 0 || req.PositionMS > 1e11 {
		fail(w, 400, "Invalid position")
		return
	}
	video := req.CopyID == "" && youtubeID.MatchString(req.YouTubeID)
	download := req.YouTubeID == "" && validID(req.CopyID)
	if !video && !download {
		fail(w, 400, "Choose a YouTube song or a desktop download")
		return
	}
	if !m.stillAllowed(r, musicControls) {
		fail(w, 403, "Desktop controls unavailable")
		return
	}
	showTunes(r.Context())
	var track tunesTrack
	if video {
		track = tunesTrack{
			VideoID: req.YouTubeID, Title: musicLabel(req.Title, "RyoTunes"), Artists: musicLabel(req.Artist, ""),
			Thumbnail: "https://i.ytimg.com/vi/" + req.YouTubeID + "/hqdefault.jpg",
		}
	} else {
		audio, err := findDownload(r.Context(), st.Keys[id], req.CopyID)
		if err != nil {
			fail(w, 404, "Refresh your downloads")
			return
		}
		defer audio.Close()
		track = audio.track
	}
	m.perform(w, r, "play_at", map[string]any{"item": track, "position": float64(req.PositionMS) / 1000})
}

func showTunes(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "gtk-launch", "ryotunes").Run() != nil {
		return
	}
	for {
		if _, err := os.Stat(tunesSocket()); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}
