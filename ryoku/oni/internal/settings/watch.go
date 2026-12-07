package settings

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"unsafe"

	"golang.org/x/sys/unix"

	"ryoku/oni/internal/paths"
)

// Watch sends the oni object each time it changes on disk. The value at the
// time of the call is the baseline and is not sent, so a caller reads after
// Watch returns. A change to any other key of the file sends nothing, and a
// file that stops parsing keeps the last good value. The channel closes when
// ctx ends or the watch on the directory is lost.
func Watch(ctx context.Context) (<-chan Oni, error) {
	path := paths.ShellJSON()
	dir, name := filepath.Dir(path), filepath.Base(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("could not create %s: %w", dir, err)
	}
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("could not watch the desktop settings: %w", err)
	}
	const mask = unix.IN_CLOSE_WRITE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM | unix.IN_CREATE |
		unix.IN_DELETE | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF
	if _, err := unix.InotifyAddWatch(fd, dir, mask); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("could not watch the desktop settings: %w", err)
	}
	// a non-blocking descriptor joins the runtime poller, so Close from
	// another goroutine wakes a pending Read
	file := os.NewFile(uintptr(fd), "inotify")
	last, _ := Read()
	out := make(chan Oni)
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-stop:
		}
		file.Close()
	}()
	go func() {
		defer close(out)
		defer close(stop)
		buf := make([]byte, 64*1024)
		for {
			n, err := file.Read(buf)
			if err != nil {
				return
			}
			relevant, lost := scan(buf[:n], name)
			if lost {
				return
			}
			if !relevant {
				continue
			}
			cur, err := Read()
			if err != nil || reflect.DeepEqual(cur, last) {
				continue
			}
			last = cur
			select {
			case out <- cur:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

// scan reports whether a batch of inotify events touches name and whether
// the watch on the directory itself ended.
func scan(buf []byte, name string) (relevant, lost bool) {
	for off := 0; off+unix.SizeofInotifyEvent <= len(buf); {
		ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
		end := off + unix.SizeofInotifyEvent + int(ev.Len)
		if end > len(buf) {
			break
		}
		if ev.Mask&(unix.IN_IGNORED|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_Q_OVERFLOW) != 0 {
			if ev.Mask&unix.IN_Q_OVERFLOW != 0 {
				relevant = true
			} else {
				lost = true
			}
		}
		raw := buf[off+unix.SizeofInotifyEvent : end]
		if i := bytes.IndexByte(raw, 0); i >= 0 {
			raw = raw[:i]
		}
		if string(raw) == name {
			relevant = true
		}
		off = end
	}
	return relevant, lost
}
