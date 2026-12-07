package harness

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"ryoku/oni/internal/paths"
)

// Every file Oni touches in a harness's home goes through this file: each
// directory is opened without following links and the final directory's
// descriptor is kept, so a concurrent path swap cannot redirect a write.

const (
	renameNoReplace = 1
	renameExchange  = 2
	// maxConfigFile bounds what Oni reads from a harness's file.
	maxConfigFile = 1 << 20
)

// integrationRename is renameat2 within one directory. Architectures without
// a known syscall number fail closed instead of falling back to rename.
func integrationRename(dir *os.File, old, new string, flags uintptr) error {
	var number uintptr
	switch runtime.GOARCH {
	case "amd64":
		number = 316
	case "arm64", "riscv64":
		number = 276
	default:
		return errors.New("safe integration file operations are unsupported on this architecture")
	}
	a, err := syscall.BytePtrFromString(old)
	if err != nil {
		return err
	}
	b, err := syscall.BytePtrFromString(new)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(number, dir.Fd(), uintptr(unsafe.Pointer(a)), dir.Fd(), uintptr(unsafe.Pointer(b)), flags, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// integrationSnapshot reads a regular file in dir without following a link.
func integrationSnapshot(dir *os.File, name string) ([]byte, os.FileInfo, error) {
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is not a regular file", name)
	}
	if info.Size() > maxConfigFile {
		return nil, nil, fmt.Errorf("%s exceeds the 1 MiB integration file limit", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfigFile+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxConfigFile {
		return nil, nil, fmt.Errorf("%s exceeds the 1 MiB integration file limit", name)
	}
	return data, info, nil
}

// integrationRejectACL refuses a file with an access ACL: replacing it with
// only its mode could widen who may read it.
func integrationRejectACL(dir *os.File, name string) error {
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("cannot inspect access ACL for %s: %w", name, err)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("cannot inspect access ACL for %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("cannot inspect access ACL for %s: not a regular file", name)
	}
	attr, _ := syscall.BytePtrFromString("system.posix_acl_access")
	_, _, errno := syscall.Syscall6(syscall.SYS_FGETXATTR, uintptr(fd), uintptr(unsafe.Pointer(attr)), 0, 0, 0, 0)
	if errno == syscall.ENODATA {
		return nil
	}
	if errno != 0 {
		return fmt.Errorf("cannot inspect access ACL for %s: %w; check filesystem ACL support", name, errno)
	}
	return fmt.Errorf("%s has an access ACL; remove it or update the file manually to preserve its permissions", name)
}

// integrationBackupName reserves an unused hidden name in dir.
func integrationBackupName(dir *os.File, prefix string) (string, error) {
	tmp, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), prefix)
	if err != nil {
		return "", err
	}
	name := filepath.Base(tmp.Name())
	err = tmp.Close()
	if err == nil {
		err = syscall.Unlinkat(int(dir.Fd()), name)
	}
	return name, err
}

// lockHarness serialises integration changes between Oni processes. The
// lock lives in Oni's own state folder, so Oni leaves nothing in the root of
// the home; the one earlier builds left there goes once the lock is held.
func lockHarness(home string) (*os.File, error) {
	path := filepath.Join(paths.State(), "harness.lock")
	if _, err := ensureDir(path); err != nil {
		return nil, err
	}
	dir, err := integrationDir(path, false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("harness lock is not a regular file")
	}
	if err == nil {
		err = syscall.Flock(fd, syscall.LOCK_EX)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	removeOldLock(home)
	return f, nil
}

// removeOldLock removes ~/.ryoni-harness.lock from earlier builds, and only
// when it is a regular file.
func removeOldLock(home string) {
	old := filepath.Join(home, ".ryoni-harness.lock")
	if info, err := os.Lstat(old); err != nil || !info.Mode().IsRegular() {
		return
	}
	dir, err := integrationDir(old, false)
	if err != nil {
		return
	}
	defer dir.Close()
	_ = syscall.Unlinkat(int(dir.Fd()), filepath.Base(old))
}

func integrationDigest(content []byte) string {
	return fmt.Sprintf("%x\n", sha256.Sum256(content))
}

func digest(content []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(content))
}

// integrationDir opens every directory component of path without following
// links and returns the final directory, creating missing ones when create.
func integrationDir(path string, create bool) (*os.File, error) {
	abs, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}
		next, openErr := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if errors.Is(openErr, syscall.ENOENT) && create {
			if mkdirErr := syscall.Mkdirat(fd, part, 0700); mkdirErr != nil && !errors.Is(mkdirErr, syscall.EEXIST) {
				syscall.Close(fd)
				return nil, mkdirErr
			}
			next, openErr = syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		}
		syscall.Close(fd)
		if openErr != nil {
			return nil, openErr
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), abs), nil
}

// readIntegrationRegular reads path, reporting an absent file as absent.
func readIntegrationRegular(path string) ([]byte, bool, error) {
	state, err := readState(path)
	return state.data, state.exists, err
}

// fileState is a file as Oni last saw it; publishFile and removeFile act
// only while the file is still exactly that.
type fileState struct {
	data   []byte
	info   os.FileInfo
	exists bool
}

func readState(path string) (fileState, error) {
	dir, err := integrationDir(path, false)
	if errors.Is(err, syscall.ENOENT) {
		return fileState{}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	defer dir.Close()
	data, info, err := integrationSnapshot(dir, filepath.Base(path))
	if errors.Is(err, syscall.ENOENT) {
		return fileState{}, nil
	}
	if errors.Is(err, syscall.ELOOP) {
		return fileState{}, fmt.Errorf("%s is a symbolic link; Oni does not change linked files", path)
	}
	if err != nil {
		return fileState{}, err
	}
	return fileState{data: data, info: info, exists: true}, nil
}

// same reports whether dir/name still holds what s describes.
func (s fileState) same(dir *os.File, name string) bool {
	data, info, err := integrationSnapshot(dir, name)
	if !s.exists {
		return errors.Is(err, syscall.ENOENT)
	}
	return err == nil && os.SameFile(s.info, info) && s.info.Mode() == info.Mode() && bytes.Equal(s.data, data)
}

// publishFile replaces path with data while it still holds prev, keeping the
// file's mode. A new file is created 0600.
func publishFile(path string, prev fileState, data []byte) (result error) {
	dir, err := integrationDir(path, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	if !prev.same(dir, name) {
		return fmt.Errorf("%s changed while Oni was updating it; nothing was written", path)
	}
	mode := os.FileMode(0600)
	if prev.exists {
		if err := integrationRejectACL(dir, name); err != nil {
			return err
		}
		mode = prev.info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(fmt.Sprintf("/proc/self/fd/%d", dir.Fd()), ".oni-"+name+"-*")
	if err != nil {
		return err
	}
	tmpName := filepath.Base(tmp.Name())
	keep := false
	defer func() {
		if !keep {
			if err := syscall.Unlinkat(int(dir.Fd()), tmpName); err != nil && !errors.Is(err, syscall.ENOENT) {
				result = errors.Join(result, fmt.Errorf("could not remove the temporary file %s: %w", filepath.Join(filepath.Dir(path), tmpName), err))
			}
		}
	}()
	err = tmp.Chmod(mode)
	if err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	if !prev.exists {
		if err := integrationRename(dir, tmpName, name, renameNoReplace); err != nil {
			return fmt.Errorf("could not create %s: %w", path, err)
		}
		_ = dir.Sync()
		return nil
	}
	if err := integrationRename(dir, tmpName, name, renameExchange); err != nil {
		return fmt.Errorf("could not replace %s: %w", path, err)
	}
	// The displaced file now sits at tmpName. If another writer slipped in,
	// both versions stay on disk for the user rather than one being lost.
	if !prev.same(dir, tmpName) {
		keep = true
		return fmt.Errorf("%s changed while Oni was replacing it; the other version is kept at %s", path, filepath.Join(filepath.Dir(path), tmpName))
	}
	_ = dir.Sync()
	return nil
}

// removeFile deletes path while it still holds prev.
func removeFile(path string, prev fileState) error {
	if !prev.exists {
		return nil
	}
	dir, err := integrationDir(path, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(path)
	if !prev.same(dir, name) {
		return fmt.Errorf("%s changed; Oni kept it as it is", path)
	}
	hidden, err := integrationBackupName(dir, ".oni-removed-*")
	if err != nil {
		return err
	}
	if err := integrationRename(dir, name, hidden, renameNoReplace); err != nil {
		return err
	}
	if !prev.same(dir, hidden) {
		if err := integrationRename(dir, hidden, name, renameNoReplace); err != nil {
			return fmt.Errorf("%s changed during removal; it is kept at %s", path, filepath.Join(filepath.Dir(path), hidden))
		}
		return fmt.Errorf("%s changed during removal; Oni put it back unchanged", path)
	}
	if err := syscall.Unlinkat(int(dir.Fd()), hidden); err != nil {
		return fmt.Errorf("could not remove %s: %w", path, err)
	}
	_ = dir.Sync()
	return nil
}

// createIntegrationFile creates path, refusing to replace anything.
func createIntegrationFile(path string, content []byte, mode os.FileMode) error {
	dir, err := integrationDir(path, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), filepath.Base(path), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, uint32(mode.Perm()))
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), path)
	_, err = file.Write(content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s failed; partial file preserved: %w", path, err)
	}
	return nil
}

// removeIntegrationPath deletes path when it holds exactly expected.
func removeIntegrationPath(path string, expected []byte) error {
	state, err := readState(path)
	if err != nil {
		return err
	}
	if !state.exists {
		return fmt.Errorf("%s is missing", path)
	}
	if !bytes.Equal(state.data, expected) {
		return fmt.Errorf("%s changed; preserving it", path)
	}
	return removeFile(path, state)
}

// ensureDir creates the missing folders above path, each 0700, and returns
// the ones it made, outermost first, so undo can take them away again.
func ensureDir(path string) ([]string, error) {
	abs, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer func() { syscall.Close(fd) }()
	var made []string
	cur := "/"
	for _, part := range strings.Split(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		next, err := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if errors.Is(err, syscall.ENOENT) {
			mkErr := syscall.Mkdirat(fd, part, 0700)
			if mkErr != nil && !errors.Is(mkErr, syscall.EEXIST) {
				return made, mkErr
			}
			if mkErr == nil {
				made = append(made, cur)
			}
			next, err = syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		}
		if err != nil {
			return made, err
		}
		syscall.Close(fd)
		fd = next
	}
	return made, nil
}

// removeDirs removes the folders Oni made that are empty again, innermost
// first. A folder that holds anything stays, and so do the ones above it.
func removeDirs(dirs []string) {
	for i := len(dirs) - 1; i >= 0; i-- {
		parent, err := integrationDir(dirs[i], false)
		if err != nil {
			return
		}
		err = rmdirAt(parent, filepath.Base(dirs[i]))
		parent.Close()
		if err != nil && !errors.Is(err, syscall.ENOENT) {
			return
		}
	}
}

// rmdirAt removes an empty directory name inside dir.
func rmdirAt(dir *os.File, name string) error {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, dir.Fd(), uintptr(unsafe.Pointer(p)), atRemoveDir)
	if errno != 0 {
		return errno
	}
	return nil
}

// atRemoveDir is Linux's AT_REMOVEDIR, which the syscall package lacks.
const atRemoveDir = 0x200
