package mobile

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const maxArtworkBytes = 8 << 20

var publicArtClient = &http.Client{
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// An imported thumbnail path is only valid within RyoTunes' own artwork directories.
func tunesArtwork(thumbnail string) string {
	cache, err := os.UserCacheDir()
	if err != nil || thumbnail == "" || len(thumbnail) > 4096 {
		return ""
	}
	if filepath.IsAbs(thumbnail) {
		data := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) {
			home, err := os.UserHomeDir()
			if err != nil {
				return ""
			}
			data = filepath.Join(home, ".local", "share")
		}
		dir := filepath.Dir(thumbnail)
		if filepath.Clean(thumbnail) != thumbnail || (dir != filepath.Join(cache, "dev.ryoku.ryotunes", "audio", "local") && dir != filepath.Join(data, "dev.ryoku.ryotunes", "covers", "playlists")) {
			return ""
		}
		if isCover(thumbnail) {
			return thumbnail
		}
		return ""
	}
	if !strings.HasPrefix(thumbnail, "https://") && !strings.HasPrefix(thumbnail, "ryotunes-collage:") {
		return ""
	}

	// RyoTunes' diskArtworkName hashes the source and the big-endian size.
	for _, size := range []uint64{512, 768, 384, 1024, 256, 1536, 2048, 192, 128, 96, 64, 48, 32} {
		key := hash(thumbnail + "\x00" + string(binary.BigEndian.AppendUint64(nil, size)))
		base := filepath.Join(cache, "ryotunes", "art", key)
		for _, ext := range []string{".jpg", ".png"} {
			if isCover(base + ext) {
				return base + ext
			}
		}
	}
	return ""
}

func isCover(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maxArtworkBytes
}

func publicCoverSource(thumbnail, videoID string, videoOnly bool) string {
	if !youtubeID.MatchString(videoID) || len(thumbnail) > 4096 {
		return ""
	}
	u, err := url.Parse(thumbnail)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || u.Path == "" || u.Path == "/" {
		return ""
	}
	switch u.Host {
	case "i.ytimg.com", "i1.ytimg.com":
		if !strings.HasPrefix(u.EscapedPath(), "/vi/"+videoID+"/") {
			return ""
		}
		// Never relay provider query parameters when the public cover has a canonical URL.
		return "https://i.ytimg.com/vi/" + videoID + "/hqdefault.jpg"
	case "lh3.googleusercontent.com", "yt3.googleusercontent.com", "yt3.ggpht.com":
		if !videoOnly && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" {
			return u.String()
		}
	}
	return ""
}

func (m *musicBridge) artRef(owner, thumbnail, videoID string, upload, community bool) string {
	if path := tunesArtwork(thumbnail); path != "" {
		return m.remember(owner, "art", tunesTrack{VideoID: path}, "")
	}
	if source := publicCoverSource(thumbnail, videoID, upload); (!upload || community) && source != "" {
		return m.remember(owner, "art", tunesTrack{VideoID: source}, "")
	}
	return ""
}

func readArtwork(path string) []byte {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > maxArtworkBytes {
		return nil
	}
	return encodeArtwork(f)
}

func fetchPublicCover(ctx context.Context, client *http.Client, source string) []byte {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(request)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > maxArtworkBytes {
		return nil
	}
	return encodeArtwork(resp.Body)
}

func encodeArtwork(input io.Reader) []byte {
	raw, err := io.ReadAll(io.LimitReader(input, maxArtworkBytes+1))
	if err != nil || len(raw) > maxArtworkBytes {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	if cfg.Width > 1024 || cfg.Height > 1024 {
		dst := image.NewRGBA(image.Rect(0, 0, (cfg.Width+1)/2, (cfg.Height+1)/2))
		for y := range dst.Bounds().Dy() {
			for x := range dst.Bounds().Dx() {
				dst.Set(x, y, src.At(2*x, 2*y))
			}
		}
		src = dst
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, src, &jpeg.Options{Quality: 88}) != nil || buf.Len() > 2<<20 {
		return nil
	}
	return buf.Bytes()
}

func (m *musicBridge) art(w http.ResponseWriter, r *http.Request, st state, id string) {
	ref, ok := m.lookup(st.Keys[id], "art", r.PathValue("id"))
	if !ok {
		fail(w, 404, "No cover available")
		return
	}
	if !m.lockActionAllowed(r, music, lockedMusicRoute(r)) {
		fail(w, 403, "Music sharing unavailable")
		return
	}
	var data []byte
	if source := ref.item.VideoID; strings.HasPrefix(source, "https://") {
		data = m.cachedCover(r.Context(), source, func() []byte {
			return fetchPublicCover(r.Context(), publicArtClient, source)
		})
	} else {
		data = readArtwork(ref.item.VideoID)
	}
	if len(data) == 0 {
		fail(w, 404, "No cover available")
		return
	}
	if !m.lockActionAllowed(r, music, lockedMusicRoute(r)) {
		fail(w, 403, "Music sharing unavailable")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(data)
}

func (m *musicBridge) cachedCover(ctx context.Context, source string, load func() []byte) []byte {
	m.mu.Lock()
	if cover, ok := m.covers[source]; ok && time.Now().Before(cover.expires) {
		data := cover.data
		m.mu.Unlock()
		return data
	}
	m.mu.Unlock()
	data := load()
	if len(data) == 0 && ctx.Err() != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if cover, ok := m.covers[source]; ok && time.Now().Before(cover.expires) && len(cover.data) > 0 {
		return cover.data
	}
	if _, ok := m.covers[source]; !ok && len(m.covers) >= 64 {
		var victim string
		for key, cover := range m.covers {
			if victim == "" || cover.expires.Before(m.covers[victim].expires) {
				victim = key
			}
		}
		delete(m.covers, victim)
	}
	m.covers[source] = musicCover{data, time.Now().Add(musicLifetime)}
	return data
}
