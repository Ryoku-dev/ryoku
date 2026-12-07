package store

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// ErrPinMismatch is a pinned program whose content changed since it was
// bound. The keeper refuses to run it until the user binds it again.
var ErrPinMismatch = errors.New("The program changed since it was bound to this item, so it was not run. Bind it again if the change is yours.")

// maxLinks bounds how many symbolic links one path may pass through, as the
// kernel does.
const maxLinks = 40

// pinProgram checks that path is a program and, when the user could replace
// it, returns the SHA-256 the keeper checks before it runs the file.
func pinProgram(path string) (pinned bool, sum string, err error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return false, "", invalid("There is no program at that path.")
	}
	controlled, err := userControlled(path)
	if err != nil {
		return false, "", invalid("There is no program at that path.")
	}
	if !controlled {
		return false, "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, "", invalid("The program cannot be read, so it cannot be pinned.")
	}
	defer f.Close()
	sum, err = fileSHA256(f)
	if err != nil {
		return false, "", invalid("The program cannot be read, so it cannot be pinned.")
	}
	return true, sum, nil
}

func fileSHA256(f *os.File) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, io.NewSectionReader(f, 0, 1<<62)); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// CheckPin reports ErrPinMismatch when b is a pinned program binding and the
// open file f, the one the keeper is about to run, is not what was pinned.
// It reads f from its start without moving its offset.
func CheckPin(b Binding, f *os.File) error {
	if b.Kind != BindProgram || !b.Pinned {
		return nil
	}
	sum, err := fileSHA256(f)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(sum), []byte(b.SHA256)) != 1 {
		return ErrPinMismatch
	}
	return nil
}

// userControlled reports whether the user could change what path names:
// any directory on the way, any symbolic link on the way, or the file
// itself, that the user owns or may write, following every link the path
// passes through and checking the chain of each link's target as well.
func userControlled(path string) (bool, error) {
	links := 0
	pending := strings.Split(strings.TrimPrefix(filepath.Clean(path), "/"), "/")
	current := "/"
	if controlled(current) {
		return true, nil
	}
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			current = filepath.Dir(current)
			continue
		}
		next := filepath.Join(current, name)
		info, err := os.Lstat(next)
		if err != nil {
			return false, err
		}
		if controlled(next) {
			return true, nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			current = next
			continue
		}
		if links++; links > maxLinks {
			return false, errors.New("too many links")
		}
		target, err := os.Readlink(next)
		if err != nil {
			return false, err
		}
		if filepath.IsAbs(target) {
			current = "/"
		}
		pending = append(strings.Split(target, "/"), pending...)
	}
	return false, nil
}

// controlled reports a path, not followed if it is a link, that the user
// owns or may write. A link's own mode means nothing, so a link counts only
// by its owner; its directory and its target are checked on their own.
func controlled(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) == os.Getuid() {
		return true
	}
	return info.Mode()&os.ModeSymlink == 0 && unix.Access(path, unix.W_OK) == nil
}
