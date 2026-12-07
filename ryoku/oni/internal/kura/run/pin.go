package run

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// maxPinned is the largest program a pinned run copies into memory.
const maxPinned = 256 << 20

// afterPinCheck runs once a pinned program has passed its check, which is
// the moment a writer to the file would strike; tests change the file there.
var afterPinCheck = func(program string) {}

// sealedCopy copies program into a sealed memory file while hashing the
// bytes it copies, and returns that copy, opened read-only, only when the
// hash matches the pin. A pin exists only for a file the user could change,
// so a program that shares the user's rights (a shielded agent writing the
// workspace, for one) could rewrite it in place after any check of the file
// itself; the sealed copy cannot change, so what was checked is what runs.
//
// The copy runs through /proc/self/fd, which leaves the descriptor open in
// the child on purpose: an interpreter started for a #! script opens the
// script again through that same path. A program that finds its own files
// through /proc/self/exe sees the memory file instead of its real path.
func sealedCopy(program, pin string) (*os.File, error) {
	want, err := hex.DecodeString(strings.TrimSpace(pin))
	if err != nil || len(want) != sha256.Size {
		return nil, fmt.Errorf("The pinned hash for %s is not a SHA-256 in hex.", program)
	}
	src, err := os.Open(program)
	if err != nil {
		return nil, fmt.Errorf("Cannot open %s: %v.", program, cause(err))
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, fmt.Errorf("Cannot read %s: %v.", program, cause(err))
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file.", program)
	}
	tooLarge := fmt.Errorf("%s is larger than %d MiB, too large to copy for a pinned run. Install it where only root can change it, such as /usr/local/bin, and bind it again.", program, maxPinned>>20)
	if info.Size() > maxPinned {
		return nil, tooLarge
	}

	fd, err := unix.MemfdCreate("onid-run", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING|unix.MFD_EXEC)
	if errors.Is(err, unix.EINVAL) {
		// Kernels before 6.3 do not know MFD_EXEC; their memory files are
		// always executable.
		fd, err = unix.MemfdCreate("onid-run", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	}
	if err != nil {
		return nil, fmt.Errorf("Cannot make a sealed copy of %s: %v.", program, err)
	}
	copied := os.NewFile(uintptr(fd), "onid-run")
	defer copied.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(copied, sum), io.LimitReader(src, maxPinned+1))
	if err != nil {
		return nil, fmt.Errorf("Cannot copy %s: %v.", program, cause(err))
	}
	if n > maxPinned {
		return nil, tooLarge
	}
	if _, err := unix.FcntlInt(uintptr(fd), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_SHRINK|unix.F_SEAL_GROW|unix.F_SEAL_SEAL); err != nil {
		return nil, fmt.Errorf("Cannot seal the copy of %s: %v.", program, err)
	}
	if subtle.ConstantTimeCompare(sum.Sum(nil), want) != 1 {
		return nil, fmt.Errorf("%s has changed since it was bound, so it was not run.", program)
	}
	// exec refuses a file that any descriptor holds open for writing, so the
	// run gets a read-only one and the writable one is closed here.
	readOnly, err := os.OpenFile("/proc/self/fd/"+strconv.Itoa(fd), os.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("Cannot open the sealed copy of %s: %v.", program, cause(err))
	}
	afterPinCheck(program)
	return readOnly, nil
}
