package browser

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// BridgeRole is the ONID_ROLE under which onid runs the bridge.
const BridgeRole = "browser-bridge"

// The browser speaks the DevTools protocol on a pipe (--remote-debugging-
// pipe): NUL-terminated JSON messages, commands on its fd 3 and replies and
// events on its fd 4. agent-browser only speaks it over a WebSocket. The
// bridge joins the two, and it runs in a network namespace of its own, so
// the WebSocket port exists only there: nothing on this machine's network,
// a shielded harness included, can reach the browser's controls. Oni runs
// agent-browser inside the same namespace.
const (
	// bridgePath is the WebSocket path of the browser target.
	bridgePath = "/devtools/browser/oni"
	// probeID is the id of the bridge's own readiness command; agent-browser
	// numbers its commands from 1 and never gets near it.
	probeID = 1<<31 - 1
	// maxMessage caps one DevTools message, either way.
	maxMessage = 256 << 20
)

// BridgeMain runs the bridge. fd 3 reads the browser's pipe, fd 4 writes
// to it. It prints "ready <port>" once the browser answered, and ends when
// stdin (its lifeline to onid) closes or the browser's pipe ends.
func BridgeMain(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge takes no arguments.")
		return 2
	}
	from := os.NewFile(3, "from-browser")
	to := os.NewFile(4, "to-browser")
	if from == nil || to == nil {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge has no pipe to the browser.")
		return 2
	}
	if !isPipe(from) || !isPipe(to) {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge has no pipe to the browser.")
		return 2
	}
	// The bridge listens only where nothing else can reach it: a network
	// namespace of its own, which has nothing but its loopback.
	if ifaces, err := net.Interfaces(); err != nil || len(ifaces) != 1 || ifaces[0].Flags&net.FlagLoopback == 0 {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge runs only in a network namespace of its own.")
		return 2
	}
	if err := loopbackUp(); err != nil {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge could not bring up its loopback:", err)
		return 1
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, "onid: the browser bridge could not listen:", err)
		return 1
	}
	b := newBridge(from, to)
	version, err := b.probe(15 * time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "onid: the browser did not answer on its pipe:", err)
		return 1
	}
	b.version = version
	port := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: b, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	fmt.Fprintf(os.Stdout, "ready %d\n", port)
	lifeline := make(chan struct{})
	go func() {
		io.Copy(io.Discard, os.Stdin)
		close(lifeline)
	}()
	select {
	case <-lifeline:
	case <-b.ended:
	}
	srv.Close()
	return 0
}

func isPipe(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeNamedPipe != 0
}

// loopbackUp brings up lo in this new network namespace.
func loopbackUp() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	ifr, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return err
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr)
}

// bridge relays between one WebSocket client at a time and the pipe.
type bridge struct {
	from    *bufio.Reader
	toMu    sync.Mutex
	to      io.Writer
	version json.RawMessage

	mu     sync.Mutex
	client *wsConn
	// probe receives the reply to the readiness command.
	probeReply chan json.RawMessage
	ended      chan struct{}
}

func newBridge(from io.Reader, to io.Writer) *bridge {
	b := &bridge{from: bufio.NewReaderSize(from, 1<<20), to: to, probeReply: make(chan json.RawMessage, 1), ended: make(chan struct{})}
	go b.pump()
	return b
}

// pump reads the browser's messages and hands each to the client, the
// probe's reply to the probe. With no client a message is dropped.
func (b *bridge) pump() {
	defer close(b.ended)
	probing := true
	for {
		msg, err := b.from.ReadBytes(0)
		if err != nil {
			b.mu.Lock()
			if b.client != nil {
				b.client.close()
			}
			b.mu.Unlock()
			return
		}
		msg = msg[:len(msg)-1]
		if probing {
			var reply struct {
				ID     int64           `json:"id"`
				Result json.RawMessage `json:"result"`
			}
			if json.Unmarshal(msg, &reply) == nil && reply.ID == probeID {
				probing = false
				b.probeReply <- reply.Result
				continue
			}
		}
		b.mu.Lock()
		c := b.client
		b.mu.Unlock()
		if c != nil {
			c.writeText(msg)
		}
	}
}

func (b *bridge) send(msg []byte) error {
	if len(msg) > maxMessage || bytes.IndexByte(msg, 0) >= 0 {
		return errors.New("bad message")
	}
	b.toMu.Lock()
	defer b.toMu.Unlock()
	if _, err := b.to.Write(append(msg, 0)); err != nil {
		return err
	}
	return nil
}

// probe asks the browser for its version, which proves the pipe works.
func (b *bridge) probe(limit time.Duration) (json.RawMessage, error) {
	if err := b.send([]byte(`{"id":` + strconv.Itoa(probeID) + `,"method":"Browser.getVersion"}`)); err != nil {
		return nil, err
	}
	select {
	case v := <-b.probeReply:
		return v, nil
	case <-b.ended:
		return nil, errors.New("the pipe closed")
	case <-time.After(limit):
		return nil, errors.New("no answer")
	}
}

// ServeHTTP answers the discovery request agent-browser may make and
// upgrades the browser target's path to a WebSocket.
func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ws := "ws://" + r.Host + bridgePath
	switch r.URL.Path {
	case "/json/version":
		var v struct {
			Product         string `json:"product"`
			ProtocolVersion string `json:"protocolVersion"`
			UserAgent       string `json:"userAgent"`
			JSVersion       string `json:"jsVersion"`
		}
		json.Unmarshal(b.version, &v)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"Browser": v.Product, "Protocol-Version": v.ProtocolVersion, "User-Agent": v.UserAgent,
			"V8-Version": v.JSVersion, "webSocketDebuggerUrl": ws,
		})
	case bridgePath:
		b.upgrade(w, r)
	default:
		http.NotFound(w, r)
	}
}

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

func (b *bridge) upgrade(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if r.Method != http.MethodGet || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
		http.Error(w, "a WebSocket is expected", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no upgrade", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
	if err := rw.Flush(); err != nil {
		conn.Close()
		return
	}
	c := &wsConn{conn: conn, r: rw.Reader}
	b.mu.Lock()
	if b.client != nil {
		b.client.close()
	}
	b.client = c
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		if b.client == c {
			b.client = nil
		}
		b.mu.Unlock()
		c.close()
	}()
	for {
		msg, err := c.readMessage()
		if err != nil {
			return
		}
		if b.send(msg) != nil {
			return
		}
	}
}

// wsConn is the server side of one WebSocket (RFC 6455), text messages
// only, as the DevTools protocol uses.
type wsConn struct {
	conn net.Conn
	r    *bufio.Reader
	wmu  sync.Mutex
	once sync.Once
}

func (c *wsConn) close() { c.once.Do(func() { c.conn.Close() }) }

// readMessage returns the next whole data message, answering pings and
// ending at a close frame.
func (c *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		var head [2]byte
		if _, err := io.ReadFull(c.r, head[:]); err != nil {
			return nil, err
		}
		fin, op := head[0]&0x80 != 0, head[0]&0x0f
		masked := head[1]&0x80 != 0
		n := uint64(head[1] & 0x7f)
		switch n {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(c.r, ext[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(c.r, ext[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(ext[:])
		}
		if !masked || n > maxMessage || uint64(len(msg))+n > maxMessage {
			return nil, errors.New("bad frame")
		}
		var mask [4]byte
		if _, err := io.ReadFull(c.r, mask[:]); err != nil {
			return nil, err
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(c.r, payload); err != nil {
			return nil, err
		}
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
		switch op {
		case 0x8:
			c.writeFrame(0x8, nil)
			return nil, io.EOF
		case 0x9:
			c.writeFrame(0xA, payload)
			continue
		case 0xA:
			continue
		case 0x0, 0x1, 0x2:
			msg = append(msg, payload...)
			if fin {
				return msg, nil
			}
		default:
			return nil, errors.New("bad opcode")
		}
	}
}

func (c *wsConn) writeText(msg []byte) error { return c.writeFrame(0x1, msg) }

func (c *wsConn) writeFrame(op byte, payload []byte) error {
	var head [10]byte
	head[0] = 0x80 | op
	n := len(payload)
	h := 2
	switch {
	case n < 126:
		head[1] = byte(n)
	case n <= 0xffff:
		head[1] = 126
		binary.BigEndian.PutUint16(head[2:], uint16(n))
		h = 4
	default:
		head[1] = 127
		binary.BigEndian.PutUint64(head[2:], uint64(n))
		h = 10
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.conn.Write(head[:h]); err != nil {
		return err
	}
	_, err := c.conn.Write(payload)
	return err
}
