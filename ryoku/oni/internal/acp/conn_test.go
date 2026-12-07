package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// peer is the agent's end of a pipe pair: it reads what the Conn writes
// and writes what the Conn reads.
type peer struct {
	in  *bufio.Scanner
	out io.WriteCloser
}

func pair(t *testing.T, h Handlers) (*Conn, *peer) {
	t.Helper()
	agentR, connW := io.Pipe()
	connR, agentW := io.Pipe()
	c := NewConn(connR, connW, h)
	t.Cleanup(func() { agentW.Close(); connW.Close() })
	sc := bufio.NewScanner(agentR)
	sc.Buffer(make([]byte, 1024), MaxLine+2)
	return c, &peer{in: sc, out: agentW}
}

func (p *peer) read(t *testing.T) map[string]any {
	t.Helper()
	if !p.in.Scan() {
		t.Fatal("the connection wrote nothing")
	}
	var m map[string]any
	if err := json.Unmarshal(p.in.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func (p *peer) write(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(p.out, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

func TestCallGetsItsOwnResultAmongNotifications(t *testing.T) {
	notes := make(chan string, 4)
	c, p := pair(t, Handlers{Notify: func(method string, params json.RawMessage) { notes <- method + " " + string(params) }})
	done := make(chan error, 1)
	var res struct {
		SessionID string `json:"sessionId"`
	}
	go func() {
		done <- c.Call(context.Background(), "session/new", SessionParams{Cwd: "/w", McpServers: []any{}}, &res)
	}()
	m := p.read(t)
	if m["method"] != "session/new" || m["jsonrpc"] != "2.0" || m["id"] != float64(1) {
		t.Fatalf("request: %v", m)
	}
	p.write(t, `{"jsonrpc":"2.0","method":"session/update","params":{"x":1}}`)
	p.write(t, `{"jsonrpc":"2.0","id":1,"result":{"sessionId":"s1"}}`)
	if err := <-done; err != nil || res.SessionID != "s1" {
		t.Fatalf("result %+v, %v", res, err)
	}
	if got := <-notes; got != `session/update {"x":1}` {
		t.Fatalf("notification: %s", got)
	}
}

func TestCallReturnsTheAgentsError(t *testing.T) {
	c, p := pair(t, Handlers{})
	done := make(chan error, 1)
	go func() { done <- c.Call(context.Background(), "session/load", nil, nil) }()
	p.read(t)
	p.write(t, `{"jsonrpc":"2.0","id":1,"error":{"code":-32002,"message":"Resource not found"}}`)
	err := <-done
	if !IsCode(err, CodeNotFound) {
		t.Fatalf("error: %v", err)
	}
}

func TestRequestWithIDZeroIsAnsweredOnce(t *testing.T) {
	got := make(chan *Incoming, 1)
	_, p := pair(t, Handlers{Request: func(in *Incoming) { got <- in }})
	p.write(t, `{"jsonrpc":"2.0","id":0,"method":"session/request_permission","params":{}}`)
	in := <-got
	if in.Key() != "0" || in.Method != MethodRequestPermission {
		t.Fatalf("incoming: %+v", in)
	}
	replied := make(chan error, 1)
	go func() { replied <- in.Reply(map[string]string{"ok": "yes"}) }()
	m := p.read(t)
	if err := <-replied; err != nil {
		t.Fatal(err)
	}
	if err := in.Fail(1, "late"); err == nil {
		t.Fatal("a second answer was sent")
	}
	if m["id"] != float64(0) || m["result"].(map[string]any)["ok"] != "yes" || m["error"] != nil {
		t.Fatalf("answer: %v", m)
	}
}

func TestUnhandledRequestIsMethodNotFound(t *testing.T) {
	_, p := pair(t, Handlers{})
	p.write(t, `{"jsonrpc":"2.0","id":"x","method":"fs/read_text_file","params":{}}`)
	m := p.read(t)
	if m["id"] != "x" || m["error"].(map[string]any)["code"] != float64(CodeMethodNotFound) {
		t.Fatalf("answer: %v", m)
	}
}

func TestEndOfStreamFailsWaitingCalls(t *testing.T) {
	c, p := pair(t, Handlers{})
	done := make(chan error, 1)
	go func() { done <- c.Call(context.Background(), "session/prompt", nil, nil) }()
	p.read(t)
	p.out.Close()
	if err := <-done; !errors.Is(err, ErrClosed) {
		t.Fatalf("error: %v", err)
	}
	<-c.Done()
	if err := c.Call(context.Background(), "x", nil, nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("call after the end: %v", err)
	}
}

func TestBrokenLineEndsTheConnection(t *testing.T) {
	c, p := pair(t, Handlers{})
	p.write(t, `not json`)
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the connection did not end")
	}
	if err := c.Err(); err == nil || errors.Is(err, ErrClosed) {
		t.Fatalf("reason: %v", err)
	}
}

func TestOversizedLineEndsTheConnection(t *testing.T) {
	c, p := pair(t, Handlers{})
	go func() { _, _ = io.WriteString(p.out, `{"x":"`+strings.Repeat("a", MaxLine)+`"}`+"\n") }()
	select {
	case <-c.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the connection did not end")
	}
	if err := c.Err(); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("reason: %v", err)
	}
}

func TestCallStopsWaitingWhenItsContextEnds(t *testing.T) {
	c, p := pair(t, Handlers{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Call(ctx, "session/prompt", nil, nil) }()
	p.read(t)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("error: %v", err)
	}
	// A late answer to the forgotten call is dropped quietly.
	p.write(t, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	go func() { done <- c.Call(context.Background(), "x", nil, nil) }()
	if m := p.read(t); m["id"] != float64(2) {
		t.Fatalf("next request: %v", m)
	}
	p.write(t, `{"jsonrpc":"2.0","id":2,"result":{}}`)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
