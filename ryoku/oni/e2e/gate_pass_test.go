package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// passHostsVariable is the stand-in address the onipasshosts_e2e build of
// onid reads (internal/gate/passthrough_testhosts.go). The onid every
// other test runs, like every released one, is built without the tag and
// has no such variable: the pass-through hosts are fixed constants there.
const passHostsVariable = "ONI_E2E_PASS_HOSTS"

var (
	passOnidOnce sync.Once
	passOnid     string
	passOnidErr  error
)

// buildPassOnid builds onid with the onipasshosts_e2e tag, once a run.
func buildPassOnid(t *testing.T) string {
	t.Helper()
	passOnidOnce.Do(func() {
		module, err := filepath.Abs("..")
		if err != nil {
			passOnidErr = err
			return
		}
		out := filepath.Join(scratch, "pass-bin", "onid")
		cmd := exec.Command("go", "build", "-tags", "onipasshosts_e2e", "-o", out, "./cmd/onid")
		cmd.Dir = module
		if text, err := cmd.CombinedOutput(); err != nil {
			passOnidErr = fmt.Errorf("go build -tags onipasshosts_e2e: %v\n%s", err, text)
			return
		}
		passOnid = out
	})
	if passOnidErr != nil {
		t.Fatal(passOnidErr)
	}
	return passOnid
}

// passBackend stands in for chatgpt.com/backend-api (and api.openai.com,
// api.anthropic.com) under one loopback address. It answers a Responses
// request with a fixed sentence and every other request (Codex's plugin,
// account and analytics calls to chatgpt_base_url) with 404.
type passBackend struct {
	*httptest.Server
	mu        sync.Mutex
	responses []passSeen
	others    []string
}

type passSeen struct {
	path   string
	header http.Header
	body   []byte
}

const passAnswer = "ONI-E2E-CHATGPT-PASS-ANSWER"

func newPassBackend(t *testing.T) *passBackend {
	b := &passBackend{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		b.mu.Lock()
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/responses") {
			b.responses = append(b.responses, passSeen{path: r.URL.Path, header: r.Header.Clone(), body: body})
		} else {
			b.others = append(b.others, r.Method+" "+r.URL.Path)
		}
		b.mu.Unlock()
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Codex-Turn-State", "e2e-turn-state")
		io.WriteString(w, passSSE())
	}))
	t.Cleanup(b.Close)
	return b
}

func (b *passBackend) seenResponses() []passSeen {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]passSeen(nil), b.responses...)
}

// passSSE is a whole Responses stream as the ChatGPT backend sends it.
func passSSE() string {
	ev := func(v map[string]any) string {
		data, _ := json.Marshal(v)
		return "event: " + v["type"].(string) + "\ndata: " + string(data) + "\n\n"
	}
	msg := func(status string, content []any) map[string]any {
		return map[string]any{"type": "message", "id": "msg_e2e", "role": "assistant", "status": status, "content": content}
	}
	text := []any{map[string]any{"type": "output_text", "text": passAnswer, "annotations": []any{}}}
	return ev(map[string]any{"type": "response.created", "sequence_number": 0, "response": map[string]any{"id": "resp_e2e", "object": "response", "status": "in_progress", "model": "gpt-5.5", "output": []any{}}}) +
		ev(map[string]any{"type": "response.output_item.added", "sequence_number": 1, "output_index": 0, "item": msg("in_progress", []any{})}) +
		ev(map[string]any{"type": "response.output_text.delta", "sequence_number": 2, "item_id": "msg_e2e", "output_index": 0, "content_index": 0, "delta": passAnswer}) +
		ev(map[string]any{"type": "response.output_item.done", "sequence_number": 3, "output_index": 0, "item": msg("completed", text)}) +
		ev(map[string]any{"type": "response.completed", "sequence_number": 4, "response": map[string]any{"id": "resp_e2e", "object": "response", "status": "completed", "model": "gpt-5.5",
			"output": []any{msg("completed", text)}, "usage": map[string]any{"input_tokens": 21, "input_tokens_details": map[string]any{"cached_tokens": 5}, "output_tokens": 6, "total_tokens": 27}}})
}

// fakeJWT is a token shaped as ChatGPT's, signed by nobody; Codex only
// reads its claims.
func fakeJWT(claims map[string]any) string {
	enc := base64.RawURLEncoding
	head, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT"})
	body, _ := json.Marshal(claims)
	return enc.EncodeToString(head) + "." + enc.EncodeToString(body) + "." + enc.EncodeToString([]byte("e2e-signature"))
}

// codexBinary is the native Codex program the npm package carries, or
// empty when it is not installed. Its node launcher needs the person's
// own Node setup, which a throwaway home does not have.
func codexBinary() string {
	for _, path := range []string{
		"/home/nero/.local/lib/node_modules/@openai/codex/node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/bin/codex",
		"/usr/lib/node_modules/@openai/codex/node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/bin/codex",
	} {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// TestGatePassThrough runs the real onid, built for tests so its
// pass-through hosts stand on loopback, and proves a Codex request made
// with a ChatGPT sign-in goes to the ChatGPT backend's path with only the
// allowed headers, comes back byte for byte, is booked to its client with
// its usage, and is refused when the client's pass-through is off. When
// the Codex program is installed it then signs a real Codex in with a
// made-up ChatGPT login and runs one prompt through the Gate.
func TestGatePassThrough(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	onid := filepath.Join(h.bin, "onid")
	must(t, os.Remove(onid))
	must(t, os.Link(buildPassOnid(t), onid))
	backend := newPassBackend(t)
	h.extraEnv = append(h.extraEnv, passHostsVariable+"="+backend.URL)

	sh := newShell(t, h)
	port := sh.holdGate(0)
	h.writeSettings(map[string]any{"oni": map[string]any{"on": true, "gate": map[string]any{"on": true, "port": port}}})
	gateCfg, err := json.Marshal(map[string]any{"port": port, "savers": "off"})
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(h.dir, ".config", "ryoku", "oni"), 0o700))
	must(t, os.WriteFile(filepath.Join(h.dir, ".config", "ryoku", "oni", "gate.json"), gateCfg, 0o600))
	sh.startBroker()
	sh.start()
	gateURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitFor(t, 20*time.Second, "the Gate answering", func() bool {
		resp, err := http.Get(gateURL + "/")
		if err != nil {
			return false
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode == 200 && string(data) == `{"oni":"gate"}`
	})

	admin := h.dial(t, wire.SideAdmin)
	native := map[string]string{"*": "native"}
	var on, off wire.GateClientCreateResult
	mustCall(t, admin, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "Codex", Harness: "codex", Passthrough: true, Mapping: native}, &on)
	mustCall(t, admin, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "Codex off", Harness: "codex-off", Passthrough: false, Mapping: native}, &off)

	access := fakeJWT(map[string]any{"https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "acct-e2e"}, "exp": time.Now().Add(30 * 24 * time.Hour).Unix()})
	account := "acct-e2e-" + secretValue("")
	post := func(token string) (*http.Response, string) {
		t.Helper()
		body := `{"model":"gpt-5.5","instructions":"You are Codex.","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"say hi"}]}],"store":false,"stream":true,"include":["reasoning.encrypted_content"]}`
		req, err := http.NewRequest(http.MethodPost, gateURL+"/s/"+token+"/v1/responses", strings.NewReader(body))
		must(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("ChatGPT-Account-ID", account)
		req.Header.Set("Originator", "codex_exec")
		req.Header.Set("Session-Id", "e2e-session")
		req.Header.Set("Cookie", "person=own-cookie")
		req.Header.Set("X-Extra", "stays at the Gate")
		resp, err := http.DefaultClient.Do(req)
		must(t, err)
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(data)
	}

	t.Run("a ChatGPT sign-in passes through byte for byte", func(t *testing.T) {
		resp, body := post(on.Token)
		if resp.StatusCode != 200 || body != passSSE() || resp.Header.Get("X-Codex-Turn-State") != "e2e-turn-state" {
			t.Fatalf("the answer was not relayed as sent: %d %v\n%s", resp.StatusCode, resp.Header, body)
		}
		got := backend.seenResponses()
		if len(got) != 1 || got[0].path != "/backend-api/codex/responses" {
			t.Fatalf("the backend got %+v", got)
		}
		hd := got[0].header
		if hd.Get("Authorization") != "Bearer "+access || hd.Get("Chatgpt-Account-Id") != account || hd.Get("Session-Id") != "e2e-session" || hd.Get("Originator") != "codex_exec" {
			t.Fatalf("the sign-in did not reach the backend as sent: %v", hd)
		}
		if hd.Get("Cookie") != "" || hd.Get("X-Extra") != "" {
			t.Fatalf("headers outside the allow-list reached the backend: %v", hd)
		}
		for _, values := range hd {
			for _, v := range values {
				if strings.Contains(v, on.Token) {
					t.Fatal("the Oni token reached the backend")
				}
			}
		}
		var rows wire.GateRequestsResult
		waitFor(t, 10*time.Second, "the ledger row", func() bool {
			mustCall(t, admin, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 10}, &rows)
			return len(rows.Rows) > 0
		})
		r := rows.Rows[0]
		if !r.Passthrough || r.Provider != "chatgpt" || r.Client != on.Client.ID || r.Harness != "codex" || r.Input != 21 || r.Output != 6 || r.CacheRead != 5 || r.Status != 200 || !r.Stream {
			t.Fatalf("the row %+v", r)
		}
	})

	t.Run("pass-through off refuses and sends nothing", func(t *testing.T) {
		before := len(backend.seenResponses())
		resp, body := post(off.Token)
		var v struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if resp.StatusCode != http.StatusBadRequest || json.Unmarshal([]byte(body), &v) != nil ||
			!strings.HasPrefix(v.Error.Message, "Pass-through is off for this client, so codex-off's own sign-in is not used") {
			t.Fatalf("with pass-through off: %d %s", resp.StatusCode, body)
		}
		if len(backend.seenResponses()) != before {
			t.Fatal("a request of a client with pass-through off reached the backend")
		}
	})

	t.Run("a real Codex signed in with ChatGPT runs through the Gate", func(t *testing.T) {
		codex := codexBinary()
		if codex == "" {
			t.Skip("the native Codex program is not installed")
		}
		before := len(backend.seenResponses())
		// Codex's own home stays outside the scenario root: its auth.json
		// holds the made-up sign-in, which the sweep below looks for
		// everywhere Oni writes.
		codexHome := t.TempDir()
		idClaims := map[string]any{"https://api.openai.com/auth": map[string]any{"chatgpt_account_id": account, "chatgpt_plan_type": "plus", "chatgpt_user_id": "user-e2e"},
			"email": "e2e@example.invalid", "exp": time.Now().Add(30 * 24 * time.Hour).Unix()}
		auth, err := json.Marshal(map[string]any{"auth_mode": "chatgpt", "OPENAI_API_KEY": nil, "last_refresh": time.Now().UTC().Format(time.RFC3339),
			"tokens": map[string]any{"id_token": fakeJWT(idClaims), "access_token": access, "refresh_token": "e2e-refresh", "account_id": account}})
		must(t, err)
		must(t, os.WriteFile(filepath.Join(codexHome, "auth.json"), auth, 0o600))
		// The lines the codex driver writes, plus chatgpt_base_url so the
		// plugin, account and analytics calls of a ChatGPT sign-in reach
		// the stand-in instead of chatgpt.com.
		profile := fmt.Sprintf("model = \"gpt-5.5\"\nmodel_provider = \"oni\"\nmodel_providers.oni = { name = \"Oni\", base_url = %q, wire_api = \"responses\", requires_openai_auth = true }\n",
			gateURL+"/s/"+on.Token+"/v1")
		must(t, os.WriteFile(filepath.Join(codexHome, "oni.config.toml"), []byte(profile), 0o600))
		must(t, os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte(fmt.Sprintf("chatgpt_base_url = %q\n", backend.URL+"/backend-api/")), 0o600))
		env := append([]string{"CODEX_HOME=" + codexHome}, offline...)
		r := h.run(runOpts{env: env}, codex, "exec", "--profile", "oni", "--skip-git-repo-check", "say hi")
		if r.code != 0 || !strings.Contains(r.stdout, passAnswer) {
			t.Fatalf("codex exec through the Gate: %s", r)
		}
		got := backend.seenResponses()
		if len(got) != before+1 {
			t.Fatalf("the backend got %d Responses requests from Codex", len(got)-before)
		}
		c := got[before]
		var req map[string]any
		must(t, json.Unmarshal(c.body, &req))
		if c.path != "/backend-api/codex/responses" || c.header.Get("Authorization") != "Bearer "+access || c.header.Get("Chatgpt-Account-Id") != account ||
			req["model"] != "gpt-5.5" || req["stream"] != true || req["store"] != false {
			t.Fatalf("Codex's request reached the backend as %s %v %s", c.path, c.header, c.body)
		}
		t.Logf("Codex sent headers %v", headerNames(c.header))
		backend.mu.Lock()
		others := append([]string(nil), backend.others...)
		backend.mu.Unlock()
		t.Logf("Codex's other calls: %v", others)
		// Codex's model list goes through the Gate to the ChatGPT backend
		// for a pass-through client with a ChatGPT sign-in.
		if !slices.Contains(others, "GET /backend-api/codex/models") {
			t.Errorf("Codex's model list request did not reach the ChatGPT backend: %v", others)
		}
	})

	// The sign-in and the off client's token must be nowhere. The on
	// client's token is in Codex's own profile and Codex prints its base
	// URL in its own log lines, so it is looked for only where Oni writes:
	// the scenario's files and onid's output.
	h.sweep(t, access, account, off.Token)
	must(t, filepath.WalkDir(h.root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if data, rerr := os.ReadFile(path); rerr == nil && strings.Contains(string(data), on.Token) {
				t.Errorf("the Oni token is in %s", path)
			}
		}
		return nil
	}))
	if strings.Contains(h.daemonLog.String(), on.Token) {
		t.Error("the Oni token is in onid's output")
	}
}

func headerNames(h http.Header) []string {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	return names
}
