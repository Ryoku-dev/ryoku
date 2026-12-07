package gate

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TestCodexModelListPassesThrough: Codex's model list request goes to its
// own host for a client with pass-through on and a ChatGPT sign-in, with
// only the allowed headers and the Oni token left behind, and comes back as
// it is without the host's cookies; without pass-through, or with an API
// key, the Gate answers with its own list and the host is never asked.
func TestCodexModelListPassesThrough(t *testing.T) {
	const access = "chatgpt-access-token-fixture" // rashin-reviewer:allow secret-fixture
	const catalogue = `{"models":[{"slug":"gpt-5.5-codex","display_name":"GPT-5.5 Codex"}]}`
	var mu sync.Mutex
	var asked []*http.Request
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Clone(r.Context()))
		mu.Unlock()
		if r.URL.Path != "/backend-api/codex/models" || r.URL.Query().Get("client_version") != "0.160.0" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Etag", `"v1"`)
		w.Header().Set("Set-Cookie", "session=host-cookie")
		_, _ = io.WriteString(w, catalogue)
	}))
	t.Cleanup(host.Close)
	e := newEnv(t, nil)
	e.g.mu.Lock()
	e.g.pass.chatgpt, e.g.pass.private = host.URL+"/backend-api/codex", true
	e.g.mu.Unlock()
	passing := e.token("codex", true, nil)
	plain := e.token("pi", false, nil)

	get := func(token string, header map[string]string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodGet, e.url+"/s/"+token+"/v1/models?client_version=0.160.0", nil)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp, readBody(t, resp)
	}
	signIn := map[string]string{"Authorization": "Bearer " + access, "ChatGPT-Account-ID": "acct-1", "Originator": "codex_cli_rs", "Cookie": "mine=1", "X-Forwarded-For": "10.0.0.1"}
	resp, body := get(passing, signIn)
	if resp.StatusCode != http.StatusOK || body != catalogue || resp.Header.Get("Etag") != `"v1"` || resp.Header.Get("Set-Cookie") != "" {
		t.Fatalf("the model list: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	mu.Lock()
	sent := asked[0]
	mu.Unlock()
	if sent.Header.Get("Authorization") != "Bearer "+access || sent.Header.Get("Chatgpt-Account-Id") != "acct-1" || sent.Header.Get("Originator") != "codex_cli_rs" ||
		sent.Header.Get("Cookie") != "" || sent.Header.Get("X-Forwarded-For") != "" || strings.Contains(sent.URL.String(), passing) {
		t.Fatalf("the host was sent %s %v", sent.URL, sent.Header)
	}

	own := func(token string, header map[string]string) {
		t.Helper()
		resp, body := get(token, header)
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list.Data) == 0 || list.Data[0].ID != "oni/auto" {
			t.Fatalf("the Gate's own list: %d %s", resp.StatusCode, body)
		}
	}
	own(plain, signIn)
	own(passing, map[string]string{"Authorization": "Bearer sk-proj-api-key-fixture"}) // rashin-reviewer:allow secret-fixture
	own(passing, nil)
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 {
		t.Fatalf("the host was asked %d times", len(asked))
	}
}
