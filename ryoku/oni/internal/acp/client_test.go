package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// TestMain doubles as a scripted ACP agent when ACP_TEST_AGENT is set, so
// the client is tested against a real child process.
func TestMain(m *testing.M) {
	if os.Getenv("ACP_TEST_AGENT") == "1" {
		fakeAgent()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeAgent serves initialize, session/new, session/resume, set_config_option
// and session/prompt. A prompt streams a message, asks permission to run a
// command, then reports the outcome as its message and ends the turn; a
// session/cancel while it waits ends the turn cancelled.
func fakeAgent() {
	out := json.NewEncoder(os.Stdout)
	var mu sync.Mutex
	send := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		_ = out.Encode(v)
	}
	update := func(u map[string]any) {
		send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "s1", "update": u}})
	}
	fmt.Fprintln(os.Stderr, "fake agent started")
	permAnswer := make(chan json.RawMessage, 1)
	cancelled := make(chan struct{}, 1)
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1024), 1<<20)
	for sc.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			os.Exit(2)
		}
		reply := func(result any) { send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result}) }
		model := map[string]any{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": "a/one",
			"options": []any{map[string]any{"value": "a/one", "name": "One"}, map[string]any{"value": "a/two", "name": "Two"}}}
		switch {
		case m.Method == "" && string(m.ID) == "0":
			permAnswer <- m.Result
		case m.Method == "initialize":
			reply(map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "fake"},
				"agentCapabilities": map[string]any{"loadSession": true, "sessionCapabilities": map[string]any{"resume": map[string]any{}, "fork": map[string]any{}}}})
		case m.Method == "session/new":
			reply(map[string]any{"sessionId": "s1", "configOptions": []any{model}})
		case m.Method == "session/fork":
			var p SessionParams
			_ = json.Unmarshal(m.Params, &p)
			reply(map[string]any{"sessionId": p.SessionID + "-fork-" + p.Cwd, "configOptions": []any{model}})
		case m.Method == "session/resume":
			reply(map[string]any{"configOptions": []any{model}})
		case m.Method == "session/set_config_option":
			model["currentValue"] = "a/two"
			reply(map[string]any{"configOptions": []any{model}})
		case m.Method == "session/cancel":
			cancelled <- struct{}{}
		case m.Method == "session/prompt":
			go func(id json.RawMessage) {
				update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "working"}})
				send(map[string]any{"jsonrpc": "2.0", "id": 0, "method": "session/request_permission", "params": map[string]any{
					"sessionId": "s1",
					"toolCall":  map[string]any{"toolCallId": "t1", "title": "echo hi", "kind": "execute", "rawInput": map[string]any{"command": "echo hi"}},
					"options": []any{
						map[string]any{"optionId": "yes", "name": "Allow once", "kind": "allow_once"},
						map[string]any{"optionId": "no", "name": "Reject", "kind": "reject_once"},
					},
				}})
				stop := "end_turn"
				select {
				case ans := <-permAnswer:
					update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": string(ans)}})
				case <-cancelled:
					stop = "cancelled"
				}
				send(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": stop, "usage": map[string]any{"inputTokens": 3, "outputTokens": 4}}})
			}(m.ID)
		default:
			send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "no"}})
		}
	}
}

type recorder struct {
	mu      sync.Mutex
	updates []json.RawMessage
	perms   chan *PermissionCall
}

func (r *recorder) Update(n SessionNotification) {
	r.mu.Lock()
	r.updates = append(r.updates, n.Update)
	r.mu.Unlock()
}

func (r *recorder) Permission(p *PermissionCall) { r.perms <- p }

func (r *recorder) texts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, u := range r.updates {
		out = append(out, blockText(json.RawMessage(mustField(u, "content"))))
	}
	return out
}

func mustField(raw json.RawMessage, key string) json.RawMessage {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	return m[key]
}

func startFake(t *testing.T) (*Client, *recorder) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), "ACP_TEST_AGENT=1")
	r := &recorder{perms: make(chan *PermissionCall, 1)}
	c, err := Start(cmd, r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	return c, r
}

func TestClientRunsATurnWithAPermission(t *testing.T) {
	c, r := startFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !c.Info.AgentCapabilities.LoadSession || !c.Info.AgentCapabilities.SessionCapabilities.CanResume() || c.Info.AgentCapabilities.SessionCapabilities.CanClose() {
		t.Fatalf("capabilities: %+v", c.Info.AgentCapabilities)
	}
	s, err := c.NewSession(ctx, "/w")
	if err != nil || s.SessionID != "s1" || len(s.ConfigOptions) != 1 || s.ConfigOptions[0].Current() != "a/one" {
		t.Fatalf("session: %+v, %v", s, err)
	}
	opts, err := c.SetConfigOption(ctx, "s1", "model", "a/two")
	if err != nil || opts[0].Current() != "a/two" {
		t.Fatalf("set option: %+v, %v", opts, err)
	}
	done := make(chan PromptResult, 1)
	go func() {
		res, err := c.Prompt(ctx, "s1", []ContentBlock{{Type: "text", Text: "hi"}})
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	p := <-r.perms
	if p.Key() != "0" || p.ToolCall.Kind != "execute" || InputText(p.ToolCall.RawInput) != "echo hi" {
		t.Fatalf("permission: %+v", p.PermissionParams)
	}
	opt, ok := p.Option(AllowAlways, AllowOnce)
	if !ok || opt.OptionID != "yes" {
		t.Fatalf("option: %+v", opt)
	}
	if err := p.Select(opt.OptionID); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res.StopReason != StopEndTurn || res.Usage == nil || res.Usage.OutputTokens != 4 {
		t.Fatalf("result: %+v", res)
	}
	texts := r.texts()
	if len(texts) != 2 || texts[0] != "working" || texts[1] != `{"outcome":{"outcome":"selected","optionId":"yes"}}` {
		t.Fatalf("updates: %q", texts)
	}
	if c.Stderr() != "fake agent started" {
		t.Fatalf("stderr: %q", c.Stderr())
	}
}

func TestClientCancelEndsTheTurnCancelled(t *testing.T) {
	c, r := startFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.ResumeSession(ctx, "s1", "/w"); err != nil {
		t.Fatal(err)
	}
	done := make(chan PromptResult, 1)
	go func() {
		res, _ := c.Prompt(ctx, "s1", []ContentBlock{{Type: "text", Text: "hi"}})
		done <- res
	}()
	p := <-r.perms
	if err := c.Cancel("s1"); err != nil {
		t.Fatal(err)
	}
	if err := p.Cancel(); err != nil {
		t.Fatal(err)
	}
	if res := <-done; res.StopReason != StopCancelled {
		t.Fatalf("result: %+v", res)
	}
}

func TestClientCloseKillsTheAgentAndFailsCalls(t *testing.T) {
	c, _ := startFake(t)
	c.Close()
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the connection did not end with the agent")
	}
	if _, err := c.NewSession(context.Background(), "/w"); err == nil {
		t.Fatal("a call to a closed agent succeeded")
	}
}

func TestClientSaysWhyAnAgentRefusesAnUnknownMethod(t *testing.T) {
	c, _ := startFake(t)
	err := c.CloseSession(context.Background(), "s1")
	if err != nil {
		t.Fatalf("closing a session the agent cannot close: %v", err)
	}
	_, err = c.LoadSession(context.Background(), "s1", "/w")
	if !IsCode(err, CodeMethodNotFound) {
		t.Fatalf("load: %v", err)
	}
}

func TestClientForksASessionOnlyWhenTheAgentCan(t *testing.T) {
	c, _ := startFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !c.Info.AgentCapabilities.SessionCapabilities.CanFork() {
		t.Fatalf("capabilities: %+v", c.Info.AgentCapabilities)
	}
	res, err := c.ForkSession(ctx, "s1", "/w2")
	if err != nil || res.SessionID != "s1-fork-/w2" || len(res.ConfigOptions) != 1 {
		t.Fatalf("fork: %+v, %v", res, err)
	}
	c.Info.AgentCapabilities.SessionCapabilities.Fork = nil
	if _, err := c.ForkSession(ctx, "s1", "/w2"); !errors.Is(err, ErrNoFork) {
		t.Fatalf("a fork the agent never offered: %v", err)
	}
}
