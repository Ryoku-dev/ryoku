package gate

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// strongAnswer is a System One verdict that the request is hard work.
const strongAnswer = `{"model":"decider","answers":{"difficulty":{"type":"score","score":3.6,"confidence":0.6,"probabilities":{"0":0,"1":0,"2":0.05,"3":0.3,"4":0.65}},"kind":{"type":"choice","choice":"reasoning","confidence":0.9}}}`

// TestMain makes this test binary a stand-in llama-server when it is run
// with the local decider's command line: it answers /health and every
// /v1/systemone question with strongAnswer.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args, "--alias") && slices.Contains(os.Args, local.DeciderAlias) {
		port := os.Args[slices.Index(os.Args, "--port")+1]
		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"status":"ok"}`) })
		mux.HandleFunc("/v1/systemone", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, strongAnswer) })
		_ = http.ListenAndServe("127.0.0.1:"+port, mux)
		return
	}
	os.Exit(m.Run())
}

// deciderHost is a System One endpoint on loopback that answers answer and
// keeps the Authorization and state of each request.
type deciderHost struct {
	*httptest.Server
	mu     sync.Mutex
	auth   []string
	states []string
}

func newDeciderHost(t *testing.T, answer string) *deciderHost {
	h := &deciderHost{}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			State string `json:"state"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		h.mu.Lock()
		h.auth = append(h.auth, r.Header.Get("Authorization"))
		h.states = append(h.states, body.State)
		h.mu.Unlock()
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(h.Close)
	return h
}

// classedEnv is an env whose chat providers serve one light and one strong
// model.
func classedEnv(t *testing.T) *env {
	return newEnv(t, func(c *config) {
		for i := range c.Custom {
			switch c.Custom[i].ID {
			case "up-chat":
				c.Custom[i].Settings = map[string]catalog.ModelSetting{"m1": {Class: catalog.ClassLight}}
			case "up-keyed":
				c.Custom[i].Settings = map[string]catalog.ModelSetting{"k1": {Class: catalog.ClassStrong}}
			}
		}
	})
}

// A decider whose host is off this computer is never asked until the person
// confirms that host; the confirmation lapses when the host changes; one on
// this computer needs none; a decider switched off or with no kind is not
// asked. Settings Oni cannot follow are refused.
func TestRemoteDeciderNeedsConsent(t *testing.T) {
	e := newEnv(t, nil)
	jev := wire.GateDeciderSettings{Kind: wire.DeciderSystemOne, URL: "https://api.typesafe.ai", Model: "jev-latest", Key: "TYPESAFE_API_KEY"}
	got, err := e.g.SetDecider(jev)
	if err != nil {
		t.Fatal(err)
	}
	if got.Active || !got.Remote || got.Host != "api.typesafe.ai" || !strings.Contains(got.Why, "up to 4,000 characters, may go to api.typesafe.ai") || got.Settings.RemoteConsent {
		t.Fatalf("an unconfirmed remote decider: %+v", got)
	}
	if e.g.router.Decided() {
		t.Fatal("the router was handed an unconfirmed decider")
	}
	jev.RemoteConsent = true
	if got, _ = e.g.SetDecider(jev); !got.Active || !got.Settings.RemoteConsent || got.Settings.Mode != "ambiguous" || got.Settings.Floor != 0.55 || !e.g.router.Decided() {
		t.Fatalf("a confirmed remote decider: %+v", got)
	}
	jev.URL, jev.RemoteConsent = "https://api.decisionmodels.io", false
	if got, _ = e.g.SetDecider(jev); got.Active || got.Settings.RemoteConsent || e.g.router.Decided() {
		t.Fatalf("the confirmation followed the decider to another host: %+v", got)
	}
	near := newDeciderHost(t, strongAnswer)
	if got, _ = e.g.SetDecider(wire.GateDeciderSettings{Kind: wire.DeciderSystemOne, URL: near.URL}); !got.Active || got.Remote {
		t.Fatalf("a decider on this computer: %+v", got)
	}
	if got, _ = e.g.SetDecider(wire.GateDeciderSettings{Kind: wire.DeciderSystemOne, URL: near.URL, Mode: "off"}); got.Active || e.g.router.Decided() {
		t.Fatalf("a decider switched off: %+v", got)
	}
	if got, _ = e.g.SetDecider(wire.GateDeciderSettings{}); got.Active || got.Why == "" {
		t.Fatalf("no decider: %+v", got)
	}
	for _, bad := range []wire.GateDeciderSettings{
		{Kind: "magic"},
		{Kind: wire.DeciderSystemOne},
		{Kind: wire.DeciderSystemOne, URL: "http://api.typesafe.ai"},
		{Kind: wire.DeciderOpenAI, URL: "https://x.example.com/v1"},
		{Kind: wire.DeciderSystemOne, URL: near.URL, Mode: "sometimes"},
		{Kind: wire.DeciderSystemOne, URL: near.URL, Floor: 2},
		{Kind: wire.DeciderSystemOne, URL: near.URL, Key: "lower"},
		{Kind: wire.DeciderLocal, ModelFile: "julia.gguf"},
		{Kind: wire.DeciderLocal, ModelFile: filepath.Join(t.TempDir(), "missing.gguf")},
	} {
		if _, err := e.g.SetDecider(bad); wire.CodeOf(err) != wire.CodeInvalid {
			t.Errorf("%+v was taken: %v", bad, err)
		}
	}
}

// Routing asks a decider on this computer for an unsure turn, with the
// decider's own key through Kura, sends it the last message alone, books
// its verdict in the row's reason, and the rules answer when it is gone;
// gate.decider.test shows both answers.
func TestRoutingFollowsTheDecider(t *testing.T) {
	e := classedEnv(t)
	host := newDeciderHost(t, strongAnswer)
	e.kura.mu.Lock()
	e.kura.states["DECIDER_KEY"] = "stored"
	e.kura.mu.Unlock()
	if _, err := e.g.SetDecider(wire.GateDeciderSettings{Kind: wire.DeciderSystemOne, URL: host.URL, Key: "DECIDER_KEY", Model: "jev-latest"}); err != nil {
		t.Fatal(err)
	}
	token := e.token("generic", false, nil)
	body := `{"model":"oni/auto","stream":false,"messages":[{"role":"system","content":"the harness's long system prompt"},{"role":"user","content":"hi there"}]}`
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, body)
	if text := readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-keyed/k1" {
		t.Fatalf("the decider's class was not followed: %d %s %s", resp.StatusCode, resp.Header.Get("X-Oni-Model"), text)
	}
	host.mu.Lock()
	if len(host.auth) != 1 || host.auth[0] != "Bearer "+secretOf("DECIDER_KEY") || host.states[0] != "hi there" {
		t.Fatalf("the decider was sent %q with %q", host.states, host.auth)
	}
	host.mu.Unlock()
	if row := e.rows(1)[0]; !strings.HasPrefix(row.Reason, "strong: ") || !strings.Contains(row.Reason, "decider:jev-latest at ") {
		t.Fatalf("row reason %q", row.Reason)
	}

	test, err := e.g.TestDecider(context.Background(), "Compare raft and paxos")
	if err != nil || test.Rules.Tier != "strong" || test.Decider == nil || test.Decider.Tier != "strong" || test.Used.By != test.Decider.By {
		t.Fatalf("decider test %+v, %v", test, err)
	}

	host.Close()
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, strings.Replace(body, "hi there", "hello again", 1))
	if readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-chat/m1" {
		t.Fatalf("with the decider gone the rules did not answer: %d %s", resp.StatusCode, resp.Header.Get("X-Oni-Model"))
	}
	if test, _ := e.g.TestDecider(context.Background(), "hi"); test.Decider != nil || !strings.Contains(test.Error, "gave no answer") || test.Used.By != "rules" {
		t.Fatalf("a decider that is gone: %+v", test)
	}
}

// The local decider runs only while the Gate is on, the decider is local
// and not off, and has a model file; it stops when any of these goes, and
// when the Gate closes; a model over 600 MB is refused when it is chosen.
// Routing reaches it on loopback with no key and no confirmation.
func TestLocalDeciderLifecycle(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(t.TempDir(), "julia.gguf")
	if err := os.WriteFile(model, []byte("GGUF"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := classedEnv(t)
	waitRunning := func(want bool) local.DeciderStatus {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			st := e.g.runtime.Status()
			if st.Running == want && !st.Starting {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("the local decider is %+v, want running %v", st, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	settings := wire.GateDeciderSettings{Kind: wire.DeciderLocal, Server: self, ModelFile: model}
	got, err := e.g.SetDecider(settings)
	if err != nil {
		t.Fatal(err)
	}
	if got.Active || !strings.Contains(got.Why, "Gate is on") || e.g.runtime.Status().Running || e.g.runtime.Status().Starting {
		t.Fatalf("the local decider runs while the Gate is off: %+v", got)
	}
	if _, err := e.g.StartLocalDecider(context.Background()); wire.CodeOf(err) != wire.CodeUnavailable {
		t.Fatalf("a start while the Gate is off: %v", err)
	}
	e.g.SetSwitch(true, 0)
	st := waitRunning(true)
	if got := e.g.Decider(); !got.Active || got.Remote || !got.Runtime.Running || got.Runtime.PID != st.PID {
		t.Fatalf("the local decider with the Gate on: %+v", got)
	}

	token := e.token("generic", false, nil)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, `{"model":"oni/auto","stream":false,"messages":[{"role":"user","content":"hi there"}]}`)
	if readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Oni-Model") != "up-keyed/k1" {
		t.Fatalf("the local decider's class was not followed: %d %s", resp.StatusCode, resp.Header.Get("X-Oni-Model"))
	}
	if row := e.rows(1)[0]; !strings.Contains(row.Reason, "decider:local julia") {
		t.Fatalf("row reason %q", row.Reason)
	}

	e.g.SetSwitch(false, 0)
	waitRunning(false)
	if err := syscall.Kill(st.PID, 0); err == nil {
		t.Fatal("the server outlived the Gate's switch")
	}
	e.g.SetSwitch(true, 0)
	waitRunning(true)
	settings.Mode = "off"
	if _, err := e.g.SetDecider(settings); err != nil {
		t.Fatal(err)
	}
	waitRunning(false)
	settings.Mode = ""
	if _, err := e.g.SetDecider(settings); err != nil {
		t.Fatal(err)
	}
	waitRunning(true)
	stopped := e.g.StopLocalDecider()
	if stopped.Runtime.Running {
		t.Fatalf("stop: %+v", stopped)
	}
	if got, err := e.g.StartLocalDecider(context.Background()); err != nil || !got.Runtime.Running {
		t.Fatalf("start: %+v %v", got, err)
	}
	pid := e.g.runtime.Status().PID
	if _, err := e.g.SetDecider(wire.GateDeciderSettings{}); err != nil {
		t.Fatal(err)
	}
	waitRunning(false)

	big := filepath.Join(t.TempDir(), "chat.gguf")
	f, _ := os.Create(big)
	_ = f.Truncate(local.DeciderMaxBytes + 1)
	f.Close()
	if _, err := e.g.SetDecider(wire.GateDeciderSettings{Kind: wire.DeciderLocal, Server: self, ModelFile: big}); wire.CodeOf(err) != wire.CodeInvalid || !strings.Contains(err.Error(), "up to 600 MB") {
		t.Fatalf("a model over 600 MB: %v", err)
	}
	if _, err := e.g.SetDecider(settings); err != nil {
		t.Fatal(err)
	}
	pid = waitRunning(true).PID
	if err := e.g.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		t.Fatal("the local decider outlived the Gate")
	}
}

// A preset download goes only through the explicit op, and once its pinned
// hash is checked becomes the local decider's model file; an unknown preset
// is refused.
func TestDeciderDownloadSetsTheModelFile(t *testing.T) {
	e := newEnv(t, nil)
	var asked atomic.Int32
	e.g.download = func(_ context.Context, p local.DeciderPreset, dir string, progress func(done, total int64)) (string, error) {
		asked.Add(1)
		progress(p.Size, p.Size)
		path := filepath.Join(dir, p.File)
		return path, os.WriteFile(path, []byte("GGUF"), 0o600)
	}
	if err := os.MkdirAll(e.g.decidersDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := e.g.Decider(); len(got.Presets) != 2 || got.Presets[0].ID != "julia-1-q8" || got.Presets[0].Path != "" || asked.Load() != 0 {
		t.Fatalf("presets before a download: %+v", got.Presets)
	}
	ops := registrar{}
	Register(ops, e.g, Deps{})
	got, events, err := ops.callEvents(t, wire.OpGateLocalDeciderDownload, wire.GateLocalDownloadArgs{Preset: "julia-1-q8"})
	if err != nil {
		t.Fatal(err)
	}
	decider := got.(wire.GateDecider)
	if decider.Settings.ModelFile != filepath.Join(e.g.decidersDir(), "Julia-1-Q8_0.gguf") || len(events) != 1 || !strings.Contains(events[0], `"done":168166400`) {
		t.Fatalf("after the download: %+v, events %v", decider.Settings, events)
	}
	if _, err := e.g.DownloadDecider(context.Background(), "chat-model", nil); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("an unknown preset: %v", err)
	}
}

// The person's settings name a model an endpoint does not list, and give
// another a class and tool support; a tools test opens a model whose
// tools nobody knew to automatic routing for a day; clearing a setting
// takes it out of gate.json.
func TestModelSettingsAndToolsTest(t *testing.T) {
	e := newEnv(t, func(c *config) {
		for i := range c.Custom {
			if c.Custom[i].ID == "up-chat" {
				c.Custom[i].Models = nil
			}
		}
	})
	got, err := e.g.SetModel(context.Background(), wire.GateModelSetArgs{ID: "up-chat/qwen3-32b", Tools: "no"})
	if err != nil || got.ID != "up-chat/qwen3-32b" || got.Class != "strong" || got.ClassBy != "size" || got.Tools || got.ToolsBy != "setting" {
		t.Fatalf("a model only a setting names: %+v %v", got, err)
	}
	if got, _ = e.g.SetModel(context.Background(), wire.GateModelSetArgs{ID: "up-chat/qwen3-32b", Class: "light"}); got.Class != "light" || got.ClassBy != "setting" || got.ToolsKnown {
		t.Fatalf("a class setting, the tools setting cleared: %+v", got)
	}
	token := e.token("generic", false, nil)
	tools := requestBody("chat", "oni/auto", false, true)
	resp := e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, tools)
	if readBody(t, resp); resp.Header.Get("X-Oni-Model") == "up-chat/qwen3-32b" {
		t.Fatal("a model whose tools nobody knows took a request with tools")
	}
	result, err := e.g.TestTools(context.Background(), "up-chat/qwen3-32b")
	if err != nil || !result.Tested || !result.Tools || result.At == 0 {
		t.Fatalf("tools test %+v, %v", result, err)
	}
	sent := e.up.seen()
	var last struct {
		Tools      []json.RawMessage `json:"tools"`
		ToolChoice json.RawMessage   `json:"tool_choice"`
	}
	_ = json.Unmarshal(sent[len(sent)-1].Body, &last)
	if len(last.Tools) != 1 || !strings.Contains(string(last.ToolChoice), "oni_ping") {
		t.Fatalf("the tools test sent %s", sent[len(sent)-1].Body)
	}
	models, _ := e.g.Models(context.Background(), wire.GateModelsArgs{IDs: []string{"up-chat/qwen3-32b"}})
	if m := models.Models[0]; !m.Tools || m.ToolsBy != "test" || m.ToolsTested == 0 {
		t.Fatalf("after the test: %+v", m)
	}
	resp = e.post(pathChat, map[string]string{"Authorization": "Bearer " + token}, strings.Replace(tools, "oni/auto", "up-chat/qwen3-32b", 1))
	if readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("the tested model refused: %d", resp.StatusCode)
	}
	if got, _ = e.g.SetModel(context.Background(), wire.GateModelSetArgs{ID: "up-chat/qwen3-32b", Tools: "no"}); got.Tools || got.ToolsBy != "setting" || got.ClassBy == "setting" {
		t.Fatalf("a tools setting over a test, with the class cleared: %+v", got)
	}
	if _, err := e.g.SetModel(context.Background(), wire.GateModelSetArgs{ID: "up-chat/qwen3-32b"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mustRead(t, e.config)), "qwen3-32b") {
		t.Fatal("a cleared setting stayed in gate.json")
	}
	for _, bad := range []wire.GateModelSetArgs{{ID: "nobody/m", Class: "light"}, {ID: "up-chat/m", Class: "huge"}, {ID: "no-slash"}} {
		if _, err := e.g.SetModel(context.Background(), bad); err == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	if _, err := e.g.TestTools(context.Background(), "nobody/m"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a tools test of no model: %v", err)
	}
}

// Local servers are listed, moved and unlisted; each starts off; removing
// the last keeps the list empty across a reopen instead of bringing back
// the defaults; an older gate.json's local address and built-in provider
// settings are brought up to date.
func TestLocalServersAndAnOlderConfig(t *testing.T) {
	e := newEnv(t, nil)
	p, err := e.g.PutLocalServer(context.Background(), wire.GateLocalServer{Address: "http://127.0.0.1:1/x/v1"})
	if err != nil || p.ID != "llamacpp-1" || p.Kind != wire.ProviderLocal || p.Enabled || p.Name != "llama.cpp at 127.0.0.1:1" {
		t.Fatalf("a listed server: %+v %v", p, err)
	}
	if p, err = e.g.PutLocalServer(context.Background(), wire.GateLocalServer{Address: "http://127.0.0.1:1/y/v1"}); err != nil || p.ID != "llamacpp-1-2" {
		t.Fatalf("a second server on the port: %+v %v", p, err)
	}
	if p, err = e.g.PutLocalServer(context.Background(), wire.GateLocalServer{ID: "llamacpp-1-2", Address: "http://127.0.0.1:2/v1"}); err != nil || p.BaseURL != "http://127.0.0.1:2/v1" {
		t.Fatalf("a moved server: %+v %v", p, err)
	}
	if _, err := e.g.PutLocalServer(context.Background(), wire.GateLocalServer{Address: "ftp://127.0.0.1:2"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an ftp address: %v", err)
	}
	if _, err := e.g.PutLocalServer(context.Background(), wire.GateLocalServer{ID: "llamacpp-7", Address: "http://127.0.0.1:2/v1"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("moving a server nobody listed: %v", err)
	}
	for _, id := range []string{"llamacpp", "llamacpp-9931", "llamacpp-1", "llamacpp-1-2"} {
		if err := e.g.RemoveLocalServer(id); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.g.Close(); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(e.config)
	if err != nil || cfg.LocalServers == nil || len(cfg.LocalServers) != 0 {
		t.Fatalf("an emptied list came back as %+v, %v", cfg.LocalServers, err)
	}

	old := filepath.Join(t.TempDir(), "gate.json")
	enabled := true
	if err := settings.WriteFile(old, map[string]any{
		"port": 4102, "savers": "off", "stickyMinutes": 30,
		"local":     map[string]string{"llamacpp": "http://127.0.0.1:8181/v1", "ollama-local": "http://127.0.0.1:11434/v1"},
		"providers": map[string]providerSetting{"groq": {Enabled: &enabled, Key: "GROQ_API_KEY"}, "llamacpp": {Enabled: &enabled}},
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err = loadConfig(old)
	if err != nil || len(cfg.LocalServers) != 2 || cfg.LocalServers[0].Address != "http://127.0.0.1:8181/v1" || cfg.LocalServers[1].Address != "http://127.0.0.1:9931/v1" {
		t.Fatalf("an older config: %+v, %v", cfg.LocalServers, err)
	}
	if _, kept := cfg.Providers["groq"]; kept || cfg.Providers["llamacpp"].Enabled == nil {
		t.Fatalf("an older config's settings: %+v", cfg.Providers)
	}
}
