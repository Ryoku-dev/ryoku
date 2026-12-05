package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func assistantFixture(t *testing.T, id, script string) string {
	t.Helper()
	home := isolatedHarnessHome(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	if err := os.MkdirAll(filepath.Join(home, "config", "ryoku"), 0700); err != nil {
		t.Fatal(err)
	}
	settings, _ := json.Marshal(map[string]any{"oni": map[string]any{"on": true, "harness": id}})
	if err := os.WriteFile(filepath.Join(home, "config", "ryoku", "shell.json"), settings, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", id}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", id), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestAssistantInvokesConnectedHarnesses(t *testing.T) {
	for _, tc := range []struct {
		id, response string
		args         []string
	}{
		{"omp", `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`, []string{"--print", "--mode", "json", "--no-context-files", "--no-session"}},
		{"pi", `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`, []string{"--print", "--mode", "json", "--no-context-files", "--no-session"}},
		{"codex", `{"type":"item.completed","item":{"type":"agent_message","text":"done"}}`, []string{"exec", "--skip-git-repo-check", "--json", "--ephemeral", "-"}},
		{"claude", `{"type":"result","result":"done","is_error":false}`, []string{"--print", "--output-format", "json", "--no-session-persistence"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			script := "printf '%s\\n' \"$@\" > \"$HOME/args\"\nwhile IFS= read -r line; do printf '%s\\n' \"$line\" >> \"$HOME/input\"; done\nprintf '%s\\n' '" + tc.response + "'\n"
			home := assistantFixture(t, tc.id, script)
			t.Setenv("XDG_SESSION_TYPE", "wayland")
			result, err := runAssistant(context.Background(), "open a terminal")
			if err != nil {
				t.Fatal(err)
			}
			if result.(map[string]any)["text"] != "done" {
				t.Fatalf("result: %#v", result)
			}
			args, err := os.ReadFile(filepath.Join(home, "args"))
			if err != nil {
				t.Fatal(err)
			}
			if string(args) != strings.Join(tc.args, "\n")+"\n" {
				t.Fatalf("args: %q", args)
			}
			input, err := os.ReadFile(filepath.Join(home, "input"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(input), "open a terminal") || !strings.Contains(string(input), "ryoku-oni tool") {
				t.Fatalf("input: %q", input)
			}
			kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"Local system context", `"session_type":"wayland"`, `"architecture":"` + runtime.GOARCH + `"`, strings.TrimSpace(string(kernel))} {
				if !strings.Contains(string(input), want) {
					t.Fatalf("initial prompt lacks %q", want)
				}
			}
		})
	}
}

func TestAssistantHermesACP(t *testing.T) {
	for _, permission := range []bool{false, true} {
		t.Run(map[bool]string{false: "answer", true: "permission"}[permission], func(t *testing.T) {
			turn := `printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"tool_call","content":[{"type":"content","content":{"type":"text","text":"tool output"}}]}}}' '{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"done"}}}}' '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}'`
			if permission {
				turn = `printf '%s\n' '{"jsonrpc":"2.0","id":42,"method":"session/request_permission","params":{}}'; read -r reply; printf '%s\n' "$reply" > "$HOME/reply"`
			}
			script := `if [ "$1" = plugins ]; then printf '%s\n' '[{"name":"ryoku-oni","status":"enabled","source":"user"}]'; exit; fi
read -r init
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'
read -r new
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s"}}'
read -r prompt
` + turn + "\n"
			assistantFixture(t, "hermes", script)
			result, err := runAssistant(context.Background(), "hello")
			if permission {
				if err == nil || !strings.Contains(err.Error(), "permission") {
					t.Fatalf("expected permission error: %v", err)
				}
			} else if err != nil || result.(map[string]any)["text"] != "done" {
				t.Fatalf("result=%v err=%v", result, err)
			}
		})
	}
}

func TestAssistantSelectionAndFailures(t *testing.T) {
	home := assistantFixture(t, "omp", "exit 1\n")
	_, err := runAssistant(context.Background(), "hello")
	if err == nil || !strings.Contains(err.Error(), "could not complete") {
		t.Fatalf("failed process: %v", err)
	}
	settings := filepath.Join(home, "config", "ryoku", "shell.json")
	for _, content := range []string{`{}`, `{"oni":{"harness":"unknown"}}`, `{"oni":{"harness":"pi"}}`} {
		if err := os.WriteFile(settings, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := runAssistant(context.Background(), "hello"); err == nil {
			t.Fatalf("accepted %s", content)
		}
	}
	if _, err := assistantAnswer("claude", []byte(`{"type":"result","result":"done","permission_denials":[{}]}`)); err == nil {
		t.Fatal("accepted denied permission")
	}
	for _, output := range []string{"", `{}`, `{"type":"turn.failed"}`} {
		if _, err := assistantAnswer("codex", []byte(output)); err == nil {
			t.Fatalf("accepted %q", output)
		}
	}
}

func TestAssistantCancellation(t *testing.T) {
	assistantFixture(t, "omp", "exec /bin/sleep 30\n")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := dispatch(ctx, request{Op: "ask", Text: "hello"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestAssistantHermesConnectionRequiresEnabledPlugin(t *testing.T) {
	home := assistantFixture(t, "hermes", `printf '%s\n' '[{"name":"ryoku-oni","status":"enabled","source":"user"}]'`)
	status := func() harnessStatus {
		t.Helper()
		for _, s := range statusesForTest(t) {
			if s.ID == "hermes" {
				return s
			}
		}
		t.Fatal("missing Hermes status")
		return harnessStatus{}
	}
	if s := status(); !s.Connected || s.Status != "connected" {
		t.Fatalf("enabled: %+v", s)
	}
	bin := filepath.Join(home, "bin", "hermes")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' '[{\"name\":\"ryoku-oni\",\"status\":\"disabled\",\"source\":\"user\"}]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Connected || s.Status != "needs_action" {
		t.Fatalf("disabled: %+v", s)
	}
	if _, err := runAssistant(context.Background(), "hello"); err == nil || !strings.Contains(err.Error(), "plugins enable") {
		t.Fatalf("disabled: %v", err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' '[{\"name\":\"ryoku-oni\",\"status\":\"enabled\",\"source\":\"user\"}]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	files := HermesIntegrationFiles(home)
	if err := os.WriteFile(files[0].path, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Connected || s.Status != "conflict" {
		t.Fatalf("tampered: %+v", s)
	}
}

func TestAssistantDaemonToolHelper(t *testing.T) {
	if os.Getenv("ONI_ASSISTANT_HELPER") != "1" {
		return
	}
	result, err := callDaemon(request{Op: "tool", Args: []string{"system", "memory"}})
	if err != nil || !json.Valid(result) {
		os.Exit(2)
	}
	fmt.Print("{\"type\":\"message_end\",\"message\":{\"role\":\"assistant\",\"content\":[{\"type\":\"text\",\"text\":\"tool-ok\"}]}}\n")
	os.Exit(0)
}

func TestAssistantDaemonAskAndTool(t *testing.T) {
	home := assistantFixture(t, "omp", `exec "$ONI_TEST_EXE" -test.run=^TestAssistantDaemonToolHelper$`)
	if err := os.WriteFile(filepath.Join(home, "bin", "pi"), []byte("#!/bin/sh\nprintf used > \"$HOME/pi-used\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONI_TEST_EXE", exe)
	t.Setenv("ONI_ASSISTANT_HELPER", "1")
	runtime, err := os.MkdirTemp("", "oni-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(runtime)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	dir, err := runtimeDir()
	if err != nil {
		t.Fatal(err)
	}
	testStartBroker(t, dir)
	listener, err := net.Listen("unix", filepath.Join(dir, "daemon.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveListener(ctx, listener, func() bool { return true }, time.Minute, nil) }()
	defer func() { cancel(); <-done }()
	result, err := callDaemon(request{Op: "ask", Text: "check memory"})
	if err != nil {
		t.Fatal(err)
	}
	var answer map[string]string
	if json.Unmarshal(result, &answer) != nil || answer["text"] != "tool-ok" {
		t.Fatalf("answer: %s", result)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "omp"), []byte("#!/bin/sh\nprintf started > \"$HOME/started\"\nexec /bin/sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { _, err := callDaemon(request{Op: "ask", Text: "wait"}); finished <- err }()
	deadline := time.After(3 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(home, "started")); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("harness did not start")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("cancelled daemon request succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled daemon request did not finish")
	}
	if _, err := os.Stat(filepath.Join(home, "pi-used")); !os.IsNotExist(err) {
		t.Fatalf("unselected harness was invoked: %v", err)
	}
}

func TestAssistantAnswerPiRealMessageShapes(t *testing.T) {
	stream := `{"type":"session","version":3}
{"type":"message_start","message":{"role":"system","content":"system instructions"}}
{"type":"message_end","message":{"role":"system","content":"system instructions"}}
{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"Report memory"}]}}
{"type":"message_end","message":{"role":"custom","content":"hook guidance"}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"toolCall","id":"call-1","name":"bash","arguments":{"command":"ryoku-oni tool system memory"}}],"stopReason":"toolUse"}}
{"type":"message_end","message":{"role":"toolResult","content":[{"type":"text","text":"8388608000"}]}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Fixture Oni answer: 8388608000 bytes total memory."}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`
	answer, err := assistantAnswer("pi", []byte(stream))
	if err != nil || answer != "Fixture Oni answer: 8388608000 bytes total memory." {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
}
