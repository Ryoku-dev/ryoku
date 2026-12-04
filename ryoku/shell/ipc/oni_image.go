package main

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func oniReadImage(path string) (string, error) {
	unavailable := errors.New("Could not read the selected image")
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" || filepath.Dir(path) != filepath.Clean(runtime) || !strings.HasPrefix(filepath.Base(path), "oni-shot-") {
		return "", unavailable
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", unavailable
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", unavailable
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return "", unavailable
	}
	defer func() {
		current, err := os.Lstat(path)
		if err == nil && os.SameFile(info, current) {
			_ = os.Remove(path)
		}
	}()
	if info.Size() > 2*1024*1024 {
		return "", unavailable
	}
	image, err := io.ReadAll(io.LimitReader(file, 2*1024*1024+1))
	if err != nil || len(image) == 0 || len(image) > 2*1024*1024 {
		return "", unavailable
	}
	defer clear(image)
	return base64.StdEncoding.EncodeToString(image), nil
}
