// Package acptest is a scripted ACP agent for tests: what a prompt says
// decides what the agent does, so a test drives text, tool calls,
// permission requests, cancels and resumes without a model. e2e/acpstub
// runs it as a program; package tests run it in a re-executed test binary.
//
// A prompt that contains
//
//	"permission"  runs `make test` after asking for permission
//	"read"        reads note.txt in its folder after asking for permission
//	"oni tool"    asks to run `ryoni tool exec /bin/echo approved`, then runs it
//	"secret"      answers with a secret-looking key
//	"slow"        streams until it is cancelled
//	"hold till go" waits until a file named go appears in Dir, removes it
//	              and ends the turn as finished
//	"remember"    lists the earlier prompts of its session
//
// and anything else is echoed back in three deltas. Sessions are kept as
// files in Dir, so a new process resumes them as a real harness does; with
// Fork set, session/fork copies one (its prompts and model) as a new one.
package acptest

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SecretText is what a "secret" prompt answers; a transcript must never
// keep it. // rashin-reviewer:allow secret-fixture
const SecretText = "sk-" + "acpstub-9f8e7d6c5b4a39281706f5e4" // rashin-reviewer:allow generic-secret

// Agent is one scripted agent process.
type Agent struct {
	// Dir keeps the sessions; empty keeps them in memory only.
	Dir string
	// Fork names session/fork among the capabilities and serves it.
	Fork bool
	// NoResume leaves session/resume out of the capabilities, so a client
	// reopens with session/load.
	NoResume bool

	out *json.Encoder
	wmu sync.Mutex

	mu       sync.Mutex
	next     int
	sessions map[string]*session
	answers  map[string]chan json.RawMessage
	cancels  map[string]chan struct{}
	reqID    int
}

type session struct {
	ID      string   `json:"id"`
	Cwd     string   `json:"cwd"`
	Model   string   `json:"model"`
	Prompts []string `json:"prompts"`
}

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// Serve answers requests from in on out until in ends.
func (a *Agent) Serve(in io.Reader, out io.Writer) error {
	a.out = json.NewEncoder(out)
	a.sessions = map[string]*session{}
	a.answers = map[string]chan json.RawMessage{}
	a.cancels = map[string]chan struct{}{}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 32<<20)
	var turns sync.WaitGroup
	defer turns.Wait()
	for sc.Scan() {
		var m message
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			return err
		}
		switch {
		case m.Method == "" && len(m.ID) > 0:
			a.mu.Lock()
			ch := a.answers[string(m.ID)]
			delete(a.answers, string(m.ID))
			a.mu.Unlock()
			if ch != nil {
				ch <- m.Result
			}
		case m.Method == "session/prompt":
			turns.Add(1)
			go func() {
				defer turns.Done()
				a.prompt(m)
			}()
		default:
			a.handle(m)
		}
	}
	return sc.Err()
}

func (a *Agent) send(v any) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	_ = a.out.Encode(v)
}

func (a *Agent) reply(id json.RawMessage, result any) {
	a.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (a *Agent) fail(id json.RawMessage, code int, msg string) {
	a.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
}

func (a *Agent) update(sid string, u map[string]any) {
	a.send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": sid, "update": u}})
}

func configOptions(s *session) []any {
	return []any{
		map[string]any{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": s.Model, "options": []any{
			map[string]any{"value": "stub/fast", "name": "Stub Fast"}, map[string]any{"value": "stub/slow", "name": "Stub Slow"},
		}},
		map[string]any{"id": "thinking", "name": "Thinking", "category": "thought_level", "type": "select", "currentValue": "low", "options": []any{
			map[string]any{"value": "low", "name": "Low"}, map[string]any{"value": "high", "name": "High"},
		}},
	}
}

func (a *Agent) handle(m message) {
	var p struct {
		SessionID string `json:"sessionId"`
		Cwd       string `json:"cwd"`
		ConfigID  string `json:"configId"`
		Value     string `json:"value"`
	}
	_ = json.Unmarshal(m.Params, &p)
	switch m.Method {
	case "initialize":
		caps := map[string]any{"loadSession": true, "promptCapabilities": map[string]any{"image": true}, "sessionCapabilities": map[string]any{"close": map[string]any{}}}
		if !a.NoResume {
			caps["sessionCapabilities"].(map[string]any)["resume"] = map[string]any{}
		}
		if a.Fork {
			caps["sessionCapabilities"].(map[string]any)["fork"] = map[string]any{}
		}
		a.reply(m.ID, map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "acpstub"}, "agentCapabilities": caps})
	case "session/fork":
		src := a.load(p.SessionID)
		if src == nil || !a.Fork {
			a.fail(m.ID, -32002, "Resource not found: "+p.SessionID)
			return
		}
		a.mu.Lock()
		a.next++
		var b [6]byte
		_, _ = rand.Read(b[:])
		s := &session{ID: fmt.Sprintf("stub-%x-%d", b, a.next), Cwd: p.Cwd, Model: src.Model, Prompts: append([]string(nil), src.Prompts...)}
		a.sessions[s.ID] = s
		a.mu.Unlock()
		a.save(s)
		a.reply(m.ID, map[string]any{"sessionId": s.ID, "configOptions": configOptions(s)})
	case "session/new":
		a.mu.Lock()
		a.next++
		// random, since agents in their own PID namespaces share pids
		var b [6]byte
		_, _ = rand.Read(b[:])
		s := &session{ID: fmt.Sprintf("stub-%x-%d", b, a.next), Cwd: p.Cwd, Model: "stub/fast"}
		a.sessions[s.ID] = s
		a.mu.Unlock()
		a.save(s)
		a.reply(m.ID, map[string]any{"sessionId": s.ID, "configOptions": configOptions(s)})
	case "session/resume", "session/load":
		s := a.load(p.SessionID)
		if s == nil || (m.Method == "session/resume" && a.NoResume) {
			a.fail(m.ID, -32002, "Resource not found: "+p.SessionID)
			return
		}
		if m.Method == "session/load" {
			for _, pr := range s.Prompts {
				a.update(s.ID, map[string]any{"sessionUpdate": "user_message_chunk", "content": map[string]any{"type": "text", "text": pr}})
				a.update(s.ID, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "replayed"}})
			}
		}
		a.reply(m.ID, map[string]any{"configOptions": configOptions(s)})
	case "session/set_config_option":
		s := a.get(p.SessionID)
		if s == nil {
			a.fail(m.ID, -32002, "no session")
			return
		}
		if p.ConfigID == "model" {
			a.mu.Lock()
			s.Model = p.Value
			a.mu.Unlock()
			a.save(s)
		}
		a.reply(m.ID, map[string]any{"configOptions": configOptions(s)})
	case "session/cancel":
		a.mu.Lock()
		if ch := a.cancels[p.SessionID]; ch != nil {
			close(ch)
			delete(a.cancels, p.SessionID)
		}
		a.mu.Unlock()
	case "session/close":
		a.reply(m.ID, map[string]any{})
	default:
		if len(m.ID) > 0 {
			a.fail(m.ID, -32601, "Method not found")
		}
	}
}

func (a *Agent) get(id string) *session {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessions[id]
}

func (a *Agent) save(s *session) {
	if a.Dir == "" {
		return
	}
	a.mu.Lock()
	data, _ := json.Marshal(s)
	a.mu.Unlock()
	_ = os.MkdirAll(a.Dir, 0o700)
	_ = os.WriteFile(filepath.Join(a.Dir, s.ID+".json"), data, 0o600)
}

func (a *Agent) load(id string) *session {
	if s := a.get(id); s != nil {
		return s
	}
	if a.Dir == "" || strings.ContainsAny(id, "/\\") {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(a.Dir, id+".json"))
	if err != nil {
		return nil
	}
	var s session
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	a.mu.Lock()
	a.sessions[id] = &s
	a.mu.Unlock()
	return &s
}

// ask sends a permission request and waits for its answer, or for the
// turn's cancel.
func (a *Agent) ask(sid, call, kind, command string, locations []string, cancel chan struct{}) (string, bool) {
	a.mu.Lock()
	id := json.RawMessage(fmt.Sprint(a.reqID))
	a.reqID++
	ch := make(chan json.RawMessage, 1)
	a.answers[string(id)] = ch
	a.mu.Unlock()
	locs := []any{}
	for _, l := range locations {
		locs = append(locs, map[string]any{"path": l})
	}
	input := map[string]any{"command": command}
	if kind == "read" {
		input = map[string]any{"path": command}
	}
	a.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": "session/request_permission", "params": map[string]any{
		"sessionId": sid,
		"toolCall":  map[string]any{"toolCallId": call, "title": command, "kind": kind, "status": "pending", "rawInput": input, "locations": locs},
		"options": []any{
			map[string]any{"optionId": "allow-once", "name": "Allow once", "kind": "allow_once"},
			map[string]any{"optionId": "allow-always", "name": "Always allow", "kind": "allow_always"},
			map[string]any{"optionId": "reject-once", "name": "Reject", "kind": "reject_once"},
		},
	}})
	select {
	case res := <-ch:
		var out struct {
			Outcome struct {
				Outcome  string `json:"outcome"`
				OptionID string `json:"optionId"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(res, &out)
		if out.Outcome.Outcome == "cancelled" {
			return "", false
		}
		return out.Outcome.OptionID, true
	case <-cancel:
		return "", false
	}
}

func (a *Agent) prompt(m message) {
	var p struct {
		SessionID string `json:"sessionId"`
		Prompt    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(m.Params, &p)
	s := a.get(p.SessionID)
	if s == nil {
		a.fail(m.ID, -32002, "no session")
		return
	}
	text, images := "", 0
	for _, b := range p.Prompt {
		if b.Type == "text" {
			text += b.Text
		}
		if b.Type == "image" {
			images++
		}
	}
	cancel := make(chan struct{})
	a.mu.Lock()
	a.cancels[s.ID] = cancel
	earlier := append([]string(nil), s.Prompts...)
	s.Prompts = append(s.Prompts, text)
	a.mu.Unlock()
	a.save(s)
	say := func(t string) {
		a.update(s.ID, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": t}})
	}
	end := func(stop string) {
		a.mu.Lock()
		delete(a.cancels, s.ID)
		a.mu.Unlock()
		a.reply(m.ID, map[string]any{"stopReason": stop, "usage": map[string]any{"inputTokens": len(text), "outputTokens": 7}})
	}
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "hold till go"):
		gate := filepath.Join(a.Dir, "go")
		for {
			select {
			case <-cancel:
				end("cancelled")
				return
			case <-time.After(20 * time.Millisecond):
				if os.Remove(gate) == nil {
					say("went on")
					end("end_turn")
					return
				}
			}
		}
	case strings.Contains(lower, "slow"):
		for i := 0; ; i++ {
			select {
			case <-cancel:
				end("cancelled")
				return
			case <-time.After(50 * time.Millisecond):
				if i < 100 {
					say(".")
				}
			}
		}
	case strings.Contains(lower, "oni tool"):
		cmd := "ryoni tool exec /bin/echo approved"
		a.update(s.ID, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "oni-1", "title": cmd, "kind": "execute", "status": "pending", "rawInput": map[string]any{"command": cmd}})
		option, ok := a.ask(s.ID, "oni-1", "execute", cmd, nil, cancel)
		if !ok {
			end("cancelled")
			return
		}
		if !strings.HasPrefix(option, "allow") {
			say("not allowed")
			end("end_turn")
			return
		}
		out, err := exec.Command("ryoni", "tool", "exec", "/bin/echo", "approved").CombinedOutput()
		status := "completed"
		if err != nil {
			status = "failed"
		}
		a.update(s.ID, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "oni-1", "status": status,
			"content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": string(out)}}}})
		say("ran ryoni tool: " + status)
		end("end_turn")
	case strings.Contains(lower, "permission"), strings.Contains(lower, "read"):
		kind, command, locs := "execute", "make test", []string(nil)
		if !strings.Contains(lower, "permission") {
			kind, command, locs = "read", "note.txt", []string{filepath.Join(s.Cwd, "note.txt")}
		}
		a.update(s.ID, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-1", "title": command, "kind": kind, "status": "pending", "rawInput": map[string]any{"command": command}})
		option, ok := a.ask(s.ID, "call-1", kind, command, locs, cancel)
		if !ok {
			end("cancelled")
			return
		}
		if !strings.HasPrefix(option, "allow") {
			a.update(s.ID, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "failed"})
			say("not allowed: " + option)
			end("end_turn")
			return
		}
		a.update(s.ID, map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "completed",
			"content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "tests passed"}}}})
		say("allowed with " + option)
		end("end_turn")
	case strings.Contains(lower, "secret"):
		say("the key is " + SecretText[:10])
		say(SecretText[10:] + " keep it")
		end("end_turn")
	case strings.Contains(lower, "remember"):
		say(fmt.Sprintf("earlier: %q", earlier))
		end("end_turn")
	default:
		if images > 0 {
			say(fmt.Sprintf("%d pictures. ", images))
		}
		words := strings.Fields(text)
		say("You said: ")
		say(strings.Join(words, " "))
		say(".")
		end("end_turn")
	}
}
