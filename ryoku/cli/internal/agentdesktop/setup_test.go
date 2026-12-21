package agentdesktop

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSetupPrintsBothServersAndWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, h := range harnesses() {
		var out bytes.Buffer
		if err := runSetup([]string{h.name}, &out); err != nil {
			t.Fatalf("%s: %v", h.name, err)
		}
		for _, want := range []string{"ryoku-studio", "ryoku-hub", "studio", "agent", "mcp"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s prints no %q:\n%s", h.name, want, out.String())
			}
		}
	}
	if left, _ := os.ReadDir(home); len(left) != 0 {
		t.Fatalf("printing wrote %v", left)
	}
}

// the help says setup registers every server, not one
func TestHelpSaysSetupRegistersEveryServer(t *testing.T) {
	var out bytes.Buffer
	if err := Run([]string{"help"}, &out); err != nil || !strings.Contains(out.String(), "[--write] register Ryoku's MCP servers with an agent") {
		t.Fatalf("help = %v\n%s", err, out.String())
	}
}

func setupConfig(t *testing.T, path string) map[string]any {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	return config
}

func TestSetupWritesPiAndRyoniProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	pi := filepath.Join(home, ".pi", "agent", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(pi), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pi, []byte(`{"mcpServers":{"mine":{"command":"x"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetup([]string{"pi", "--write"}, &out); err != nil {
		t.Fatal(err)
	}
	servers := setupConfig(t, pi)["mcpServers"].(map[string]any)
	studio := map[string]any{"command": "ryoku-hub", "args": []any{"studio", "mcp"}}
	if servers["mine"] == nil || servers["ryoku"] == nil || !reflect.DeepEqual(servers["ryoku-studio"], studio) {
		t.Fatalf("pi servers = %v", servers)
	}

	// Ryoni's OMP profile is written only once Ryoni made it
	if err := runSetup([]string{"omp-ryoni", "--write"}, &out); err == nil {
		t.Fatal("wrote into a Ryoni profile that is not there")
	}
	if _, err := os.Stat(filepath.Join(home, ".omp")); !os.IsNotExist(err) {
		t.Fatalf("setup made the profile itself: %v", err)
	}
	profile := filepath.Join(home, ".omp", "profiles", "ryoni", "agent")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runSetup([]string{"omp-ryoni", "--write"}, &out); err != nil {
		t.Fatal(err)
	}
	servers = setupConfig(t, filepath.Join(profile, "mcp.json"))["mcpServers"].(map[string]any)
	studio["type"] = "stdio"
	if servers["ryoku"] == nil || !reflect.DeepEqual(servers["ryoku-studio"], studio) {
		t.Fatalf("omp-ryoni servers = %v", servers)
	}
}

func TestSetupCodexAddsWhatIsMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// as an older setup left it
	old := "model = \"x\"\n\n[mcp_servers.ryoku]\ncommand = \"ryoku\"\nargs = [\"agent\", \"mcp\"]\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetup([]string{"codex", "--write"}, &out); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(path)
	if want := old + "\n[mcp_servers.ryoku-studio]\ncommand = \"ryoku-hub\"\nargs = [\"studio\", \"mcp\"]\n"; string(body) != want {
		t.Fatalf("config.toml =\n%s", body)
	}
	out.Reset()
	if err := runSetup([]string{"codex", "--write"}, &out); err != nil || !strings.Contains(out.String(), "already has") {
		t.Fatalf("second run: %q, %v", out.String(), err)
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, body) {
		t.Fatal("a second run changed config.toml")
	}
}

func TestSetupClaudeAddsEachServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	// a stand-in for Claude Code that has ryoku already, from an older setup
	fake := "#!/bin/sh\necho \"$*\" >> '" + log + "'\ncase \"$*\" in *' ryoku -- '*) echo 'ryoku already exists' >&2; exit 1 ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	var out bytes.Buffer
	if err := runSetup([]string{"claude", "--write"}, &out); err == nil || !strings.HasPrefix(err.Error(), "ryoku:") {
		t.Fatalf("the refusal for ryoku was lost: %v", err)
	}
	ran, _ := os.ReadFile(log)
	if string(ran) != "mcp add --scope user ryoku -- ryoku agent mcp\nmcp add --scope user ryoku-studio -- ryoku-hub studio mcp\n" {
		t.Fatalf("claude ran:\n%s", ran)
	}
}

// a harness config can hold keys, so writing into one never opens it to others
func TestSetupKeepsFileModes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	pi := filepath.Join(home, ".pi", "agent", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(pi), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pi, []byte(`{"mcpServers":{"mine":{"command":"x","env":{"KEY":"k"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, name := range []string{"pi", "cursor"} {
		if err := runSetup([]string{name, "--write"}, &out); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{pi, filepath.Join(home, ".cursor", "mcp.json")} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v, %v", path, info.Mode(), err)
		}
	}
	if mine := setupConfig(t, pi)["mcpServers"].(map[string]any)["mine"].(map[string]any); mine["env"] == nil {
		t.Fatalf("pi lost its own server's env: %v", mine)
	}
}

// a server Codex already has some other way is never declared twice: Codex would not load the file
func TestSetupCodexLeavesOtherFormsAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// each config and the one server it lacks, whose block the refusal must give
	for config, missing := range map[string]string{
		"model = \"x\"\n\n[mcp_servers]\nryoku = { command = \"ryoku\", args = [\"agent\", \"mcp\"] }\n":          "ryoku-studio",
		"mcp_servers.ryoku-studio.command = \"ryoku-hub\"\n":                                                      "ryoku",
		"[mcp_servers.\"ryoku\"]\ncommand = \"ryoku\"\n":                                                          "ryoku-studio",
		"[mcp_servers]\nryoku = { command = \"ryoku\" }\n\n[mcp_servers.ryoku-studio]\ncommand = \"ryoku-hub\"\n": "",
	} {
		if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := runSetup([]string{"codex", "--write"}, &out)
		switch {
		case missing == "" && err != nil:
			t.Errorf("%q lacks nothing: %v", config, err)
		case missing != "" && (err == nil || !strings.Contains(err.Error(), "left alone") || !strings.Contains(err.Error(), "[mcp_servers."+missing+"]")):
			t.Errorf("%q: want the %s block, got %v", config, missing, err)
		}
		for _, s := range servers {
			if s.name != missing && err != nil && strings.Contains(err.Error(), "[mcp_servers."+s.name+"]") {
				t.Errorf("%q: asks for %s, which it has", config, s.name)
			}
		}
		if body, _ := os.ReadFile(path); string(body) != config {
			t.Errorf("config.toml changed:\n%s", body)
		}
	}
}
