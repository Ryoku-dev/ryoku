package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/wire"
)

// upstream is a scripted Chat Completions provider that answers every
// request with one fixed sentence and records the credential it was sent.
type upstream struct {
	*httptest.Server
	answer string
	model  string
	mu     sync.Mutex
	chats  []string // Authorization of each chat request
	lists  []string // Authorization of each model listing
}

func newUpstream(t *testing.T, answer, model string) *upstream {
	u := &upstream{answer: answer, model: model}
	u.Server = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	auth := r.Header.Get("Authorization")
	switch r.URL.Path {
	case "/v1/models":
		u.mu.Lock()
		u.lists = append(u.lists, auth)
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"object":"list","data":[{"id":%q,"object":"model","owned_by":"e2e","context_length":200000}]}`, u.model)
	case "/v1/chat/completions":
		u.mu.Lock()
		u.chats = append(u.chats, auth)
		u.mu.Unlock()
		var req struct {
			Stream bool `json:"stream"`
		}
		_ = json.Unmarshal(body, &req)
		content, _ := json.Marshal(u.answer)
		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"id":"c1","object":"chat.completion","created":1,"model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`, u.model, content)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%s},\"finish_reason\":null}]}\n\n", u.model, content)
		fmt.Fprintf(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":3,\"total_tokens\":8}}\n\ndata: [DONE]\n\n", u.model)
	default:
		http.NotFound(w, r)
	}
}

func (u *upstream) seen() (chats, lists []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.chats...), append([]string(nil), u.lists...)
}

// fileHash is a file's SHA-256, or "absent".
func fileHash(t *testing.T, path string) string {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "absent"
	}
	must(t, err)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// harnessRun is one real harness run for one prompt.
type harnessRun struct {
	id     string
	argv   []string
	answer string
}

// TestGate wires the real claude, codex, pi and omp to the Gate through
// ryoni harness connect, runs one prompt through each against scripted
// providers, one keyless and one whose key Kura holds, and proves the
// wiring comes off byte for byte when the Gate is switched off and when
// onid retire runs.
func TestGate(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	port := sh.holdGate(0)
	// The Gate starts off: the harnesses are connected first, so what
	// connecting writes (skill and hook) is told apart from the Gate wiring.
	sh.gateOff()
	h.writeSettings(map[string]any{"oni": map[string]any{"on": true, "gate": map[string]any{"on": false, "port": port}}})

	// No local server may be probed: both are pointed at a closed port, and
	// off until chosen. Only the providers this test adds can be asked.
	closed := "http://127.0.0.1:1/v1"
	gateCfg, err := json.Marshal(map[string]any{"port": port, "savers": "off", "stickyMinutes": 30,
		"localServers": []map[string]string{{"id": catalog.LlamaCpp, "address": closed}, {"id": catalog.LlamaCpp + "-9931", "address": closed}}})
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(h.dir, ".config", "ryoku", "oni"), 0o700))
	must(t, os.WriteFile(filepath.Join(h.dir, ".config", "ryoku", "oni", "gate.json"), gateCfg, 0o600))

	linkHarnesses(t, h)

	// What the person had in the harness configs before Oni came.
	configs := map[string]string{
		"claude": filepath.Join(h.dir, ".claude", "settings.json"),
		"codex":  filepath.Join(h.dir, ".codex", "oni.config.toml"),
		"pi":     filepath.Join(h.dir, ".pi", "agent", "models.json"),
		"omp":    filepath.Join(h.dir, ".omp", "agent", "models.yml"),
	}
	original := map[string]string{
		"claude": "{\n  \"theme\": \"dark\",\n  \"env\": {\"MY_FLAG\": \"1\"}\n}\n",
		"pi":     "{\n  \"providers\": {\n    \"mine\": {\"baseUrl\": \"http://127.0.0.1:1/v1\", \"api\": \"openai-completions\", \"apiKey\": \"none\", \"models\": [{\"id\": \"x\"}]}\n  }\n}\n",
		"omp":    "providers:\n  mine:\n    baseUrl: \"http://127.0.0.1:1/v1\"\n    api: openai-completions\n    auth: none\n    models:\n      - id: \"x\"\n",
	}
	for id, text := range original {
		must(t, os.MkdirAll(filepath.Dir(configs[id]), 0o700))
		must(t, os.WriteFile(configs[id], []byte(text), 0o600))
	}
	must(t, os.MkdirAll(filepath.Join(h.dir, ".codex"), 0o700))
	before := map[string]string{}
	for id, path := range configs {
		before[id] = fileHash(t, path)
	}
	// connected is each config once the harness is connected with the Gate
	// off; Gate wiring must come off back to exactly these bytes.
	connected := map[string]string{}
	restored := func() bool {
		for id, path := range configs {
			if fileHash(t, path) != connected[id] {
				return false
			}
		}
		return true
	}

	script := newUpstream(t, "ONI-E2E-SCRIPT-ANSWER", "m1")
	keyed := newUpstream(t, "ONI-E2E-KEYED-ANSWER", "m2")
	keyedPort := keyed.Listener.Addr().(*net.TCPAddr).Port
	upstreamKey := secretValue("upk-")

	sh.startBroker()
	sh.start()

	// The provider key lives in Kura, bound to the keyed provider's host.
	kura := h.dial(t, wire.SideKuraAdmin)
	var recovery wire.RecoveryResult
	mustCall(t, kura, wire.OpKuraInit, wire.PassphraseArgs{Passphrase: kuraPassphrase}, &recovery)
	_ = call(t, kura, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: kuraPassphrase}, nil)
	mustCall(t, kura, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: wire.ItemInput{Kind: "key", Name: "UPSTREAM_KEY", Value: &upstreamKey,
		Bindings: []wire.Binding{{Kind: "host", Host: fmt.Sprintf("127.0.0.1:%d", keyedPort), Mode: "allow",
			Attach: wire.Attach{Type: "bearer"}, AllowHTTP: true, AllowPrivate: true}}}}, nil)
	kura.Close()

	admin := h.dial(t, wire.SideAdmin)
	var scriptP, keyedP wire.Provider
	// A provider on this computer is refused unless it is saved as private.
	err = call(t, admin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{
		Name: "Script", BaseURL: script.URL + "/v1", Protocol: "chat", Auth: catalog.AuthNone, Tier: catalog.TierFree}}, nil)
	if want := "The address of Script is on this computer or a private network; save it with allowPrivate set to reach it there."; wire.CodeOf(err) == "" || err.Error() != want {
		t.Errorf("a loopback provider saved without allowPrivate: %v", err)
	}
	mustCall(t, admin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{
		Name: "Script", BaseURL: script.URL + "/v1", Protocol: "chat", Auth: catalog.AuthNone, Tier: catalog.TierFree, AllowPrivate: true}}, &scriptP)
	mustCall(t, admin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{
		Name: "Keyed", BaseURL: keyed.URL + "/v1", Protocol: "chat", Auth: catalog.AuthBearer, Key: "UPSTREAM_KEY", AllowPrivate: true}}, &keyedP)
	t.Logf("providers: %+v\n%+v", scriptP, keyedP)
	// the Gate offers what the person added and the listed local servers,
	// nothing else, and the servers stay off
	var listed wire.GateProvidersResult
	mustCall(t, admin, wire.OpGateProviders, wire.Empty{}, &listed)
	if len(listed.Providers) != 4 {
		t.Errorf("the Gate offers %d providers: %+v", len(listed.Providers), listed.Providers)
	}
	for _, p := range listed.Providers {
		switch p.ID {
		case scriptP.ID, keyedP.ID:
			if p.Kind != wire.ProviderCustom || !p.Enabled {
				t.Errorf("an added provider is %+v", p)
			}
		case catalog.LlamaCpp, catalog.LlamaCpp + "-9931":
			if p.Kind != wire.ProviderLocal || p.Enabled || p.BaseURL != closed {
				t.Errorf("a local server is %+v", p)
			}
		default:
			t.Errorf("the Gate offers a provider nobody added: %+v", p)
		}
	}
	var models wire.GateModelsResult
	mustCall(t, admin, wire.OpGateModels, wire.GateModelsArgs{Refresh: true, Limit: 50}, &models)
	t.Logf("models: %+v", models)
	scriptModel, keyedModel := scriptP.ID+"/m1", keyedP.ID+"/m2"
	mustCall(t, admin, wire.OpGateRoutePut, wire.GateRoutePutArgs{Route: wire.Route{ID: "auto", Name: "Auto", Targets: []string{scriptModel}}}, nil)
	mustCall(t, admin, wire.OpGateRoutePut, wire.GateRoutePutArgs{Route: wire.Route{ID: "keyed", Name: "Keyed", Targets: []string{keyedModel}}}, nil)

	for _, id := range []string{"claude", "codex", "pi", "omp"} {
		if r := h.ryoni(runOpts{}, "harness", "connect", id); r.code != 0 {
			t.Fatalf("harness connect %s: %s", id, r)
		}
	}
	for id, path := range configs {
		connected[id] = fileHash(t, path)
	}

	gateOn := func(t *testing.T) {
		t.Helper()
		if r := h.ryoni(runOpts{}, "gate", "on"); r.code != 0 {
			t.Fatalf("ryoni gate on: %s", r)
		}
		// As the shell does on the settings change: hold the port and hand
		// it to the running onid, or start one with it.
		sh.holdGate(port)
		if err := sh.gateOn(); err != nil {
			t.Logf("handing the listeners to the running onid: %v; starting one with them", err)
			if _, ended := sh.waitExit(70 * time.Second); !ended {
				t.Fatal("onid neither took the listeners nor ended")
			}
			sh.start()
		}
		waitFor(t, 15*time.Second, "the Gate wiring in every connected harness", func() bool {
			for id, path := range configs {
				if fileHash(t, path) == connected[id] {
					return false
				}
			}
			return true
		})
	}
	gateOn(t)
	admin = h.dial(t, wire.SideAdmin)
	var clients wire.GateClientsResult
	mustCall(t, admin, wire.OpGateClients, wire.Empty{}, &clients)
	for _, c := range clients.Clients {
		c.Mapping = map[string]string{"*": "route:auto"}
		if c.Harness == "claude" {
			c.Mapping = map[string]string{"*": "route:keyed"}
		}
		c.Passthrough = false
		mustCall(t, admin, wire.OpGateClientPut, wire.GateClientPutArgs{Client: c}, nil)
	}
	for id, path := range configs {
		data, _ := os.ReadFile(path)
		t.Logf("%s wiring in %s:\n%s", id, path, data)
	}

	prompt := "Reply with one short sentence."
	runs := []harnessRun{
		{"claude", []string{"claude", "-p", prompt, "--model", "claude-sonnet-4-5", "--output-format", "text"}, keyed.answer},
		{"codex", []string{"codex", "exec", "--profile", "oni", "--skip-git-repo-check", prompt}, script.answer},
		{"pi", []string{"pi", "-p", "--provider", "oni", "--model", "oni/keyed", prompt}, keyed.answer},
		{"omp", []string{"omp", "-p", "--model", "oni/oni/auto", prompt}, script.answer},
	}
	harnessEnv := append([]string{"ANTHROPIC_API_KEY=e2e-not-a-key"}, offline...)
	for _, run := range runs {
		t.Run(run.id, func(t *testing.T) {
			r := h.run(runOpts{env: harnessEnv}, append([]string{filepath.Join(h.bin, run.argv[0])}, run.argv[1:]...)...)
			if r.code != 0 || !strings.Contains(r.stdout+r.stderr, run.answer) {
				t.Fatalf("%s did not print %s: %s", run.id, run.answer, r)
			}
		})
	}

	t.Run("the keyed provider got its key from Kura and no Gate file holds it", func(t *testing.T) {
		chats, lists := keyed.seen()
		if len(chats) == 0 {
			t.Fatal("the keyed provider answered no request")
		}
		for _, auth := range append(chats, lists...) {
			if auth != "Bearer "+upstreamKey {
				t.Errorf("the keyed provider got Authorization %q", auth)
			}
		}
		chats, _ = script.seen()
		for _, auth := range chats {
			if auth != "" {
				t.Errorf("the keyless provider got Authorization %q", auth)
			}
		}
	})

	t.Run("usage and the ledger show the four harnesses", func(t *testing.T) {
		var rows wire.GateRequestsResult
		mustCall(t, admin, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 100}, &rows)
		byHarness := map[string]int{}
		for _, row := range rows.Rows {
			t.Logf("row: %s %s asked %s, answered %s/%s, status %d, %s", row.Harness, row.Protocol, row.Requested, row.Provider, row.Model, row.Status, row.Reason)
			if row.Status == 200 {
				byHarness[row.Harness]++
			}
		}
		for _, id := range []string{"claude", "codex", "pi", "omp"} {
			if byHarness[id] == 0 {
				t.Errorf("the ledger has no answered request of %s", id)
			}
		}
		r := h.ryoni(runOpts{}, "gate", "usage")
		var usage wire.GateUsageResult
		if r.code != 0 || json.Unmarshal([]byte(r.stdout), &usage) != nil || usage.Totals.Requests < int64(len(rows.Rows)) {
			t.Errorf("ryoni gate usage: %s", r)
		}
	})

	t.Run("a wrong token gets 401 in each protocol's shape", func(t *testing.T) {
		base := fmt.Sprintf("http://127.0.0.1:%d", port)
		wrong := "oni-" + strings.Repeat("a", 32)
		cases := []struct {
			path, body string
			shape      func(map[string]any) bool
		}{
			{"/v1/chat/completions", `{"model":"oni/auto","messages":[{"role":"user","content":"hi"}]}`, openAIError},
			{"/v1/responses", `{"model":"oni/auto","input":"hi"}`, openAIError},
			{"/v1/messages", `{"model":"oni/auto","max_tokens":10,"messages":[{"role":"user","content":"hi"}]}`, anthropicError},
		}
		for _, c := range cases {
			req, _ := http.NewRequest(http.MethodPost, base+c.path, strings.NewReader(c.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+wrong)
			resp, err := http.DefaultClient.Do(req)
			must(t, err)
			data, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var v map[string]any
			if resp.StatusCode != 401 || json.Unmarshal(data, &v) != nil || !c.shape(v) {
				t.Errorf("%s with a wrong token: %d %s", c.path, resp.StatusCode, data)
			}
		}
	})

	t.Run("turning the Gate off restores every config byte for byte", func(t *testing.T) {
		r := h.ryoni(runOpts{}, "gate", "off")
		if r.code != 0 {
			t.Fatalf("ryoni gate off: %s", r)
		}
		if strings.Contains(r.stdout, `"on":true`) {
			t.Errorf("step failed: ryoni gate off answered with the Gate still on: %s", r.stdout)
		}
		deadline := time.Now().Add(10 * time.Second)
		for !restored() && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		if !restored() {
			for id, path := range configs {
				if fileHash(t, path) != connected[id] {
					t.Errorf("step failed: 10 s after the Gate turned off onid had not undone %s's wiring in %s", id, path)
				}
			}
		}
		sh.gateOff()
		if out, err := sh.retire(); err != nil {
			t.Errorf("onid retire after the Gate turned off: %v\n%s", err, out)
		}
		for id, path := range configs {
			if fileHash(t, path) != connected[id] {
				data, _ := os.ReadFile(path)
				t.Errorf("%s's config %s is not what it was before the wiring after the Gate turned off and onid retire ran:\n%s", id, path, data)
			}
		}
	})

	t.Run("onid retire restores the configs after a wiring", func(t *testing.T) {
		gateOn(t)
		sh.closeLifeline()
		if _, ended := sh.waitExit(10 * time.Second); !ended {
			t.Fatal("onid did not end with its lifeline")
		}
		if restored() {
			t.Log("ending onid removed the wiring by itself")
		}
		out, err := sh.retire()
		if err != nil {
			t.Fatalf("onid retire: %v\n%s", err, out)
		}
		for id, path := range configs {
			if got := fileHash(t, path); got != connected[id] {
				data, _ := os.ReadFile(path)
				t.Errorf("onid retire left %s changed:\n%s", path, data)
			}
		}
	})

	t.Run("disconnecting puts back what the person had", func(t *testing.T) {
		sh.gateOff()
		for _, id := range []string{"claude", "codex", "pi", "omp"} {
			if r := h.ryoni(runOpts{}, "harness", "disconnect", id); r.code != 0 {
				t.Errorf("harness disconnect %s: %s", id, r)
			}
		}
		for id, path := range configs {
			if got := fileHash(t, path); got != before[id] {
				data, _ := os.ReadFile(path)
				t.Errorf("after disconnect %s's %s is not what the person had:\n%s", id, path, data)
			}
			for _, side := range []string{".oni-backup", ".oni-receipt"} {
				if _, err := os.Stat(path + side); err == nil {
					t.Errorf("%s%s is still there after disconnect", path, side)
				}
			}
		}
	})

	h.sweep(t, upstreamKey, recovery.Recovery)
}

func openAIError(v map[string]any) bool {
	e, ok := v["error"].(map[string]any)
	return ok && e["message"] != nil
}

func anthropicError(v map[string]any) bool {
	e, ok := v["error"].(map[string]any)
	return ok && v["type"] == "error" && e["type"] == "authentication_error"
}
