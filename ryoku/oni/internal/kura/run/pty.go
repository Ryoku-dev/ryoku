package run

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// openPTY returns a pseudo-terminal pair. The child end comes from
// TIOCGPTPEER on the master itself, so no path under /dev/pts is trusted to
// still name the same terminal between the unlock and the open.
func openPTY(size TTY) (master, child *os.File, err error) {
	mfd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("Cannot open a terminal: %v.", err)
	}
	if err := unix.IoctlSetPointerInt(mfd, unix.TIOCSPTLCK, 0); err != nil {
		unix.Close(mfd)
		return nil, nil, fmt.Errorf("Cannot unlock a terminal: %v.", err)
	}
	sfd, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(mfd), uintptr(unix.TIOCGPTPEER), uintptr(unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC))
	if errno != 0 {
		unix.Close(mfd)
		return nil, nil, fmt.Errorf("Cannot open the program side of a terminal: %v.", errno)
	}
	if err := setSize(mfd, size); err != nil {
		unix.Close(mfd)
		unix.Close(int(sfd))
		return nil, nil, err
	}
	// Nonblocking puts the master in the runtime poller, so closing it ends a
	// read that a stray holder of the child end would otherwise keep open.
	if err := unix.SetNonblock(mfd, true); err != nil {
		unix.Close(mfd)
		unix.Close(int(sfd))
		return nil, nil, fmt.Errorf("Cannot prepare a terminal: %v.", err)
	}
	return os.NewFile(uintptr(mfd), "/dev/ptmx"), os.NewFile(sfd, "pty"), nil
}

func setSize(fd int, size TTY) error {
	if size.Cols <= 0 || size.Rows <= 0 || size.Cols > 0xffff || size.Rows > 0xffff {
		return fmt.Errorf("A terminal size of %d by %d is not usable.", size.Cols, size.Rows)
	}
	ws := &unix.Winsize{Col: uint16(size.Cols), Row: uint16(size.Rows)}
	if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, ws); err != nil {
		return fmt.Errorf("Cannot set the terminal size: %v.", err)
	}
	return nil
}

// eofByte is what the terminal's line discipline treats as end of input.
func eofByte(fd int) byte {
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil || t.Cc[unix.VEOF] == 0 {
		return 0x04
	}
	return t.Cc[unix.VEOF]
}
