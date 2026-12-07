package main

import (
	"io"
	"os"

	"golang.org/x/sys/unix"

	"ryoku/oni/wire"
)

// terminalOf returns the file behind s when it is a terminal.
func terminalOf(s any) (*os.File, bool) {
	f, ok := s.(*os.File)
	if !ok {
		return nil, false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return f, err == nil
}

// sizeOf reads a terminal's size; nil when it cannot be read.
func sizeOf(f *os.File) *wire.TTY {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return nil
	}
	return &wire.TTY{Cols: int(ws.Col), Rows: int(ws.Row)}
}

// sizeSource is the terminal whose size a remote pty should follow: the
// one output goes to, else the one input comes from.
func sizeSource(stdout io.Writer, stdin io.Reader) *os.File {
	if f, ok := terminalOf(stdout); ok {
		return f
	}
	if f, ok := terminalOf(stdin); ok {
		return f
	}
	return nil
}

// makeRaw puts a terminal in raw mode, as ssh does, so every key reaches
// the remote pty; restore puts back what was there.
func makeRaw(f *os.File) (restore func(), err error) {
	fd := int(f.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	raw := *old
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		return nil, err
	}
	return func() { _ = unix.IoctlSetTermios(fd, unix.TCSETS, old) }, nil
}
