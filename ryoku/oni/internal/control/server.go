package control

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// Limits on what one client may hold of a socket.
const (
	// maxConns is how many connections one socket keeps; more are closed
	// at once.
	maxConns = 64
	// frameTimeout is how long a frame may take from its first byte to
	// its last.
	frameTimeout = 10 * time.Second
	// connIdle is how long a connection may wait between requests.
	connIdle = 5 * time.Minute
	// writeTimeout is how long one write to a client may take.
	writeTimeout = 10 * time.Second
)

// server is one of onid's two sockets.
type server struct {
	d    *daemon
	side wire.Side
	ln   *net.UnixListener
	// msgCap is the largest message any op of this side may send, checked
	// against a frame's header before its payload is read.
	msgCap int

	mu    sync.Mutex
	conns map[*net.UnixConn]bool
	wg    sync.WaitGroup
}

// listenSide opens path for side, private to this user. The runtime
// directory is already 0700; the socket mode keeps it private if it is
// ever moved.
func listenSide(d *daemon, side wire.Side, path string) (*server, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("could not clear the old %s socket: %w", side, err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("could not open the %s socket: %w", side, err)
	}
	ln.SetUnlinkOnClose(true)
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return nil, fmt.Errorf("could not make the %s socket private: %w", side, err)
	}
	msgCap := 0
	for op, spec := range wire.Ops {
		if wire.Accepts(side, op) {
			msgCap = max(msgCap, spec.Cap)
		}
	}
	return &server{d: d, side: side, ln: ln, msgCap: min(msgCap, wire.MaxMessage), conns: map[*net.UnixConn]bool{}}, nil
}

func (s *server) serve() {
	for {
		nc, err := s.ln.AcceptUnix()
		if err != nil {
			return
		}
		s.mu.Lock()
		full := len(s.conns) >= maxConns
		if !full {
			s.conns[nc] = true
		}
		s.mu.Unlock()
		if full {
			nc.Close()
			continue
		}
		s.wg.Add(1)
		go s.handle(nc)
	}
}

// close stops accepting and closes every connection, which cancels its
// request, then waits for the handlers.
func (s *server) close() {
	s.ln.Close()
	s.mu.Lock()
	for nc := range s.conns {
		nc.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// handle admits one peer of this user and serves its requests one at a time.
func (s *server) handle(nc *net.UnixConn) {
	defer s.wg.Done()
	defer func() {
		s.mu.Lock()
		delete(s.conns, nc)
		s.mu.Unlock()
		nc.Close()
	}()
	info, err := s.d.opts.PeerOf(nc)
	if errors.Is(err, peer.ErrHidden) && info.SameUser() {
		s.d.logf("refused process %d, whose program it cannot read", info.Pid)
		_ = nc.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_ = wire.NewConn(nc).WriteRefusal(wire.NewError(wire.CodeDenied, hiddenSentence))
		return
	}
	if err != nil || !info.SameUser() {
		return
	}
	// Who the peer is gets decided here, before the ready byte, because the
	// Oni app lets its /proc entry be read only until that byte arrives.
	shielded := isolated(info.Pid)
	app := !shielded && info.Runs(s.d.opts.AppPath)
	// harnesses reach Oni on the agent side; the admin side is the person's
	via := ""
	if s.side == wire.SideAgent {
		via = viaHarness(info.Pid)
	}
	s.d.count(&s.d.conns, 1)
	defer s.d.count(&s.d.conns, -1)
	wc := wire.NewConn(&writeDeadline{c: nc, limit: s.d.opts.WriteTimeout})
	// The process's place is taken before its ready byte, so a program
	// that saw every earlier connection ready finds them all counted.
	key := procKey{info.Pid, info.Start}
	if !s.d.joinProc(key) {
		if wc.WriteReady() == nil {
			refuse(wc, nc, "Oni already has 16 connections from this program, so it refused one more. Close one and try again.")
		}
		return
	}
	defer s.d.leaveProc(key)
	if wc.WriteReady() != nil {
		return
	}
	c := &conn{wc: wc, nc: nc, side: s.side, peer: info, isolated: shielded, app: app, via: via, idle: s.d.opts.ConnIdle,
		owned: map[string]bool{}, joined: map[string]bool{}}
	defer s.d.connEnded(c)
	c.setBusy(false)
	frames := make(chan frameRead)
	stop := make(chan struct{})
	defer close(stop)
	go c.readFrames(s.msgCap, s.d.opts.FrameTimeout, frames, stop)
	for {
		var fr frameRead
		select {
		case <-s.d.ctx.Done():
			return
		case fr = <-frames:
		}
		if fr.err != nil || fr.f.Type != wire.FrameMessage {
			return
		}
		m, err := wire.DecodeMessage(fr.f.Payload)
		if err != nil {
			return
		}
		switch m := m.(type) {
		case *wire.Request:
			c.setBusy(true)
			ok := s.d.mux.request(c, m, len(fr.f.Payload), frames)
			c.setBusy(false)
			if !ok {
				return
			}
		case *wire.Cancel, *wire.Event:
			// late signals for a request that already ended
		default:
			return
		}
	}
}

// conn is one admitted peer.
type conn struct {
	wc   *wire.Conn
	nc   *net.UnixConn
	side wire.Side
	peer peer.Info
	// isolated is a peer in another pid namespace: a shielded program.
	isolated bool
	// app is a peer that ran the Oni app's file when it connected.
	app bool
	// via is the harness the peer runs under by its parents' names; a
	// label only, see viaHarness.
	via  string
	idle time.Duration

	// deadlineMu orders the read deadline the reader sets for a frame with
	// the one a request sets while it runs; it also guards owned and
	// joined.
	deadlineMu sync.Mutex
	busy       bool
	inFrame    bool
	// owned are the sessions this connection opened: they end with it.
	owned map[string]bool
	// joined are the sessions this connection's requests named.
	joined map[string]bool
}

// setBusy lets a running request wait as long as it needs; between
// requests the connection must send its next one within the idle time.
func (c *conn) setBusy(busy bool) {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	c.busy = busy
	if !c.inFrame {
		c.restDeadlineLocked()
	}
}

// own records a session this connection opened, or forgets one it closed.
// A connection that owns a session holds it open, so it is never idle.
func (c *conn) own(id string, owned bool) {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	if owned {
		c.owned[id] = true
	} else {
		delete(c.owned, id)
	}
	if !c.inFrame {
		c.restDeadlineLocked()
	}
}

func (c *conn) restDeadlineLocked() {
	if c.busy || len(c.owned) > 0 {
		_ = c.nc.SetReadDeadline(time.Time{})
	} else {
		_ = c.nc.SetReadDeadline(time.Now().Add(c.idle))
	}
}

// writeDeadline gives every write to a client a time limit, so a client
// that stops reading cannot hold a handler, a subscription or the daemon.
// It wraps the connection rather than embedding it, so a gathered write
// cannot reach the socket around Write.
//
// A write that fails may have sent part of a frame, after which nothing
// else sent on the stream can be read as a frame, so the first failure
// closes the connection. Left open, a later small write such as the
// failed request's reply can still fit in the socket buffer, and a client
// that stopped reading would be kept until its idle time.
type writeDeadline struct {
	c     *net.UnixConn
	limit time.Duration
}

func (w *writeDeadline) Write(p []byte) (int, error) {
	_ = w.c.SetWriteDeadline(time.Now().Add(w.limit))
	n, err := w.c.Write(p)
	if err != nil {
		_ = w.c.Close()
	}
	return n, err
}

func (w *writeDeadline) Read(p []byte) (int, error)         { return w.c.Read(p) }
func (w *writeDeadline) Close() error                       { return w.c.Close() }
func (w *writeDeadline) LocalAddr() net.Addr                { return w.c.LocalAddr() }
func (w *writeDeadline) RemoteAddr() net.Addr               { return w.c.RemoteAddr() }
func (w *writeDeadline) SetDeadline(t time.Time) error      { return w.c.SetDeadline(t) }
func (w *writeDeadline) SetReadDeadline(t time.Time) error  { return w.c.SetReadDeadline(t) }
func (w *writeDeadline) SetWriteDeadline(t time.Time) error { return w.c.SetWriteDeadline(t) }

// refuse answers the first request of a connection over a limit with a
// sentence, then closes it.
func refuse(wc *wire.Conn, nc *net.UnixConn, sentence string) {
	_ = nc.SetReadDeadline(time.Now().Add(2 * time.Second))
	m, err := wc.ReadMessage()
	if err != nil {
		return
	}
	if req, ok := m.(*wire.Request); ok {
		_ = wc.WriteMessage(wire.FailReply(req.ID, wire.NewError(wire.CodeBusy, sentence)))
	}
}

// frameRead is one frame or the error that ended the connection.
type frameRead struct {
	f   wire.Frame
	err error
}

// readFrames reads the client's frames. A frame's header is checked
// against the side's largest message and the chunk size before any of its
// payload is read, and the whole frame must arrive within the frame time.
func (c *conn) readFrames(msgCap int, within time.Duration, out chan<- frameRead, stop <-chan struct{}) {
	r := bufio.NewReaderSize(c.nc, 32<<10)
	for {
		f, err := c.readFrame(r, msgCap, within)
		select {
		case out <- frameRead{f, err}:
		case <-stop:
			return
		}
		if err != nil {
			return
		}
	}
}

func (c *conn) readFrame(r *bufio.Reader, msgCap int, within time.Duration) (wire.Frame, error) {
	first, err := r.ReadByte()
	if err != nil {
		return wire.Frame{}, err
	}
	c.deadlineMu.Lock()
	c.inFrame = true
	_ = c.nc.SetReadDeadline(time.Now().Add(within))
	c.deadlineMu.Unlock()
	defer func() {
		c.deadlineMu.Lock()
		c.inFrame = false
		c.restDeadlineLocked()
		c.deadlineMu.Unlock()
	}()
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return wire.Frame{}, io.ErrUnexpectedEOF
	}
	t := wire.FrameType(first)
	limit := 0
	switch t {
	case wire.FrameMessage:
		limit = msgCap
	case wire.FrameInput:
		limit = wire.MaxChunk
	case wire.FrameInputEnd:
	default:
		return wire.Frame{}, wire.NewError(wire.CodeInvalid, "A client sent a frame type it may not send.")
	}
	n := binary.BigEndian.Uint32(head[:])
	if uint64(n) > uint64(limit) {
		return wire.Frame{}, wire.NewError(wire.CodeTooLarge, "A client sent a frame larger than this socket takes.")
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return wire.Frame{}, io.ErrUnexpectedEOF
	}
	return wire.Frame{Type: t, Payload: payload}, nil
}

// isolated reports whether pid runs in a pid namespace other than onid's,
// as every program inside the shield does. A process whose namespace
// cannot be read counts as isolated, so it never gains what an open one
// has.
func isolated(pid int) bool {
	own, err := os.Readlink("/proc/self/ns/pid")
	if err != nil {
		return false
	}
	theirs, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "ns", "pid"))
	return err != nil || theirs != own
}
