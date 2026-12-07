package control

import (
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// perClient is how many connections one process, or one harness session,
// may hold at once, so no single program can take every slot of a socket.
const perClient = 16

// procKey names a process even after its pid is reused.
type procKey struct {
	pid   int
	start uint64
}

// joinProc counts one more connection of a process, refusing past the cap.
func (d *daemon) joinProc(k procKey) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.procConns == nil {
		d.procConns = map[procKey]int{}
	}
	if d.procConns[k] >= perClient {
		return false
	}
	d.procConns[k]++
	return true
}

func (d *daemon) leaveProc(k procKey) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.procConns[k]--; d.procConns[k] <= 0 {
		delete(d.procConns, k)
	}
}

// joinSession counts a connection whose requests name session id,
// refusing past the cap.
func (d *daemon) joinSession(c *conn, id string) error {
	c.deadlineMu.Lock()
	joined := c.joined[id]
	c.deadlineMu.Unlock()
	if joined {
		return nil
	}
	d.mu.Lock()
	if d.sessionConns == nil {
		d.sessionConns = map[string]int{}
	}
	if d.sessionConns[id] >= perClient {
		d.mu.Unlock()
		return wire.NewError(wire.CodeBusy, "This harness session already has 16 connections to Oni, so it refused one more. Close one and try again.")
	}
	d.sessionConns[id]++
	d.mu.Unlock()
	c.deadlineMu.Lock()
	c.joined[id] = true
	c.deadlineMu.Unlock()
	return nil
}

// connEnded lets go of what a connection held: its place in each session
// count, and the sessions it opened, which end with it however it ended.
func (d *daemon) connEnded(c *conn) {
	c.deadlineMu.Lock()
	joined, owned := c.joined, c.owned
	c.joined, c.owned = map[string]bool{}, map[string]bool{}
	c.deadlineMu.Unlock()
	d.mu.Lock()
	for id := range joined {
		if d.sessionConns[id]--; d.sessionConns[id] <= 0 {
			delete(d.sessionConns, id)
		}
	}
	d.mu.Unlock()
	for id := range owned {
		_ = d.sessions.Close(id)
	}
}

// sessionsChanged keeps a connection's owned sessions in step with the
// session ops it ran successfully.
func (d *daemon) sessionsChanged(c *conn, req *wire.Request, result any) {
	switch req.Op {
	case wire.OpSessionOpen:
		if res, ok := result.(wire.SessionOpenResult); ok && res.Session != "" {
			c.own(res.Session, true)
		}
	case wire.OpSessionClose:
		var args wire.SessionCloseArgs
		if wire.DecodeArgs(req.Args, &args) == nil {
			c.own(args.Session, false)
		}
	}
}

// sessionOf is the session a requester belongs to, as the session table
// gave it when the request named its token.
func (d *daemon) sessionOf(who wire.Requester) (assist.Session, bool) {
	if who.Session == "" {
		return assist.Session{}, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s, ok := d.known[who.Session]
	return s, ok
}

// remember keeps a session the table resolved, so tools can find its
// shield by the id requests carry.
func (d *daemon) remember(s assist.Session) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.known == nil {
		d.known = map[string]assist.Session{}
	}
	d.known[s.ID] = s
}

func (d *daemon) forget(id string) {
	d.mu.Lock()
	delete(d.known, id)
	d.mu.Unlock()
}
