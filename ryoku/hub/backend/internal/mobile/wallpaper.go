package mobile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const maxWallpaper = 48 << 20

type wallpaperPoster struct {
	source   os.FileInfo
	revision string
	jpeg     []byte
}

func (s Service) currentPoster(ctx context.Context) wallpaperPoster {
	if s.Wallpaper == nil {
		return wallpaperPoster{}
	}
	m := s.monitor
	m.posterMu.Lock()
	defer m.posterMu.Unlock()
	if ctx.Err() != nil {
		return wallpaperPoster{}
	}
	path := s.Wallpaper()
	if !filepath.IsAbs(path) {
		return wallpaperPoster{}
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return wallpaperPoster{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxWallpaper {
		return wallpaperPoster{}
	}
	if prev := m.poster.source; prev != nil && os.SameFile(info, prev) && info.Size() == prev.Size() && info.ModTime() == prev.ModTime() {
		return m.poster
	}
	data := s.renderPoster(ctx, file)
	if ctx.Err() != nil {
		return wallpaperPoster{}
	}
	m.poster = wallpaperPoster{source: info}
	if len(data) != 0 {
		sum := sha256.Sum256(data)
		m.poster.revision = hex.EncodeToString(sum[:16])
		m.poster.jpeg = data
	}
	return m.poster
}

func (s Service) renderPoster(ctx context.Context, source io.Reader) []byte {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-nostdin", "-protocol_whitelist", "pipe",
		"-format_whitelist", "png_pipe,jpeg_pipe,webp_pipe,gif,bmp_pipe", "-max_pixels", "40000000",
		"-threads", "1", "-filter_threads", "1", "-i", "pipe:0", "-map", "0:v:0", "-frames:v", "1",
		"-vf", "scale='min(1280,iw)':'min(1280,ih)':force_original_aspect_ratio=decrease",
		"-map_metadata", "-1", "-threads", "1", "-q:v", "3", "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
	cmd.Stdin = io.LimitReader(source, maxWallpaper)
	raw, err := s.Output(cmd, 2<<20)
	if err != nil {
		return nil
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width > 1280 || config.Height > 1280 {
		return nil
	}
	return raw
}

func (s Service) wallpaper(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	poster := s.currentPoster(r.Context())
	if !s.stillAllowed(r, preview) {
		fail(w, 403, "Desktop preview unavailable")
		return
	}
	if len(poster.jpeg) == 0 {
		fail(w, 404, "No wallpaper preview")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("ETag", `"`+poster.revision+`"`)
	w.Write(poster.jpeg)
}
