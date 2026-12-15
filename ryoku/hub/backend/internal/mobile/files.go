package mobile

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxFile = 512 << 20
const maxPending = 64

var tooLarge = errors.New("file exceeds 512 MiB")

type transfer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Tune *song  `json:"tune,omitempty"`
}

func validID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil
}

func validName(name string) bool {
	return name != "" && len(name) <= 210 && utf8.ValidString(name) && strings.TrimSpace(name) == name &&
		!strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\") &&
		strings.IndexFunc(name, func(c rune) bool { return !unicode.IsPrint(c) }) < 0
}

func (s Service) outbox(id string) string {
	return filepath.Join(s.Dir, "outbox", id)
}

func (s Service) pending(st state, id string) []transfer {
	items := []transfer{}
	if track, ok := st.tune(id); ok {
		items = append(items, track.Item)
	}
	files, _ := os.ReadDir(s.outbox(id))
	for _, file := range files {
		key, name, ok := strings.Cut(file.Name(), "-")
		if !ok || !validID(key) || !validName(name) {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
			continue
		}
		items = append(items, transfer{ID: key, Name: name, Size: info.Size()})
		if len(items) == maxPending {
			break
		}
	}
	return items
}

// Publish only complete transfers and never replace an existing file.
func save(dir, name string, src io.Reader, check func() bool) (transfer, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return transfer{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return transfer{}, err
	}
	defer root.Close()
	return saveIn(root, name, src, maxFile, func(*os.File, int64) error {
		if !check() {
			return os.ErrPermission
		}
		return nil
	})
}

func saveIn(root *os.Root, name string, src io.Reader, limit int64, validate func(*os.File, int64) error) (transfer, error) {
	temp := ".incoming-" + newID()
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return transfer{}, err
	}
	defer root.Remove(temp)
	n, err := io.Copy(f, io.LimitReader(src, limit+1))
	if err == nil && n > limit {
		err = tooLarge
	}
	if err == nil {
		err = validate(f, n)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return transfer{}, err
	}
	for i := 0; i < 1000; i++ {
		dest := name
		if i > 0 {
			ext := filepath.Ext(name)
			dest = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
		}
		err = root.Link(temp, dest)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return transfer{Name: dest, Size: n}, err
	}
	return transfer{}, os.ErrExist
}

func (s Service) canShare(id string) bool {
	st, err := s.read()
	return err == nil && st.Files && st.Keys[id] != ""
}

func (s Service) stage(st state, id, path string) (transfer, error) {
	name := filepath.Base(path)
	if !validName(name) {
		return transfer{}, errors.New("choose a regular file with a visible name")
	}
	if len(s.pending(st, id)) >= maxPending {
		return transfer{}, errors.New("this phone has too many pending files")
	}
	info, err := os.Stat(path)
	if err != nil {
		return transfer{}, err
	}
	if !info.Mode().IsRegular() {
		return transfer{}, errors.New("choose a regular file")
	}
	if info.Size() > maxFile {
		return transfer{}, tooLarge
	}
	f, err := os.Open(path)
	if err != nil {
		return transfer{}, err
	}
	defer f.Close()
	key := newID()
	result, err := save(s.outbox(id), key+"-"+name, f, func() bool { return s.canShare(id) })
	if err != nil {
		return transfer{}, err
	}
	result.ID, result.Name = key, name
	return result, nil
}

func (s Service) receive(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	name := r.URL.Query().Get("name")
	if !validName(name) {
		fail(w, 400, "Choose a file with a shorter, visible name")
		return
	}
	if r.ContentLength > maxFile {
		fail(w, 413, tooLarge.Error())
		return
	}
	downloads := os.Getenv("XDG_DOWNLOAD_DIR")
	if !filepath.IsAbs(downloads) {
		downloads = filepath.Join(os.Getenv("HOME"), "Downloads")
	}
	item, err := save(filepath.Join(downloads, "Ryoku Hub"), name, r.Body, func() bool { return s.stillAllowed(r, files) })
	switch {
	case err == nil:
		send(w, 200, map[string]string{"name": item.Name})
	case errors.Is(err, tooLarge):
		fail(w, 413, tooLarge.Error())
	case errors.Is(err, os.ErrPermission):
		fail(w, 403, "File sharing unavailable")
	default:
		fail(w, 500, "Could not save this file")
	}
}

func (s Service) pickup(w http.ResponseWriter, r *http.Request, st state, id string) {
	for _, item := range s.pending(st, id) {
		if r.PathValue("id") != item.ID {
			continue
		}
		path := filepath.Join(s.outbox(id), item.ID+"-"+item.Name)
		if item.Tune != nil {
			path = s.tunePath(id, item.ID)
		}
		if r.Method == http.MethodDelete {
			var err error
			if item.Tune != nil {
				err = s.change(func(st *state) error {
					if st.Tunes[id].Item.ID != item.ID {
						return os.ErrNotExist
					}
					s.clearTune(st, id)
					return nil
				})
			} else {
				err = os.Remove(path)
			}
			if err != nil {
				fail(w, 404, "File unavailable")
				return
			}
			send(w, 200, struct{}{})
			return
		}
		f, err := os.Open(path)
		if err != nil {
			break
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(item.Size))
		_, _ = io.Copy(w, f)
		return
	}
	fail(w, 404, "File unavailable")
}
