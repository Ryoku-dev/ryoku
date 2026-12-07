package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
)

func TestHermesPluginRegistersPrivateContextAndSkill(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	home := harnesstest.Home(t)
	t.Setenv("PATH", filepath.Dir(python)+string(os.PathListSeparator)+os.Getenv("PATH"))
	mustConnect(t, "hermes")
	plugin := files(t, "hermes", home)[1].Path
	program := `import os, runpy, sys
from pathlib import Path
class Context:
    def register_skill(self, name, path):
        assert name == "ryoku-oni" and Path(path).is_file()
        self.skill = path
    def register_hook(self, name, callback):
        assert name == "pre_llm_call"
        self.callback = callback
ctx = Context()
plugin = runpy.run_path(sys.argv[1])
plugin["register"](ctx)
config = Path(os.environ["XDG_CONFIG_HOME"]) / "ryoku" / "shell.json"
config.parent.mkdir(parents=True)
assert ctx.callback() is None
for value in ('{}', '{"oni":{"on":false}}', '{"oni":{"on":1}}', 'invalid', ' ' * (1024 * 1024 + 1)):
    config.write_text(value)
    assert ctx.callback() is None
config.write_text('{"oni":{"on":true}}')
result = ctx.callback(user_message="secret prompt", model="private model", credentials="secret token")
assert set(result) == {"context"}
assert "ryoku-oni:ryoku-oni" in result["context"]
assert all(secret not in result["context"] for secret in ("secret prompt", "private model", "secret token"))
config.write_text('{"oni":{"on":false}}')
assert ctx.callback() is None
config.write_text('{"oni":{"on":true}}')
Path(sys.argv[1]).unlink()
assert ctx.callback() is None
empty = Context()
plugin["register"](empty)
assert not hasattr(empty, "callback") and not hasattr(empty, "skill")
`
	cmd := exec.Command(python, "-I", "-c", program, plugin)
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("plugin execution failed: %v\n%s", err, out)
	}
}

func TestRunArgsFillTheChosenModel(t *testing.T) {
	cases := []struct {
		id   string
		sel  Selection
		want []string
	}{
		{"omp", Selection{}, []string{"--print", "--mode", "json", "--no-context-files", "--no-session"}},
		{"omp", Selection{Model: "sonnet", Provider: "anthropic", Thinking: "high"}, []string{"--print", "--mode", "json", "--no-context-files", "--no-session", "--model=anthropic/sonnet", "--thinking=high"}},
		{"omp", Selection{Model: "anthropic/sonnet", Provider: "anthropic", Thinking: "auto"}, []string{"--print", "--mode", "json", "--no-context-files", "--no-session", "--model=anthropic/sonnet"}},
		{"claude", Selection{Model: "opus"}, []string{"--print", "--output-format", "json", "--no-session-persistence", "--model", "opus"}},
		{"codex", Selection{Model: "gpt-5"}, []string{"exec", "--skip-git-repo-check", "--json", "--ephemeral", "-", "-c", "model=gpt-5"}},
	}
	for _, c := range cases {
		got, err := RunArgs(builtin(t, c.id), c.sel)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %+v: %q %v", c.id, c.sel, got, err)
		}
	}
	if _, err := RunArgs(builtin(t, "hermes"), Selection{}); err == nil {
		t.Error("Hermes got one-shot arguments although it runs over ACP")
	}
}

func TestCodexGateModelNeedsTheWiredProfile(t *testing.T) {
	rec := builtin(t, "codex")
	gate := Selection{Model: "oni/fast", Provider: "oni"}
	if _, err := RunArgs(rec, gate); err == nil {
		t.Fatal("a Gate model ran on an unwired Codex")
	}
	rec.Wired = true
	got, err := RunArgs(rec, gate)
	want := []string{"exec", "--profile", "oni", "--skip-git-repo-check", "--json", "--ephemeral", "-", "-c", "model=oni/fast"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestSessionPointsOneRunAtTheGate(t *testing.T) {
	g := Endpoint{URL: "http://127.0.0.1:4102/", Token: "oni-SESSION", Routes: []string{"fast"}}
	if env := DriverFor(builtin(t, "claude")).SessionEnv(builtin(t, "claude"), g); !slices.Equal(env, []string{"ANTHROPIC_BASE_URL=http://127.0.0.1:4102/s/oni-SESSION"}) {
		t.Errorf("claude env %q", env)
	}
	generic := Record{ID: "tool", Command: "tool", Driver: "made-up"}
	env := DriverFor(generic).SessionEnv(generic, g)
	for _, want := range []string{"OPENAI_BASE_URL=http://127.0.0.1:4102/s/oni-SESSION/v1", "OPENAI_API_KEY=oni-SESSION", "ANTHROPIC_BASE_URL=http://127.0.0.1:4102/s/oni-SESSION", "ANTHROPIC_AUTH_TOKEN=oni-SESSION"} {
		if !slices.Contains(env, want) {
			t.Errorf("generic env lacks %s: %q", want, env)
		}
	}
	args := codexDriver{}.SessionArgs(builtin(t, "codex"), g)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, `model_provider="oni"`) || !strings.Contains(joined, `base_url = "http://127.0.0.1:4102/s/oni-SESSION/v1"`) || !strings.Contains(joined, `wire_api = "responses"`) || !strings.Contains(joined, `model="oni/fast"`) {
		t.Errorf("codex session args %q", args)
	}
	if strings.Contains(joined, "requires_openai_auth") {
		t.Errorf("codex asks for its own sign-in with pass-through off: %q", args)
	}
	g.Passthrough = true
	joined = strings.Join(codexDriver{}.SessionArgs(builtin(t, "codex"), g), " ")
	if !strings.Contains(joined, "requires_openai_auth = true") || !strings.Contains(joined, `base_url = "http://127.0.0.1:4102/s/oni-SESSION/v1"`) || !strings.Contains(joined, `name = "Oni"`) {
		t.Errorf("codex session args with pass-through %q", joined)
	}
	for _, never := range []string{`name = "OpenAI"`, "env_key", "experimental_bearer_token", "chatgpt_base_url", "openai_base_url", "supports_websockets"} {
		if strings.Contains(joined, never) {
			t.Errorf("codex session args carry %s: %q", never, joined)
		}
	}
}

func TestUnknownDriverBehavesAsGeneric(t *testing.T) {
	rec := Record{ID: "claude", Command: "claude", Driver: "made-up", RunArgs: []string{"run"}, ModelArgs: []string{"-m", "{model}"}}
	if DriverFor(rec).Name() != DriverGeneric {
		t.Fatalf("driver %s", DriverFor(rec).Name())
	}
	args, err := RunArgs(rec, Selection{Model: "m"})
	if err != nil || !slices.Equal(args, []string{"run", "-m", "m"}) {
		t.Fatalf("args %q %v", args, err)
	}
	if answer, err := Answer(rec, []byte("  plain text\n")); err != nil || answer != "plain text" {
		t.Fatalf("answer %q %v", answer, err)
	}
	if DriverFor(rec).WireState(rec, t.TempDir()) != "unsupported" {
		t.Fatal("a generic harness claims Gate wiring")
	}
}

func TestAnswerParsers(t *testing.T) {
	stream := `{"type":"session","version":3}
{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"Report memory"}]}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"toolCall","id":"call-1","name":"bash","arguments":{}}],"stopReason":"toolUse"}}
{"type":"message_end","message":{"role":"toolResult","content":[{"type":"text","text":"8388608000"}]}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"8388608000 bytes total memory."}],"stopReason":"stop"}}
`
	if got, err := Answer(builtin(t, "pi"), []byte(stream)); err != nil || got != "8388608000 bytes total memory." {
		t.Errorf("pi: %q %v", got, err)
	}
	if _, err := Answer(builtin(t, "omp"), []byte(`{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error"}}`)); err == nil {
		t.Error("omp error stop accepted")
	}
	if got, err := Answer(builtin(t, "codex"), []byte(`{"type":"item.completed","item":{"type":"agent_message","text":" done "}}`)); err != nil || got != "done" {
		t.Errorf("codex: %q %v", got, err)
	}
	for _, bad := range []string{"", "{}", `{"type":"turn.failed"}`, "not json"} {
		if _, err := Answer(builtin(t, "codex"), []byte(bad)); err == nil {
			t.Errorf("codex accepted %q", bad)
		}
	}
	if _, err := Answer(builtin(t, "claude"), []byte(`{"type":"result","result":"done","permission_denials":[{}]}`)); err == nil {
		t.Error("claude permission denial accepted")
	}
}

func TestSplitCommandLine(t *testing.T) {
	got, err := splitCommandLine(`tool --list "two words" 'single "q"' a\ b ""`)
	want := []string{"tool", "--list", "two words", `single "q"`, "a b", ""}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := splitCommandLine(`tool "open`); err == nil {
		t.Fatal("unclosed quote accepted")
	}
}

func TestModelCommandReadsTablesAndJSON(t *testing.T) {
	dir := t.TempDir()
	table := filepath.Join(dir, "table")
	if err := os.WriteFile(table, []byte("#!/bin/sh\nprintf 'provider  model     context\\noni       oni/auto  128K\\nanthropic sonnet    200K\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	opts, err := runModelCommand(t.Context(), `"`+table+`" --list`)
	if err != nil || len(opts) != 2 || opts[0].ID != "oni/oni/auto" || opts[1].ID != "anthropic/sonnet" || opts[1].Provider != "anthropic" {
		t.Fatalf("table: %+v %v", opts, err)
	}
	doc := filepath.Join(dir, "doc")
	if err := os.WriteFile(doc, []byte("#!/bin/sh\nprintf '{\"options\":[{\"id\":\"m1\",\"provider\":\"p\"}]}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if opts, err := runModelCommand(t.Context(), doc); err != nil || len(opts) != 1 || opts[0].Name != "m1" {
		t.Fatalf("json: %+v %v", opts, err)
	}
}

func TestHermesModelsReadProvidersAndCurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	config := "model:\n  provider: nous\n  default: hermes-4\nproviders:\n  # oni:begin\n  oni:\n    name: \"Oni\"\n    models:\n      - \"oni/auto\"\n  # oni:end\n  local:\n    models:\n      - qwen\nother: 1\n"
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	opts := hermesModels(path)
	var ids []string
	for _, o := range opts {
		ids = append(ids, o.Provider+"/"+o.ID)
	}
	if !slices.Equal(ids, []string{"nous/hermes-4", "oni/oni/auto", "local/qwen"}) {
		t.Fatalf("models %q", ids)
	}
}
