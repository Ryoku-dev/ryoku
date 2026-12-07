package assist

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/wire"
)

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
			script := "printf '%s\\n' \"$@\" > \"$HOME/args\"\nprintf '%s\\n' \"$ONI_SESSION\" > \"$HOME/session\"\nwhile IFS= read -r line; do printf '%s\\n' \"$line\" >> \"$HOME/input\"; done\nprintf '%s\\n' '" + tc.response + "'\n"
			home := unshieldedFixture(t, tc.id, script)
			t.Setenv("XDG_SESSION_TYPE", "wayland")
			answer, err := New(Deps{}).Ask(context.Background(), "open a terminal")
			if err != nil {
				t.Fatal(err)
			}
			if answer != "done" {
				t.Fatalf("answer: %q", answer)
			}
			args, err := os.ReadFile(filepath.Join(home, "args"))
			if err != nil {
				t.Fatal(err)
			}
			if string(args) != strings.Join(tc.args, "\n")+"\n" {
				t.Fatalf("args: %q", args)
			}
			session, err := os.ReadFile(filepath.Join(home, "session"))
			if err != nil || !strings.HasPrefix(string(session), "oni-") {
				t.Fatalf("ONI_SESSION: %q %v", session, err)
			}
			input, err := os.ReadFile(filepath.Join(home, "input"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(input), "open a terminal") || !strings.Contains(string(input), "ryoni tool") {
				t.Fatalf("input: %q", input)
			}
			if strings.Contains(string(input), shieldedNote) {
				t.Fatal("an unshielded run was told it is shielded")
			}
			kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"Local system context", `"session_type":"wayland"`, `"architecture":"` + runtime.GOARCH + `"`, strings.TrimSpace(string(kernel)), "ryoni tool apps inspect"} {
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
				turn = `printf '%s\n' '{"jsonrpc":"2.0","id":42,"method":"session/request_permission","params":{"sessionId":"s","toolCall":{"toolCallId":"t","title":"ls","kind":"execute","rawInput":{"command":"ls -l"}},"options":[{"optionId":"yes","name":"Allow","kind":"allow_once"},{"optionId":"no","name":"Reject","kind":"reject_once"}]}}'
read -r reply
printf '%s\n' "$reply" > "$HOME/reply"
printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"done"}}}}' '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}'`
			}
			script := `if [ "$1" = plugins ]; then printf '%s\n' '[{"name":"ryoku-oni","status":"enabled","source":"user"}]'; exit; fi
read -r init
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'
read -r new
printf '%s\n' "$new" > "$HOME/new"
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s"}}'
read -r prompt
printf '%s\n' "$prompt" > "$HOME/prompt"
[ -s AGENTS.md ] && : > "$HOME/agents"
` + turn + "\n"
			home := unshieldedFixture(t, "hermes", script)
			if permission {
				// the person answers the harness's question through the broker
				sc := &answeringScreen{verdict: wire.VerdictOnce}
				b, err := approve.New(approve.Options{Presenter: sc, RulesPath: filepath.Join(home, "rules.json")})
				if err != nil {
					t.Fatal(err)
				}
				sc.b = b
				answer, err := New(Deps{Broker: b}).Ask(context.Background(), "hello")
				if err != nil || answer != "done" {
					t.Fatalf("answer=%q err=%v", answer, err)
				}
				reply, _ := os.ReadFile(filepath.Join(home, "reply"))
				if !strings.Contains(string(reply), `"optionId":"yes"`) || !strings.Contains(string(reply), `"id":42`) {
					t.Fatalf("reply %s", reply)
				}
				shown := sc.seen()
				if len(shown) != 1 || shown[0].Kind != approve.KindAgent || shown[0].Title != "Hermes wants to run a command." || shown[0].Subject != "ls -l" {
					t.Fatalf("shown %+v", shown)
				}
				// without a way to ask, the request is cancelled, never granted
				if answer, err := New(Deps{}).Ask(context.Background(), "hello"); err != nil || answer != "done" {
					t.Fatalf("answer=%q err=%v", answer, err)
				}
				reply, _ = os.ReadFile(filepath.Join(home, "reply"))
				if !strings.Contains(string(reply), `"outcome":"cancelled"`) {
					t.Fatalf("reply without a broker %s", reply)
				}
				return
			}
			answer, err := New(Deps{}).Ask(context.Background(), "hello")
			if err != nil || answer != "done" {
				t.Fatalf("answer=%q err=%v", answer, err)
			}
			prompt, err := os.ReadFile(filepath.Join(home, "prompt"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(prompt), "You are Oni") || !strings.Contains(string(prompt), "hello") {
				t.Fatalf("an ACP harness must get the persona from its workspace, not its prompt: %s", prompt)
			}
			if _, err := os.Stat(filepath.Join(home, "agents")); err != nil {
				t.Fatal("the ACP workspace has no AGENTS.md")
			}
			newSession, err := os.ReadFile(filepath.Join(home, "new"))
			if err != nil || strings.Contains(string(newSession), home) {
				t.Fatalf("the ACP session must start in a fresh workspace, not the home: %s", newSession)
			}
		})
	}
}

func TestAssistantSelectionAndFailures(t *testing.T) {
	home := unshieldedFixture(t, "omp", "exit 1\n")
	a := New(Deps{})
	_, err := a.Ask(context.Background(), "hello")
	if err == nil || !strings.Contains(err.Error(), "could not complete") {
		t.Fatalf("failed process: %v", err)
	}
	settingsFile := filepath.Join(home, "config", "ryoku", "shell.json")
	for _, content := range []string{`{}`, `{"oni":{"harness":"unknown","shield":false}}`, `{"oni":{"harness":"pi","shield":false}}`} {
		if err := os.WriteFile(settingsFile, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Ask(context.Background(), "hello"); err == nil {
			t.Fatalf("accepted %s", content)
		}
	}
	if _, err := harness.Answer(harness.Record{ID: "claude"}, []byte(`{"type":"result","result":"done","permission_denials":[{}]}`)); err == nil {
		t.Fatal("accepted denied permission")
	}
	for _, output := range []string{"", `{}`, `{"type":"turn.failed"}`} {
		if _, err := harness.Answer(harness.Record{ID: "codex"}, []byte(output)); err == nil {
			t.Fatalf("accepted %q", output)
		}
	}
}

func TestAssistantWorkspaceIsRemoved(t *testing.T) {
	home := unshieldedFixture(t, "omp", `pwd > "$HOME/cwd"
printf '%s\n' '{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}'
`)
	if _, err := New(Deps{}).Ask(context.Background(), "hello"); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.ReadFile(filepath.Join(home, "cwd"))
	if err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(string(cwd))
	if !strings.HasPrefix(dir, os.Getenv("XDG_RUNTIME_DIR")+"/") {
		t.Fatalf("the ask ran in %s, outside the runtime directory", dir)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the ask's workspace %s was left behind", dir)
	}
}

func TestAssistantHermesConnectionRequiresEnabledPlugin(t *testing.T) {
	home := unshieldedFixture(t, "hermes", `printf '%s\n' '[{"name":"ryoku-oni","status":"enabled","source":"user"}]'`)
	status := func() wire.Harness {
		t.Helper()
		list, err := harness.Harnesses()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range list.Harnesses {
			if s.ID == "hermes" {
				return s
			}
		}
		t.Fatal("missing Hermes status")
		return wire.Harness{}
	}
	if s := status(); s.Connected != wire.ConnectedYes {
		t.Fatalf("enabled: %+v", s)
	}
	bin := filepath.Join(home, "bin", "hermes")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' '[{\"name\":\"ryoku-oni\",\"status\":\"disabled\",\"source\":\"user\"}]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Connected != wire.ConnectedPartial || !strings.Contains(s.Note, "plugins enable") {
		t.Fatalf("disabled: %+v", s)
	}
	if _, err := New(Deps{}).Ask(context.Background(), "hello"); err == nil || !strings.Contains(err.Error(), "plugins enable") {
		t.Fatalf("disabled: %v", err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' '[{\"name\":\"ryoku-oni\",\"status\":\"enabled\",\"source\":\"user\"}]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".hermes", "plugins", "ryoku-oni", "plugin.yaml"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Connected != wire.ConnectedConflict {
		t.Fatalf("tampered: %+v", s)
	}
}

func TestAssistantAnswerPiRealMessageShapes(t *testing.T) {
	stream := `{"type":"session","version":3}
{"type":"message_start","message":{"role":"system","content":"system instructions"}}
{"type":"message_end","message":{"role":"system","content":"system instructions"}}
{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"Report memory"}]}}
{"type":"message_end","message":{"role":"custom","content":"hook guidance"}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"toolCall","id":"call-1","name":"bash","arguments":{"command":"ryoni tool system memory"}}],"stopReason":"toolUse"}}
{"type":"message_end","message":{"role":"toolResult","content":[{"type":"text","text":"8388608000"}]}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Fixture Oni answer: 8388608000 bytes total memory."}],"stopReason":"stop"}}
{"type":"agent_settled","aborted":false}
`
	answer, err := harness.Answer(harness.Record{ID: "pi"}, []byte(stream))
	if err != nil || answer != "Fixture Oni answer: 8388608000 bytes total memory." {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
}

// answeringScreen answers every approval it is shown with verdict.
type answeringScreen struct {
	b       *approve.Broker
	verdict string
	mu      sync.Mutex
	shown   []wire.Approval
}

func (s *answeringScreen) Show(a wire.Approval) error {
	s.mu.Lock()
	s.shown = append(s.shown, a)
	s.mu.Unlock()
	go func() { _ = s.b.Answer(a.ID, s.verdict) }()
	return nil
}

func (s *answeringScreen) End(string) {}

func (s *answeringScreen) seen() []wire.Approval {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]wire.Approval(nil), s.shown...)
}
