package control

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/internal/peer"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// raw is a connection that sends exactly what a test writes, so it can
// break the rules the client keeps.
type raw struct {
	nc net.Conn
	wc *wire.Conn
}

func rawDial(t *testing.T, side wire.Side) *raw {
	t.Helper()
	nc, err := net.Dial("unix", unixPath(t, side))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { nc.Close() })
	wc := wire.NewConn(nc)
	_ = nc.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := wc.ReadReady(); err != nil {
		t.Fatalf("no ready byte: %v", err)
	}
	_ = nc.SetReadDeadline(time.Time{})
	return &raw{nc: nc, wc: wc}
}

// request sends one request built from raw JSON args and returns its reply.
func (r *raw) request(t *testing.T, op, args, session string) *wire.Reply {
	t.Helper()
	req := &wire.Request{ID: 1, Op: op, Args: json.RawMessage(args), Session: session}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(r.nc, wire.FrameMessage, data); err != nil {
		t.Fatal(err)
	}
	_ = r.nc.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		m, err := r.wc.ReadMessage()
		if err != nil {
			t.Fatalf("no reply to %s: %v", op, err)
		}
		if reply, ok := m.(*wire.Reply); ok {
			return reply
		}
	}
}

// closed reports whether the server closed the connection within d.
func closed(nc net.Conn, d time.Duration) bool {
	_ = nc.SetReadDeadline(time.Now().Add(d))
	var b [1]byte
	_, err := nc.Read(b[:])
	return errors.Is(err, io.EOF)
}

func TestRefusesToRunWithoutALifeline(t *testing.T) {
	regular, err := os.CreateTemp(t.TempDir(), "file")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		env   []string
		files []*os.File
		want  string
	}{
		{"no lifeline", nil, nil, "started by the Ryoku shell"},
		{"wrong descriptor", []string{"ONID_LIFELINE_FD=7"}, nil, "must be 3"},
		{"not a pipe", []string{"ONID_LIFELINE_FD=3"}, []*os.File{regular}, "not a pipe or a socket"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = append([]string{"ONID_CONTROL_TEST_MAIN=1", "HOME=" + t.TempDir()}, tc.env...)
			cmd.ExtraFiles = tc.files
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.want) {
				t.Fatalf("got %v: %s, want a refusal saying %q", err, out, tc.want)
			}
		})
	}
}

func TestPeerOfAnotherUserIsClosed(t *testing.T) {
	home(t, nil)
	start(t, func(o *Options) {
		o.PeerOf = func(nc *net.UnixConn) (peer.Info, error) {
			info, err := peer.Of(nc)
			info.Uid = os.Getuid() + 1
			return info, err
		}
	})
	for _, side := range []wire.Side{wire.SideAgent, wire.SideAdmin} {
		nc, err := net.Dial("unix", unixPath(t, side))
		if err != nil {
			t.Fatal(err)
		}
		if !closed(nc, 5*time.Second) {
			t.Fatalf("the %s socket served a peer of another user", side)
		}
		nc.Close()
	}
}

func TestAdminOpOnAgentSocketIsDenied(t *testing.T) {
	home(t, nil)
	start(t, nil)
	r := rawDial(t, wire.SideAgent)
	for _, op := range []string{wire.OpStatus, wire.OpSessionOpen, wire.OpApprovalsAnswer, wire.OpKuraState} {
		reply := r.request(t, op, `{}`, "")
		if reply.OK || reply.Error.Code != wire.CodeDenied {
			t.Fatalf("%s on the agent socket: %+v", op, reply)
		}
	}
	if reply := r.request(t, "no.such.op", `{}`, ""); reply.OK || reply.Error.Code != wire.CodeUnsupported {
		t.Fatalf("unknown op: %+v", reply)
	}
}

func TestSizeCaps(t *testing.T) {
	home(t, nil)
	start(t, nil)
	t.Run("frame header over the side's largest message", func(t *testing.T) {
		r := rawDial(t, wire.SideAgent)
		var head [5]byte
		head[0] = byte(wire.FrameMessage)
		binary.BigEndian.PutUint32(head[1:], 1<<20)
		if _, err := r.nc.Write(head[:]); err != nil {
			t.Fatal(err)
		}
		if !closed(r.nc, 5*time.Second) {
			t.Fatal("a frame header over the cap did not close the connection")
		}
	})
	t.Run("op over its own cap", func(t *testing.T) {
		r := rawDial(t, wire.SideAdmin)
		pad := strings.Repeat("x", 100<<10)
		reply := r.request(t, wire.OpStatus, `{"pad":"`+pad+`"}`, "")
		if reply.OK || reply.Error.Code != wire.CodeTooLarge {
			t.Fatalf("got %+v, want too_large", reply)
		}
	})
}

func TestReceiveLimits(t *testing.T) {
	home(t, nil)
	start(t, func(o *Options) {
		o.FrameTimeout = 300 * time.Millisecond
		o.ConnIdle = 600 * time.Millisecond
	})
	t.Run("a frame must finish in time", func(t *testing.T) {
		r := rawDial(t, wire.SideAgent)
		if _, err := r.nc.Write([]byte{byte(wire.FrameMessage), 0}); err != nil {
			t.Fatal(err)
		}
		if !closed(r.nc, 3*time.Second) {
			t.Fatal("a stalled frame kept the connection")
		}
	})
	t.Run("an idle connection is closed", func(t *testing.T) {
		r := rawDial(t, wire.SideAdmin)
		if reply := r.request(t, wire.OpSettingsGet, `{}`, ""); !reply.OK {
			t.Fatalf("settings.get: %+v", reply.Error)
		}
		begun := time.Now()
		if !closed(r.nc, 5*time.Second) {
			t.Fatal("an idle connection stayed open")
		}
		if time.Since(begun) < 400*time.Millisecond {
			t.Fatal("the connection was closed before its idle time")
		}
	})
	t.Run("a running subscription is not idle", func(t *testing.T) {
		c := dial(t, wire.SideAdmin)
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		err := c.Subscribe(ctx, []string{wire.TopicGate}, func(string, json.RawMessage) {})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("the subscription ended early: %v", err)
		}
	})
	t.Run("at most 64 connections", func(t *testing.T) {
		var conns []net.Conn
		defer func() {
			for _, c := range conns {
				c.Close()
			}
		}()
		for range maxConns {
			r := rawDial(t, wire.SideAgent)
			conns = append(conns, r.nc)
		}
		nc, err := net.Dial("unix", unixPath(t, wire.SideAgent))
		if err != nil {
			t.Fatal(err)
		}
		defer nc.Close()
		if !closed(nc, 3*time.Second) {
			t.Fatal("a connection over the limit was served")
		}
	})
}

// session opens an unshielded session of the fake claude harness and
// returns its id and token.
func session(t *testing.T, admin *client.Conn) (string, string) {
	t.Helper()
	admin.SetMeta(&wire.Meta{Cwd: t.TempDir()})
	defer admin.SetMeta(nil)
	var res wire.SessionOpenResult
	if err := do(t, admin, wire.OpSessionOpen, wire.SessionOpenArgs{Harness: "claude", Unshielded: true}, &res); err != nil {
		t.Fatal(err)
	}
	for _, kv := range res.Env {
		if token, ok := strings.CutPrefix(kv, "ONI_SESSION="); ok {
			return res.Session, token
		}
	}
	t.Fatal("the session has no token")
	return "", ""
}

func TestRequesterComesFromThePeerAndTheSessionTable(t *testing.T) {
	home(t, nil)
	ks := &keepers{}
	start(t, func(o *Options) { o.StartKeeper = ks.start })
	admin := dial(t, wire.SideAdmin)
	first, firstToken := session(t, admin)
	second, secondToken := session(t, admin)
	if len(first) < 32 || first == second {
		t.Fatalf("session ids %q and %q", first, second)
	}

	agent := dial(t, wire.SideAgent)
	agent.SetSession(secondToken)
	if err := do(t, agent, wire.OpUseFill, wire.UseFillArgs{Login: "github", Field: wire.FieldPassword}, nil); err != nil {
		t.Fatal(err)
	}
	var got wire.LinkUseFillArgs
	if err := wire.DecodeArgs(ks.last().find(wire.OpLinkUseFill).Args, &got); err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	want := wire.Requester{Session: second, Harness: "claude", Exe: filepath.Base(self), Pid: os.Getpid()}
	if got.Requester != want {
		t.Fatalf("requester %+v, want %+v", got.Requester, want)
	}

	r := rawDial(t, wire.SideAgent)
	for _, args := range []string{
		`{"login":"github","field":"password","requester":{"session":"` + first + `","harness":"claude"}}`,
		`{"login":"github","field":"password","role":"gate"}`,
	} {
		if reply := r.request(t, wire.OpUseFill, args, secondToken); reply.OK || reply.Error.Code != wire.CodeInvalid {
			t.Fatalf("claimed fields were not refused: %+v", reply)
		}
	}
	for _, token := range []string{first, "oni-MADEUP", second} {
		if reply := r.request(t, wire.OpUseFill, `{"login":"github","field":"password"}`, token); reply.OK || reply.Error.Code != wire.CodeDenied {
			t.Fatalf("session %q was accepted: %+v", token, reply)
		}
	}

	if err := do(t, admin, wire.OpSessionClose, wire.SessionCloseArgs{Session: first}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		ended := ""
		for _, req := range ks.last().requests() {
			if req.Op == wire.OpLinkSessionEnd {
				var a wire.LinkSessionEndArgs
				_ = wire.DecodeArgs(req.Args, &a)
				ended = a.Session
			}
		}
		if ended == first {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("closing session %s did not end its Kura grants (last end: %q)", first, ended)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = firstToken
}

func TestToolApprovalOnTheLink(t *testing.T) {
	home(t, nil)
	r := start(t, nil)
	agent := dial(t, wire.SideAgent)
	for _, verdict := range []string{wire.VerdictOnce, wire.VerdictDeny} {
		done := make(chan error, 1)
		go func() {
			done <- do(t, agent, wire.OpTool, wire.ToolArgs{Argv: []string{"exec", "/bin/true"}}, nil)
		}()
		line := r.shell.next(t, "approval")
		id, _ := line["id"].(string)
		expires, _ := line["expires"].(float64)
		if len(id) != 32 || line["kind"] != "tool" || expires < float64(time.Now().Unix()) || expires > float64(time.Now().Add(time.Hour).Unix()) {
			t.Fatalf("approval line %v", line)
		}
		r.shell.send(t, map[string]string{"t": "answer", "id": id, "verdict": verdict})
		err := <-done
		if verdict == wire.VerdictOnce && err != nil {
			t.Fatalf("an approved tool failed: %v", err)
		}
		if verdict == wire.VerdictDeny {
			wantCode(t, err, wire.CodeDenied)
		}
		r.shell.next(t, "approval.end")
	}
}

func TestOnlyThePersonAnswersApprovals(t *testing.T) {
	home(t, nil)
	self, _ := os.Executable()
	for _, tc := range []struct {
		name, app, want string
	}{
		{"from a program that is not the app", "/usr/bin/ryoni-app", "Answer approvals in Oni or on the desktop."},
		{"from the program that asked", self, "A program cannot answer an approval it asked for."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := start(t, func(o *Options) { o.AppPath = tc.app })
			agent := dial(t, wire.SideAgent)
			go func() { _ = do(t, agent, wire.OpTool, wire.ToolArgs{Argv: []string{"exec", "/bin/true"}}, nil) }()
			line := r.shell.next(t, "approval")
			admin := dial(t, wire.SideAdmin)
			err := do(t, admin, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: line["id"].(string), Verdict: wire.VerdictOnce}, nil)
			wantCode(t, err, wire.CodeDenied)
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %q, want %q", err, tc.want)
			}
			err = do(t, admin, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingFullAccess, Value: json.RawMessage("true")}, nil)
			if tc.app != self {
				wantCode(t, err, wire.CodeDenied)
			} else if err != nil {
				t.Fatalf("the app could not change full access: %v", err)
			}
			r.shell.send(t, map[string]string{"t": "answer", "id": line["id"].(string), "verdict": wire.VerdictDeny})
			r.shell.lifeline.Close()
			if err := r.wait(t, 10*time.Second); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestKeeperStartsOnDemandAndRestartsAfterDeath(t *testing.T) {
	home(t, nil)
	ks := &keepers{state: wire.KuraState{Exists: true, Locked: false, AutoUnlock: true}}
	start(t, func(o *Options) {
		o.StartKeeper = ks.start
		o.KeeperRetry = 300 * time.Millisecond
	})
	admin := dial(t, wire.SideAdmin)
	var st wire.KuraState
	if err := do(t, admin, wire.OpStatus, wire.Empty{}, &wire.Status{}); err != nil {
		t.Fatal(err)
	}
	if ks.count() != 0 {
		t.Fatal("status started the keeper")
	}
	if err := do(t, admin, wire.OpKuraState, wire.Empty{}, &st); err != nil {
		t.Fatal(err)
	}
	if ks.count() != 1 || !st.Running || st.Pid != os.Getpid() {
		t.Fatalf("kura.state: %+v with %d keepers", st, ks.count())
	}

	ks.handle = func(c *wire.Conn, req *wire.Request) {
		if req.Op != wire.OpLinkUseHTTP {
			linkDefault(c, req, wire.KuraState{Exists: true})
			return
		}
		var a wire.LinkUseHTTPArgs
		if err := wire.DecodeArgs(req.Args, &a); err != nil || a.Role != wire.RoleAgent || a.Item != "API_KEY" || a.Requester.Pid != os.Getpid() {
			_ = c.WriteMessage(wire.FailReply(req.ID, wire.NewError(wire.CodeInvalid, "unexpected use")))
			return
		}
		ev, _ := wire.NewEvent(req.ID, wire.EventHead, wire.HeadEvent{Status: 200})
		_ = c.WriteMessage(ev)
		_ = c.WriteChunk(wire.FrameOutput, []byte("hello"))
		reply, _ := wire.NewReply(req.ID, wire.UseHTTPResult{Status: 200, Bytes: 5})
		_ = c.WriteMessage(reply)
	}
	ks.last().mu.Lock()
	ks.last().handle = ks.handle
	ks.last().mu.Unlock()
	agent := dial(t, wire.SideAgent)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s := agent.Stream(ctx, wire.OpUseHTTP, wire.UseHTTPArgs{Item: "API_KEY", Method: "GET", URL: "https://example.com/"})
	var body, head string
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body += string(part.Stdout)
		if part.Event == wire.EventHead {
			head = string(part.Data)
		}
	}
	var res wire.UseHTTPResult
	if err := s.Result(&res); err != nil || res.Status != 200 || body != "hello" || !strings.Contains(head, "200") {
		t.Fatalf("use.http: %v %+v body %q head %q", err, res, body, head)
	}

	ks.last().Kill()
	deadline := time.Now().Add(2 * time.Second)
	var gone error
	for time.Now().Before(deadline) {
		gone = do(t, admin, wire.OpKuraNames, wire.Empty{}, nil)
		if gone != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	wantCode(t, gone, wire.CodeUnavailable)
	time.Sleep(350 * time.Millisecond)
	var names wire.KuraNamesResult
	if err := do(t, admin, wire.OpKuraNames, wire.Empty{}, &names); err != nil {
		t.Fatalf("the keeper was not started again: %v", err)
	}
	if ks.count() != 2 || len(names.Items) != 1 {
		t.Fatalf("%d keepers, names %+v", ks.count(), names)
	}
}

func TestKeeperQuestions(t *testing.T) {
	home(t, nil)
	ks := &keepers{state: wire.KuraState{Exists: true, Locked: false}}
	r := start(t, func(o *Options) {
		o.StartKeeper = ks.start
		o.Focus = func(context.Context) (wire.WindowFocusResult, error) {
			return wire.WindowFocusResult{ID: "w7", AppID: "org.example.Browser", Title: "Sign in", Pid: 42}, nil
		}
	})
	if err := do(t, dial(t, wire.SideAdmin), wire.OpKuraState, wire.Empty{}, nil); err != nil {
		t.Fatal(err)
	}
	k := ks.last()
	reply, err := k.ask(wire.OpWindowFocus, wire.Empty{})
	var focus wire.WindowFocusResult
	if err != nil || !reply.OK || wire.DecodeArgs(reply.Result, &focus) != nil || focus.ID != "w7" {
		t.Fatalf("window.focus: %v %+v", err, reply)
	}
	answered := make(chan *wire.Reply, 1)
	go func() {
		reply, _ := k.ask(wire.OpSoftApprove, wire.SoftApproveArgs{Approval: wire.Approval{
			Kind: "use", Title: "Use API_KEY for example.com?", Options: []string{wire.VerdictOnce, wire.VerdictDeny},
			Requester: wire.Requester{Harness: "claude", Pid: 99},
		}})
		answered <- reply
	}()
	line := r.shell.next(t, "approval")
	if line["kind"] != "use" {
		t.Fatalf("approval line %v", line)
	}
	r.shell.send(t, map[string]string{"t": "answer", "id": line["id"].(string), "verdict": wire.VerdictOnce})
	reply = <-answered
	var verdict wire.SoftApproveResult
	if reply == nil || !reply.OK || wire.DecodeArgs(reply.Result, &verdict) != nil || verdict.Verdict != wire.VerdictOnce {
		t.Fatalf("soft.approve: %+v", reply)
	}
	if reply, err := k.ask(wire.OpNotify, wire.NotifyArgs{Level: "warn", Title: "Kura is locked.", Body: "A harness waits."}); err != nil || !reply.OK {
		t.Fatalf("notify: %v %+v", err, reply)
	}
	if line := r.shell.next(t, "notice"); line["title"] != "Kura is locked." {
		t.Fatalf("notice %v", line)
	}
}

func TestCancelOnClose(t *testing.T) {
	home(t, nil)
	ks := &keepers{state: wire.KuraState{Exists: true}}
	gone := make(chan struct{})
	ks.handle = func(c *wire.Conn, req *wire.Request) {
		if req.Op != wire.OpLinkUseHTTP {
			linkDefault(c, req, wire.KuraState{Exists: true})
			return
		}
		ev, _ := wire.NewEvent(req.ID, wire.EventHead, wire.HeadEvent{Status: 200})
		_ = c.WriteMessage(ev)
		for {
			if _, err := c.ReadFrame(); err != nil {
				close(gone)
				return
			}
		}
	}
	start(t, func(o *Options) { o.StartKeeper = ks.start })
	agent := dial(t, wire.SideAgent)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s := agent.Stream(ctx, wire.OpUseHTTP, wire.UseHTTPArgs{Item: "API_KEY", Method: "GET", URL: "https://example.com/"})
	if part, err := s.Recv(); err != nil || part.Event != wire.EventHead {
		t.Fatalf("no head: %v", err)
	}
	agent.Close()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the client did not cancel the use on the keeper")
	}
}

func TestGateServesOnInheritedListeners(t *testing.T) {
	home(t, map[string]any{"gate": map[string]any{"on": true, "port": 4102}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	start(t, func(o *Options) { o.Gate = []net.Listener{ln} })
	url := "http://" + ln.Addr().String() + "/"
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.TrimSpace(string(b)) != `{"oni":"gate"}` {
		t.Fatalf("GET / answered %q", b)
	}
	if err := settings.Patch("gate.on", false); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", ln.Addr().String(), 200*time.Millisecond)
		if err != nil {
			break
		}
		c.Close()
		if time.Now().After(deadline) {
			t.Fatal("the Gate's inherited listener stayed open after the Gate was switched off")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSettingsChangesAndSwitchOff(t *testing.T) {
	home(t, nil)
	r := start(t, nil)
	if err := settings.Patch("voiceCommand", false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if !r.alive() {
		t.Fatal("another key's change ended the daemon")
	}
	var got wire.SettingsGetResult
	if err := do(t, dial(t, wire.SideAdmin), wire.OpSettingsGet, wire.Empty{}, &got); err != nil || got.VoiceCommand {
		t.Fatalf("settings.get after the change: %v %+v", err, got)
	}
	if err := settings.Patch("on", false); err != nil {
		t.Fatal(err)
	}
	if err := r.wait(t, 5*time.Second); err != nil {
		t.Fatalf("switching Oni off: %v", err)
	}
}

func TestIdleRule(t *testing.T) {
	const idle = 400 * time.Millisecond
	tune := func(ks *keepers) func(*Options) {
		return func(o *Options) {
			o.Idle = idle
			if ks != nil {
				o.StartKeeper = ks.start
			}
		}
	}
	t.Run("nothing to do", func(t *testing.T) {
		home(t, nil)
		r := start(t, tune(nil))
		if err := r.wait(t, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("an open connection", func(t *testing.T) {
		home(t, nil)
		r := start(t, tune(nil))
		raw := rawDial(t, wire.SideAgent)
		time.Sleep(3 * idle)
		if !r.alive() {
			t.Fatal("the daemon ended with a connection open")
		}
		raw.nc.Close()
		if err := r.wait(t, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a keeper holding an unlock", func(t *testing.T) {
		home(t, nil)
		ks := &keepers{state: wire.KuraState{Exists: true, Locked: false}}
		r := start(t, tune(ks))
		admin := dial(t, wire.SideAdmin)
		if err := do(t, admin, wire.OpKuraState, wire.Empty{}, nil); err != nil {
			t.Fatal(err)
		}
		admin.Close()
		time.Sleep(3 * idle)
		if !r.alive() {
			t.Fatal("the daemon ended while the keeper held an unlock a restart would lose")
		}
		if err := ks.last().setState(wire.KuraState{Exists: true, Locked: false, AutoUnlock: true}); err != nil {
			t.Fatal(err)
		}
		if err := r.wait(t, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSubscribeDeliversEveryTopic(t *testing.T) {
	home(t, map[string]any{"gate": map[string]any{"on": true}})
	self, _ := os.Executable()
	ks := &keepers{state: wire.KuraState{Exists: true}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := start(t, func(o *Options) {
		o.StartKeeper = ks.start
		o.Gate = []net.Listener{ln}
		o.AppPath = self
	})
	sub := dial(t, wire.SideAdmin)
	seen := &recorder{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	go func() {
		_ = sub.Subscribe(ctx, []string{wire.TopicStatus, wire.TopicApprovals, wire.TopicActivity, wire.TopicUsage, wire.TopicHarness, wire.TopicGate, wire.TopicKura},
			func(topic string, data json.RawMessage) {
				if topic == wire.TopicHarness {
					select {
					case <-ready:
					default:
						close(ready)
					}
				}
				seen.add(topic + " " + string(data))
			})
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("the subscription sent no snapshot")
	}
	// topics have no order between them, so each expectation is matched
	// against everything received since the action that should cause it
	var from int
	act := func() { from = seen.len() }
	expect := func(topic, contains string) {
		t.Helper()
		if !seen.wait(from, 10*time.Second, func(e string) bool {
			return strings.HasPrefix(e, topic+" ") && strings.Contains(e, contains)
		}) {
			t.Fatalf("no %s event containing %q", topic, contains)
		}
	}
	other := dial(t, wire.SideAdmin)

	act()
	if err := do(t, other, wire.OpHarnessSelect, wire.IDArgs{ID: "codex"}, nil); err != nil {
		t.Fatal(err)
	}
	expect(wire.TopicHarness, `"selected":"codex"`)
	expect(wire.TopicStatus, `"id":"codex"`)

	act()
	saver := wire.SaversSafe
	if err := do(t, other, wire.OpGateSet, wire.GateSetArgs{Savers: &saver}, nil); err != nil {
		t.Fatal(err)
	}
	expect(wire.TopicGate, `"savers":"safe"`)

	act()
	if err := do(t, other, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingThinking, Value: json.RawMessage(`"high"`)}, nil); err != nil {
		t.Fatal(err)
	}
	expect(wire.TopicActivity, "Changed a setting")

	act()
	agent := dial(t, wire.SideAgent)
	go func() { _ = do(t, agent, wire.OpTool, wire.ToolArgs{Argv: []string{"exec", "/bin/true"}}, nil) }()
	expect(wire.TopicApprovals, `"kind":"tool"`)
	line := r.shell.next(t, "approval")
	r.shell.send(t, map[string]string{"t": "answer", "id": line["id"].(string), "verdict": wire.VerdictDeny})

	act()
	if err := do(t, other, wire.OpKuraState, wire.Empty{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := ks.last().setState(wire.KuraState{Exists: true, Items: 3}); err != nil {
		t.Fatal(err)
	}
	expect(wire.TopicKura, `"items":3`)

	act()
	var created wire.GateClientCreateResult
	if err := do(t, other, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "test"}, &created); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/v1/chat/completions",
		strings.NewReader(`{"model":"oni/local","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+created.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	expect(wire.TopicUsage, `"requested":"oni/local"`)
}

// recorder keeps every event a subscription received, in order.
type recorder struct {
	mu     sync.Mutex
	events []string
}

func (r *recorder) add(e string) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}

func (r *recorder) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// wait reports whether an event at index from or later matches within d.
func (r *recorder) wait(from int, d time.Duration, match func(string) bool) bool {
	deadline := time.Now().Add(d)
	for {
		r.mu.Lock()
		events := r.events[min(from, len(r.events)):]
		for _, e := range events {
			if match(e) {
				r.mu.Unlock()
				return true
			}
		}
		r.mu.Unlock()
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFocusFromState(t *testing.T) {
	one := `{"windows":[{"id":"a","appId":"org.a","title":"A","pid":5,"focusOrder":1},{"id":"b","appId":"org.b","title":"B","pid":6,"focusOrder":0}]}`
	got, err := focusFrom([]byte(one))
	if err != nil || got != (wire.WindowFocusResult{ID: "b", AppID: "org.b", Title: "B", Pid: 6}) {
		t.Fatalf("got %+v %v", got, err)
	}
	for _, state := range []string{
		`{"windows":[{"id":"a","focusOrder":0},{"id":"b","focusOrder":0}]}`,
		`{"windows":[]}`,
		`not json`,
	} {
		if _, err := focusFrom([]byte(state)); wire.CodeOf(err) != wire.CodeUnavailable {
			t.Fatalf("%s: %v", state, err)
		}
	}
}

func TestLinkLinesStayWithinTheShellsLimit(t *testing.T) {
	home(t, nil)
	r := start(t, nil)
	long := strings.Repeat("ż", 1000)
	detail := make([]string, 28)
	for i := range detail {
		detail[i] = long
	}
	err := (&link{d: nil, conn: nil}).Show(wire.Approval{})
	if err == nil {
		t.Fatal("a link without a connection accepted a line")
	}
	go func() {
		agent := dial(t, wire.SideAgent)
		_ = do(t, agent, wire.OpTool, wire.ToolArgs{Argv: append([]string{"exec", "/bin/echo"}, detail...)}, nil)
	}()
	line := r.shell.next(t, "approval")
	b, _ := json.Marshal(line)
	if len(b) > linkLineMax {
		t.Fatalf("the approval line is %d bytes", len(b))
	}
	r.shell.send(t, map[string]string{"t": "answer", "id": line["id"].(string), "verdict": wire.VerdictDeny})
}
