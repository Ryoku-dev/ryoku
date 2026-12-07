package control

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// distinctPeers makes every connection look like its own process, so the
// per-process cap does not hide the limit under test.
func distinctPeers(o *Options) {
	var n atomic.Uint64
	o.PeerOf = func(nc *net.UnixConn) (peer.Info, error) {
		info, err := peer.Of(nc)
		info.Start += n.Add(1)
		return info, err
	}
}

func TestSessionEndsWithTheConnectionThatOpenedIt(t *testing.T) {
	home(t, nil)
	r := start(t, func(o *Options) {
		o.ConnIdle = 300 * time.Millisecond
		o.Idle = 400 * time.Millisecond
	})
	admin := dial(t, wire.SideAdmin)
	id, _ := session(t, admin)
	time.Sleep(time.Second)
	// a connection that holds a session open is never idle
	if err := do(t, admin, wire.OpSettingsGet, wire.Empty{}, nil); err != nil {
		t.Fatalf("the connection that owns a session was closed as idle: %v", err)
	}
	admin.Close()
	other := dial(t, wire.SideAdmin)
	eventually(t, "the session outlived the connection that opened it", func() bool {
		return wire.CodeOf(do(t, other, wire.OpSessionClose, wire.SessionCloseArgs{Session: id}, nil)) == wire.CodeNotFound
	})
	other.Close()
	if err := r.wait(t, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestConnectionCaps(t *testing.T) {
	t.Run("per process", func(t *testing.T) {
		home(t, nil)
		start(t, nil)
		for range perClient {
			rawDial(t, wire.SideAgent)
		}
		r := rawDial(t, wire.SideAgent)
		reply := r.request(t, wire.OpContext, `{"text":"hi"}`, "")
		if reply.OK || reply.Error.Code != wire.CodeBusy || !strings.Contains(reply.Error.Message, "16 connections from this program") {
			t.Fatalf("the 17th connection of one process got %+v", reply)
		}
	})
	t.Run("per socket", func(t *testing.T) {
		home(t, nil)
		start(t, distinctPeers)
		for range maxConns {
			rawDial(t, wire.SideAgent)
		}
		nc, err := net.Dial("unix", unixPath(t, wire.SideAgent))
		if err != nil {
			t.Fatal(err)
		}
		defer nc.Close()
		if !closed(nc, 3*time.Second) {
			t.Fatal("a connection over the socket's limit was served")
		}
	})
	t.Run("per session", func(t *testing.T) {
		home(t, nil)
		ks := &keepers{state: wire.KuraState{Exists: true}}
		start(t, func(o *Options) {
			distinctPeers(o)
			o.StartKeeper = ks.start
		})
		_, token := session(t, dial(t, wire.SideAdmin))
		args := `{"login":"github","field":"password"}`
		for range perClient {
			if reply := rawDial(t, wire.SideAgent).request(t, wire.OpUseFill, args, token); !reply.OK {
				t.Fatalf("a session connection under the cap was refused: %+v", reply.Error)
			}
		}
		reply := rawDial(t, wire.SideAgent).request(t, wire.OpUseFill, args, token)
		if reply.OK || reply.Error.Code != wire.CodeBusy {
			t.Fatalf("the 17th connection of one session got %+v", reply)
		}
	})
}

// The harness events alone are far more than a socket buffer holds, so the
// subscriber's writes block, one times out, and the connection must close:
// a later small write, such as the reply that says the subscription
// failed, still fits in the buffer and must not keep the client.
func TestSubscriberThatDoesNotReadIsDropped(t *testing.T) {
	home(t, nil)
	start(t, func(o *Options) { o.WriteTimeout = 200 * time.Millisecond })
	sub := rawDial(t, wire.SideAdmin)
	args, _ := json.Marshal(wire.SubscribeArgs{Topics: []string{wire.TopicHarness, wire.TopicStatus, wire.TopicActivity}})
	data, _ := json.Marshal(&wire.Request{ID: 1, Op: wire.OpSubscribe, Args: args})
	if err := wire.WriteFrame(sub.nc, wire.FrameMessage, data); err != nil {
		t.Fatal(err)
	}
	admin := dial(t, wire.SideAdmin)
	ids := []string{"codex", "claude"}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 400; i++ {
			if err := do(t, admin, wire.OpHarnessSelect, wire.IDArgs{ID: ids[i%2]}, nil); err != nil {
				t.Errorf("select %d failed, so the subscriber may not have fallen behind: %v", i, err)
				return
			}
		}
	}()
	<-done
	_ = sub.nc.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.Copy(io.Discard, sub.nc); err != nil {
		t.Fatalf("the subscriber that did not read was kept: %v", err)
	}
}

// After a write times out, nothing more goes out on the stream: the rest of
// a cut frame would be read as the start of the next.
func TestAFailedWriteClosesTheConnection(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := fdConn(t, fds[0]).(*net.UnixConn), fdConn(t, fds[1])
	defer theirs.Close()
	w := &writeDeadline{c: ours, limit: 50 * time.Millisecond}
	block := make([]byte, 64<<10)
	for {
		if _, err := w.Write(block); err != nil {
			break
		}
	}
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("a small write after a failed one went out")
	}
	_ = theirs.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.Copy(io.Discard, theirs); err != nil {
		t.Fatalf("the other end was not closed: %v", err)
	}
}

func TestLogScrubFailsClosed(t *testing.T) {
	home(t, nil)
	d := &daemon{ctx: context.Background(), opts: Options{Log: io.Discard}}
	k := newKeeper(d)
	if got := k.scrub("token sk-1"); got != "token sk-1" {
		t.Fatalf("without a store the text was changed to %q", got)
	}
	if _, err := paths.EnsureData(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.KuraDB(), []byte("RYOKURA1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := k.scrub("token sk-1"); got != "" {
		t.Fatalf("a stopped keeper with a store kept %q", got)
	}

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	channel := os.NewFile(uintptr(fds[1]), "channel")
	defer os.NewFile(uintptr(fds[0]), "ours").Close()
	var failing atomic.Bool
	failing.Store(true)
	ks := &keepers{handle: func(c *wire.Conn, req *wire.Request) {
		if req.Op == wire.OpLinkScrub && failing.Load() {
			_ = c.WriteMessage(wire.FailReply(req.ID, wire.NewError(wire.CodeInternal, "broken")))
			return
		}
		linkDefault(c, req, wire.KuraState{})
	}}
	proc, err := ks.start(channel)
	channel.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Kill()
	set := func(st wire.KuraState) {
		k.mu.Lock()
		k.proc, k.state = proc, &st
		k.mu.Unlock()
	}
	set(wire.KuraState{Exists: true, Locked: true})
	if got := k.scrub("token sk-1"); got != "" {
		t.Fatalf("a locked keeper kept %q", got)
	}
	set(wire.KuraState{Exists: true})
	if got := k.scrub("token sk-1"); got != "" {
		t.Fatalf("a failed scrub kept %q", got)
	}
	failing.Store(false)
	if got := k.scrub("token sk-1"); got != "token sk-1" {
		t.Fatalf("an open keeper's scrub gave %q", got)
	}
}

func TestAnswerFromTheAskersParentIsRefused(t *testing.T) {
	home(t, nil)
	self, _ := os.Executable()
	r := start(t, func(o *Options) { o.AppPath = self })
	asker := exec.Command(self, "-test.run=^$")
	asker.Env = append(os.Environ(), "ONID_CONTROL_TEST_ASK=1")
	if err := asker.Start(); err != nil {
		t.Fatal(err)
	}
	defer asker.Wait()
	line := r.shell.next(t, "approval")
	id := line["id"].(string)
	err := do(t, dial(t, wire.SideAdmin), wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: id, Verdict: wire.VerdictOnce}, nil)
	wantCode(t, err, wire.CodeDenied)
	if !strings.Contains(err.Error(), "cannot answer an approval it asked for") {
		t.Fatalf("got %q", err)
	}
	r.shell.send(t, map[string]string{"t": "answer", "id": id, "verdict": wire.VerdictDeny})
}
