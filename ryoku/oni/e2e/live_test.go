package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/wire"
)

// liveKey reads a key from the file the environment names; the value is
// never logged.
func liveKey(t *testing.T, env string) string {
	t.Helper()
	data, err := os.ReadFile(os.Getenv(env))
	must(t, err)
	key := strings.TrimSpace(string(data))
	if key == "" {
		t.Fatalf("%s names an empty file", env)
	}
	return key
}

// TestLiveGateDeciderChat runs the Gate against the real FreeAI endpoint
// with TypeSafe's hosted System One decider, then a real omp chat through
// the Gate. It needs ONI_LIVE_FREEAI_KEY_FILE and ONI_LIVE_JEV_KEY_FILE,
// paths to files that hold the two keys, and a real omp on PATH. The keys
// reach onid only through Kura; the sweep at the end proves no file or
// output of the run holds either.
func TestLiveGateDeciderChat(t *testing.T) {
	if os.Getenv("ONI_LIVE_FREEAI_KEY_FILE") == "" || os.Getenv("ONI_LIVE_JEV_KEY_FILE") == "" {
		t.Skip("set ONI_LIVE_FREEAI_KEY_FILE and ONI_LIVE_JEV_KEY_FILE to run against the real FreeAI and TypeSafe endpoints")
	}
	omp, err := exec.LookPath("omp")
	if err != nil {
		t.Skip("omp is not installed")
	}
	if omp, err = filepath.EvalSymlinks(omp); err != nil {
		t.Skip("omp cannot be resolved")
	}
	freeaiKey := liveKey(t, "ONI_LIVE_FREEAI_KEY_FILE")
	jevKey := liveKey(t, "ONI_LIVE_JEV_KEY_FILE")

	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	port := sh.holdGate(0)
	sh.gateOff()
	h.writeSettings(map[string]any{"oni": map[string]any{"on": true, "gate": map[string]any{"on": false, "port": port}}})
	// No local server may be probed.
	closed := "http://127.0.0.1:1/v1"
	gateCfg, err := json.Marshal(map[string]any{"port": port, "savers": "off", "stickyMinutes": 30,
		"localServers": []map[string]string{{"id": catalog.LlamaCpp, "address": closed}}})
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(h.dir, ".config", "ryoku", "oni"), 0o700))
	must(t, os.WriteFile(filepath.Join(h.dir, ".config", "ryoku", "oni", "gate.json"), gateCfg, 0o600))
	must(t, os.Symlink(omp, filepath.Join(h.bin, "omp")))
	modelsYML := filepath.Join(h.dir, ".omp", "agent", "models.yml")

	sh.startBroker()
	sh.start()

	// 1. Kura: the two keys, each bound to its own host.
	kura := h.dial(t, wire.SideKuraAdmin)
	var recovery wire.RecoveryResult
	mustCall(t, kura, wire.OpKuraInit, wire.PassphraseArgs{Passphrase: kuraPassphrase}, &recovery)
	_ = call(t, kura, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: kuraPassphrase}, nil)
	for _, k := range []struct{ name, value, host string }{
		{"FREEAI_KEY", freeaiKey, "api.free.ai"},
		{"JEV_KEY", jevKey, "api.typesafe.ai"},
	} {
		value := k.value
		mustCall(t, kura, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: wire.ItemInput{Kind: "key", Name: k.name, Value: &value,
			Bindings: []wire.Binding{{Kind: "host", Host: k.host, Mode: "allow", Attach: wire.Attach{Type: "bearer"}}}}}, nil)
	}
	kura.Close()

	// 2. Gate: FreeAI and the decider.
	admin := h.dial(t, wire.SideAdmin)
	var free wire.Provider
	mustCall(t, admin, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{
		Name: "FreeAI", BaseURL: "https://api.free.ai/v1", Protocol: "chat", Auth: catalog.AuthBearer, Key: "FREEAI_KEY", Tier: catalog.TierFree}}, &free)
	t.Logf("provider: id=%s tier=%s key=%s health=%s enabled=%v", free.ID, free.Tier, free.KeyState, free.Health, free.Enabled)

	var listed wire.GateModelsResult
	mustCall(t, admin, wire.OpGateModels, wire.GateModelsArgs{Provider: free.ID, Refresh: true, Limit: 50}, &listed)
	for _, m := range listed.Models {
		t.Logf("listed: %s class=%s by=%s tools=%v/%s available=%v", m.ID, m.Class, m.ClassBy, m.Tools, m.ToolsBy, m.Available)
	}
	automatic := func() string {
		var all wire.GateProvidersResult
		mustCall(t, admin, wire.OpGateProviders, wire.Empty{}, &all)
		for _, p := range all.Providers {
			if p.ID == free.ID {
				return p.Automatic
			}
		}
		t.Fatalf("the Gate lost the provider %s", free.ID)
		return ""
	}
	// FreeAI lists hundreds of chat models, most not served by this key, so
	// none routes automatically until the person selects some; a model
	// setting selects a model.
	if note := automatic(); !strings.Contains(note, "none routes automatically") {
		t.Fatalf("before any selection: %q", note)
	} else {
		t.Logf("before any selection: %s", note)
	}
	for _, m := range []struct{ id, class string }{{"qwen-coder", wire.ClassStandard}, {"qwen7b", wire.ClassLight}} {
		var got wire.Model
		mustCall(t, admin, wire.OpGateModelSet, wire.GateModelSetArgs{ID: free.ID + "/" + m.id, Class: m.class}, &got)
		t.Logf("selected: %s class=%s by=%s available=%v", got.ID, got.Class, got.ClassBy, got.Available)
	}
	if note := automatic(); note != "Only the 2 models you selected route automatically." {
		t.Fatalf("after selecting two models: %q", note)
	}
	coder := free.ID + "/qwen-coder"
	var tools wire.GateToolsTestResult
	mustCall(t, admin, wire.OpGateModelTestTools, wire.GateModelTestToolsArgs{ID: coder}, &tools)
	t.Logf("test_tools %s: tested=%v tools=%v ms=%d reason=%q error=%q", tools.ID, tools.Tested, tools.Tools, tools.Ms, tools.Reason, tools.Error)

	var decider wire.GateDecider
	mustCall(t, admin, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: wire.GateDeciderSettings{
		Kind: wire.DeciderSystemOne, Mode: "ambiguous", URL: "https://api.typesafe.ai", Model: "jev-latest", Key: "JEV_KEY", RemoteConsent: true}}, &decider)
	t.Logf("decider: active=%v host=%s remote=%v key=%s why=%q", decider.Active, decider.Host, decider.Remote, decider.KeyState, decider.Why)
	if !decider.Active {
		t.Fatalf("the decider is not active: %s", decider.Why)
	}
	for _, text := range []string{"hi there", "Prove the sum of two even numbers is even", "Write a title for this chat: fixing a flaky test"} {
		var res wire.GateDeciderTestResult
		start := time.Now()
		mustCall(t, admin, wire.OpGateDeciderTest, wire.GateDeciderTestArgs{Text: text}, &res)
		line := fmt.Sprintf("decider test %q: rules=%s/%.2f (%s: %s)", text, res.Rules.Tier, res.Rules.Conf, res.Rules.By, res.Rules.Reason)
		if res.Decider != nil {
			line += fmt.Sprintf(" decider=%s/%.2f (%s: %s)", res.Decider.Tier, res.Decider.Conf, res.Decider.By, res.Decider.Reason)
		} else {
			line += " decider=none"
		}
		t.Logf("%s used=%s by %s, error=%q, ms=%d (round trip %d ms)", line, res.Used.Tier, res.Used.By, res.Error, res.Ms, time.Since(start).Milliseconds())
	}

	// omp is registered with slim ACP arguments and connected while the Gate
	// is off, so the Gate wiring is told apart from connecting.
	mustCall(t, admin, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{
		ID: "omp", Name: "omp", Command: omp, Driver: "omp", SkillDir: ".omp/agent/skills",
		AcpArgs: []string{"acp", "--approval-mode", "always-ask", "--no-skills", "--no-rules", "--no-extensions", "--no-lsp", "--tools=read,bash"},
	}}, nil)
	if r := h.ryoni(runOpts{}, "harness", "connect", "omp"); r.code != 0 {
		t.Fatalf("harness connect omp: %s", r)
	}

	// 3. Gate on, a client, one Chat Completions request.
	if r := h.ryoni(runOpts{}, "gate", "on"); r.code != 0 {
		t.Fatalf("ryoni gate on: %s", r)
	}
	sh.holdGate(port)
	if err := sh.gateOn(); err != nil {
		t.Logf("handing the listeners to the running onid: %v; starting one with them", err)
		if _, ended := sh.waitExit(70 * time.Second); !ended {
			t.Fatal("onid neither took the listeners nor ended")
		}
		sh.start()
	}
	waitFor(t, 15*time.Second, "the Gate wiring in omp's models.yml", func() bool {
		data, _ := os.ReadFile(modelsYML)
		return strings.Contains(string(data), "oni:")
	})
	wired, _ := os.ReadFile(modelsYML)
	t.Logf("omp models.yml after wiring (the token is not shown):\n%s", redactToken(string(wired)))
	admin = h.dial(t, wire.SideAdmin)

	var created wire.GateClientCreateResult
	mustCall(t, admin, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "live-e2e", Harness: "live-e2e"}, &created)
	t.Logf("client %s mapping=%v passthrough=%v", created.Client.ID, created.Client.Mapping, created.Client.Passthrough)

	body, _ := json.Marshal(map[string]any{"model": "oni/auto", "max_tokens": 200,
		"messages": []map[string]string{{"role": "user", "content": "Reply with one short sentence about the sea."}}})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+created.Token)
	start := time.Now()
	resp, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
	must(t, err)
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("oni/auto: HTTP %d in %d ms: %s", resp.StatusCode, time.Since(start).Milliseconds(), data)
	var completion struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(data, &completion) != nil || len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		t.Fatalf("the request to oni/auto got no answer: %d %s", resp.StatusCode, data)
	}
	rows := func() []wire.RequestRow {
		var r wire.GateRequestsResult
		mustCall(t, admin, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 100}, &r)
		return r.Rows
	}
	logRow := func(row wire.RequestRow) {
		t.Logf("row: client=%s harness=%q %s asked %s -> %s/%s status=%d attempts=%d stream=%v in=%d out=%d ttfb=%dms total=%dms error=%q\n     reason: %s",
			row.Client, row.Harness, row.Protocol, row.Requested, row.Provider, row.Model, row.Status, row.Attempts, row.Stream, row.Input, row.Output, row.TTFBMs, row.DurationMs, row.Error, row.Reason)
	}
	var first wire.RequestRow
	for _, row := range rows() {
		if row.Client == created.Client.ID {
			logRow(row)
			first = row
			break
		}
	}
	switch {
	case first.ID == "":
		t.Error("the ledger has no row of the request")
	case first.Provider != free.ID || !strings.HasPrefix(first.Model, "qwen") || first.Status != 200:
		t.Errorf("the request was not answered by a FreeAI model: %+v", first)
	case first.Reason == "" || !(strings.Contains(first.Reason, "light") || strings.Contains(first.Reason, "standard") || strings.Contains(first.Reason, "strong")) ||
		!(strings.Contains(first.Reason, "rules") || strings.Contains(first.Reason, "decider")):
		t.Errorf("the reason does not name the class and who decided: %q", first.Reason)
	}

	// 4. A chat on omp through the Gate.
	sh.setAnswer(func(a linkApproval) string {
		if strings.HasPrefix(a.Title, "omp wants to") {
			return "once"
		}
		return ""
	})
	r := h.ryoni(runOpts{}, "chat", "new", "--harness=omp", "--model=oni/oni/auto", "--title=Gate")
	if r.code != 0 {
		t.Fatalf("chat new: %s\nonid: %s", r, h.daemonLog.String())
	}
	var info wire.ChatInfo
	must(t, json.Unmarshal([]byte(r.stdout), &info))
	t.Logf("chat %s on %s model %q", info.ID, info.Harness, info.Model)
	r = h.ryoni(runOpts{}, "chat", "send", info.ID, "Run the shell command `echo gate-ok` with your bash tool and tell me what it printed.")
	must(t, os.WriteFile(filepath.Join(scratch, "live-chat.jsonl"), []byte(r.stdout), 0o600))
	if r.code != 0 {
		t.Fatalf("chat send: %s\nonid: %s", r, h.daemonLog.String())
	}
	evs := chatEvents(t, r.stdout)
	said := chatSaid(t, evs)
	var toolOut strings.Builder
	for _, ev := range chatOf(t, evs, wire.ChatEvTool) {
		var d wire.ChatToolData
		must(t, json.Unmarshal(ev.Data, &d))
		toolOut.WriteString(d.Output + d.Terminal)
		t.Logf("tool: %s %s status=%s input=%q output=%q terminal=%q", d.Call, d.Title, d.Status, d.Input, d.Output, d.Terminal)
	}
	for _, ev := range chatOf(t, evs, wire.ChatEvPermission) {
		var d wire.ChatPermissionData
		must(t, json.Unmarshal(ev.Data, &d))
		t.Logf("permission: %s %s input=%q", d.Request, d.Title, d.Input)
	}
	for _, ev := range chatOf(t, evs, wire.ChatEvPermissionResolved) {
		t.Logf("permission resolved: %s", ev.Data)
	}
	t.Logf("chat answer: %q", said)
	if len(chatOf(t, evs, wire.ChatEvPermission)) == 0 {
		t.Errorf("omp asked no permission for its command: %s", r.stdout)
	}
	if !strings.Contains(toolOut.String(), "gate-ok") {
		t.Errorf("the transcript shows no tool output with gate-ok: %s", r.stdout)
	}
	if strings.TrimSpace(said) == "" {
		t.Errorf("omp gave no final text: %s", r.stdout)
	}
	if len(chatOf(t, evs, wire.ChatEvError)) != 0 {
		t.Errorf("the chat reported errors: %s", r.stdout)
	}

	ompRows := 0
	for _, row := range rows() {
		if row.Harness != "omp" {
			continue
		}
		logRow(row)
		if row.Provider == free.ID && strings.HasPrefix(row.Model, "qwen") && row.Status == 200 {
			ompRows++
		}
	}
	if ompRows == 0 {
		t.Errorf("the Gate's request list has no answered request from omp's client to a FreeAI model")
	}

	// 5. Everything off.
	if r := h.ryoni(runOpts{}, "chat", "delete", info.ID); r.code != 0 {
		t.Errorf("chat delete: %s", r)
	}
	if r := h.ryoni(runOpts{}, "gate", "off"); r.code != 0 {
		t.Errorf("ryoni gate off: %s", r)
	}
	sh.gateOff()
	waitFor(t, 10*time.Second, "the Gate wiring to come off omp's models.yml", func() bool {
		data, _ := os.ReadFile(modelsYML)
		return !strings.Contains(string(data), "/s/oni-")
	})
	if r := h.ryoni(runOpts{}, "harness", "disconnect", "omp"); r.code != 0 {
		t.Errorf("harness disconnect omp: %s", r)
	}
	mustCall(t, admin, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: wire.GateDeciderSettings{}}, nil)
	h.sweep(t, freeaiKey, jevKey, recovery.Recovery)
}

// redactToken hides the Gate token in a harness config before it is logged.
func redactToken(text string) string {
	for {
		i := strings.Index(text, "/s/oni-")
		if i < 0 {
			return text
		}
		j := i + len("/s/oni-")
		for j < len(text) && (text[j] >= 'a' && text[j] <= 'z' || text[j] >= 'A' && text[j] <= 'Z' || text[j] >= '2' && text[j] <= '7') {
			j++
		}
		text = text[:i] + "/s/<token>" + text[j:]
	}
}
