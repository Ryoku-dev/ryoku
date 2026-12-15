package mobile

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Read only RyoTunes' own artwork caches. In particular, a thumbnail in an
// imported playlist is neither a URL to fetch nor an arbitrary file to open.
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
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= 8<<20
}

func (m *musicBridge) artRef(owner, thumbnail string) string {
	path := tunesArtwork(thumbnail)
	if path == "" {
		return ""
	}
	return m.remember(owner, "art", tunesTrack{VideoID: path}, "")
}

func readArtwork(path string) []byte {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > 8<<20 {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil {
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
	data := readArtwork(ref.item.VideoID)
	if len(data) == 0 {
		fail(w, 404, "No cover available")
		return
	}
	if !m.stillAllowed(r, music) {
		fail(w, 403, "Music sharing unavailable")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(data)
}
