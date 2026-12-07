package gate

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// harnessCredential is a harness's own sign-in, which only the native
// host may ever see.
const harnessCredential = "sk-ant-oat01-harness-own-credential" // rashin-reviewer:allow model-api-key

// nativeHost is a scripted api.anthropic.com.
type nativeHost struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []seen
	queries  []string
	status   []int
	delay    time.Duration
	big      int
}

func newNativeHost(t *testing.T, e *env) *nativeHost {
	h := &nativeHost{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.requests = append(h.requests, seen{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		h.queries = append(h.queries, r.URL.RawQuery)
		status := http.StatusOK
		if len(h.status) > 0 {
			status, h.status = h.status[0], h.status[1:]
		}
		delay, big := h.delay, h.big
		h.mu.Unlock()
		time.Sleep(delay)
		w.Header().Set("Request-Id", "req_native")
		if status != http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			io.WriteString(w, `{"type":"error","error":{"type":"rate_limit_error","message":"Number of requests has exceeded your rate limit."}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if big > 0 {
			io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_big\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"a1\",\"content\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n")
			streamBig(w, big, func(piece string) string {
				return "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"" + piece + "\"}}\n\n"
			}, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
			return
		}
		io.WriteString(w, anthropicSSE(false))
	}))
	t.Cleanup(h.srv.Close)
	e.g.mu.Lock()
	e.g.pass.anthropic = h.srv.URL
	e.g.pass.private = true
	e.g.mu.Unlock()
	return h
}

func (h *nativeHost) seen() []seen {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]seen(nil), h.requests...)
}

func TestPassThroughRelaysUnchangedAndKeepsNoCredential(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	e := newEnv(t, nil)
	host := newNativeHost(t, e)
	token := e.token("claude", true, map[string]string{"*": mapNative})
	body := requestBody("anthropic", "claude-opus-4-5", true, false)
	req, err := http.NewRequest(http.MethodPost, e.url+"/s/"+token+pathMessages+"?beta=true", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+harnessCredential)
	req.Header.Set("X-Api-Key", token)
	req.Header.Set("Anthropic-Version", "2023-06-01")
	req.Header.Set("Anthropic-Beta", "oauth-2025-04-20")
	req.Header.Set("Connection", "keep-alive, X-Hop")
	req.Header.Set("X-Hop", "hop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || got != anthropicSSE(false) || resp.Header.Get("Request-Id") != "req_native" {
		t.Fatalf("the answer was not relayed as sent: %d %v\n%s", resp.StatusCode, resp.Header, got)
	}
	sent := host.seen()
	if len(sent) != 1 {
		t.Fatalf("the native host got %d requests", len(sent))
	}
	s := sent[0]
	if s.Path != pathMessages || host.queries[0] != "beta=true" || string(s.Body) != body {
		t.Fatalf("the native host got %s?%s %s", s.Path, host.queries[0], s.Body)
	}
	if s.Header.Get("Authorization") != "Bearer "+harnessCredential || s.Header.Get("Anthropic-Beta") != "oauth-2025-04-20" {
		t.Fatalf("the harness's headers were changed: %v", s.Header)
	}
	if s.Header.Get("X-Hop") != "" || strings.Contains(strings.Join(s.Header.Values("Connection"), ","), "X-Hop") {
		t.Fatalf("hop-by-hop headers were relayed: %v", s.Header)
	}
	for _, values := range s.Header {
		for _, v := range values {
			if strings.Contains(v, token) {
				t.Fatalf("the Oni token reached the native host: %v", s.Header)
			}
		}
	}
	rows := e.rows(1)
	if len(rows) != 1 || !rows[0].Passthrough || !rows[0].Stream || rows[0].Provider != "anthropic" || rows[0].Input != 11 || rows[0].Output != 7 ||
		rows[0].Status != http.StatusOK || rows[0].Saved != 0 || rows[0].TTFBMs > rows[0].DurationMs {
		t.Fatalf("rows %+v", rows)
	}
	usage, err := e.g.Usage(groupArgs("provider"))
	if err != nil {
		t.Fatal(err)
	}
	if usage.Totals.Requests != 1 || usage.Totals.Input != 11 || usage.Totals.Output != 7 {
		t.Fatalf("counters %+v", usage.Totals)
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
		if bytes.Contains(data, []byte(harnessCredential)) || bytes.Contains(data, []byte(token)) {
			t.Fatalf("the %s keeps a credential", name)
		}
	}
}

func TestPassThroughFallsBackWhenTheHostIsBusy(t *testing.T) {
	e := newEnv(t, nil)
	host := newNativeHost(t, e)
	host.status = []int{http.StatusTooManyRequests, http.StatusTooManyRequests}
	header := map[string]string{"Authorization": "Bearer " + harnessCredential, "Anthropic-Version": "2023-06-01"}

	plain := e.token("plain", true, map[string]string{"*": mapNative})
	resp := e.post("/s/"+plain+pathMessages, header, requestBody("anthropic", "claude-opus-4-5", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "exceeded your rate limit") {
		t.Fatalf("without a fallback the refusal was not relayed: %d %s", resp.StatusCode, body)
	}

	token := e.token("claude", true, map[string]string{"*": mapNative, "fallback": "up-chat/m1"})
	resp = e.post("/s/"+token+pathMessages, header, requestBody("anthropic", "claude-opus-4-5", false, false))
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-chat/m1" || readAnswer(t, "anthropic", false, body).text != upstreamText {
		t.Fatalf("the fallback did not answer: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	if len(host.seen()) != 2 {
		t.Fatalf("the native host was asked %d times", len(host.seen()))
	}
	for _, s := range e.up.seen() {
		if strings.Contains(s.Header.Get("Authorization"), harnessCredential) || s.Header.Get("X-Api-Key") != "" {
			t.Fatalf("the harness's credential reached another provider: %v", s.Header)
		}
	}
	rows := e.rows(2)
	if len(rows) != 2 || rows[0].Provider != "up-chat" || !strings.Contains(rows[0].Reason, "fallback") || rows[1].Status != http.StatusTooManyRequests {
		t.Fatalf("rows %+v", rows)
	}
}

func TestPassThroughNeedsTheHarnessCredential(t *testing.T) {
	e := newEnv(t, nil)
	host := newNativeHost(t, e)
	token := e.token("claude", true, map[string]string{"*": mapNative})
	resp := e.post(pathMessages, map[string]string{"X-Api-Key": token, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", "claude-opus-4-5", false, false))
	body := readBody(t, resp)
	if message, ok := errorMessage("anthropic", body); resp.StatusCode != http.StatusBadRequest || len(host.seen()) != 0 || !ok ||
		message != "The request carries no sign-in of claude's own, so it cannot pass through to its host. Sign claude in, or map this model to a route in Oni." {
		t.Fatalf("a request without the harness's credential was not refused clearly: %d %s", resp.StatusCode, body)
	}
	chat := e.token("pi", true, map[string]string{"*": mapNative})
	resp = e.post("/s/"+chat+pathChat, map[string]string{"Authorization": "Bearer pi-own-key"}, requestBody("chat", "gpt-5.5", false, false))
	body = readBody(t, resp)
	if message, ok := errorMessage("chat", body); resp.StatusCode != http.StatusBadRequest || !ok || !strings.Contains(message, "Only Anthropic Messages and OpenAI Responses") {
		t.Fatalf("a Chat Completions pass-through was not refused clearly: %d %s", resp.StatusCode, body)
	}
	if len(host.seen()) != 0 {
		t.Fatal("a refused request reached the native host")
	}
}

// TestPassThroughSavesToolResults: with the savers on, the native host gets
// the saved tool results and the row says how much was saved and when the
// answer started.
func TestPassThroughSavesToolResults(t *testing.T) {
	e := newEnv(t, func(c *config) { c.Savers = wire.SaversSafe })
	host := newNativeHost(t, e)
	host.mu.Lock()
	host.delay = 30 * time.Millisecond
	host.mu.Unlock()
	token := e.token("claude", true, map[string]string{"*": mapNative})
	body := `{"model":"claude-opus-4-5","max_tokens":64,"messages":[{"role":"user","content":"run it"},` +
		`{"role":"assistant","content":[{"type":"tool_use","id":"toolu_a","name":"sh","input":{"cmd":"ls"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_a","content":"\u001b[31mred\u001b[0m"}]}]}`
	resp := e.post("/s/"+token+pathMessages, map[string]string{"Authorization": "Bearer " + harnessCredential, "Anthropic-Version": "2023-06-01"}, body)
	if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, got)
	}
	sent := host.seen()
	if len(sent) != 1 || strings.Contains(string(sent[0].Body), `\u001b`) || !strings.Contains(string(sent[0].Body), `"red"`) {
		t.Fatalf("the native host got %s", sent[0].Body)
	}
	rows := e.rows(1)
	if len(rows) != 1 || !rows[0].Passthrough || rows[0].Stream || rows[0].TTFBMs < 30 || rows[0].TTFBMs > rows[0].DurationMs {
		t.Fatalf("rows %+v", rows)
	}
	usage, err := e.g.Usage(groupArgs("provider"))
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Saved <= 0 || int64(rows[0].Saved) != usage.Totals.Saved {
		t.Fatalf("saved row %d counters %d", rows[0].Saved, usage.Totals.Saved)
	}
}
