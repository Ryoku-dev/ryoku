package gate

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/wire"
)

func TestKeyedProviderGoesThroughKura(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, requestBody("chat", "up-keyed/k1", false, false))
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	var sent []seen
	for _, s := range e.up.seen() {
		if s.Path == "/chat/completions" {
			sent = append(sent, s)
		}
	}
	if len(sent) != 1 || sent[0].Header.Get("Authorization") != "Bearer "+secretOf("UP_KEYED_API_KEY") {
		t.Fatalf("Kura did not attach the provider's key: %+v", sent)
	}
	e.kura.mu.Lock()
	used := slices.Clone(e.kura.used)
	e.kura.mu.Unlock()
	if !slices.Contains(used, "UP_KEYED_API_KEY") {
		t.Fatalf("Kura was asked for %v", used)
	}
}

func TestLockedKuraSpeaksEachProtocol(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	e.kura.setLocked(true)
	for _, kind := range []string{"chat", "anthropic", "responses"} {
		resp := e.post(protocolPath[kind], map[string]string{"Authorization": "Bearer " + token}, requestBody(kind, "up-keyed/k1", true, false))
		body := readBody(t, resp)
		message, ok := errorMessage(kind, body)
		if resp.StatusCode != http.StatusServiceUnavailable || !ok || message != "Kura is locked. Unlock it in Oni." {
			t.Fatalf("%s: %d %s", kind, resp.StatusCode, body)
		}
	}
	if st := e.g.Status(); !st.KuraLocked {
		t.Fatal("the status does not say Kura is locked")
	}
}

func TestSaversChangeOnlyToolResults(t *testing.T) {
	e := newEnv(t, func(c *config) { c.Savers = wire.SaversStrong })
	e.up.mu.Lock()
	e.up.delay = 30 * time.Millisecond
	e.up.mu.Unlock()
	token := e.token("generic", false, nil)
	noisy := "\x1b[32mok\x1b[0m   \nloading 10%\rloading 100%\n"
	var b strings.Builder
	for i := range 800 {
		b.WriteString(strings.Repeat(string(rune('a'+i%26)), 1+i%7) + " built " + string(rune('A'+i%23)) + " module output line\n")
	}
	long := b.String()
	user := "Keep \x1b[1mthis\x1b[0m exactly.\rAs it is."
	body, _ := json.Marshal(map[string]any{
		"model": "up-chat/m1", "stream": true,
		"messages": []map[string]any{
			{"role": "system", "content": "System \x1b[2mtext\x1b[0m stays."},
			{"role": "user", "content": user},
			{"role": "assistant", "content": "Calling.\x1b[0m", "tool_calls": []map[string]any{
				{"id": "call_a", "type": "function", "function": map[string]any{"name": "sh", "arguments": `{"cmd":"make \u001b[0m"}`}},
				{"id": "call_b", "type": "function", "function": map[string]any{"name": "sh", "arguments": `{"cmd":"cat log"}`}},
			}},
			{"role": "tool", "tool_call_id": "call_a", "content": noisy},
			{"role": "tool", "tool_call_id": "call_b", "content": long},
		},
	})
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, string(body))
	if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, got)
	}
	var sent struct {
		Messages []struct {
			Role      string          `json:"role"`
			Content   string          `json:"content"`
			ToolCalls json.RawMessage `json:"tool_calls"`
		} `json:"messages"`
	}
	for _, s := range e.up.seen() {
		if s.Path == "/chat/completions" {
			if err := json.Unmarshal(s.Body, &sent); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(sent.Messages) != 5 {
		t.Fatalf("the upstream got %+v", sent.Messages)
	}
	if sent.Messages[0].Content != "System \x1b[2mtext\x1b[0m stays." || sent.Messages[1].Content != user || sent.Messages[2].Content != "Calling.\x1b[0m" {
		t.Fatalf("text that is not a tool result changed: %+v", sent.Messages[:3])
	}
	if !strings.Contains(string(sent.Messages[2].ToolCalls), `make \\u001b[0m`) {
		t.Fatalf("tool-call arguments changed: %s", sent.Messages[2].ToolCalls)
	}
	if sent.Messages[3].Content != "ok\nloading 100%\n" {
		t.Fatalf("the noisy tool result was sent as %q", sent.Messages[3].Content)
	}
	id := regexp.MustCompile("ryoni saved ([0-9a-f]{16})").FindStringSubmatch(sent.Messages[4].Content)
	if id == nil || len(sent.Messages[4].Content) >= len(long) {
		t.Fatalf("the long tool result was not cut with a recall id: %d bytes", len(sent.Messages[4].Content))
	}
	ops := registrar{}
	Register(ops, e.g, Deps{})
	got, _, err := ops.callAs(t, wire.Requester{Session: "s1", Harness: "generic"}, wire.OpSavedGet, wire.IDArgs{ID: id[1]})
	if err != nil || got.(wire.Text).Text != long {
		t.Fatalf("saved.get did not return the original: %v", err)
	}
	rows := e.rows(1)
	usage, err := e.g.Usage(groupArgs("client"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || usage.Totals.Saved < int64(len(long)-16<<10)/4 || int64(rows[0].Saved) != usage.Totals.Saved ||
		!rows[0].Stream || rows[0].Passthrough || rows[0].TTFBMs < 30 || rows[0].TTFBMs > rows[0].DurationMs {
		t.Fatalf("the savings were not counted: rows %+v totals %+v", rows, usage.Totals)
	}
}

// TestSaversReachATranslatedRequest: when the request is translated, the
// provider still gets the saved tool results.
func TestSaversReachATranslatedRequest(t *testing.T) {
	e := newEnv(t, func(c *config) { c.Savers = wire.SaversSafe })
	token := e.token("claude", false, nil)
	body := `{"model":"up-chat/m1","max_tokens":64,"messages":[{"role":"user","content":"run it"},` +
		`{"role":"assistant","content":[{"type":"tool_use","id":"toolu_a","name":"sh","input":{"cmd":"ls"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_a","content":"\u001b[31mred\u001b[0m"}]}]}`
	resp := e.post(pathMessages, map[string]string{"X-Api-Key": token, "Anthropic-Version": "2023-06-01"}, body)
	if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, got)
	}
	for _, s := range e.up.seen() {
		if s.Path == "/chat/completions" && (strings.Contains(string(s.Body), `\u001b`) || !strings.Contains(string(s.Body), `"red"`)) {
			t.Fatalf("the translated request kept the unsaved result: %s", s.Body)
		}
	}
}

func TestLedgerBooksSuccessFailureAndFailover(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	if _, err := e.g.PutRoute(wire.Route{ID: "pair", Targets: []string{"up-anth/a1", "up-chat/m1"}}); err != nil {
		t.Fatal(err)
	}
	header := map[string]string{"Authorization": "Bearer " + token}

	resp := e.post(pathChat, header, requestBody("chat", "up-resp/r1", true, false))
	readBody(t, resp)
	rows := e.rows(1)
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	if r := rows[0]; r.Status != http.StatusOK || r.Protocol != "chat" || r.Requested != "up-resp/r1" || r.Provider != "up-resp" || r.Model != "r1" ||
		r.Attempts != 1 || r.Input != 11 || r.Output != 7 || r.Harness != "generic" || r.Error != "" || !r.Stream || r.Passthrough {
		t.Fatalf("success row %+v", r)
	}

	e.up.refuseNext(http.StatusInternalServerError)
	resp = e.post(pathChat, header, requestBody("chat", "oni/pair", false, false))
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-chat/m1" || resp.Header.Get("X-Oni-Attempts") != "2" {
		t.Fatalf("the failover answered %d %v %s", resp.StatusCode, resp.Header, body)
	}
	rows = e.rows(2)
	if r := rows[0]; len(rows) != 2 || r.Attempts != 2 || r.Provider != "up-chat" || !strings.Contains(r.Reason, "failed over from up-anth/a1") {
		t.Fatalf("failover row %+v", rows[0])
	}

	e.up.refuseNext(http.StatusInternalServerError)
	resp = e.post(pathChat, header, requestBody("chat", "up-chat/m1", false, false))
	body = readBody(t, resp)
	if message, ok := errorMessage("chat", body); resp.StatusCode < 500 || !ok || !strings.Contains(message, "did not answer") {
		t.Fatalf("a failed exact model answered %d %s", resp.StatusCode, body)
	}
	rows = e.rows(3)
	if r := rows[0]; len(rows) != 3 || r.Status < 500 || r.Error == "" || r.Provider != "up-chat" || r.Attempts != 1 {
		t.Fatalf("failure row %+v", rows[0])
	}

	usage, err := e.g.Usage(groupArgs("client"))
	if err != nil {
		t.Fatal(err)
	}
	// four attempts: one answer, a failover of two, and one failure
	if tot := usage.Totals; tot.Requests != 4 || tot.Failures != 2 || tot.Input != 22 || tot.Output != 14 {
		t.Fatalf("counters %+v", tot)
	}
	e.mu.Lock()
	var usageRows int
	for _, n := range e.notified {
		if _, ok := n.(wire.RequestRow); ok {
			usageRows++
		}
	}
	e.mu.Unlock()
	if usageRows != 3 {
		t.Fatalf("subscribers were told of %d requests", usageRows)
	}
}

func TestModelListingInTheCallersShape(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("generic", false, nil)
	if err := e.g.SetFavourite("up-resp/r1", true); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []proto.Kind{proto.Chat, proto.Anthropic} {
		req, _ := http.NewRequest(http.MethodGet, e.url+pathModels, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if kind == proto.Anthropic {
			req.Header.Set("Anthropic-Version", "2023-06-01")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var list struct {
			Object string `json:"object"`
			Data   []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(readBody(t, resp)), &list); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, m := range list.Data {
			ids = append(ids, m.ID)
		}
		want := []string{"oni/auto", "oni/fast", "oni/smart", "oni/local", "up-resp/r1"}
		if len(ids) < len(want) || !slices.Equal(ids[:len(want)], want) || !slices.Contains(ids, "up-chat/m1") {
			t.Fatalf("%s listing %v", kind, ids)
		}
		if (kind == proto.Chat) != (list.Object == "list") {
			t.Fatalf("%s listing is not in its shape: %q", kind, list.Object)
		}
	}
}

func TestCountTokensAnswersLocally(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("claude", false, nil)
	resp := e.post(pathCount, map[string]string{"X-Api-Key": token, "Anthropic-Version": "2023-06-01"}, `{"model":"claude-opus-4-5","messages":[{"role":"user","content":"How many tokens is this?"}]}`)
	var got struct {
		InputTokens int `json:"input_tokens"`
	}
	if err := json.Unmarshal([]byte(readBody(t, resp)), &got); err != nil || resp.StatusCode != http.StatusOK || got.InputTokens <= 0 {
		t.Fatalf("count answered %d %+v %v", resp.StatusCode, got, err)
	}
	for _, s := range e.up.seen() {
		if s.Path != "/models" {
			t.Fatalf("counting reached a provider: %s", s.Path)
		}
	}
}

// TestTranslationSaysWhatItLeftOut: a request that loses something when
// translated says so in its row; one sent in its own protocol does not.
func TestTranslationSaysWhatItLeftOut(t *testing.T) {
	e := newEnv(t, nil)
	token := e.token("codex", false, nil)
	body := func(model string) string {
		return `{"model":"` + model + `","input":"Look it up.","tools":[{"type":"web_search"}]}`
	}
	for i, model := range []string{"up-chat/m1", "up-resp/r1"} {
		resp := e.post(pathResponses, map[string]string{"Authorization": "Bearer " + token}, body(model))
		if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", model, resp.StatusCode, got)
		}
		row := e.rows(i + 1)[0]
		if left := strings.Contains(row.Reason, "left out the web search tool"); left != (model == "up-chat/m1") {
			t.Fatalf("%s row reason %q", model, row.Reason)
		}
	}
}
