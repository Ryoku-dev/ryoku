package harness

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
)

func TestLegacyACPRowBecomesACPArguments(t *testing.T) {
	var rec Record
	if err := json.Unmarshal([]byte(`{"id":"hermes","command":"hermes","acp":true,"runAcp":true}`), &rec); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rec.AcpArgs, []string{"acp"}) || !rec.RunACP || !rec.SpeaksACP() {
		t.Fatalf("legacy row read as %+v", rec)
	}
	if err := json.Unmarshal([]byte(`{"id":"x","command":"x","acp":true,"acpCommand":"x-acp"}`), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.AcpArgs != nil || rec.AcpCommand != "x-acp" {
		t.Fatalf("an explicit ACP command was overridden: %+v", rec)
	}
	if err := json.Unmarshal([]byte(`{"id":"y","command":"y","acp":false}`), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.SpeaksACP() {
		t.Fatalf("a row without ACP speaks it: %+v", rec)
	}
	out, err := json.Marshal(Record{ID: "z", Command: "z", AcpArgs: []string{"acp"}})
	if err != nil || strings.Contains(string(out), `"acp":`) || !strings.Contains(string(out), `"acpArgs":["acp"]`) {
		t.Fatalf("written as %s %v", out, err)
	}
}

func TestACPCommandForOmpAlwaysAsks(t *testing.T) {
	home := harnesstest.Home(t)
	l, err := ACPCommand(builtin(t, "omp"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, "bin", "omp"), "acp", "--approval-mode", "always-ask"}
	if !slices.Equal(l.Argv, want) {
		t.Fatalf("argv %q, want %q", l.Argv, want)
	}
	own := builtin(t, "omp")
	own.AcpArgs = []string{"acp", "--approval-mode=write"}
	if l, _ := ACPCommand(own); slices.Contains(l.Argv, "always-ask") {
		t.Fatalf("a record's own approval mode was overridden: %q", l.Argv)
	}
}

func TestACPCommandNamesTheMissingAdapter(t *testing.T) {
	home := harnesstest.Home(t)
	for id, install := range map[string]string{"claude": "claude-agent-acp", "codex": "codex-acp", "pi": "pi-acp"} {
		_, err := ACPCommand(builtin(t, id))
		// pi-acp is the one adapter Ryoku does not ship
		hint := "ryoku update"
		if id == "pi" {
			hint = "npm install -g"
		}
		if err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), install) {
			t.Fatalf("%s: %v", id, err)
		}
		if ready, note := ACPState(builtin(t, id)); ready || note != err.Error() {
			t.Fatalf("%s state %v %q", id, ready, note)
		}
	}
	adapter := filepath.Join(home, "bin", "claude-agent-acp")
	if err := os.WriteFile(adapter, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := ACPCommand(builtin(t, "claude"))
	if err != nil || l.Argv[0] != adapter || !slices.Contains(l.Env, "CLAUDE_CODE_EXECUTABLE="+filepath.Join(home, "bin", "claude")) {
		t.Fatalf("claude launch %+v %v", l, err)
	}
	if ready, note := ACPState(Record{ID: "plain", Name: "plain", Command: "plain"}); ready || note != "" {
		t.Fatalf("a record without ACP: %v %q", ready, note)
	}
}

func TestACPEnvSplitsNamesFromValues(t *testing.T) {
	harnesstest.Home(t)
	rec := Record{ID: "tool", Name: "tool", Command: "omp", AcpArgs: []string{"acp"}, AcpEnv: []string{"TOOL_HOME", "TOOL_MODE=quiet"}}
	if err := rec.validate(); err != nil {
		t.Fatal(err)
	}
	l, err := ACPCommand(rec)
	if err != nil || !slices.Equal(l.Names, []string{"TOOL_HOME"}) || !slices.Equal(l.Env, []string{"TOOL_MODE=quiet"}) {
		t.Fatalf("launch %+v %v", l, err)
	}
	for _, bad := range [][]string{{"1BAD"}, {"OK=two\nlines"}, {"=value"}} {
		rec.AcpEnv = bad
		if rec.validate() == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
	rec.AcpEnv, rec.AcpArgs, rec.RunACP = nil, nil, true
	if rec.validate() == nil {
		t.Fatal("a record that runs asks over ACP without an ACP command was accepted")
	}
}

// The model picker reads omp's choices over a real ACP handshake.
func TestModelsComeFromTheACPHandshake(t *testing.T) {
	home := harnesstest.Home(t)
	script := `#!/bin/sh
read line
echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}'
read line
echo '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s","configOptions":[{"id":"model","name":"Model","category":"model","type":"select","currentValue":"free/a","options":[{"value":"free/a","name":"A"},{"value":"paid/b","name":"B"}]},{"id":"thinking","name":"Thinking","category":"thought_level","type":"select","currentValue":"low","options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}}'
sleep 5
`
	if err := os.WriteFile(filepath.Join(home, "bin", "omp"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	list, err := DriverFor(builtin(t, "omp")).Models(context.Background(), builtin(t, "omp"))
	if err != nil {
		t.Fatal(err)
	}
	if list.Source != SourceACP || len(list.Models) != 2 || list.Models[1].Provider != "paid" || !slices.Equal(list.Thinking, []string{"low", "high"}) {
		t.Fatalf("models %+v", list)
	}
}
