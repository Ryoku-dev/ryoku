// Package control is onid in its control role: it serves the agent and admin
// sockets, the Gate on the ports the shell hands over, and the supervisor
// link to the shell, and it starts and supervises the Kura keeper. It runs
// only while the shell holds its lifeline and Oni is on.
package control

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// Fixed timings of the role.
const (
	idleExit     = 60 * time.Second
	keeperRetry  = 5 * time.Second
	keeperReady  = 5 * time.Second
	keeperStopIn = 5 * time.Second
)

// disabledSentence is what every request hears while Oni is off; the desktop
// bar matches it exactly.
const disabledSentence = "Oni is disabled in Ryoku Settings"

// Options start the control role. Main fills them from the environment the
// shell sets; tests fill them directly.
type Options struct {
	// Lifeline is the read end the shell holds open while onid may run.
	Lifeline *os.File
	// Link is the supervisor link to the shell; nil runs without a desktop.
	Link net.Conn
	// Gate are the listeners the shell bound for the Gate.
	Gate []net.Listener
	// Self is the onid program; empty means this executable.
	Self string
	// AppPath is the Oni app the kernel must name as the peer of an op
	// only the person may call; empty means ryoni-app beside Self.
	AppPath string
	// Log receives what only the daemon's own stderr may show.
	Log io.Writer

	// Seams for tests; nil means the real one.
	PeerOf      func(*net.UnixConn) (peer.Info, error)
	StartKeeper func(channel *os.File) (KeeperProcess, error)
	Focus       func(ctx context.Context) (wire.WindowFocusResult, error)
	// Idle is how long the daemon waits with nothing to do before it exits.
	Idle time.Duration
	// KeeperRetry is the shortest time between two keeper starts.
	KeeperRetry time.Duration
	// ConnIdle and FrameTimeout bound how long a client may keep a
	// connection idle and take over one frame.
	ConnIdle     time.Duration
	FrameTimeout time.Duration
	// WriteTimeout bounds one write to a client.
	WriteTimeout time.Duration
}

func (o *Options) defaults() error {
	if o.Lifeline == nil {
		return errors.New("Oni must be started by the Ryoku shell.")
	}
	if o.Log == nil {
		o.Log = os.Stderr
	}
	if o.Self == "" {
		self, err := os.Executable()
		if err != nil {
			return fmt.Errorf("Oni cannot find its own program: %w", err)
		}
		o.Self = self
	}
	if o.PeerOf == nil {
		o.PeerOf = peer.Of
	}
	if o.StartKeeper == nil {
		o.StartKeeper = startKeeperProcess
	}
	if o.Focus == nil {
		o.Focus = focusedWindow
	}
	if o.Idle == 0 {
		o.Idle = idleExit
	}
	if o.KeeperRetry == 0 {
		o.KeeperRetry = keeperRetry
	}
	if o.AppPath == "" {
		o.AppPath = filepath.Join(filepath.Dir(o.Self), "ryoni-app")
	}
	if o.ConnIdle == 0 {
		o.ConnIdle = connIdle
	}
	if o.FrameTimeout == 0 {
		o.FrameTimeout = frameTimeout
	}
	if o.WriteTimeout == 0 {
		o.WriteTimeout = writeTimeout
	}
	return nil
}

// Main runs the control role with the descriptors the shell passed: the
// lifeline on ONID_LIFELINE_FD, the link on ONID_LINK_FD and the Gate's
// listeners on ONID_GATE_FDS. It refuses to run without a valid lifeline.
func Main() error {
	inherited := []int{}
	lifeline, err := inheritedFD("ONID_LIFELINE_FD", 3)
	if err != nil {
		return err
	}
	inherited = append(inherited, lifeline)
	opts := Options{}
	f := os.NewFile(uintptr(lifeline), "Oni shell lifeline")
	if f == nil {
		return errors.New("The Oni shell lifeline is missing.")
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&(os.ModeNamedPipe|os.ModeSocket) == 0 {
		return errors.New("The Oni shell lifeline is not a pipe or a socket.")
	}
	opts.Lifeline = f
	if os.Getenv("ONID_LINK_FD") != "" {
		fd, err := inheritedFD("ONID_LINK_FD", 4)
		if err != nil {
			return err
		}
		inherited = append(inherited, fd)
		lf := os.NewFile(uintptr(fd), "Oni supervisor link")
		conn, err := net.FileConn(lf)
		lf.Close()
		if err != nil {
			return errors.New("The Oni supervisor link is not a socket.")
		}
		opts.Link = conn
	}
	if names := os.Getenv("ONID_GATE_FDS"); names != "" {
		for name := range strings.SplitSeq(names, ",") {
			fd, err := strconv.Atoi(name)
			if err != nil || fd < 5 {
				return fmt.Errorf("ONID_GATE_FDS names %q, which is not a Gate socket.", name)
			}
			inherited = append(inherited, fd)
			gf := os.NewFile(uintptr(fd), "Oni Gate socket")
			ln, err := net.FileListener(gf)
			gf.Close()
			if err != nil {
				return fmt.Errorf("The Gate socket on descriptor %d is not a listening socket.", fd)
			}
			opts.Gate = append(opts.Gate, ln)
		}
	}
	// The shell hands these over without close-on-exec; no child of onid
	// may inherit the lifeline, the link or the Gate's ports.
	for _, fd := range inherited {
		syscall.CloseOnExec(fd)
	}
	for _, name := range []string{"ONID_LIFELINE_FD", "ONID_LINK_FD", "ONID_GATE_FDS"} {
		os.Unsetenv(name)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	return Run(ctx, opts)
}

// inheritedFD reads the descriptor number the shell put in name; it must be
// exactly the one the contract assigns.
func inheritedFD(name string, want int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return 0, errors.New("Oni must be started by the Ryoku shell.")
	}
	if value != strconv.Itoa(want) {
		return 0, fmt.Errorf("%s must be %d, not %q.", name, want, value)
	}
	return want, nil
}
