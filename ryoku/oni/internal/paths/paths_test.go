package paths

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func isolate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	for _, name := range []string{"XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	if err := os.Mkdir(filepath.Join(root, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestPathsFollowXDGAndFallBackToHome(t *testing.T) {
	root := isolate(t)
	home := filepath.Join(root, "home")
	for got, want := range map[string]string{
		Requests():   filepath.Join(home, ".local/state/ryoku/oni/requests.jsonl"),
		Ledger():     filepath.Join(home, ".local/state/ryoku/oni/gate/ledger.db"),
		KuraDB():     filepath.Join(home, ".local/share/ryoku/oni/kura/kura.db"),
		GateConfig(): filepath.Join(home, ".config/ryoku/oni/gate.json"),
		ShellJSON():  filepath.Join(home, ".config/ryoku/shell.json"),
	} {
		if got != want {
			t.Errorf("fallback path %q, want %q", got, want)
		}
	}

	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	for got, want := range map[string]string{
		History():       filepath.Join(root, "state/ryoku/oni/history.json"),
		KuraBackup():    filepath.Join(root, "data/ryoku/oni/kura/kura.db.bak"),
		Rules():         filepath.Join(root, "config/ryoku/oni/rules.json"),
		ShellJSON():     filepath.Join(root, "config/ryoku/shell.json"),
		AgentsMD():      filepath.Join(root, "data/ryoku/oni/AGENTS.md"),
		Saved():         filepath.Join(root, "state/ryoku/oni/saved"),
		ProwlProjects(): filepath.Join(root, "state/ryoku/oni/prowl-projects.json"),
	} {
		if got != want {
			t.Errorf("XDG path %q, want %q", got, want)
		}
	}

	t.Setenv("XDG_CONFIG_HOME", "relative/config")
	if got, want := ShellJSON(), filepath.Join(home, ".config/ryoku/shell.json"); got != want {
		t.Errorf("a relative XDG_CONFIG_HOME was used: %q, want %q", got, want)
	}
}

func TestEnsureCreatesPrivateDirectories(t *testing.T) {
	root := isolate(t)
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	if err := os.MkdirAll(filepath.Join(root, "config/ryoku/oni"), 0o755); err != nil {
		t.Fatal(err)
	}
	state, err := EnsureState()
	if err != nil {
		t.Fatal(err)
	}
	data, err := EnsureData()
	if err != nil {
		t.Fatal(err)
	}
	config, err := EnsureConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{state, GateState(), Saved(), data, KuraDir(), config} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %04o, want 0700", dir, info.Mode().Perm())
		}
	}
	parent, err := os.Stat(filepath.Dir(state))
	if err != nil {
		t.Fatal(err)
	}
	if parent.Mode().Perm() != 0o755 {
		t.Errorf("the shared parent %s has mode %04o, want 0755", filepath.Dir(state), parent.Mode().Perm())
	}
}

func TestRuntimeSocketsLiveInThePrivateRuntimeDirectory(t *testing.T) {
	root := isolate(t)
	dir, err := Runtime()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(root, "run", "onid") {
		t.Fatalf("Runtime = %q", dir)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("runtime directory mode: %v, %v", info, err)
	}
	for _, get := range []func() (string, error){StartSocket, Lock, AgentSocket, ControlSocket, KuraLinkSocket, KuraAdminSocket, Captures} {
		path, err := get()
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(path) != dir {
			t.Errorf("%s is outside the runtime directory", path)
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := AgentSocket(); err == nil {
		t.Fatal("a runtime directory other users can enter was accepted")
	}
}
