package main

import (
	"encoding/json"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// Each gate verb for models, the decider and the local servers sends its
// one op on the admin side with the arguments its words say, and prints the
// result as one line.
func TestGateRoutingVerbs(t *testing.T) {
	decider := wire.GateDecider{Settings: wire.GateDeciderSettings{Kind: "local", Mode: "ambiguous"}, Endpoints: []wire.GateDeciderEndpoint{}, Presets: []wire.GateDeciderModelFile{}}
	local := wire.Provider{ID: "llamacpp-9932", Kind: wire.ProviderLocal}
	for _, tc := range []verbCase{
		{args: []string{"gate", "model", "set", "mine/qwen", "class=strong", "tools=yes"}, op: wire.OpGateModelSet,
			want: wire.GateModelSetArgs{ID: "mine/qwen", Class: "strong", Tools: "yes"}, result: wire.Model{ID: "mine/qwen", Class: "strong"}},
		{args: []string{"gate", "model", "set", "mine/qwen"}, op: wire.OpGateModelSet, want: wire.GateModelSetArgs{ID: "mine/qwen"}, result: wire.Model{ID: "mine/qwen"}},
		{args: []string{"gate", "model", "set", "mine/qwen-vl", "vision=yes"}, op: wire.OpGateModelSet,
			want: wire.GateModelSetArgs{ID: "mine/qwen-vl", Vision: "yes"}, result: wire.Model{ID: "mine/qwen-vl", Vision: true, VisionBy: "setting"}},
		{args: []string{"gate", "logins"}, op: wire.OpGateLogins, want: wire.Empty{}, result: wire.GateLoginsResult{Logins: []wire.GateLogin{{ID: "codex", Name: "Codex (ChatGPT login)"}}}},
		{args: []string{"gate", "login", "add", "claude"}, op: wire.OpGateProviderPut,
			want: wire.GateProviderPutArgs{Provider: wire.Provider{Kind: wire.ProviderLogin, Login: "claude"}}, result: wire.Provider{ID: "claude", Kind: wire.ProviderLogin, Login: "claude"}},
		{args: []string{"gate", "login", "remove", "claude"}, op: wire.OpGateProviderRemove, want: wire.IDArgs{ID: "claude"}, result: wire.Empty{}},
		{args: []string{"gate", "model", "test-tools", "mine/qwen"}, op: wire.OpGateModelTestTools, want: wire.GateModelTestToolsArgs{ID: "mine/qwen"},
			result: wire.GateToolsTestResult{ID: "mine/qwen", Tested: true, Tools: true}},
		{args: []string{"gate", "decider"}, op: wire.OpGateDecider, want: wire.Empty{}, result: decider},
		{args: []string{"gate", "decider", "set"}, stdin: `{"kind":"local","modelFile":"/m/julia.gguf"}`, op: wire.OpGateDeciderSet,
			want: wire.GateDeciderSetArgs{Settings: wire.GateDeciderSettings{Kind: "local", ModelFile: "/m/julia.gguf"}}, result: decider},
		{args: []string{"gate", "decider", "test", "compare", "two", "plans"}, op: wire.OpGateDeciderTest, want: wire.GateDeciderTestArgs{Text: "compare two plans"},
			result: wire.GateDeciderTestResult{Rules: wire.GateNeed{Tier: "strong"}, Used: wire.GateNeed{Tier: "strong"}}},
		{args: []string{"gate", "local", "add", "http://127.0.0.1:9932/v1"}, op: wire.OpGateLocalPut,
			want: wire.GateLocalPutArgs{Server: wire.GateLocalServer{Address: "http://127.0.0.1:9932/v1"}}, result: local},
		{args: []string{"gate", "local", "move", "llamacpp-9932", "http://127.0.0.1:9933/v1"}, op: wire.OpGateLocalPut,
			want: wire.GateLocalPutArgs{Server: wire.GateLocalServer{ID: "llamacpp-9932", Address: "http://127.0.0.1:9933/v1"}}, result: local},
		{args: []string{"gate", "local", "remove", "llamacpp-9932"}, op: wire.OpGateLocalRemove, want: wire.IDArgs{ID: "llamacpp-9932"}, result: wire.Empty{}},
		{args: []string{"gate", "local", "start"}, op: wire.OpGateLocalDeciderStart, want: wire.Empty{}, result: decider},
		{args: []string{"gate", "local", "stop"}, op: wire.OpGateLocalDeciderStop, want: wire.Empty{}, result: decider},
		{args: []string{"gate", "local", "download", "julia-1-q8"}, op: wire.OpGateLocalDeciderDownload, want: wire.GateLocalDownloadArgs{Preset: "julia-1-q8"}, result: decider},
		{args: []string{"gate", "provider", "put"}, stdin: `{"name":"FreeAI","baseUrl":"https://api.example.com/v1","protocol":"chat","auth":"bearer","key":"FREE_KEY"}`,
			op: wire.OpGateProviderPut, want: wire.GateProviderPutArgs{Provider: wire.Provider{Name: "FreeAI", BaseURL: "https://api.example.com/v1", Protocol: "chat", Auth: "bearer", Key: "FREE_KEY"}},
			result: wire.Provider{ID: "freeai", Name: "FreeAI"}},
		{args: []string{"gate", "provider", "remove", "freeai"}, op: wire.OpGateProviderRemove, want: wire.IDArgs{ID: "freeai"}, result: wire.Empty{}},
		{args: []string{"gate", "model", "favourite", "freeai/qwen7b", "on"}, op: wire.OpGateModelFavourite,
			want: wire.GateModelFavouriteArgs{ID: "freeai/qwen7b", On: true}, result: wire.Empty{}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			code, stdout, stderr := ryoni(t, tc.stdin, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			seen := f.seen()
			if len(seen) != 1 || seen[0].side != wire.SideAdmin || seen[0].req.Op != tc.op || !sameJSON(t, seen[0].req.Args, tc.want) {
				t.Fatalf("sent %+v", seen)
			}
			want, _ := json.Marshal(tc.result)
			if strings.TrimSuffix(stdout, "\n") != string(want) {
				t.Fatalf("printed %q, want %s", stdout, want)
			}
		})
	}
}

// Words a gate verb does not take, and settings that are not one JSON
// object, are refused before anything is sent.
func TestGateVerbsRefuseWhatTheyDoNotTake(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		stdin string
	}{
		{args: []string{"gate", "model"}},
		{args: []string{"gate", "model", "set", "mine/qwen", "size=big"}},
		{args: []string{"gate", "model", "drop", "mine/qwen"}},
		{args: []string{"gate", "decider", "set"}, stdin: `{"kind":"local","extra":1}`},
		{args: []string{"gate", "decider", "set"}, stdin: `{"kind":"local"} {}`},
		{args: []string{"gate", "decider", "forget"}},
		{args: []string{"gate", "local"}},
		{args: []string{"gate", "local", "add"}},
		{args: []string{"gate", "local", "start", "now"}},
		{args: []string{"gate", "local", "install"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			f := newFakeOni(t, answer(map[string]any{}))
			if code, _, _ := ryoni(t, tc.stdin, tc.args...); code == 0 {
				t.Fatal("the verb was taken")
			}
			if n := len(f.seen()); n != 0 {
				t.Fatalf("%d requests were sent", n)
			}
		})
	}
}
