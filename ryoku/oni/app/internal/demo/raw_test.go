package demo

import (
	"net"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// rawCall sends one request without the client's own side check.
func rawCall(t *testing.T, path, op string) *wire.Reply {
	t.Helper()
	nc, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	c := wire.NewConn(nc)
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if err := c.ReadReady(); err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMessage(&wire.Request{ID: 1, Op: op}); err != nil {
		t.Fatal(err)
	}
	m, err := c.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	reply, ok := m.(*wire.Reply)
	if !ok {
		t.Fatalf("the demo sent %T instead of a reply", m)
	}
	return reply
}
