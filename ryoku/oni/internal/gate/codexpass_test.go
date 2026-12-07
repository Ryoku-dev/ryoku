package gate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// Codex's own sign-ins as fixtures: a ChatGPT access token is a JWT, an
// API key starts with sk-. Neither is real.
const (
	chatgptAccess = "eyJhbGciOiJSUzI1NiJ9.eyJmaXh0dXJlIjp0cnVlfQ.Zml4dHVyZS1zaWduYXR1cmU" // rashin-reviewer:allow jwt
	chatgptAcct   = "acct-fixture-workspace"
	codexAPIKey   = "sk-proj-codex-own-fixture-key" // rashin-reviewer:allow model-api-key
)

// codexBody is a request shaped as Codex 0.160.0 sends it: its own tool
// kinds, store false, the reasoning seals and client metadata.
const codexBody = `{"model":"gpt-5.5","instructions":"You are Codex.","input":[` +
	`{"type":"message","role":"developer","content":[{"type":"input_text","text":"sandbox: read-only"}]},` +
	`{"type":"message","role":"user","content":[{"type":"input_text","text":"say hi"}]}],` +
	`"tools":[{"type":"function","name":"exec_command","description":"Run.","strict":false,"parameters":{"type":"object","properties":{"cmd":{"type":"string"}}}},` +
	`{"type":"custom","name":"apply_patch","description":"Patch.","format":{"type":"grammar","syntax":"lark","definition":"start: \"x\""}},` +
	`{"type":"namespace","name":"image_gen","description":"Pictures.","tools":[]},{"type":"tool_search","execution":"client"},{"type":"web_search","external_web_access":false}],` +
	`"tool_choice":"auto","parallel_tool_calls":true,"reasoning":{"effort":"medium"},"store":false,"stream":true,` +
	`"include":["reasoning.encrypted_content"],"prompt_cache_key":"01a24ef7-ef4e-7902-bea2-b7f540f4fc0f","text":{"verbosity":"low"},` +
	`"client_metadata":{"session_id":"01a24ef7-ef4e-7902-bea2-b7f540f4fc0f"}}`

// codexAnswer is the backend's stream; its usage counts cached tokens.
func codexAnswer() string {
	return strings.Replace(responsesSSE(false), `"usage":{"input_tokens":11,"output_tokens":7,"total_tokens":18}`,
		`"usage":{"input_tokens":11,"input_tokens_details":{"cached_tokens":4},"output_tokens":7,"output_tokens_details":{"reasoning_tokens":2},"total_tokens":18}`, 1)
}

// chatgptHost is a scripted ChatGPT backend and api.openai.com at once:
// /backend-api/codex/responses and /v1/responses.
type chatgptHost struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []seen
	queries  []string
	status   []int
	// pause, when set, holds the stream after its first event until it
	// closes.
	pause chan struct{}
}

func newChatGPTHost(t *testing.T, e *env) *chatgptHost {
	h := &chatgptHost{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.requests = append(h.requests, seen{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		h.queries = append(h.queries, r.URL.RawQuery)
		status := http.StatusOK
		if len(h.status) > 0 {
			status, h.status = h.status[0], h.status[1:]
		}
		pause := h.pause
		h.mu.Unlock()
		w.Header().Set("X-Request-Id", "req_chatgpt")
		w.Header().Set("Set-Cookie", "__cf_bm=fixture; Path=/; HttpOnly")
		switch status {
		case http.StatusOK:
		case http.StatusUnauthorized:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			io.WriteString(w, `{"error":{"message":"Your authentication token has expired. Please try signing in again.","type":"invalid_request_error","code":"token_expired"}}`)
			return
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			io.WriteString(w, `{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached","plan_type":"plus","resets_in_seconds":3600}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Codex-Turn-State", "turn-state-fixture")
		w.Header().Set("X-Codex-Primary-Used-Percent", "12.5")
		w.Header().Set("Openai-Model", "gpt-5.5")
		answer := codexAnswer()
		if pause != nil {
			first := strings.Index(answer, "\n\n") + 2
			io.WriteString(w, answer[:first])
			w.(http.Flusher).Flush()
			<-pause
			answer = answer[first:]
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(h.srv.Close)
	e.g.mu.Lock()
	e.g.pass.chatgpt = h.srv.URL + "/backend-api/codex"
	e.g.pass.openai = h.srv.URL + "/v1"
	e.g.pass.private = true
	e.g.mu.Unlock()
	return h
}

func (h *chatgptHost) seen() []seen {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]seen(nil), h.requests...)
}

// codexHeader is what Codex sends with a ChatGPT sign-in, and headers a
// client might add that must stay at the Gate.
func codexHeader(token string) map[string]string {
	return map[string]string{
		"Authorization":         "Bearer " + chatgptAccess,
		"ChatGPT-Account-ID":    chatgptAcct,
		"Accept":                "text/event-stream",
		"Originator":            "codex_exec",
		"User-Agent":            "codex_exec/0.160.0 (Arch Linux Rolling Release; x86_64)",
		"Session-Id":            "01a24ef7-ef4e-7902-bea2-b7f540f4fc0f",
		"Thread-Id":             "01a24ef7-ef4e-7902-bea2-b7f540f4fc0f",
		"X-Client-Request-Id":   "01a24ef7-ef4e-7902-bea2-b7f540f4fc0f",
		"X-Codex-Turn-State":    "turn-state-earlier",
		"X-Codex-Turn-Metadata": `{"turn_id":"t1"}`,
		"X-Codex-Beta-Features": "remote_compaction_v2",
		"X-Codex-Window-Id":     "w:0",
		// none of these may go on
		"X-Api-Key":       token,
		"Cookie":          "session=person-own-cookie",
		"X-Forwarded-For": "203.0.113.9",
		"X-Extra":         "from the client",
		"Connection":      "keep-alive, X-Hop",
		"X-Hop":           "hop",
	}
}

func TestCodexPassThroughRelaysAChatGPTSignIn(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := newEnv(t, nil)
	host := newChatGPTHost(t, e)
	token := e.token("codex", true, map[string]string{"*": mapNative})
	resp := e.post("/s/"+token+pathResponses+"?client=codex", codexHeader(token), codexBody)
	got := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || got != codexAnswer() {
		t.Fatalf("the answer was not relayed as sent: %d\n%s", resp.StatusCode, got)
	}
	if resp.Header.Get("X-Codex-Turn-State") != "turn-state-fixture" || resp.Header.Get("X-Codex-Primary-Used-Percent") != "12.5" ||
		resp.Header.Get("X-Request-Id") != "req_chatgpt" || resp.Header.Get("Set-Cookie") != "" {
		t.Fatalf("answer headers %v", resp.Header)
	}
	sent := host.seen()
	if len(sent) != 1 {
		t.Fatalf("the backend got %d requests", len(sent))
	}
	s := sent[0]
	if s.Path != "/backend-api/codex/responses" || host.queries[0] != "client=codex" || string(s.Body) != codexBody {
		t.Fatalf("the backend got %s?%s\n%s", s.Path, host.queries[0], s.Body)
	}
	want := []string{"Accept", "Authorization", "Chatgpt-Account-Id", "Content-Type", "Originator", "Session-Id", "Thread-Id", "User-Agent",
		"X-Client-Request-Id", "X-Codex-Beta-Features", "X-Codex-Turn-Metadata", "X-Codex-Turn-State", "X-Codex-Window-Id"}
	var names []string
	for name := range s.Header {
		// the transport's own
		if name != "Accept-Encoding" && name != "Content-Length" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Fatalf("the backend got headers %v, want %v", names, want)
	}
	header := codexHeader(token)
	for _, name := range want {
		if v, ok := lookup(header, name); name != "Content-Type" && (!ok || s.Header.Get(name) != v) {
			t.Fatalf("%s reached the backend as %q", name, s.Header.Get(name))
		}
	}
	rows := e.rows(1)
	client := e.g.Clients()[slices.IndexFunc(e.g.Clients(), func(c wire.Client) bool { return c.Harness == "codex" })]
	if len(rows) != 1 || !rows[0].Passthrough || !rows[0].Stream || rows[0].Provider != passChatGPT || rows[0].Protocol != "responses" ||
		rows[0].Client != client.ID || rows[0].Harness != "codex" || rows[0].Input != 11 || rows[0].Output != 7 || rows[0].CacheRead != 4 ||
		rows[0].Status != http.StatusOK || rows[0].TTFBMs > rows[0].DurationMs {
		t.Fatalf("rows %+v", rows)
	}
	e.g.Stop()
	e.mu.Lock()
	notified, _ := json.Marshal(e.notified)
	e.mu.Unlock()
	config, err := os.ReadFile(e.config)
	if err != nil {
		t.Fatal(err)
	}
	ledgerBytes, err := os.ReadFile(e.ledger)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"config": config, "ledger": ledgerBytes, "notices": notified, "log": logs.Bytes()} {
		for _, secret := range []string{chatgptAccess, chatgptAcct, token} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("the %s keeps a credential", name)
			}
		}
	}
}

// lookup finds a header in a fixture map by its canonical name.
func lookup(m map[string]string, name string) (string, bool) {
	for k, v := range m {
		if http.CanonicalHeaderKey(k) == http.CanonicalHeaderKey(name) {
			return v, true
		}
	}
	return "", false
}

func TestCodexPassThroughSendsAnAPIKeyToOpenAI(t *testing.T) {
	e := newEnv(t, nil)
	host := newChatGPTHost(t, e)
	token := e.token("codex", true, map[string]string{"*": mapNative})
	resp := e.post("/s/"+token+pathResponses, map[string]string{"Authorization": "Bearer " + codexAPIKey, "OpenAI-Organization": "org-fixture"}, codexBody)
	if got := readBody(t, resp); resp.StatusCode != http.StatusOK || got != codexAnswer() {
		t.Fatalf("%d %s", resp.StatusCode, got)
	}
	sent := host.seen()
	if len(sent) != 1 || sent[0].Path != "/v1/responses" || sent[0].Header.Get("Authorization") != "Bearer "+codexAPIKey ||
		sent[0].Header.Get("Openai-Organization") != "org-fixture" || sent[0].Header.Get("Chatgpt-Account-Id") != "" {
		t.Fatalf("the API host got %+v", sent)
	}
	if rows := e.rows(1); len(rows) != 1 || rows[0].Provider != passOpenAI || !rows[0].Passthrough {
		t.Fatalf("rows %+v", rows)
	}
}

// TestCodexPassThroughStreams: each event reaches Codex as the backend
// sends it, not once the answer is whole.
func TestCodexPassThroughStreams(t *testing.T) {
	e := newEnv(t, nil)
	host := newChatGPTHost(t, e)
	pause := make(chan struct{})
	host.mu.Lock()
	host.pause = pause
	host.mu.Unlock()
	token := e.token("codex", true, map[string]string{"*": mapNative})
	resp := e.post("/s/"+token+pathResponses, codexHeader(token), codexBody)
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	first := make(chan string, 1)
	go func() {
		var b strings.Builder
		for {
			line, err := reader.ReadString('\n')
			b.WriteString(line)
			if err != nil || line == "\n" {
				first <- b.String()
				return
			}
		}
	}()
	select {
	case event := <-first:
		if !strings.HasPrefix(event, "event: response.created\n") {
			t.Fatalf("first event %q", event)
		}
	case <-time.After(5 * time.Second):
		close(pause)
		t.Fatal("the first event was held back until the answer ended")
	}
	close(pause)
	rest, err := io.ReadAll(reader)
	if err != nil || !strings.HasSuffix(string(rest), "\n\n") || !strings.Contains(string(rest), "response.completed") {
		t.Fatalf("the rest of the stream: %v %q", err, rest)
	}
	if rows := e.rows(1); len(rows) != 1 || rows[0].Output != 7 || rows[0].TTFBMs > rows[0].DurationMs {
		t.Fatalf("rows %+v", rows)
	}
}

// TestCodexPassThroughRelaysRefusals: the backend's own refusals reach
// Codex as it sent them, so it refreshes its sign-in on a 401 and shows its
// usage limit on a 429; a mapped fallback takes over a 429.
func TestCodexPassThroughRelaysRefusals(t *testing.T) {
	e := newEnv(t, nil)
	host := newChatGPTHost(t, e)
	host.mu.Lock()
	host.status = []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusTooManyRequests}
	host.mu.Unlock()
	token := e.token("codex", true, map[string]string{"*": mapNative})
	resp := e.post("/s/"+token+pathResponses, codexHeader(token), codexBody)
	if body := readBody(t, resp); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, `"code":"token_expired"`) {
		t.Fatalf("the 401 was not relayed: %d %s", resp.StatusCode, body)
	}
	resp = e.post("/s/"+token+pathResponses, codexHeader(token), codexBody)
	if body := readBody(t, resp); resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "usage_limit_reached") {
		t.Fatalf("the 429 was not relayed: %d %s", resp.StatusCode, body)
	}
	fallback := e.token("codex", true, map[string]string{"*": mapNative, "fallback": "up-resp/r1"})
	resp = e.post("/s/"+fallback+pathResponses, codexHeader(fallback), codexBody)
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-resp/r1" {
		t.Fatalf("the fallback did not answer: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	for _, s := range e.up.seen() {
		if strings.Contains(s.Header.Get("Authorization"), chatgptAccess) || s.Header.Get("Chatgpt-Account-Id") != "" {
			t.Fatalf("Codex's sign-in reached another provider: %v", s.Header)
		}
	}
	rows := e.rows(3)
	if len(rows) != 3 || rows[2].Status != http.StatusUnauthorized || rows[1].Status != http.StatusTooManyRequests || rows[0].Provider != "up-resp" {
		t.Fatalf("rows %+v", rows)
	}

	host.srv.Close()
	resp = e.post("/s/"+fallback+pathResponses, codexHeader(fallback), codexBody)
	body := readBody(t, resp)
	if message, ok := errorMessage("responses", body); resp.StatusCode != 502 || !ok ||
		!strings.HasPrefix(message, "The harness's own host could not be reached: ") || strings.Contains(message, "127.0.0.1") {
		t.Fatalf("an unreachable backend: %d %s", resp.StatusCode, body)
	}
}

// TestCodexPassThroughNeedsTheSwitch: without pass-through for the client,
// or with the sign-in anywhere but Authorization, nothing goes to OpenAI.
func TestCodexPassThroughNeedsTheSwitch(t *testing.T) {
	e := newEnv(t, nil)
	host := newChatGPTHost(t, e)
	off := e.token("codex", false, map[string]string{"*": mapNative})
	resp := e.post("/s/"+off+pathResponses, codexHeader(off), codexBody)
	body := readBody(t, resp)
	if message, ok := errorMessage("responses", body); resp.StatusCode != http.StatusBadRequest || !ok ||
		message != "Pass-through is off for this client, so codex's own sign-in is not used, and no provider in Oni answers this model. Turn pass-through on for this client in Oni, or map this model to a route." {
		t.Fatalf("with pass-through off: %d %s", resp.StatusCode, body)
	}
	keyed := e.token("other", true, map[string]string{"*": mapNative})
	resp = e.post(pathResponses, map[string]string{"Authorization": "Bearer " + keyed, "X-Api-Key": codexAPIKey}, codexBody)
	body = readBody(t, resp)
	if message, ok := errorMessage("responses", body); resp.StatusCode != http.StatusBadRequest || !ok ||
		message != "An OpenAI Responses request passes through only with the harness's own sign-in in its Authorization header. Sign the harness in again, or turn pass-through off for this client." {
		t.Fatalf("a sign-in in X-Api-Key: %d %s", resp.StatusCode, body)
	}
	if len(host.seen()) != 0 {
		t.Fatalf("a refused request reached OpenAI: %+v", host.seen())
	}
}

func TestCodexHeadersKeepOnlyTheAllowedOnes(t *testing.T) {
	token := newToken()
	in := http.Header{}
	in.Set("Authorization", "Bearer "+token)
	in.Set("ChatGPT-Account-ID", chatgptAcct)
	in.Set("X-OpenAI-Fedramp", "true")
	in.Set("session_id", "legacy")
	in.Set("Cookie", "a=b")
	in.Set("Proxy-Authorization", "Basic eA==")
	in.Set("Content-Encoding", "zstd")
	in.Set("Forwarded", "for=203.0.113.9")
	out := codexHeaders(in)
	if out.Get("Authorization") != "" {
		t.Fatal("an Oni token in Authorization went on")
	}
	if out.Get("Chatgpt-Account-Id") != chatgptAcct || out.Get("X-Openai-Fedramp") != "true" || out.Get("Session_id") != "legacy" {
		t.Fatalf("the sign-in's own headers were dropped: %v", out)
	}
	for _, name := range []string{"Cookie", "Proxy-Authorization", "Content-Encoding", "Forwarded"} {
		if _, ok := out[name]; ok {
			t.Fatalf("%s went on", name)
		}
	}
	if !chatgptSignIn(in) || chatgptSignIn(http.Header{"Authorization": {"Bearer " + codexAPIKey}}) {
		t.Fatal("ChatGPT sign-ins are not told apart from API keys")
	}
}
