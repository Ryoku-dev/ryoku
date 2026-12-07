package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"ryoku/oni/wire"
)

// RuntimeDir returns Oni's runtime directory, creating it when missing. It
// refuses a directory another user could reach or swap, because every socket
// in it is trusted by name.
func RuntimeDir() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	name := "onid"
	if base == "" {
		base = os.TempDir()
		name = fmt.Sprintf("onid-%d", os.Getuid())
	}
	dir := filepath.Join(base, name)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", fmt.Errorf("could not create the Oni runtime directory %s: %w", dir, err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", fmt.Errorf("could not check the Oni runtime directory %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("the Oni runtime directory %s is not a directory", dir)
	}
	if info.Mode().Perm() != 0o700 {
		return "", fmt.Errorf("the Oni runtime directory %s has mode %04o; it must be 0700", dir, info.Mode().Perm())
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Getuid()) {
		return "", fmt.Errorf("the Oni runtime directory %s is not owned by the current user", dir)
	}
	return dir, nil
}

// SocketPath returns the socket that serves side inside the runtime directory.
func SocketPath(side wire.Side) (string, error) {
	name := socketName(side)
	if name == "" {
		return "", fmt.Errorf("the %s side has no socket", side)
	}
	dir, err := RuntimeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func socketName(side wire.Side) string {
	switch side {
	case wire.SideAgent:
		return "onid.sock"
	case wire.SideAdmin:
		return "control.sock"
	case wire.SideKuraAdmin:
		return "kura-admin.sock"
	case wire.SideLink:
		return "kura-link.sock"
	}
	return ""
}
