package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestClaudeIntegrationPreservesSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := `{"apiKeyHelper":"secret-command","env":{"TOKEN":"private"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"echo existing"}]}],"Stop":[{"hooks":[{"type":"command","command":"echo stop"}]}]}}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetClaudeIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	residue, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".ryoku-oni-claude-*"))
	if err != nil || len(residue) != 0 {
		t.Fatalf("secret-bearing temporary files remain after connect: %v (%v)", residue, err)
	}
	connected, err := ClaudeIntegrationState(home)
	if err != nil || !connected {
		t.Fatalf("connected=%v: %v", connected, err)
	}
	if err := SetClaudeIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]json.RawMessage
	if err = json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if string(settings["apiKeyHelper"]) != `"secret-command"` || !strings.Contains(string(settings["env"]), "private") {
		t.Fatal("credentials changed")
	}
	if !strings.Contains(string(settings["hooks"]), "echo existing") || !strings.Contains(string(settings["hooks"]), "echo stop") {
		t.Fatal("existing hooks lost")
	}
	if !strings.Contains(string(settings["hooks"]), claudeOniHookCommand) {
		t.Fatal("Claude hook missing")
	}
	if err = SetClaudeIntegration(home, false); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(settings["hooks"]), claudeOniHookCommand) || !strings.Contains(string(settings["hooks"]), "echo existing") || !strings.Contains(string(settings["hooks"]), "echo stop") {
		t.Fatal("disconnect changed unrelated hooks")
	}
	if string(settings["apiKeyHelper"]) != `"secret-command"` || !strings.Contains(string(settings["env"]), "private") {
		t.Fatal("disconnect changed credentials")
	}
	connected, err = ClaudeIntegrationState(home)
	if err != nil || connected {
		t.Fatalf("connected=%v: %v", connected, err)
	}
	residue, err = filepath.Glob(filepath.Join(filepath.Dir(path), ".ryoku-oni-claude-*"))
	if err != nil || len(residue) != 0 {
		t.Fatalf("secret-bearing temporary files remain: %v (%v)", residue, err)
	}
}

func TestClaudeCustomConfigAndConflicts(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(home, "custom")
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	if err := SetClaudeIntegration(home, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(custom, "skills", "ryoku-oni", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(custom, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err = json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	hooks := root["hooks"].(map[string]any)
	group := hooks["UserPromptSubmit"].([]any)[0].(map[string]any)
	group["matcher"] = "changed"
	changed, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err = SetClaudeIntegration(home, false); err == nil {
		t.Fatal("modified hook accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(changed) {
		t.Fatalf("modified settings not preserved: %v", err)
	}
	if _, err = os.Stat(filepath.Join(custom, "skills", "ryoku-oni", "SKILL.md")); err != nil {
		t.Fatal("skill removed on conflict", err)
	}
}

func TestClaudeMalformedSettingsPreserved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{`, `{"hooks":null}`, `{"hooks":{"UserPromptSubmit":{}}}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := SetClaudeIntegration(home, true); err == nil {
			t.Fatalf("accepted %s", bad)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != bad {
			t.Fatalf("settings changed: %v", err)
		}
	}
}

func TestClaudeRejectsAccessACL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"env":{"TOKEN":"private"}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	// Linux POSIX ACL xattrs use a version header followed by tagged entries.
	acl := make([]byte, 4+5*8)
	binary.LittleEndian.PutUint32(acl, 2)
	for i, entry := range []struct {
		tag, perm uint16
		id        uint32
	}{
		{1, 6, ^uint32(0)},
		{2, 4, uint32(os.Getuid()) + 1},
		{4, 0, ^uint32(0)},
		{16, 4, ^uint32(0)},
		{32, 0, ^uint32(0)},
	} {
		offset := 4 + i*8
		binary.LittleEndian.PutUint16(acl[offset:], entry.tag)
		binary.LittleEndian.PutUint16(acl[offset+2:], entry.perm)
		binary.LittleEndian.PutUint32(acl[offset+4:], entry.id)
	}
	if err := syscall.Setxattr(path, "system.posix_acl_access", acl, 0); err != nil {
		if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
			t.Skipf("filesystem does not support POSIX ACLs: %v", err)
		}
		t.Fatal(err)
	}
	if err := SetClaudeIntegration(home, true); err == nil {
		t.Fatal("accepted settings with an access ACL")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(original) {
		t.Fatalf("ACL-bearing settings changed: %v", err)
	}
	residue, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".ryoku-oni-claude-*"))
	if err != nil || len(residue) != 0 {
		t.Fatalf("secret-bearing temporary files remain: %v (%v)", residue, err)
	}
}
