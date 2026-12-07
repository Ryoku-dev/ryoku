package client

import (
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/wire"
)

func statusServer(c *wire.Conn, req *wire.Request) wire.Message {
	return ok(req.ID, wire.Status{On: true, Version: "test"})
}

func TestDialStartsOnidAfterWait(t *testing.T) {
	dir := runtimeDir(t)
	var once sync.Once
	starts := fakeStart(t, dir, func(n int64) string {
		if n == 1 {
			return "wait"
		}
		once.Do(func() { serve(t, wire.SideAdmin, requests(statusServer)) })
		return "ok"
	})
	conn, err := Dial(t.Context(), wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var st wire.Status
	if err := conn.Call(t.Context(), wire.OpStatus, nil, &st); err != nil || st.Version != "test" {
		t.Fatalf("status %+v, %v", st, err)
	}
	if n := starts.Load(); n != 2 {
		t.Fatalf("%d start requests, want 2", n)
	}
}

// A server that hangs up before its ready byte has seen nothing, so Dial
// must try again rather than fail or send into the void.
func TestDialRetriesWithoutReadyByte(t *testing.T) {
	dir := runtimeDir(t)
	path, err := SocketPath(wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var accepted atomic.Int64
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			if accepted.Add(1) == 1 {
				nc.Close()
				continue
			}
			c := wire.NewConn(nc)
			if c.WriteReady() == nil {
				go requests(statusServer)(c)
			}
		}
	}()
	starts := fakeStart(t, dir, func(int64) string { return "ok" })
	conn, err := Dial(t.Context(), wire.SideAgent)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if accepted.Load() != 2 || starts.Load() != 1 {
		t.Fatalf("%d connections and %d start requests, want 2 and 1", accepted.Load(), starts.Load())
	}
}

func TestDialStartRefusals(t *testing.T) {
	cases := map[string]string{
		"disabled": wire.CodeDisabled,
		"error":    wire.CodeUnavailable,
	}
	for answer, code := range cases {
		t.Run(answer, func(t *testing.T) {
			dir := runtimeDir(t)
			starts := fakeStart(t, dir, func(int64) string { return answer })
			_, err := Dial(t.Context(), wire.SideAgent)
			if wire.CodeOf(err) != code {
				t.Fatalf("got %v, want %s", err, code)
			}
			if starts.Load() != 1 {
				t.Fatalf("%d start requests, want 1", starts.Load())
			}
		})
	}
}

func TestDialStartTimeout(t *testing.T) {
	cases := map[string]bool{"shell never answers": true, "no shell": false}
	for name, shell := range cases {
		t.Run(name, func(t *testing.T) {
			dir := runtimeDir(t)
			setStartWait(t, 300*time.Millisecond)
			if shell {
				fakeStart(t, dir, func(int64) string { return "" })
			}
			began := time.Now()
			_, err := Dial(t.Context(), wire.SideAdmin)
			if wire.CodeOf(err) != wire.CodeUnavailable {
				t.Fatalf("got %v, want unavailable", err)
			}
			if took := time.Since(began); took > 3*time.Second {
				t.Fatalf("gave up after %v", took)
			}
		})
	}
}

func TestDialKuraAdminWakesKeeperFirst(t *testing.T) {
	runtimeDir(t)
	var asked atomic.Bool
	serve(t, wire.SideAdmin, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
		if req.Op != wire.OpKuraState {
			return wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "Unexpected request."))
		}
		serve(t, wire.SideKuraAdmin, requests(func(c *wire.Conn, req *wire.Request) wire.Message {
			return ok(req.ID, wire.KuraItemsResult{Items: []wire.Item{{Name: "GITHUB_TOKEN"}}})
		}))
		asked.Store(true)
		return ok(req.ID, wire.KuraState{Exists: true, Locked: true, Running: true, Pid: os.Getpid()})
	}))
	conn, err := Dial(t.Context(), wire.SideKuraAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if !asked.Load() {
		t.Fatal("control was not asked for Kura's state")
	}
	var items wire.KuraItemsResult
	if err := conn.Call(t.Context(), wire.OpKuraItems, wire.KuraItemsArgs{}, &items); err != nil || len(items.Items) != 1 {
		t.Fatalf("items %+v, %v", items, err)
	}
	if err := conn.Call(t.Context(), wire.OpStatus, nil, nil); wire.CodeOf(err) != wire.CodeUnsupported {
		t.Fatalf("control op on the Kura admin side: got %v", err)
	}
}
