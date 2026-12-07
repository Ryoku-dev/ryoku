package control

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/wire"
)

// handOver sends one gate line with a fresh listener and closes the
// test's own copy, as the shell's copy no longer matters to the test.
func handOver(t *testing.T, r *running, line map[string]any) string {
	t.Helper()
	addr, f := tcpFile(t)
	r.shell.sendFDs(t, line, int(f.Fd()))
	f.Close()
	return addr
}

// tcpFile makes a loopback listener and returns its address and a copy
// of its descriptor; the listener itself is closed.
func tcpFile(t *testing.T) (string, *os.File) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f, err := ln.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr, f
}

func gateAnswers(addr string) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get("http://" + addr + "/")
	if err != nil {
		return false
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return strings.TrimSpace(string(b)) == `{"oni":"gate"}`
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestGateListenersOverTheLink(t *testing.T) {
	home(t, map[string]any{"gate": map[string]any{"on": true, "port": 4102}})
	r := start(t, nil)

	first := handOver(t, r, map[string]any{"t": "gate", "on": true, "port": 4102, "listeners": 1})
	eventually(t, "the Gate did not serve on the listener handed over the link", func() bool { return gateAnswers(first) })

	second := handOver(t, r, map[string]any{"t": "gate", "on": true, "port": 4103, "listeners": 1})
	eventually(t, "the Gate did not move to the new listener", func() bool { return gateAnswers(second) })
	eventually(t, "the replaced listener stayed open", func() bool {
		c, err := net.DialTimeout("tcp", first, 200*time.Millisecond)
		if err == nil {
			c.Close()
		}
		return err != nil
	})

	// a descriptor that comes with another kind of line is closed, and the
	// link goes on
	third := handOver(t, r, map[string]any{"t": "session", "state": "unlocked"})
	eventually(t, "a descriptor sent with a session line was kept", func() bool {
		c, err := net.DialTimeout("tcp", third, 200*time.Millisecond)
		if err == nil {
			c.Close()
		}
		return err != nil
	})

	r.shell.send(t, map[string]any{"t": "gate", "on": false})
	eventually(t, "the Gate's listener stayed open after the off line", func() bool {
		c, err := net.DialTimeout("tcp", second, 200*time.Millisecond)
		if err == nil {
			c.Close()
		}
		return err != nil
	})

	// a count that differs from what came with the line ends the link
	handOver(t, r, map[string]any{"t": "gate", "on": true, "port": 4102, "listeners": 2})
	timeout := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-r.shell.lines:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("a gate line with the wrong count did not end the link")
		}
	}
}

// upstream is a scripted chat provider; hold makes it wait before it answers.
func upstream(t *testing.T, hold, reached chan struct{}) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"m1","object":"model"}]}`)
			return
		}
		if reached != nil {
			reached <- struct{}{}
		}
		if hold != nil {
			<-hold
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"c1","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"scripted answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func scripted(base string) []catalog.Provider {
	return []catalog.Provider{{
		ID: "up", Name: "Up", Tier: catalog.TierFree, Protocol: "chat", BaseURL: base, Auth: catalog.AuthNone, AllowPrivate: true,
		Models: []catalog.Model{{ID: "m1", Name: "M1", Tools: true, Context: 200000, QualityRank: 1}},
	}}
}

// gateRequest sends one chat request for up/m1 with a fresh client token.
func gateRequest(t *testing.T, admin interface {
	Call(context.Context, string, any, any) error
}, addr string) (*http.Response, error) {
	t.Helper()
	var created wire.GateClientCreateResult
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := admin.Call(ctx, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "test"}, &created); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/v1/chat/completions",
		strings.NewReader(`{"model":"up/m1","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Authorization", "Bearer "+created.Token)
	req.Header.Set("Content-Type", "application/json")
	return http.DefaultClient.Do(req)
}

func TestUsageAfterAnAnswer(t *testing.T) {
	h := home(t, map[string]any{"gate": map[string]any{"on": true}})
	writeGate(t, h, scripted(upstream(t, nil, nil).URL))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	start(t, func(o *Options) { o.Gate = []net.Listener{ln} })
	sub := dial(t, wire.SideAdmin)
	usage := make(chan wire.RequestRow, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = sub.Subscribe(ctx, []string{wire.TopicUsage}, func(_ string, data json.RawMessage) {
			var row wire.RequestRow
			if json.Unmarshal(data, &row) == nil {
				usage <- row
			}
		})
	}()
	time.Sleep(100 * time.Millisecond)
	resp, err := gateRequest(t, dial(t, wire.SideAdmin), ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "scripted answer") {
		t.Fatalf("the Gate answered %d %s", resp.StatusCode, body)
	}
	select {
	case row := <-usage:
		if row.Provider != "up" || row.Model != "m1" {
			t.Fatalf("usage row %+v", row)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no usage event after the answer")
	}
}

func TestIdleRuleWithTheGateBusy(t *testing.T) {
	h := home(t, map[string]any{"gate": map[string]any{"on": true}})
	hold, reached := make(chan struct{}), make(chan struct{}, 1)
	writeGate(t, h, scripted(upstream(t, hold, reached).URL))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const idle = 400 * time.Millisecond
	r := start(t, func(o *Options) {
		o.Gate = []net.Listener{ln}
		o.Idle = idle
	})
	admin := dial(t, wire.SideAdmin)
	answered := make(chan error, 1)
	go func() {
		resp, err := gateRequest(t, admin, ln.Addr().String())
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		answered <- err
	}()
	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the provider")
	}
	admin.Close()
	time.Sleep(3 * idle)
	if !r.alive() {
		t.Fatal("the daemon ended with a Gate request in flight")
	}
	close(hold)
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if err := r.wait(t, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestGateSetRepliesWithTheSwitchAndTheFact(t *testing.T) {
	home(t, map[string]any{"gate": map[string]any{"on": true, "port": 4102}})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	r := start(t, func(o *Options) { o.Gate = []net.Listener{ln} })
	eventually(t, "the Gate did not serve on its inherited listener", func() bool { return gateAnswers(addr) })
	admin := dial(t, wire.SideAdmin)

	off := false
	var st wire.GateStatus
	if err := do(t, admin, wire.OpGateSet, wire.GateSetArgs{On: &off}, &st); err != nil {
		t.Fatal(err)
	}
	if st.On || st.Listening {
		t.Fatalf("gate.set off replied on=%v listening=%v", st.On, st.Listening)
	}
	if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		c.Close()
		t.Fatal("the Gate still accepted after gate.set off replied")
	}

	seen := &recorder{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = dial(t, wire.SideAdmin).Subscribe(ctx, []string{wire.TopicGate}, func(_ string, data json.RawMessage) {
			seen.add(string(data))
		})
	}()
	if !seen.wait(0, 5*time.Second, func(string) bool { return true }) {
		t.Fatal("no gate snapshot")
	}
	on := true
	if err := do(t, admin, wire.OpGateSet, wire.GateSetArgs{On: &on}, &st); err != nil {
		t.Fatal(err)
	}
	if !st.On || st.Listening {
		t.Fatalf("gate.set on before the shell handed listeners over replied on=%v listening=%v", st.On, st.Listening)
	}
	from := seen.len()
	next := handOver(t, r, map[string]any{"t": "gate", "on": true, "port": 4102, "listeners": 1})
	if !seen.wait(from, 5*time.Second, func(e string) bool {
		return strings.Contains(e, `"on":true`) && strings.Contains(e, `"listening":true`)
	}) {
		t.Fatal("the gate topic did not say listening once the listeners arrived")
	}
	eventually(t, "the Gate did not serve on the handed-over listener", func() bool { return gateAnswers(next) })
}
