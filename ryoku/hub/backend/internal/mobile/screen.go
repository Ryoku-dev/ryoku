package mobile

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type connectionKey struct{}

func connectionContext(ctx context.Context, conn net.Conn) context.Context {
	if secured, ok := conn.(*tls.Conn); ok {
		conn = secured.NetConn()
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		return context.WithValue(ctx, connectionKey{}, tcp)
	}
	return ctx
}

// Keep stale video out of the send queue when a wireless link slows down.
func limitPendingVideo(ctx context.Context) func() {
	tcp, _ := ctx.Value(connectionKey{}).(*net.TCPConn)
	if tcp == nil {
		return func() {}
	}
	raw, err := tcp.SyscallConn()
	if err != nil {
		return func() {}
	}
	var restore = func() {}
	_ = raw.Control(func(fd uintptr) {
		const opts = unix.TCP_NOTSENT_LOWAT
		previous, err := unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, opts)
		if err != nil || unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, opts, 32768) != nil {
			return
		}
		restore = func() {
			_ = raw.Control(func(current uintptr) {
				_ = unix.SetsockoptInt(int(current), unix.IPPROTO_TCP, opts, previous)
			})
		}
	})
	return restore
}

func screens(p permissions) bool { return p.Screen }

type screenBridge struct {
	Service
	open    func(context.Context, context.CancelFunc) (uint32, *os.File, func(), error)
	session sync.Mutex
	mu      sync.Mutex
	viewer  string
}

func (b *screenBridge) active(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return id != "" && b.viewer == id
}

func (b *screenBridge) viewerID(id string) {
	b.mu.Lock()
	b.viewer = id
	b.mu.Unlock()
}

func (b Service) watchAccess(ctx context.Context, cancel context.CancelFunc, r *http.Request, id string, allowed func(permissions) bool, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			st, err := b.read()
			if err != nil || !allowed(st.forPhone(id)) || st.authorized(r) != id || !b.eventUnlocked(ctx) {
				cancel()
				return
			}
		}
	}
}

func (b *screenBridge) stream(w http.ResponseWriter, r *http.Request, _ state, id string) {
	width, rate := "1280", "30"
	switch r.URL.Query().Get("quality") {
	case "balanced", "":
	case "sharp":
		width, rate = "1920", "60"
	default:
		fail(w, 400, "Choose a display quality")
		return
	}
	if r.Method != http.MethodGet {
		fail(w, 405, "Start a screen session from Hub")
		return
	}
	helper, err := exec.LookPath("ryoku-hub-stream")
	if err != nil {
		fail(w, 503, "Install the Ryoku Hub desktop streaming helper first.")
		return
	}
	if !b.session.TryLock() {
		fail(w, 409, "Another screen session is open. End it first.")
		return
	}
	defer b.session.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go b.watchAccess(ctx, cancel, r, id, screens, 125*time.Millisecond)
	node, remote, closePortal, err := b.open(ctx, cancel)
	if err != nil {
		fail(w, 409, "No screen shared. Choose a display on Ryoku and try again.")
		return
	}
	defer closePortal()
	defer remote.Close()
	if !b.stillAllowed(r, screens) || ctx.Err() != nil {
		fail(w, 403, "Screen sharing ended")
		return
	}
	cmd := exec.CommandContext(ctx, helper, strconv.FormatUint(uint64(node), 10), width, rate)
	cmd.ExtraFiles = []*os.File{remote}
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		fail(w, 503, "Couldn’t start the Ryoku video encoder.")
		return
	}
	remote.Close()
	defer func() { cancel(); pipe.Close(); cmd.Wait() }()
	frames := make(chan []byte)
	go readFrames(ctx, pipe, frames)
	go b.output(ctx, "notify-send", "-a", "Ryoku Hub", "-i", "video-display", "Sharing your desktop", "A paired phone can see this display. Stop sharing in Super+K → Phone.")
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	var first []byte
	select {
	case first = <-frames:
	case <-ctx.Done():
	case <-deadline.C:
	}
	if first == nil || ctx.Err() != nil {
		fail(w, 503, "No video from the selected display. Check screen sharing on Ryoku.")
		return
	}
	restore := limitPendingVideo(ctx)
	defer restore()
	b.viewerID(id)
	defer b.viewerID("")
	w.Header().Set("Content-Type", "application/vnd.ryoku.avc")
	controller := http.NewResponseController(w)
	sendFrame := func(data []byte) bool {
		if ctx.Err() != nil || data == nil {
			return false
		}
		_ = controller.SetWriteDeadline(time.Now().Add(1500 * time.Millisecond))
		_, err := w.Write(data)
		if err != nil || controller.Flush() != nil {
			return false
		}
		_ = controller.SetWriteDeadline(time.Time{})
		return true
	}
	if !sendFrame(first) {
		return
	}
	heartbeat := time.NewTicker(2 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if !sendFrame(make([]byte, 8)) {
				return
			}
		case data := <-frames:
			if !sendFrame(data) {
				return
			}
		}
	}
}

// Keep a single access unit in flight. The helper discards stale raw frames before encoding.
func readFrames(ctx context.Context, src io.Reader, frames chan<- []byte) {
	defer close(frames)
	var header [8]byte
	for {
		if _, err := io.ReadFull(src, header[:]); err != nil {
			return
		}
		width, height, n := binary.BigEndian.Uint16(header[:]), binary.BigEndian.Uint16(header[2:]), binary.BigEndian.Uint32(header[4:])
		if width == 0 || height == 0 || width > 4096 || height > 4096 || n == 0 || n > 4<<20 {
			return
		}
		packet := make([]byte, n+8)
		copy(packet, header[:])
		if _, err := io.ReadFull(src, packet[8:]); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case frames <- packet:
		}
	}
}
