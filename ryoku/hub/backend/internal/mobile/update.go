package mobile

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const maxAPK = 128 << 20

type apkBuild struct {
	Name   string `json:"name"`
	Digest string `json:"sha256"`
	Size   int64  `json:"bytes"`
}

func updates(p permissions) bool { return p.Updates }

func (s Service) stageAPK(path string) error {
	name := filepath.Base(path)
	if !validName(name) || !strings.EqualFold(filepath.Ext(name), ".apk") {
		return errors.New("choose a Ryoku Hub APK")
	}
	src, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer src.Close()
	stat, err := src.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() <= 0 || stat.Size() > maxAPK {
		return errors.New("choose an APK up to 128 MiB")
	}
	tmp, err := os.CreateTemp(s.Dir, ".build-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(src, maxAPK+1))
	if err != nil || n != stat.Size() {
		return errors.New("could not copy the complete APK")
	}
	z, err := zip.NewReader(tmp, n)
	if err != nil {
		return errors.New("invalid APK")
	}
	if file, err := z.Open("AndroidManifest.xml"); err != nil {
		return errors.New("missing Android manifest")
	} else {
		file.Close()
	}
	build := &apkBuild{name, hex.EncodeToString(sum.Sum(nil)), n}
	return s.change(func(st *state) error {
		if err := os.Rename(tmp.Name(), filepath.Join(s.Dir, "update.apk")); err != nil {
			return err
		}
		st.Build = build
		return nil
	})
}

func (s Service) fetchAPK(w http.ResponseWriter, r *http.Request, st state, _ string) {
	b := st.Build
	if b == nil || b.Digest != r.PathValue("digest") {
		fail(w, 404, "Check for updates again")
		return
	}
	file, err := os.OpenFile(filepath.Join(s.Dir, "update.apk"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		fail(w, 404, "Choose the APK on your computer again")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != b.Size || b.Size > maxAPK {
		fail(w, 409, "Update changed")
		return
	}
	if !s.stillAllowed(r, updates) {
		fail(w, 403, "Updates are off")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "update.apk", info.ModTime(), file)
}
