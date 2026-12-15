package mobile

import (
	"context"
	"errors"
	"image/jpeg"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const photoLimit = 48 << 20

var (
	expiredCapture = errors.New("request expired")
	invalidPhoto   = errors.New("not a JPEG photo")
)

type captureOffer struct {
	ID     string `json:"id"`
	Folder string `json:"folder"`
}

// Only the offer crosses the network. The desktop chooses and pins the directory.
type captureTarget struct {
	captureOffer
	Path    string `json:"path"`
	Dev     uint64 `json:"dev"`
	Ino     uint64 `json:"ino"`
	Expires int64  `json:"expires"`
}

func (st state) offer(id string) *captureOffer {
	target, ok := st.Captures[id]
	if !ok || !st.Files || time.Now().Unix() >= target.Expires {
		return nil
	}
	return &target.captureOffer
}

func (s Service) askPhoto(id, dir string) (captureOffer, error) {
	if !s.running() || !s.unlocked(context.Background()) {
		return captureOffer{}, errors.New("start Ryoku Hub and unlock your desktop")
	}
	path, err := filepath.Abs(dir)
	if err != nil || !utf8.ValidString(path) {
		return captureOffer{}, errors.New("choose a local folder")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return captureOffer{}, errors.New("choose a local folder")
	}
	stat := info.Sys().(*syscall.Stat_t)
	name := filepath.Base(path)
	if strings.IndexFunc(name, func(c rune) bool { return !unicode.IsPrint(c) }) >= 0 {
		return captureOffer{}, errors.New("choose a folder with a visible name")
	}
	request := captureOffer{ID: newID(), Folder: name}
	err = s.change(func(st *state) error {
		if !st.Files || st.Keys[id] == "" {
			return os.ErrPermission
		}
		if st.Captures == nil {
			st.Captures = make(map[string]captureTarget)
		}
		st.Captures[id] = captureTarget{request, path, stat.Dev, stat.Ino, time.Now().Add(5 * time.Minute).Unix()}
		return nil
	})
	return request, err
}

func (s Service) finishCapture(r *http.Request, id string) error {
	return s.change(func(st *state) error {
		if st.authorized(r) != id || !st.Files || !s.unlocked(r.Context()) {
			return os.ErrPermission
		}
		if request := st.offer(id); request == nil || request.ID != r.PathValue("id") {
			return expiredCapture
		}
		delete(st.Captures, id)
		return nil
	})
}

func (s Service) capture(w http.ResponseWriter, r *http.Request, st state, id string) {
	offer := st.offer(id)
	if offer == nil || offer.ID != r.PathValue("id") {
		fail(w, 404, "Request expired")
		return
	}
	var item transfer
	var err error
	if r.Method == http.MethodDelete {
		err = s.finishCapture(r, id)
	} else {
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mediaType != "image/jpeg" {
			fail(w, 415, "Choose a JPEG photo")
			return
		}
		if r.ContentLength > photoLimit {
			fail(w, 413, "Photo exceeds 48 MiB")
			return
		}
		target := st.Captures[id]
		_ = http.NewResponseController(w).SetReadDeadline(time.Unix(target.Expires, 0))
		item, err = s.savePhoto(r, target, id)
	}
	switch {
	case errors.Is(err, tooLarge):
		fail(w, 413, "Photo exceeds 48 MiB")
	case errors.Is(err, invalidPhoto):
		fail(w, 422, "Choose a complete JPEG photo")
	case errors.Is(err, expiredCapture):
		fail(w, 404, "Request expired")
	case errors.Is(err, os.ErrPermission):
		fail(w, 403, "File sharing unavailable")
	case err != nil:
		fail(w, 500, "Could not save the photo")
	case r.Method == http.MethodDelete:
		send(w, 200, struct{}{})
	default:
		s.noteFile(id, st.Captures[id].Path, item)
		send(w, 200, map[string]string{"name": item.Name})
	}
}

func (s Service) savePhoto(r *http.Request, target captureTarget, id string) (transfer, error) {
	root, err := os.OpenRoot(target.Path)
	if err != nil {
		return transfer{}, expiredCapture
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil {
		return transfer{}, expiredCapture
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Dev != target.Dev || stat.Ino != target.Ino {
		return transfer{}, expiredCapture
	}
	name := time.Now().Format("Photo 2006-01-02 15.04.05.jpg")
	return saveIn(root, name, r.Body, photoLimit, func(f *os.File, n int64) error {
		var end [2]byte
		if _, err := f.ReadAt(end[:], n-2); err != nil || end != [2]byte{0xff, 0xd9} {
			return invalidPhoto
		}
		config, err := jpeg.DecodeConfig(io.NewSectionReader(f, 0, n))
		if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 100_000_000 {
			return invalidPhoto
		}
		current, err := os.Stat(target.Path)
		if err != nil || !os.SameFile(info, current) {
			return expiredCapture
		}
		return s.finishCapture(r, id)
	})
}
