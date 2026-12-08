package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// fakeKura holds keys by item name and attaches one as a bearer header,
// as the keeper does for a binding that says so.
type fakeKura struct {
	mu     sync.Mutex
	states map[string]string
	locked bool
	used   []string
	// asked is the address each item's state was last asked for
	asked map[string]string
}

func secretOf(item string) string { return "sk-secret-" + strings.ToLower(item) }

func (k *fakeKura) KeyState(item, address string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.asked == nil {
		k.asked = map[string]string{}
	}
	k.asked[item] = address
	if k.locked {
		return "locked"
	}
	if state, ok := k.states[item]; ok {
		return state
	}
	return "missing"
}

func (k *fakeKura) Do(ctx context.Context, item string, req *http.Request) (*http.Response, error) {
	k.mu.Lock()
	k.used = append(k.used, item)
	locked := k.locked
	k.mu.Unlock()
	if locked {
		return nil, wire.NewError(wire.CodeLocked, "Kura is locked.")
	}
	req = req.WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+secretOf(item))
	return http.DefaultTransport.RoundTrip(req)
}

func (k *fakeKura) setLocked(locked bool) {
	k.mu.Lock()
	k.locked = locked
	k.mu.Unlock()
}

// seen is one request an upstream received.
type seen struct {
	Path   string
	Header http.Header
	Body   []byte
}

// upstream is a scripted provider speaking all three protocols under one
// address. Each answer streams, as the Gate always asks; a request that
// sends tools gets a tool call, any other the text.
type upstream struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []seen
	// refuse answers the next requests with these statuses, in order.
	refuse []int
	// hold, when set, keeps every model request waiting until it closes.
	hold chan struct{}
	// delay is how long every model answer waits before its first byte.
	delay time.Duration
	// big, when set, makes a Chat Completions answer this many bytes of
	// text, written piece by piece as a provider streams it.
	big int
}

const (
	upstreamText = "Hello from upstream"
	toolName     = "read_file"
	toolArgs     = `{"path":"/etc/hostname"}`
)

func newUpstream(t *testing.T) *upstream {
	u := &upstream{}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.requests = append(u.requests, seen{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	var status int
	if len(u.refuse) > 0 && r.URL.Path != "/models" {
		status, u.refuse = u.refuse[0], u.refuse[1:]
	}
	hold, delay, big := u.hold, u.delay, u.big
	u.mu.Unlock()
	if r.URL.Path != "/models" {
		time.Sleep(delay)
	}
	if hold != nil && r.URL.Path != "/models" {
		<-hold
	}
	if status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down %d"}}`, status)
		return
	}
	var req struct {
		Tools []json.RawMessage `json:"tools"`
	}
	_ = json.Unmarshal(body, &req)
	tools := len(req.Tools) > 0
	w.Header().Set("Content-Type", "text/event-stream")
	switch r.URL.Path {
	case "/chat/completions":
		if big > 0 {
			streamBig(w, big, func(piece string) string {
				return `data: {"id":"chatcmpl-big","object":"chat.completion.chunk","created":1765000000,"model":"m1","choices":[{"index":0,"delta":{"content":"` + piece + `"},"finish_reason":null}]}` + "\n\n"
			}, `data: {"id":"chatcmpl-big","object":"chat.completion.chunk","created":1765000000,"model":"m1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		io.WriteString(w, chatSSE(tools))
	case "/v1/messages":
		io.WriteString(w, anthropicSSE(tools))
	case "/responses":
		io.WriteString(w, responsesSSE(tools))
	default:
		http.NotFound(w, r)
	}
}

func (u *upstream) seen() []seen {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]seen(nil), u.requests...)
}

func (u *upstream) refuseNext(statuses ...int) {
	u.mu.Lock()
	u.refuse = append(u.refuse, statuses...)
	u.mu.Unlock()
}

func chatSSE(tools bool) string {
	chunk := func(delta, finish string) string {
		f := "null"
		if finish != "" {
			f = `"` + finish + `"`
		}
		return `data: {"id":"chatcmpl-up1","object":"chat.completion.chunk","created":1765000000,"model":"m1","choices":[{"index":0,"delta":` + delta + `,"finish_reason":` + f + "}]}\n\n"
	}
	usage := `data: {"id":"chatcmpl-up1","object":"chat.completion.chunk","created":1765000000,"model":"m1","choices":[],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}` + "\n\n"
	if tools {
		args, _ := json.Marshal(toolArgs)
		return chunk(`{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"`+toolName+`","arguments":""}}]}`, "") +
			chunk(`{"tool_calls":[{"index":0,"function":{"arguments":`+string(args)+`}}]}`, "") +
			chunk(`{}`, "tool_calls") + usage + "data: [DONE]\n\n"
	}
	return chunk(`{"role":"assistant","content":"Hello from "}`, "") + chunk(`{"content":"upstream"}`, "") +
		chunk(`{}`, "stop") + usage + "data: [DONE]\n\n"
}

func anthropicSSE(tools bool) string {
	ev := func(name, data string) string { return "event: " + name + "\ndata: " + data + "\n\n" }
	out := ev("message_start", `{"type":"message_start","message":{"id":"msg_upstream1","type":"message","role":"assistant","model":"a1","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":11,"output_tokens":1}}}`)
	stop := "end_turn"
	if tools {
		partial, _ := json.Marshal(toolArgs)
		out += ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"`+toolName+`","input":{}}}`) +
			ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":`+string(partial)+`}}`) +
			ev("content_block_stop", `{"type":"content_block_stop","index":0}`)
		stop = "tool_use"
	} else {
		out += ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`) +
			ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello from "}}`) +
			ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"upstream"}}`) +
			ev("content_block_stop", `{"type":"content_block_stop","index":0}`)
	}
	return out + ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stop+`","stop_sequence":null},"usage":{"output_tokens":7}}`) +
		ev("message_stop", `{"type":"message_stop"}`)
}

func responsesSSE(tools bool) string {
	ev := func(name, data string) string { return "event: " + name + "\ndata: " + data + "\n\n" }
	head := `{"id":"resp_upstream1","object":"response","created_at":1765000000,"model":"r1","status":"%s","output":%s,"usage":%s}`
	out := ev("response.created", `{"type":"response.created","sequence_number":0,"response":`+fmt.Sprintf(head, "in_progress", "[]", "null")+`}`)
	var item string
	if tools {
		args, _ := json.Marshal(toolArgs)
		item = `{"id":"fc_1","type":"function_call","status":"completed","call_id":"call_1","name":"` + toolName + `","arguments":` + string(args) + `}`
		out += ev("response.output_item.added", `{"type":"response.output_item.added","sequence_number":1,"output_index":0,"item":{"id":"fc_1","type":"function_call","status":"in_progress","call_id":"call_1","name":"`+toolName+`","arguments":""}}`) +
			ev("response.function_call_arguments.delta", `{"type":"response.function_call_arguments.delta","sequence_number":2,"item_id":"fc_1","output_index":0,"delta":`+string(args)+`}`) +
			ev("response.function_call_arguments.done", `{"type":"response.function_call_arguments.done","sequence_number":3,"item_id":"fc_1","output_index":0,"name":"`+toolName+`","arguments":`+string(args)+`}`) +
			ev("response.output_item.done", `{"type":"response.output_item.done","sequence_number":4,"output_index":0,"item":`+item+`}`)
	} else {
		item = `{"id":"msg_1","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":"Hello from upstream","annotations":[]}]}`
		out += ev("response.output_item.added", `{"type":"response.output_item.added","sequence_number":1,"output_index":0,"item":{"id":"msg_1","type":"message","status":"in_progress","role":"assistant","content":[]}}`) +
			ev("response.content_part.added", `{"type":"response.content_part.added","sequence_number":2,"item_id":"msg_1","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`) +
			ev("response.output_text.delta", `{"type":"response.output_text.delta","sequence_number":3,"item_id":"msg_1","output_index":0,"content_index":0,"delta":"Hello from "}`) +
			ev("response.output_text.delta", `{"type":"response.output_text.delta","sequence_number":4,"item_id":"msg_1","output_index":0,"content_index":0,"delta":"upstream"}`) +
			ev("response.output_text.done", `{"type":"response.output_text.done","sequence_number":5,"item_id":"msg_1","output_index":0,"content_index":0,"text":"Hello from upstream"}`) +
			ev("response.output_item.done", `{"type":"response.output_item.done","sequence_number":6,"output_index":0,"item":`+item+`}`)
	}
	usage := `{"input_tokens":11,"output_tokens":7,"total_tokens":18}`
	return out + ev("response.completed", `{"type":"response.completed","sequence_number":9,"response":`+fmt.Sprintf(head, "completed", "["+item+"]", usage)+`}`)
}

// env is a Gate serving on loopback with scripted providers behind it.
type env struct {
	t      *testing.T
	g      *Gate
	url    string
	kura   *fakeKura
	up     *upstream
	config string
	ledger string

	mu       sync.Mutex
	notified []any
}

// providers of the test: one of each protocol and a keyed one, all at the
// scripted upstream.
func testProviders(base string) []catalog.Provider {
	model := func(id string) []catalog.Model {
		return []catalog.Model{{ID: id, Name: strings.ToUpper(id), Tools: true, Context: 200000}}
	}
	return []catalog.Provider{
		{ID: "up-chat", Name: "Up Chat", Tier: catalog.TierFree, Protocol: "chat", BaseURL: base, Auth: catalog.AuthNone, AllowPrivate: true, Models: model("m1")},
		{ID: "up-anth", Name: "Up Anthropic", Tier: catalog.TierFree, Protocol: "anthropic", BaseURL: base, Auth: catalog.AuthNone, AllowPrivate: true, Models: model("a1")},
		{ID: "up-resp", Name: "Up Responses", Tier: catalog.TierFree, Protocol: "responses", BaseURL: base, Auth: catalog.AuthNone, AllowPrivate: true, Models: model("r1")},
		{ID: "up-keyed", Name: "Up Keyed", Tier: catalog.TierFree, Protocol: "chat", BaseURL: base, Auth: catalog.AuthBearer, AllowPrivate: true, Models: model("k1")},
	}
}

// newEnv opens a Gate in a throwaway home whose only providers are the
// test's own and whose local servers point at a closed port, so nothing
// leaves the machine.
func newEnv(t *testing.T, edit func(*config)) *env {
	t.Helper()
	return newEnvLogins(t, edit, nil)
}

// newEnvLogins is newEnv whose harness sign-ins run on logins; nil is the
// real runner.
func newEnvLogins(t *testing.T, edit func(*config), logins LoginRunner) *env {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, filepath.Join(home, strings.ToLower(name)))
	}
	e := &env{t: t, kura: &fakeKura{states: map[string]string{"UP_KEYED_API_KEY": "stored"}}, up: newUpstream(t)}
	e.config = filepath.Join(home, "config", "gate.json")
	e.ledger = filepath.Join(home, "state", "gate", "ledger.db")
	cfg := defaultConfig()
	cfg.LocalServers = []localServer{{ID: catalog.LlamaCpp, Address: "http://127.0.0.1:1/v1"}, {ID: "llamacpp-9931", Address: "http://127.0.0.1:1/v1"}}
	cfg.Custom = testProviders(e.up.srv.URL)
	if edit != nil {
		edit(&cfg)
	}
	if err := settings.WriteFile(e.config, cfg); err != nil {
		t.Fatal(err)
	}
	g, err := Open(Options{
		ConfigPath: e.config, LedgerPath: e.ledger, SavedDir: filepath.Join(home, "state", "saved"), Kura: e.kura,
		Logins: logins,
		Notify: func(topic string, data any) {
			e.mu.Lock()
			e.notified = append(e.notified, data)
			e.mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.g = g
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- g.Serve(ctx, l) }()
	e.url = "http://" + l.Addr().String()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, on := g.listening(); on {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the Gate never started serving")
		}
	}
	t.Cleanup(func() {
		cancel()
		select {
		case <-served:
		case <-time.After(10 * time.Second):
			t.Error("the Gate did not stop serving")
		}
		if err := g.Close(); err != nil {
			t.Error(err)
		}
	})
	return e
}

// token makes a durable client for a harness, with a mapping and
// pass-through as given.
func (e *env) token(harness string, passthrough bool, mapping map[string]string) string {
	e.t.Helper()
	token, err := e.g.ClientToken(harness)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range e.g.Clients() {
		if c.Harness == harness {
			c.Passthrough = passthrough
			if mapping != nil {
				c.Mapping = mapping
			}
			if _, err := e.g.PutClient(c); err != nil {
				e.t.Fatal(err)
			}
		}
	}
	return token
}

// post sends body to path with the given headers.
func (e *env) post(path string, header map[string]string, body string) *http.Response {
	e.t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.url+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// rows are the ledger's request rows, newest first, once at least want
// were booked: a request is booked just after its last byte left.
func (e *env) rows(want int) []wire.RequestRow {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := e.g.Requests(wire.GateRequestsArgs{})
		if err != nil {
			e.t.Fatal(err)
		}
		if len(got.Rows) >= want || time.Now().After(deadline) {
			return got.Rows
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// bodies of requests in each protocol, without and with a tool.
func requestBody(kind, model string, stream, tools bool) string {
	s := fmt.Sprint(stream)
	switch kind {
	case "anthropic":
		t := ""
		if tools {
			t = `,"tools":[{"name":"read_file","description":"Read a file.","input_schema":{"type":"object","properties":{"path":{"type":"string"}}}}]`
		}
		return `{"model":"` + model + `","max_tokens":256,"stream":` + s + `,"metadata":{"user_id":"user-7"},"messages":[{"role":"user","content":"Say hello."}]` + t + `}`
	case "responses":
		t := ""
		if tools {
			t = `,"tools":[{"type":"function","name":"read_file","description":"Read a file.","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}]`
		}
		return `{"model":"` + model + `","stream":` + s + `,"input":"Say hello."` + t + `}`
	}
	t := ""
	if tools {
		t = `,"tools":[{"type":"function","function":{"name":"read_file","description":"Read a file.","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]`
	}
	return `{"model":"` + model + `","stream":` + s + `,"messages":[{"role":"user","content":"Say hello."}]` + t + `}`
}

var protocolPath = map[string]string{"chat": pathChat, "anthropic": pathMessages, "responses": pathResponses}

// errorMessage pulls the message out of a protocol's error body, and says
// whether the body had that protocol's shape.
func errorMessage(kind, body string) (string, bool) {
	var v struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &v) != nil || v.Error.Message == "" {
		return "", false
	}
	if kind == "anthropic" {
		return v.Error.Message, v.Type == "error"
	}
	return v.Error.Message, v.Type == ""
}

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// groupArgs asks for the last day's usage in one bucket, grouped.
func groupArgs(group string) wire.GateUsageArgs {
	return wire.GateUsageArgs{Bucket: "day", Group: group}
}

func wireRequests(limit int) wire.GateRequestsArgs {
	return wire.GateRequestsArgs{Limit: limit}
}

// bigPiece is one piece of a big answer: plain letters, so it needs no
// escaping in any protocol.
var bigPiece = strings.Repeat("abcdefghijklmnopqrstuvwxyz012345", 1024)

// streamBig writes size bytes of text as events frame makes, flushing each,
// then the closing events.
func streamBig(w http.ResponseWriter, size int, frame func(string) string, end string) {
	flusher := w.(http.Flusher)
	for sent := 0; sent < size; sent += len(bigPiece) {
		io.WriteString(w, frame(bigPiece[:min(len(bigPiece), size-sent)]))
		flusher.Flush()
	}
	io.WriteString(w, end)
}
