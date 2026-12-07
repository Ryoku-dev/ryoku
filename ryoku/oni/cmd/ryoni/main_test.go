package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// verbCase is one command line and the single request it must send.
type verbCase struct {
	args   []string
	stdin  string
	side   wire.Side
	op     string
	want   any
	result any
	stdout string
}

func verbCases(cwd string) []verbCase {
	agent, admin := wire.SideAgent, wire.SideAdmin
	harness := wire.Harness{HarnessRecord: wire.HarnessRecord{ID: "omp", Name: "omp"}, Connected: wire.ConnectedYes}
	harnessJSON, _ := json.Marshal(harness)
	return []verbCase{
		{args: []string{"context"}, stdin: `{"text":"which wifi"}`, side: agent, op: wire.OpContext, want: wire.Text{Text: "which wifi"},
			result: wire.ContextResult{ClassificationStatus: "ok", KnowledgeStatus: "ok", Machine: wire.MachineContext{Architecture: "x86_64", CompositorStatus: "ok"}, Knowledge: []wire.KnowledgeHit{}, Guidance: []string{"g"}},
			stdout: `{"classification_status":"ok","knowledge_status":"ok","machine":{"architecture":"x86_64","compositor_status":"ok"},"knowledge":[],"guidance":["g"]}`},
		{args: []string{"ask"}, stdin: `{"text":"hi"}`, side: agent, op: wire.OpAsk, want: wire.Text{Text: "hi"}, result: wire.Text{Text: "hello"}, stdout: `{"text":"hello"}`},
		{args: []string{"tool", "system", "disk-usage", "sub"}, side: agent, op: wire.OpTool,
			want: wire.ToolArgs{Argv: []string{"system", "disk-usage", filepath.Join(cwd, "sub")}}, result: wire.ToolResult{Value: json.RawMessage(`{"bytes":12}`)}, stdout: `{"bytes":12}`},
		{args: []string{"tool", "apps", "list"}, side: agent, op: wire.OpTool, want: wire.ToolArgs{Argv: []string{"apps", "list"}}, result: wire.ToolResult{Value: json.RawMessage(`["a"]`)}, stdout: `["a"]`},
		{args: []string{"kura"}, side: agent, op: wire.OpKuraNames, want: wire.Empty{},
			result: wire.KuraNamesResult{Items: []wire.NameEntry{{Name: "GH_TOKEN", Kind: "key", Hosts: []string{"api.github.com"}}}},
			stdout: `{"locked":false,"items":[{"name":"GH_TOKEN","kind":"key","set":"","hosts":["api.github.com"],"programs":null,"windows":null}]}`},
		{args: []string{"saved", "s1"}, side: agent, op: wire.OpSavedGet, want: wire.IDArgs{ID: "s1"}, result: wire.Text{Text: "full output"}, stdout: "full output"},
		{args: []string{"fill", "mail", "--field", "password"}, side: agent, op: wire.OpUseFill, want: wire.UseFillArgs{Login: "mail", Field: wire.FieldPassword}, stdout: `{}`},
		{args: []string{"fill", "mail"}, side: agent, op: wire.OpUseFill, want: wire.UseFillArgs{Login: "mail", Field: wire.FieldBoth}, stdout: `{}`},
		{args: []string{"action"}, stdin: `{"action":"rewrite","text":"x"}`, side: admin, op: wire.OpAction,
			want: wire.ActionArgs{Action: json.RawMessage(`{"action":"rewrite","text":"x"}`)}, result: wire.ActionResult{Result: json.RawMessage(`"better"`)}, stdout: `{"result":"better"}`},
		{args: []string{"history"}, side: admin, op: wire.OpHistoryList, want: wire.Empty{}, result: wire.HistoryListResult{Entries: []string{"b", "a"}}, stdout: `{"entries":["b","a"]}`},
		{args: []string{"history", "clear"}, side: admin, op: wire.OpHistoryClear, want: wire.Empty{}, stdout: `{}`},
		{args: []string{"approvals"}, side: admin, op: wire.OpApprovalsList, want: wire.Empty{}, result: wire.ApprovalsListResult{Pending: []wire.Approval{}}, stdout: `{"pending":[]}`},
		{args: []string{"log", "5"}, side: admin, op: wire.OpLogTail, want: wire.LogTailArgs{N: 5}, result: wire.LogTailResult{Lines: []wire.LogLine{}}, stdout: `{"lines":[]}`},
		{args: []string{"log"}, side: admin, op: wire.OpLogTail, want: wire.LogTailArgs{}, result: wire.LogTailResult{Lines: []wire.LogLine{}}, stdout: `{"lines":[]}`},
		{args: []string{"prowl", "index", "proj"}, side: admin, op: wire.OpProwlIndex, want: wire.ProwlIndexArgs{Dir: filepath.Join(cwd, "proj")},
			result: wire.ProwlResult{Report: json.RawMessage(`{"indexed":"/p"}`)}, stdout: `{"indexed":"/p"}`},
		{args: []string{"models", "omp"}, side: admin, op: wire.OpHarnessModels, want: wire.IDArgs{ID: "omp"},
			result: wire.HarnessModelsResult{Models: []wire.ModelOption{}, Selected: "m", Provider: "p", Source: "acp", Thinking: []string{}}, stdout: `{"models":[],"selected":"m","provider":"p","source":"acp","thinking":[]}`},
		{args: []string{"setup-prompt", "pi"}, side: admin, op: wire.OpHarnessSetupPrompt, want: wire.IDArgs{ID: "pi"}, result: wire.Text{Text: "Paste this."}, stdout: "Paste this."},
		{args: []string{"harness", "list"}, side: admin, op: wire.OpHarnessList, want: wire.Empty{},
			result: wire.HarnessListResult{Harnesses: []wire.Harness{harness}, Selected: "omp"}, stdout: `{"harnesses":[` + string(harnessJSON) + `],"selected":"omp"}`},
		{args: []string{"harness", "register", "mine", "/opt/mine", "Mine", "--driver=generic", "--run-args=--print --json"}, side: admin, op: wire.OpHarnessRegister,
			want: wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "mine", Command: "/opt/mine", Name: "Mine", Driver: "generic", RunArgs: []string{"--print", "--json"}}}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"harness", "unregister", "mine"}, side: admin, op: wire.OpHarnessUnregister, want: wire.IDArgs{ID: "mine"}, stdout: `{}`},
		{args: []string{"harness", "select", "omp"}, side: admin, op: wire.OpHarnessSelect, want: wire.IDArgs{ID: "omp"}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"harness", "connect", "omp"}, side: admin, op: wire.OpHarnessConnect, want: wire.IDArgs{ID: "omp"}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"harness", "disconnect", "omp"}, side: admin, op: wire.OpHarnessDisconnect, want: wire.IDArgs{ID: "omp"}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"harness", "refresh"}, side: admin, op: wire.OpHarnessRefresh, want: wire.IDArgs{}, result: wire.HarnessRefreshResult{Harnesses: []wire.Harness{}}, stdout: `{"harnesses":[]}`},
		{args: []string{"harness", "register", "x", "/opt/x", "--acp-command=x-acp", "--acp-args=--stdio --quiet", "--acp-env=X_HOME,X_MODE=on", "--run-acp"}, side: admin, op: wire.OpHarnessRegister,
			want: wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "x", Command: "/opt/x", AcpCommand: "x-acp", AcpArgs: []string{"--stdio", "--quiet"}, AcpEnv: []string{"X_HOME", "X_MODE=on"}, RunACP: true}}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"harness", "register", "h", "hermes", "--acp"}, side: admin, op: wire.OpHarnessRegister,
			want: wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "h", Command: "hermes", AcpArgs: []string{"acp"}}}, result: harness, stdout: string(harnessJSON)},
		{args: []string{"chat", "new", "--harness=omp", "--mode=auto", "--temporary", "--title=T"}, side: admin, op: wire.OpChatNew,
			want: wire.ChatNewArgs{Harness: "omp", Mode: "auto", Temporary: true, Title: "T", Origin: "cli"}, result: wire.ChatInfo{ID: "ask-1", State: "starting"}},
		{args: []string{"chat", "new", "--agent"}, side: admin, op: wire.OpChatNew,
			want: wire.ChatNewArgs{Kind: "agent", Cwd: cwd, Origin: "cli"}, result: wire.ChatInfo{ID: "agent-1", State: "starting"}},
		{args: []string{"chat", "send", "ask-1", "--no-wait", "hello", "there"}, side: admin, op: wire.OpChatPrompt,
			want: wire.ChatPromptArgs{ID: "ask-1", Text: "hello there"}, result: wire.ChatPromptResult{Turn: 2}, stdout: `{"turn":2}`},
		{args: []string{"chat", "list", "--kind=agent"}, side: admin, op: wire.OpChatList, want: wire.ChatListArgs{Kind: "agent"}, result: wire.ChatListResult{Sessions: []wire.ChatInfo{}}, stdout: `{"sessions":[]}`},
		{args: []string{"chat", "stop", "ask-1"}, side: admin, op: wire.OpChatStop, want: wire.IDArgs{ID: "ask-1"}, result: wire.ChatInfo{ID: "ask-1", State: "stopped"}},
		{args: []string{"chat", "cancel", "ask-1"}, side: admin, op: wire.OpChatCancel, want: wire.IDArgs{ID: "ask-1"}, result: wire.ChatInfo{ID: "ask-1", State: "idle"}},
		{args: []string{"chat", "delete", "ask-1"}, side: admin, op: wire.OpChatDelete, want: wire.IDArgs{ID: "ask-1"}, stdout: `{}`},
		{args: []string{"chat", "mode", "ask-1", "read-only"}, side: admin, op: wire.OpChatSetMode, want: wire.ChatSetModeArgs{ID: "ask-1", Mode: "read-only"}, result: wire.ChatInfo{ID: "ask-1", Mode: "read-only"}},
		{args: []string{"chat", "model", "ask-1", "a/b"}, side: admin, op: wire.OpChatSetModel, want: wire.ChatSetModelArgs{ID: "ask-1", Model: "a/b"}, result: wire.ChatInfo{ID: "ask-1", Model: "a/b"}},
		{args: []string{"chat", "log", "ask-1", "--since=3"}, side: admin, op: wire.OpChatAttach, want: wire.ChatAttachArgs{ID: "ask-1", Since: 3},
			result: wire.ChatAttachResult{Events: []wire.ChatEvent{{Session: "ask-1", Seq: 4, Kind: "user", Data: json.RawMessage(`{"text":"hi"}`)}}},
			stdout: `{"session":"ask-1","seq":4,"ts":"0001-01-01T00:00:00Z","kind":"user","data":{"text":"hi"}}`},
		{args: []string{"harness", "test", "omp"}, side: admin, op: wire.OpHarnessTest, want: wire.IDArgs{ID: "omp"}, result: wire.HarnessTestResult{OK: true, Text: "pong", Ms: 40}, stdout: `{"ok":true,"text":"pong","ms":40}`},
		{args: []string{"gate", "status"}, side: admin, op: wire.OpGateStatus, want: wire.Empty{}, result: wire.GateStatus{On: true, Port: 4102, Wired: []string{}}},
		{args: []string{"gate", "on"}, side: admin, op: wire.OpGateSet, want: map[string]bool{"on": true}, result: wire.GateStatus{On: true}},
		{args: []string{"gate", "off"}, side: admin, op: wire.OpGateSet, want: map[string]bool{"on": false}, result: wire.GateStatus{}},
		{args: []string{"gate", "providers"}, side: admin, op: wire.OpGateProviders, want: wire.Empty{}, result: wire.GateProvidersResult{Providers: []wire.Provider{}}, stdout: `{"providers":[]}`},
		{args: []string{"gate", "routes"}, side: admin, op: wire.OpGateRoutes, want: wire.Empty{}, result: wire.GateRoutesResult{Routes: []wire.Route{}}, stdout: `{"routes":[]}`},
		{args: []string{"gate", "clients"}, side: admin, op: wire.OpGateClients, want: wire.Empty{}, result: wire.GateClientsResult{Clients: []wire.Client{}}, stdout: `{"clients":[]}`},
		{args: []string{"gate", "usage"}, side: admin, op: wire.OpGateUsage, want: wire.GateUsageArgs{}, result: wire.GateUsageResult{Buckets: []int64{}, Series: []wire.Series{}}},
		{args: []string{"gate", "test", "oni/fast"}, side: admin, op: wire.OpGateTest, want: wire.GateTestArgs{Model: "oni/fast"}, result: wire.GateTestResult{OK: true, Text: "hi"}},
		{args: []string{"kura", "status"}, side: admin, op: wire.OpKuraState, want: wire.Empty{}, result: wire.KuraState{Exists: true, Locked: true}},
		{args: []string{"kura", "lock"}, side: admin, op: wire.OpKuraLock, want: wire.Empty{}, result: wire.KuraState{Exists: true, Locked: true}},
		{args: []string{"kura", "unlock"}, side: admin, op: wire.OpKuraUnlockPrompt, want: wire.Empty{}, result: wire.KuraState{Exists: true}},
	}
}

func TestEachVerbSendsItsOpOnItsSide(t *testing.T) {
	cwd := t.TempDir()
	for _, tc := range verbCases(cwd) {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			t.Chdir(cwd)
			t.Setenv("ONI_SESSION", "oni-session-token")
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			code, stdout, stderr := ryoni(t, tc.stdin, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			seen := f.seen()
			if len(seen) != 1 {
				t.Fatalf("sent %d requests, want 1", len(seen))
			}
			got := seen[0]
			if got.side != tc.side || got.req.Op != tc.op {
				t.Fatalf("sent %s on the %s side, want %s on the %s side", got.req.Op, got.side, tc.op, tc.side)
			}
			if !sameJSON(t, got.req.Args, tc.want) {
				t.Fatalf("args %s, want %+v", got.req.Args, tc.want)
			}
			if got.req.Session != "oni-session-token" {
				t.Fatalf("session %q was not ONI_SESSION", got.req.Session)
			}
			if got.req.Meta == nil || got.req.Meta.Cwd != cwd || got.req.Meta.Env != nil {
				t.Fatalf("meta %+v must carry the working directory and no environment", got.req.Meta)
			}
			want := tc.stdout
			if want == "" {
				b, _ := json.Marshal(tc.result)
				want = string(b)
			}
			if strings.TrimSuffix(stdout, "\n") != want {
				t.Fatalf("printed %q, want %q", stdout, want)
			}
			if f.dialled(wire.SideAgent)+f.dialled(wire.SideAdmin) != 1 {
				t.Fatal("the verb dialled more than one connection")
			}
		})
	}
}

func TestAgentVerbsNeverDialTheAdminSocket(t *testing.T) {
	cwd := t.TempDir()
	for _, tc := range verbCases(cwd) {
		if tc.side != wire.SideAgent {
			continue
		}
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			t.Chdir(cwd)
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			if code, _, stderr := ryoni(t, tc.stdin, tc.args...); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if f.dialled(wire.SideAdmin) != 0 {
				t.Fatal("an agent verb dialled the admin socket")
			}
		})
	}
}

func TestAskRememberRidesInMeta(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, answer(map[string]any{wire.OpAsk: wire.Text{Text: "ok"}}))
	if code, _, stderr := ryoni(t, `{"text":"hi"}`, "ask", "--remember"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if code, _, stderr := ryoni(t, `{"text":"hi"}`, "ask"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	seen := f.seen()
	if len(seen) != 2 || !seen[0].req.Meta.Remember || seen[1].req.Meta.Remember {
		t.Fatal("only ask --remember may ask onid to remember the prompt")
	}
}

func TestModelKeepsItsShapes(t *testing.T) {
	isolate(t)
	status := wire.Status{On: true, Thinking: "high", Harness: wire.HarnessBrief{ID: "omp", Model: "glm"}}
	f := newFakeOni(t, answer(map[string]any{wire.OpStatus: status}))
	code, stdout, stderr := ryoni(t, "", "model")
	if code != 0 || stdout != `{"model":"glm","harness":"omp"}`+"\n" {
		t.Fatalf("model printed %q (exit %d: %s)", stdout, code, stderr)
	}
	code, stdout, stderr = ryoni(t, "", "model", "set", "kimi")
	if code != 0 || stdout != `{"model":"kimi"}`+"\n" {
		t.Fatalf("model set printed %q (exit %d: %s)", stdout, code, stderr)
	}
	seen := f.seen()
	set := seen[len(seen)-1]
	if set.req.Op != wire.OpHarnessModelSet || !sameJSON(t, set.req.Args, wire.HarnessModelSetArgs{ID: "omp", Model: "kimi", Thinking: "high"}) {
		t.Fatalf("model set sent %s %s; it must keep the harness and the thinking level", set.req.Op, set.req.Args)
	}
}

func TestActionKeepsTheSentencesTheShellMatches(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, answer(nil))
	code, _, stderr := ryoni(t, strings.Repeat("x", maxActionInput+1), "action")
	if code != 1 || stderr != "ryoni: Selection is too large\n" {
		t.Fatalf("oversized action: exit %d, %q", code, stderr)
	}
	code, _, stderr = ryoni(t, "not json", "action")
	if code != 1 || stderr != "ryoni: Could not read the action\n" {
		t.Fatalf("unreadable action: exit %d, %q", code, stderr)
	}
	if len(f.seen()) != 0 {
		t.Fatal("a refused action reached onid")
	}
}

func TestDaemonErrorsBecomeSentences(t *testing.T) {
	isolate(t)
	newFakeOni(t, func(wire.Side, *wire.Request, *wire.Conn) (any, error) {
		return nil, wire.NewError(wire.CodeUnavailable, "Codex is not installed or not on PATH.")
	})
	code, stdout, stderr := ryoni(t, "", "harness", "connect", "codex")
	if code != 1 || stdout != "" || stderr != "ryoni: Codex is not installed or not on PATH.\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestDisabledOniGivesTheSentenceTheShellMatches(t *testing.T) {
	isolate(t)
	fakeStart(t, "disabled")
	code, _, stderr := ryoni(t, `{"text":"hi"}`, "ask", "--remember")
	if code != 1 || stderr != "ryoni: "+disabledSentence+"\n" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestSomethingElseOnTheSocketIsRefusedWithTheClientSentence(t *testing.T) {
	isolate(t)
	f := newFakeOni(t, answer(nil))
	daemonIs(t, func() (string, error) { return "/bin/sh", nil })
	code, stdout, stderr := ryoni(t, "", "approvals")
	if code != 1 || stdout != "" || stderr != "ryoni: Something else is answering on Oni's socket, so nothing was sent.\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(f.seen()) != 0 {
		t.Fatal("a request reached a listener that is not onid")
	}
}

func TestStatusAnswersFromSettingsWhileTheDaemonIsDown(t *testing.T) {
	runtime := isolate(t)
	code, stdout, _ := ryoni(t, "", "status")
	if code != 0 || stdout != `{"on":false}`+"\n" {
		t.Fatalf("status with Oni off printed %q (exit %d)", stdout, code)
	}
	noDaemonTouched(t, runtime)
	writeSettings(t, map[string]any{"on": true})
	fakeStart(t, "error")
	code, stdout, stderr := ryoni(t, "", "status")
	if code != 0 || stdout != `{"on":true,"running":false}`+"\n" {
		t.Fatalf("status with onid down printed %q (exit %d: %s)", stdout, code, stderr)
	}
}

func TestOnAndOffWriteTheSwitchWithoutTheDaemon(t *testing.T) {
	runtime := isolate(t)
	writeSettings(t, map[string]any{"harness": "omp"})
	for _, tc := range []struct {
		verb string
		on   bool
	}{{"on", true}, {"off", false}} {
		code, stdout, stderr := ryoni(t, "", tc.verb)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tc.verb, code, stderr)
		}
		b, err := os.ReadFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "shell.json"))
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Oni struct {
				On      bool   `json:"on"`
				Harness string `json:"harness"`
			} `json:"oni"`
		}
		if err := json.Unmarshal(b, &file); err != nil || file.Oni.On != tc.on || file.Oni.Harness != "omp" {
			t.Fatalf("%s left %s", tc.verb, b)
		}
		if want, _ := json.Marshal(map[string]bool{"on": tc.on}); stdout != string(want)+"\n" {
			t.Fatalf("%s printed %q", tc.verb, stdout)
		}
	}
	noDaemonTouched(t, runtime)
}

func TestProwlWhileOniIsOffReportsDisabled(t *testing.T) {
	runtime := isolate(t)
	code, stdout, _ := ryoni(t, "", "prowl")
	var report struct {
		Enabled  bool  `json:"enabled"`
		Projects []any `json:"projects"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &report) != nil || report.Enabled || report.Projects == nil {
		t.Fatalf("prowl with Oni off printed %q (exit %d)", stdout, code)
	}
	noDaemonTouched(t, runtime)
}

func TestUsageErrorsNeverDial(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"frobnicate"},
		{"http"},
		{"http", "--bogus", "https://x"},
		{"http", "-H", "no colon", "https://x"},
		{"http", "https://a", "https://b"},
		{"run"},
		{"run", "--env"},
		{"run", "--wat", "--", "ls"},
		{"fill"},
		{"fill", "mail", "--field", "pin"},
		{"log", "many"},
		{"ask", "--forget"},
		{"context", "extra"},
		{"tool"},
		{"saved"},
		{"harness"},
		{"harness", "connect"},
		{"harness", "launch"},
		{"harness", "register", "only-id"},
		{"harness", "run"},
		{"gate"},
		{"gate", "open"},
		{"kura", "open"},
		{"history", "wipe"},
		{"model", "set"},
		{"app", "a", "b"},
		{"app", "--evil"},
		{"harness-hook", "codex", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			runtime := isolate(t)
			code, stdout, stderr := ryoni(t, "", args...)
			if code != 1 || !strings.HasPrefix(stderr, "ryoni: ") || !strings.Contains(stderr, "ryoni help") && !strings.Contains(stderr, "Usage: ryoni ") {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if stdout != "" {
				t.Fatalf("a usage error printed %q on stdout", stdout)
			}
			noDaemonTouched(t, runtime)
		})
	}
}

func TestHelpNamesEveryVerb(t *testing.T) {
	isolate(t)
	code, stdout, _ := ryoni(t, "", "help")
	if code != 0 {
		t.Fatalf("help exit %d", code)
	}
	lines := map[string]bool{}
	for _, line := range strings.Split(stdout, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "ryoni "); ok {
			lines[rest] = true
		}
	}
	for _, verb := range []string{
		"context", "ask", "tool", "http", "run", "fill", "kura", "saved",
		"status", "on", "off", "app", "action", "history",
		"harness list", "harness register", "harness unregister", "harness select", "harness connect",
		"harness disconnect", "harness refresh", "harness test", "harness run",
		"models", "model", "setup-prompt",
		"chat new", "chat send", "chat log", "chat list", "chat mode",
		"gate status", "gate on", "gate off", "gate providers", "gate routes", "gate clients", "gate usage", "gate test",
		"gate model", "gate decider", "gate local",
		"kura status", "kura lock", "kura unlock", "approvals", "log", "prowl",
		"harness-hook", "skill", "help", "version",
	} {
		found := false
		for line := range lines {
			if line == verb || strings.HasPrefix(line, verb+" ") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("help does not name %q", verb)
		}
		if _, ok := lookupVerb(strings.Fields(verb)[0]); !ok {
			t.Errorf("%q is in the contract but ryoni does not run it", verb)
		}
	}
}
