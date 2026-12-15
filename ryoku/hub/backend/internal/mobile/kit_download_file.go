package mobile

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func downloadFiles(p permissions) bool { return p.Downloads && p.Files }

func (st state) downloadOffer(id string, t desktopJob) (*os.File, *transfer) {
	if !downloadFiles(st.permissions) || t.State != "done" || t.Size < 0 || t.Size > maxFile || t.Done != t.Size ||
		!validName(t.Name) || !filepath.IsAbs(t.Dir) || filepath.Join(t.Dir, t.Name) != t.Path {
		return nil, nil
	}
	key := st.Keys[id]
	job := kitID(key, "job", t.ID)
	if !slices.Contains(st.DownloadJobs[id], job) {
		return nil, nil
	}
	finished, err := time.Parse(time.RFC3339, t.Finished)
	if err != nil {
		return nil, nil
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, t.Path, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, nil
	}
	f := os.NewFile(uintptr(fd), t.Path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != t.Size {
		f.Close()
		return nil, nil
	}
	stat := info.Sys().(*syscall.Stat_t)
	// Ryoget records whole seconds. Bind the offer to this exact file across refresh and pickup.
	if stat.Nlink != 1 || int64(stat.Ctim.Sec) > finished.Unix() {
		f.Close()
		return nil, nil
	}
	identity := fmt.Sprintf("%s:%d:%d:%d:%d:%s", job, stat.Dev, stat.Ino, stat.Ctim.Sec, stat.Ctim.Nsec, t.Name)
	return f, &transfer{ID: kitID(key, "download", identity), Name: t.Name, Size: t.Size}
}

func (s Service) kitDownloadFile(w http.ResponseWriter, r *http.Request, st state, id string) {
	tasks, err := downloadList(r.Context())
	if err != nil {
		fail(w, 503, downloadUnavailable)
		return
	}
	for _, t := range tasks {
		f, offer := st.downloadOffer(id, t)
		if f == nil {
			continue
		}
		if offer.ID != r.PathValue("job") {
			f.Close()
			continue
		}
		defer f.Close()
		if !s.stillAllowed(r, downloadFiles) {
			fail(w, 403, "File sharing paused")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(offer.Size, 10))
		w.Header().Set("Cache-Control", "no-store")
		checked := time.Now()
		for left := offer.Size; left > 0; {
			n, err := io.CopyN(w, f, min(left, 1<<20))
			if err != nil {
				return
			}
			left -= n
			if left > 0 && time.Since(checked) >= time.Second {
				if !s.stillAllowed(r, downloadFiles) {
					return
				}
				checked = time.Now()
			}
		}
		return
	}
	fail(w, 404, "File unavailable. Refresh Downloads.")
}
