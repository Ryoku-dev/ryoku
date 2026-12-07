package gate

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"ryoku/oni/internal/gate/proto"
)

// Gate-wide bounds, beside each client's limit on requests in flight: every
// session is a client of its own, so only these bound what all of them
// together can make the Gate hold.
const (
	// bodyBudget is the request body bytes held at once across all
	// clients.
	bodyBudget = 256 << 20
	// bodyIdle is how long a client may go without sending any of its
	// body before it is dropped.
	bodyIdle = 60 * time.Second
	// maxConns is the open connections on the Gate's sockets; one more is
	// closed as soon as it is accepted.
	maxConns = 256
	// maxHeaderBytes bounds a request's headers.
	maxHeaderBytes = 64 << 10
	// bodyChunk is how much of a body of unknown length is read and
	// counted at a time.
	bodyChunk = 32 << 10
)

// limits are the bounds in force; tests make them small.
type limits struct {
	body     int64
	bodyIdle time.Duration
	conns    int
}

func defaultLimits() limits {
	return limits{body: bodyBudget, bodyIdle: bodyIdle, conns: maxConns}
}

func busyProblem() proto.Problem {
	return proto.Problem{Code: proto.CodeRateLimit, Message: "Oni's Gate is busy with large requests. Try again in a moment.", RetryAfter: 1}
}

// reserve takes n bytes of the shared body budget, refusing when they would
// pass it.
func (g *Gate) reserve(n int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.bodyHeld+n > g.limits.body {
		return false
	}
	g.bodyHeld += n
	return true
}

func (g *Gate) release(n int64) {
	g.mu.Lock()
	g.bodyHeld -= n
	g.mu.Unlock()
}

// readBody reads a request body within the per-request cap and the shared
// budget, and drops a client whose body stops arriving. held is what it
// took of the budget, to be released once the request ends, also when it
// returns a problem.
func (g *Gate) readBody(w http.ResponseWriter, r *http.Request) (body []byte, held int64, p *proto.Problem) {
	g.mu.Lock()
	idle := g.limits.bodyIdle
	g.mu.Unlock()
	control := http.NewResponseController(w)
	stalled := false
	defer func() {
		// the deadline is for the body alone, as an answer may stream for
		// long; a stalled client keeps it passed, so the server does not
		// wait again for the rest of its body before closing
		if !stalled {
			_ = control.SetReadDeadline(time.Time{})
		}
	}()
	reader := http.MaxBytesReader(w, r.Body, maxBody)
	var buf bytes.Buffer
	if r.ContentLength > 0 {
		if !g.reserve(r.ContentLength) {
			return nil, 0, new(busyProblem())
		}
		held = r.ContentLength
		buf.Grow(int(r.ContentLength))
	}
	chunk := make([]byte, bodyChunk)
	for {
		if err := control.SetReadDeadline(time.Now().Add(idle)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return nil, held, &proto.Problem{Code: proto.CodeInvalid, Message: "The request body could not be read."}
		}
		n, err := reader.Read(chunk)
		if n > 0 {
			if extra := int64(buf.Len()+n) - held; extra > 0 {
				if !g.reserve(extra) {
					return nil, held, new(busyProblem())
				}
				held += extra
			}
			buf.Write(chunk[:n])
		}
		switch {
		case errors.Is(err, io.EOF):
			return buf.Bytes(), held, nil
		case err == nil:
			continue
		}
		var big *http.MaxBytesError
		var timeout net.Error
		switch {
		case errors.As(err, &big):
			return nil, held, new(tooLarge())
		case errors.As(err, &timeout) && timeout.Timeout():
			stalled = true
			w.Header().Set("Connection", "close")
			return nil, held, &proto.Problem{Status: http.StatusRequestTimeout, Code: proto.CodeInvalid, Message: "The request body stopped arriving, so the Gate gave up on it."}
		}
		return nil, held, &proto.Problem{Code: proto.CodeInvalid, Message: "The request body could not be read."}
	}
}

// conns counts the open connections of every listener the Gate serves.
type conns struct {
	mu   sync.Mutex
	open int
}

// cappedListener closes a connection past the cap as soon as it is
// accepted, so a client that opens many cannot starve the others of the
// Gate's memory and descriptors.
type cappedListener struct {
	net.Listener
	count *conns
	max   int
}

func (l cappedListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		l.count.mu.Lock()
		over := l.count.open >= l.max
		if !over {
			l.count.open++
		}
		l.count.mu.Unlock()
		if over {
			_ = c.Close()
			continue
		}
		return &countedConn{Conn: c, count: l.count}, nil
	}
}

// countedConn gives its place back once, when it closes.
type countedConn struct {
	net.Conn
	count *conns
	once  sync.Once
}

func (c *countedConn) Close() error {
	c.once.Do(func() {
		c.count.mu.Lock()
		c.count.open--
		c.count.mu.Unlock()
	})
	return c.Conn.Close()
}
