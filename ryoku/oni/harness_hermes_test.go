package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHermesIntegrationPreservesConfiguration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERMES_HOME", "")
	config := filepath.Join(home, ".hermes", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("model: private-model\nplugins:\n  enabled: [another-plugin]\n")
	if err := os.WriteFile(config, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetHermesIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	if present, err := HermesIntegrationState(home); err != nil || !present {
		t.Fatalf("installed state = %v, %v", present, err)
	}
	if err := SetHermesIntegration(home, false); err != nil {
		t.Fatal(err)
	}
	if present, err := HermesIntegrationState(home); err != nil || present {
		t.Fatalf("removed state = %v, %v", present, err)
	}
	got, err := os.ReadFile(config)
	if err != nil || string(got) != string(original) {
		t.Fatalf("configuration changed: %q, %v", got, err)
	}
}

func TestHermesIntegrationRespectsProfileAndConflicts(t *testing.T) {
	home := t.TempDir()
	profile := filepath.Join(t.TempDir(), "profile")
	t.Setenv("HERMES_HOME", profile)
	files := HermesIntegrationFiles(home)
	if !strings.HasPrefix(files[0].path, profile+string(filepath.Separator)) {
		t.Fatalf("plugin is outside selected profile: %s", files[0].path)
	}
	if err := os.MkdirAll(filepath.Dir(files[1].path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[1].path, []byte("user plugin"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetHermesIntegration(home, true); err == nil {
		t.Fatal("connection overwrote an existing plugin")
	}
	got, err := os.ReadFile(files[1].path)
	if err != nil || string(got) != "user plugin" {
		t.Fatalf("user plugin changed: %q, %v", got, err)
	}
	if _, err := os.Stat(files[0].path); !os.IsNotExist(err) {
		t.Fatalf("partial installation left behind: %v", err)
	}
}

func TestHermesPluginRegistersPrivateContextAndSkill(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	home := t.TempDir()
	t.Setenv("HERMES_HOME", "")
	if err := SetHermesIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	plugin := HermesIntegrationFiles(home)[1].path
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
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("plugin execution failed: %v\n%s", err, out)
	}
}

func TestHermesDisconnectPreservesEditedPlugin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERMES_HOME", "")
	if err := SetHermesIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	file := HermesIntegrationFiles(home)[1].path
	if err := os.WriteFile(file, []byte("local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetHermesIntegration(home, false); err == nil {
		t.Fatal("disconnect accepted edited plugin")
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "local edits" {
		t.Fatalf("edited plugin changed: %q, %v", got, err)
	}
}
