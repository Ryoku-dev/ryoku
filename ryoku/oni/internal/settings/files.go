package settings

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// ReadFile decodes one of Oni's own JSON files, such as gate.json, into v.
// A missing file returns an error that matches os.ErrNotExist.
func ReadFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return nil
}

// WriteFile replaces one of Oni's own JSON files with v: a 0600 temporary
// file with a random name in a 0700 directory, synced and renamed over the
// target, so a reader sees the old file or the new one and never half of
// either. A symbolic link in place of the directory is refused, so neither
// the mode change nor the file lands somewhere else.
func WriteFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode %s: %w", path, err)
	}
	b = append(b, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(dir), err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	d, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return openError(dir, err)
	}
	defer d.Close()
	if err := d.Chmod(0o700); err != nil {
		return fmt.Errorf("could not make %s private: %w", dir, err)
	}
	// every step below is relative to the opened directory, so swapping the
	// directory for a link after the check changes nothing
	dirfd := int(d.Fd())
	base := filepath.Base(path)
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	tmp := "." + base + ".tmp-" + hex.EncodeToString(random[:])
	fd, err := unix.Openat(dirfd, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	f := os.NewFile(uintptr(fd), tmp)
	_, err = f.Write(b)
	if err == nil {
		err = f.Chmod(0o600)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = unix.Renameat(dirfd, tmp, dirfd, base)
	}
	if err != nil {
		_ = unix.Unlinkat(dirfd, tmp, 0)
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	// a directory that cannot sync was still renamed into, so its error
	// changes nothing for the caller
	_ = d.Sync()
	return nil
}
