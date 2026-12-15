package mobile

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// The socket can outlive the daemon. Connecting to it for a playback poll
// would wake the user unit every time the player exits.
func tunesRunning() bool {
	lock, err := os.OpenFile(tunesSocket()+".lock", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer lock.Close()
	return syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == syscall.EWOULDBLOCK
}

var tunesStartup sync.Mutex

func tunesConnect(ctx context.Context, method string) (net.Conn, error) {
	if method == "get_playback" && !tunesRunning() {
		return nil, errMusicUnavailable
	}
	dial := func() (net.Conn, error) { return new(net.Dialer).DialContext(ctx, "unix", tunesSocket()) }
	switch method {
	case "get_provider", "get_playlist", "get_playlist_more", "get_library", "get_downloads":
	default:
		return dial()
	}
	tunesStartup.Lock()
	defer tunesStartup.Unlock()
	conn, err := dial()
	if err == nil || !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ECONNREFUSED) {
		return conn, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// A second standalone daemon forwards a show-window request to the first.
	if !tunesRunning() && exec.CommandContext(ctx, "systemctl", "--user", "start", "ryotunesd.socket").Run() != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !tunesRunning() {
			daemon := exec.Command("ryotunesd")
			if err := daemon.Start(); err != nil {
				return nil, err
			}
			go func() { _ = daemon.Wait() }()
		}
	}
	for {
		if conn, err := dial(); err == nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}
