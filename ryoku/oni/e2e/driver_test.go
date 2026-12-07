package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// driverStep is one shell command the scripted model asks a harness to run
// and the check its output must pass before the next step.
type driverStep struct {
	command string
	check   func(output string) bool
}

// driverScene is what the scripted model does for one run of one harness:
// what the first request must or must not hold, the commands it asks for in
// order, and its final words.
type driverScene struct {
	mustHold    []string
	mustNotHold []string
	steps       []driverStep
	answer      string
}

// driver is a scripted model that speaks the harness's own protocol
// (Anthropic Messages for Claude Code, Responses for Codex, Chat
// Completions for pi and omp) and drives the harness's real shell tool. Its
// position in a scene is the number of tool results the conversation holds,
// so side calls a harness makes on its own never move it on.
type driver struct {
	*httptest.Server
	mu     sync.Mutex
	scene  *driverScene
	name   string
	done   map[string]bool
	errors []string
	seen   []string
}

func newDriver(t *testing.T) *driver {
	d := &driver{done: map[string]bool{}}
	d.Server = httptest.NewServer(http.HandlerFunc(d.serve))
	t.Cleanup(d.Close)
	return d
}

// play sets the scene the next runs follow.
func (d *driver) play(name string, s *driverScene) {
	d.mu.Lock()
	d.name, d.scene = name, s
	d.mu.Unlock()
}

// finished reports whether the named scene reached its final words with
// every step checked, and the errors seen on the way.
func (d *driver) finished(name string) (bool, []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done[name], append(append([]string(nil), d.errors...), "requests: "+strings.Join(d.seen, ", "))
}

func (d *driver) fail(w http.ResponseWriter, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	d.mu.Lock()
	d.errors = append(d.errors, d.name+": "+msg)
	d.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": msg, "type": "invalid_request_error"}})
}

// texts gathers every string in a JSON value.
func texts(v any, out *strings.Builder) {
	switch x := v.(type) {
	case string:
		out.WriteString(x)
		out.WriteByte('\n')
	case []any:
		for _, e := range x {
			texts(e, out)
		}
	case map[string]any:
		for _, e := range x {
			texts(e, out)
		}
	}
}

func textOf(v any) string {
	var b strings.Builder
	texts(v, &b)
	return b.String()
}

// shellTool finds the harness's shell tool and how its command is named.
func shellTool(tools []any, nameOf func(map[string]any) (string, map[string]any)) (name string, arg func(string) any, ok bool) {
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		n, schema := nameOf(tool)
		switch n {
		case "Bash", "bash", "shell", "shell_command", "exec_command":
		default:
			continue
		}
		props, _ := schema["properties"].(map[string]any)
		for _, key := range []string{"command", "cmd"} {
			p, has := props[key].(map[string]any)
			if !has {
				continue
			}
			if p["type"] == "array" {
				return n, func(c string) any { return map[string]any{key: []string{"bash", "-lc", c}} }, true
			}
			return n, func(c string) any { return map[string]any{key: c} }, true
		}
	}
	return "", nil, false
}

// next judges a request: the first one against the scene's expectations,
// a later one by the output of the step before. It returns the command to
// ask for, or "" and the final words when the scene ends.
func (d *driver) next(w http.ResponseWriter, prompt string, results []string) (command, answer string, ok bool) {
	d.mu.Lock()
	s, name := d.scene, d.name
	d.mu.Unlock()
	if s == nil {
		d.fail(w, "no scene is playing")
		return "", "", false
	}
	step := len(results)
	if step == 0 {
		for _, want := range s.mustHold {
			if !strings.Contains(prompt, want) {
				d.fail(w, "the first request does not hold %q", want)
				return "", "", false
			}
		}
		for _, banned := range s.mustNotHold {
			if strings.Contains(prompt, banned) {
				d.fail(w, "the first request holds %q", banned)
				return "", "", false
			}
		}
	} else if step <= len(s.steps) && !s.steps[step-1].check(results[step-1]) {
		d.fail(w, "step %d (%s) gave %.1500s", step, s.steps[step-1].command, results[step-1])
		return "", "", false
	}
	if step < len(s.steps) {
		return s.steps[step].command, "", true
	}
	d.mu.Lock()
	d.done[name] = true
	d.mu.Unlock()
	return "", s.answer, true
}

func (d *driver) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		d.fail(w, "unreadable body")
		return
	}
	d.mu.Lock()
	d.seen = append(d.seen, d.name+" "+r.Method+" "+r.URL.Path)
	d.mu.Unlock()
	var req map[string]any
	if r.Method == http.MethodPost && json.Unmarshal(body, &req) != nil {
		d.fail(w, "not JSON")
		return
	}
	switch r.URL.Path {
	case "/v1/messages/count_tokens":
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"input_tokens":1}`)
	case "/v1/messages":
		d.messages(w, req)
	case "/v1/responses":
		d.responses(w, req)
	case "/v1/chat/completions":
		d.chat(w, req)
	case "/v1/models":
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"list","data":[{"id":"fixture","object":"model","owned_by":"e2e"}]}`)
	default:
		// omp asks a provider on this computer which kind of server it is
		// (GET /, /version, /live and the like); this one is none of them.
		if r.Method == http.MethodGet {
			http.NotFound(w, r)
			return
		}
		d.fail(w, "unexpected %s %s", r.Method, r.URL.Path)
	}
}

// messages answers Claude Code in Anthropic Messages, streamed or whole as
// the request asks.
func (d *driver) messages(w http.ResponseWriter, req map[string]any) {
	reply := sseMessages
	if req["stream"] != true {
		reply = wholeMessage
	}
	tools, _ := req["tools"].([]any)
	name, arg, ok := shellTool(tools, func(t map[string]any) (string, map[string]any) {
		n, _ := t["name"].(string)
		s, _ := t["input_schema"].(map[string]any)
		return n, s
	})
	if !ok {
		// a side call of the harness's own, such as a title
		reply(w, "", nil, "Fixture.")
		return
	}
	msgs, _ := req["messages"].([]any)
	var results []string
	for _, m := range msgs {
		content, _ := m.(map[string]any)["content"].([]any)
		for _, c := range content {
			if block, _ := c.(map[string]any); block["type"] == "tool_result" {
				results = append(results, textOf(block["content"]))
			}
		}
	}
	command, answer, ok := d.next(w, textOf(req["system"])+textOf(req["messages"]), results)
	if !ok {
		return
	}
	if command == "" {
		reply(w, "", nil, answer)
		return
	}
	reply(w, name, arg(command), "")
}

func wholeMessage(w http.ResponseWriter, tool string, input any, text string) {
	block := map[string]any{"type": "text", "text": text}
	stop := "end_turn"
	if tool != "" {
		block = map[string]any{"type": "tool_use", "id": callID("toolu_"), "name": tool, "input": input}
		stop = "tool_use"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "msg_e2e", "type": "message", "role": "assistant", "model": claudeModel,
		"content": []any{block}, "stop_reason": stop, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 1, "output_tokens": 1}})
}

var calls atomic.Int64

// callID is a fresh tool call id: Claude Code retries an answer whose
// tool call reuses an id the conversation already holds.
func callID(prefix string) string {
	return fmt.Sprintf("%se2e%d", prefix, calls.Add(1))
}

func sseMessages(w http.ResponseWriter, tool string, input any, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	ev := func(typ string, v map[string]any) {
		v["type"] = typ
		data, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, data)
	}
	ev("message_start", map[string]any{"message": map[string]any{"id": "msg_e2e", "type": "message", "role": "assistant", "model": "fixture",
		"content": []any{}, "stop_reason": nil, "usage": map[string]int{"input_tokens": 1, "output_tokens": 1}}})
	stop := "end_turn"
	if tool != "" {
		stop = "tool_use"
		args, _ := json.Marshal(input)
		ev("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "tool_use", "id": callID("toolu_"), "name": tool, "input": map[string]any{}}})
		ev("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(args)}})
	} else {
		ev("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
		ev("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{"type": "text_delta", "text": text}})
	}
	ev("content_block_stop", map[string]any{"index": 0})
	ev("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": map[string]int{"output_tokens": 1}})
	ev("message_stop", map[string]any{})
}

// responses answers Codex in OpenAI Responses, streamed.
func (d *driver) responses(w http.ResponseWriter, req map[string]any) {
	tools, _ := req["tools"].([]any)
	name, arg, ok := shellTool(tools, func(t map[string]any) (string, map[string]any) {
		n, _ := t["name"].(string)
		s, _ := t["parameters"].(map[string]any)
		return n, s
	})
	if !ok {
		sseResponses(w, "", nil, "Fixture.")
		return
	}
	input, _ := req["input"].([]any)
	var results []string
	for _, it := range input {
		if item, _ := it.(map[string]any); item["type"] == "function_call_output" {
			results = append(results, textOf(item["output"]))
		}
	}
	command, answer, ok := d.next(w, textOf(req["instructions"])+textOf(req["input"]), results)
	if !ok {
		return
	}
	if command == "" {
		sseResponses(w, "", nil, answer)
		return
	}
	sseResponses(w, name, arg(command), "")
}

func sseResponses(w http.ResponseWriter, tool string, input any, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	ev := func(typ string, v map[string]any) {
		v["type"] = typ
		data, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, data)
	}
	var item map[string]any
	if tool != "" {
		args, _ := json.Marshal(input)
		item = map[string]any{"id": callID("fc_"), "type": "function_call", "status": "completed", "call_id": callID("call_"), "name": tool, "arguments": string(args)}
	} else {
		item = map[string]any{"id": "msg_e2e", "type": "message", "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}}}
	}
	response := map[string]any{"id": "resp_e2e", "object": "response", "created_at": 1, "status": "completed", "model": "fixture", "output": []any{item},
		"parallel_tool_calls": false, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2,
			"input_tokens_details": map[string]int{"cached_tokens": 0}, "output_tokens_details": map[string]int{"reasoning_tokens": 0}}}
	started := map[string]any{}
	for k, v := range response {
		started[k] = v
	}
	started["status"], started["output"] = "in_progress", []any{}
	ev("response.created", map[string]any{"response": started})
	ev("response.output_item.added", map[string]any{"output_index": 0, "item": item})
	if tool != "" {
		ev("response.function_call_arguments.done", map[string]any{"item_id": item["id"], "output_index": 0, "arguments": item["arguments"]})
	} else {
		ev("response.output_text.delta", map[string]any{"item_id": "msg_e2e", "output_index": 0, "content_index": 0, "delta": text})
		ev("response.output_text.done", map[string]any{"item_id": "msg_e2e", "output_index": 0, "content_index": 0, "text": text})
	}
	ev("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	ev("response.completed", map[string]any{"response": response})
}

// chat answers pi and omp in Chat Completions, streamed.
func (d *driver) chat(w http.ResponseWriter, req map[string]any) {
	tools, _ := req["tools"].([]any)
	name, arg, ok := shellTool(tools, func(t map[string]any) (string, map[string]any) {
		f, _ := t["function"].(map[string]any)
		n, _ := f["name"].(string)
		s, _ := f["parameters"].(map[string]any)
		return n, s
	})
	if !ok {
		sseChat(w, "", nil, "Fixture.")
		return
	}
	msgs, _ := req["messages"].([]any)
	var results []string
	for _, m := range msgs {
		if msg, _ := m.(map[string]any); msg["role"] == "tool" {
			results = append(results, textOf(msg["content"]))
		}
	}
	command, answer, ok := d.next(w, textOf(req["messages"]), results)
	if !ok {
		return
	}
	if command == "" {
		sseChat(w, "", nil, answer)
		return
	}
	sseChat(w, name, arg(command), "")
}

func sseChat(w http.ResponseWriter, tool string, input any, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	chunk := func(delta map[string]any, finish any) {
		data, _ := json.Marshal(map[string]any{"id": "chatcmpl-e2e", "object": "chat.completion.chunk", "created": 1, "model": "fixture",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
		fmt.Fprintf(w, "data: %s\n\n", data)
	}
	chunk(map[string]any{"role": "assistant"}, nil)
	finish := "stop"
	if tool != "" {
		args, _ := json.Marshal(input)
		chunk(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": callID("call_"), "type": "function",
			"function": map[string]any{"name": tool, "arguments": string(args)}}}}, nil)
		finish = "tool_calls"
	} else {
		chunk(map[string]any{"content": text}, nil)
	}
	chunk(map[string]any{}, finish)
	io.WriteString(w, "data: [DONE]\n\n")
}

// writeFile writes a fixture file, making its directory.
func writeFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path, []byte(text), mode))
}
