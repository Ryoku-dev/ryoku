package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
)

// hookHome is an isolated harness home with a runtime directory nothing
// serves and a throwaway project as the working directory, so the hook's
// prowl indexing stays out of the source tree.
func hookHome(t *testing.T) (home, runtime string) {
	t.Helper()
	home = harnesstest.Home(t)
	runtime = shortDir(t)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	if err := os.WriteFile(filepath.Join(home, "bin", "prowl"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_PROWL", "")
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	return home, runtime
}

// panicReader proves the hook never reads the prompt a harness pipes in.
type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("the hook read the prompt") }

func runHook(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(append([]string{"harness-hook"}, args...), panicReader{}, &out, &errOut); code != 0 {
		t.Fatalf("harness-hook exit %d: %s", code, errOut.String())
	}
	return out.String()
}

type hookReply struct {
	Hook struct {
		Event   string `json:"hookEventName"`
		Context string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func TestCodexHookNeedsOniOnAndAnIntactIntegration(t *testing.T) {
	home, runtime := hookHome(t)
	skill := filepath.Join(home, ".codex", "ryoku-oni", "skill", "SKILL.md")
	harnesstest.Settings(t, home, map[string]any{"on": true})
	if got := runHook(t); strings.TrimSpace(got) != "{}" {
		t.Fatalf("a disconnected Codex got context: %q", got)
	}
	if err := harness.Connect("codex", harness.Deps{}); err != nil {
		t.Fatal(err)
	}
	var reply hookReply
	if err := json.Unmarshal([]byte(runHook(t)), &reply); err != nil || reply.Hook.Event != "UserPromptSubmit" ||
		!strings.Contains(reply.Hook.Context, skill) || !strings.Contains(reply.Hook.Context, "`ryoni context`") {
		t.Fatalf("connected Codex hook: %+v, %v", reply, err)
	}
	harnesstest.Settings(t, home, map[string]any{"on": false})
	if got := runHook(t); strings.TrimSpace(got) != "{}" {
		t.Fatalf("Oni off still gave context: %q", got)
	}
	harnesstest.Settings(t, home, map[string]any{"on": true})
	if err := os.Remove(skill); err != nil {
		t.Fatal(err)
	}
	if got := runHook(t); strings.TrimSpace(got) != "{}" {
		t.Fatalf("a broken integration still gave context: %q", got)
	}
	noDaemonTouched(t, runtime)
}

func TestClaudeHookNeedsOniOnAndAnIntactIntegration(t *testing.T) {
	home, runtime := hookHome(t)
	skill := filepath.Join(home, ".claude", "skills", "ryoku-oni", "SKILL.md")
	harnesstest.Settings(t, home, map[string]any{"on": true})
	if got := runHook(t, "claude"); got != "" {
		t.Fatalf("a disconnected Claude Code got %q", got)
	}
	if err := harness.Connect("claude", harness.Deps{}); err != nil {
		t.Fatal(err)
	}
	var reply hookReply
	if err := json.Unmarshal([]byte(runHook(t, "claude")), &reply); err != nil || reply.Hook.Event != "UserPromptSubmit" ||
		!strings.Contains(reply.Hook.Context, skill) || !strings.Contains(reply.Hook.Context, "`ryoni context`") {
		t.Fatalf("connected Claude Code hook: %+v, %v", reply, err)
	}
	harnesstest.Settings(t, home, map[string]any{"on": false})
	if got := runHook(t, "claude"); got != "" {
		t.Fatalf("Oni off still gave %q", got)
	}
	harnesstest.Settings(t, home, map[string]any{"on": true})
	if err := os.WriteFile(skill, []byte("changed by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runHook(t, "claude"); got != "" {
		t.Fatalf("a changed skill still gave %q", got)
	}
	noDaemonTouched(t, runtime)
}

func TestSkillAndVersionRunLocally(t *testing.T) {
	runtime := isolate(t)
	code, stdout, _ := ryoni(t, "", "skill")
	if code != 0 || stdout != harness.Skill || !strings.Contains(stdout, "ryoni") {
		t.Fatalf("skill: exit %d", code)
	}
	code, stdout, _ = ryoni(t, "", "version")
	if code != 0 || !strings.HasPrefix(stdout, "ryoni ") || strings.Count(stdout, "\n") != 1 {
		t.Fatalf("version printed %q (exit %d)", stdout, code)
	}
	noDaemonTouched(t, runtime)
}
