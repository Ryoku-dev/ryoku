package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

func isolatedHarnessHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"omp", "pi", "codex", "claude", "hermes"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HERMES_HOME", "")
	return home
}

func statusesForTest(t *testing.T) []harnessStatus {
	t.Helper()
	result, err := harnessCommand([]string{"list"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Harnesses []harnessStatus `json:"harnesses"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.Harnesses
}

func TestHarnessConnectDisconnectPreservesUserData(t *testing.T) {
	home := isolatedHarnessHome(t)
	config := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`{"model":"mine","apiKey":"private"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, h := range seedDefinitions() {
		if h.id == "codex" {
			continue
		}
		for range 2 {
			if _, err := harnessCommand([]string{"connect", h.id}); err != nil {
				t.Fatalf("connect %s: %v", h.id, err)
			}
		}
	}
	for _, s := range statusesForTest(t) {
		if !s.Installed {
			t.Errorf("%s not detected", s.ID)
		}
		if s.ID == "codex" {
			if !s.Supported || s.Connected {
				t.Errorf("unexpected Codex status: %+v", s)
			}
		} else if s.ID == "hermes" {
			if !s.Supported || s.Connected || s.Status != "needs_action" {
				t.Errorf("unexpected Hermes status: %+v", s)
			}
		} else if !s.Supported || !s.Connected {
			t.Errorf("not connected: %+v", s)
		}
	}
	for _, h := range seedDefinitions() {
		if h.id == "codex" {
			continue
		}
		for range 2 {
			if _, err := harnessCommand([]string{"disconnect", h.id}); err != nil {
				t.Fatalf("disconnect %s: %v", h.id, err)
			}
		}
		files := harnessFiles(home, h)
		if h.id == "claude" {
			files = []integrationFile{claudeSkillFile(home)}
		} else if h.id == "hermes" {
			files = HermesIntegrationFiles(home)
		}
		for _, f := range files {
			if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
				t.Errorf("integration still exists: %s", f.path)
			}
		}
	}
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if json.Unmarshal(data, &got) != nil || json.Unmarshal([]byte(`{"model":"mine","apiKey":"private"}`), &want) != nil {
		t.Fatal("invalid user settings")
	}
	gotSettings := got.(map[string]any)
	delete(gotSettings, "hooks")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("user settings changed: %q", data)
	}
}

func TestHarnessPreservesConflictingAndModifiedFiles(t *testing.T) {
	home := isolatedHarnessHome(t)
	h := seedDefinitions()[0]
	files := harnessFiles(home, h)
	if err := os.MkdirAll(filepath.Dir(files[1].path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[1].path, []byte("user hook"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", h.id}); err == nil {
		t.Fatal("conflicting hook accepted")
	}
	if _, err := os.Lstat(files[0].path); !os.IsNotExist(err) {
		t.Fatal("partially installed despite conflict")
	}
	if err := os.Remove(files[1].path); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", h.id}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0].path, []byte("user edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"disconnect", h.id}); err == nil {
		t.Fatal("modified skill removed")
	}
	data, err := os.ReadFile(files[0].path)
	if err != nil || string(data) != "user edits" {
		t.Fatalf("skill modified: %q %v", data, err)
	}
	if _, err := os.Stat(files[1].path); err != nil {
		t.Fatal("hook removed on failed disconnect")
	}
}

func TestHarnessRefusesSymlinkAndMissingExecutable(t *testing.T) {
	home := isolatedHarnessHome(t)
	h := seedDefinitions()[0]
	file := harnessFiles(home, h)[0].path
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(home, "user-file")
	if err := os.WriteFile(victim, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, file); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", h.id}); err == nil {
		t.Fatal("accepted symlink")
	}
	if _, err := harnessCommand([]string{"disconnect", h.id}); err == nil {
		t.Fatal("removed symlink")
	}
	data, err := os.ReadFile(victim)
	if err != nil || string(data) != "untouched" {
		t.Fatalf("victim changed: %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(home, "bin", "pi")); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", "pi"}); err == nil {
		t.Fatal("connected absent executable")
	}
}

func TestCodexHookPreservesOtherConfiguration(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := filepath.Join(home, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	initial := `{"description":"mine","hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"my-hook"}]}],"Stop":[{"hooks":[{"type":"command","command":"other-hook"}]}]}}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := harnessCommand([]string{"connect", "codex"}); err != nil {
			t.Fatal(err)
		}
	}
	connected, err := codexHookState(home)
	if err != nil || !connected {
		t.Fatalf("hook not connected: %v", err)
	}
	skill := codexSkillFile(home)
	data, err := os.ReadFile(skill.path)
	if err != nil || string(data) != oniSkill {
		t.Fatalf("private skill missing or incorrect: %v", err)
	}
	for range 2 {
		if _, err := harnessCommand([]string{"disconnect", "codex"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(skill.path); !os.IsNotExist(err) {
		t.Fatalf("private skill not removed: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal([]byte(initial), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("user hooks changed: %s", data)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "ryoku-oni")); !os.IsNotExist(err) {
		t.Fatal("shared skill installed")
	}
}

func TestHarnessReceiptSupportsUpgradesAndOldVersionRemoval(t *testing.T) {
	home := isolatedHarnessHome(t)
	for _, id := range []string{"omp", "codex"} {
		if _, err := harnessCommand([]string{"connect", id}); err != nil {
			t.Fatal(err)
		}
		var skill integrationFile
		if id == "codex" {
			skill = codexSkillFile(home)
		} else {
			skill = harnessFiles(home, seedDefinitions()[0])[0]
		}
		old := []byte("old Ryoku guidance\n")
		for range 2 {
			if err := os.WriteFile(skill.path, old, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(skill.path+".ryoku-receipt", []byte(integrationDigest(old)), 0600); err != nil {
				t.Fatal(err)
			}
			if ok, err := integrationState(skill); err != nil || !ok {
				t.Fatalf("old version is not owned: %v", err)
			}
			for _, status := range statusesForTest(t) {
				if status.ID == id && (status.Status != "update" || status.Connected) {
					t.Fatalf("old integration status: %+v", status)
				}
			}
			if _, err := harnessCommand([]string{"connect", id}); err == nil {
				t.Fatal("in-place upgrade should require disconnect")
			}
			if _, err := harnessCommand([]string{"disconnect", id}); err != nil {
				t.Fatal(err)
			}
			if _, err := harnessCommand([]string{"connect", id}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(skill.path)
			if err != nil || string(data) != oniSkill {
				t.Fatalf("reconnect did not update: %v", err)
			}
		}
		if err := os.WriteFile(skill.path, old, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(skill.path+".ryoku-receipt", []byte(integrationDigest(old)), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := harnessCommand([]string{"disconnect", id}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{skill.path, skill.path + ".ryoku-receipt"} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("old integration not removed: %s: %v", path, err)
			}
		}
	}
}

func TestHarnessReceiptRefusesEditedOrUnownedFiles(t *testing.T) {
	home := isolatedHarnessHome(t)
	if _, err := harnessCommand([]string{"connect", "claude"}); err != nil {
		t.Fatal(err)
	}
	skill := harnessFiles(home, seedDefinitions()[3])[0]
	if err := os.WriteFile(skill.path, []byte("user change"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"connect", "disconnect"} {
		if _, err := harnessCommand([]string{action, "claude"}); err == nil {
			t.Fatalf("%s accepted changed file", action)
		}
	}
	data, err := os.ReadFile(skill.path)
	if err != nil || string(data) != "user change" {
		t.Fatal("user file was changed")
	}
	if err := os.Remove(skill.path + ".ryoku-receipt"); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", "claude"}); err == nil {
		t.Fatal("accepted file without receipt")
	}
}

func TestHarnessRejectsSymlinkedParents(t *testing.T) {
	for _, id := range []string{"omp", "codex"} {
		t.Run(id, func(t *testing.T) {
			home := isolatedHarnessHome(t)
			outside := t.TempDir()
			dir := ".omp"
			if id == "codex" {
				dir = ".codex"
			}
			if err := os.Symlink(outside, filepath.Join(home, dir)); err != nil {
				t.Fatal(err)
			}
			for _, action := range []string{"connect", "disconnect"} {
				if _, err := harnessCommand([]string{action, id}); err == nil {
					t.Fatalf("%s followed a symlinked parent", action)
				}
			}
			entries, err := os.ReadDir(outside)
			if err != nil || len(entries) != 0 {
				t.Fatalf("outside directory changed: %v %v", entries, err)
			}
		})
	}
}

func TestIntegrationDirectoryDescriptorSurvivesParentSwap(t *testing.T) {
	home := t.TempDir()
	parent := filepath.Join(home, "original")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := integrationDir(filepath.Join(parent, "file"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := os.Rename(parent, parent+"-moved"); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, parent); err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Openat(int(dir.Fd()), "file", syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	syscall.Close(fd)
	if _, err := os.Stat(filepath.Join(outside, "file")); !os.IsNotExist(err) {
		t.Fatal("operation escaped through swapped parent")
	}
}

func TestInstallFailurePreservesConflictingReceipt(t *testing.T) {
	home := t.TempDir()
	f := integrationFile{filepath.Join(home, "skill"), "guidance"}
	if err := os.WriteFile(f.path+".ryoku-receipt", []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installIntegration(f, false); err == nil {
		t.Fatal("accepted conflicting receipt")
	}
	if _, err := os.Lstat(f.path); !os.IsNotExist(err) {
		t.Fatal("partial skill remains")
	}
	data, err := os.ReadFile(f.path + ".ryoku-receipt")
	if err != nil || string(data) != "user data" {
		t.Fatal("receipt changed")
	}
}

func TestConnectRollsBackFirstFileOnLaterUpdateConflict(t *testing.T) {
	home := isolatedHarnessHome(t)
	files := harnessFiles(home, seedDefinitions()[0])
	old := []byte("old hook")
	if err := os.MkdirAll(filepath.Dir(files[1].path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[1].path, old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[1].path+".ryoku-receipt", []byte(integrationDigest(old)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", "omp"}); err == nil {
		t.Fatal("expected update-needed error")
	}
	for _, path := range []string{files[0].path, files[0].path + ".ryoku-receipt"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("partial install remains at %s", path)
		}
	}
	data, err := os.ReadFile(files[1].path)
	if err != nil || string(data) != string(old) {
		t.Fatal("old hook changed")
	}
}

func TestRemovalPreservesChangedDestination(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "skill")
	if err := os.WriteFile(path, []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeIntegrationPath(path, []byte("installed")); err == nil {
		t.Fatal("removed changed file")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "user edit" {
		t.Fatal("changed file was not preserved")
	}
}

func TestCodexHooksLeaveNoRecoveryFilesOnSuccess(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := codexHookPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"hooks\":{},\"secret\":\"private-value\"}\n")
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
	for _, connect := range []bool{true, false} {
		if err := setCodexHook(home, connect); err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".ryoku-oni-hooks-*"))
		if err != nil || len(files) != 0 {
			t.Fatalf("recovery files remain after successful update: %v (%v)", files, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("private-value")) {
		t.Fatalf("user configuration lost: %s: %v", data, err)
	}
}

func TestCodexHookRefusesAccessACL(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := codexHookPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"secret\":\"private-value\",\"hooks\":{}}\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	// Linux's little-endian POSIX ACL xattr: owner, named user, group,
	// mask and other. The named entry makes this an extended access ACL.
	acl := make([]byte, 4+5*8)
	binary.LittleEndian.PutUint32(acl, 2)
	for i, entry := range []struct {
		tag, perm uint16
		id        uint32
	}{
		{1, 6, ^uint32(0)}, {2, 4, 12345}, {4, 0, ^uint32(0)},
		{16, 4, ^uint32(0)}, {32, 0, ^uint32(0)},
	} {
		binary.LittleEndian.PutUint16(acl[4+i*8:], entry.tag)
		binary.LittleEndian.PutUint16(acl[6+i*8:], entry.perm)
		binary.LittleEndian.PutUint32(acl[8+i*8:], entry.id)
	}
	if err := syscall.Setxattr(path, "system.posix_acl_access", acl, 0); err != nil {
		if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
			t.Skipf("filesystem does not support ACLs: %v", err)
		}
		t.Fatal(err)
	}
	if err := setCodexHook(home, true); err == nil || !strings.Contains(err.Error(), "ACL") {
		t.Fatalf("expected ACL refusal, got %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("configuration changed on refusal: %s: %v", data, err)
	}
	actual := make([]byte, len(acl))
	n, err := syscall.Getxattr(path, "system.posix_acl_access", actual)
	if err != nil || !bytes.Equal(actual[:n], acl) {
		t.Fatalf("ACL changed on refusal: %v", err)
	}
}

func TestCodexHookRefusesConflictingSymlink(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := codexHookPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "other-hooks.json")
	original := []byte("{\"secret\":\"unchanged\"}\n")
	if err := os.WriteFile(target, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := setCodexHook(home, true); err == nil {
		t.Fatal("expected conflicting symlink to be rejected")
	}
	data, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("symlink target changed: %s: %v", data, err)
	}
}

type forbiddenHookInput struct{}

func (forbiddenHookInput) Read([]byte) (int, error) {
	panic("hook read prompt input")
}

func TestClaudeHookRequiresEnabledCurrentIntegration(t *testing.T) {
	home := isolatedHarnessHome(t)
	config := filepath.Join(home, "config")
	t.Setenv("XDG_CONFIG_HOME", config)
	settings := filepath.Join(config, "ryoku", "shell.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		t.Fatal(err)
	}
	setEnabled := func(on bool) {
		t.Helper()
		value := `{"oni":{"on":false}}`
		if on {
			value = `{"oni":{"on":true}}`
		}
		if err := os.WriteFile(settings, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	invoke := func() string {
		t.Helper()
		var out bytes.Buffer
		if err := run([]string{"harness-hook", "claude"}, forbiddenHookInput{}, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	setEnabled(true)
	if got := invoke(); got != "" {
		t.Fatalf("unconfigured hook emitted %q", got)
	}
	if _, err := harnessCommand([]string{"connect", "claude"}); err != nil {
		t.Fatal(err)
	}
	setEnabled(false)
	if got := invoke(); got != "" {
		t.Fatalf("disabled hook emitted %q", got)
	}
	setEnabled(true)
	var result struct {
		Hook struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(invoke()), &result); err != nil || result.Hook.Event != "UserPromptSubmit" || !strings.Contains(result.Hook.Context, claudeSkillFile(home).path) {
		t.Fatalf("invalid hook output: %+v, %v", result, err)
	}
	if err := os.WriteFile(claudeSkillFile(home).path, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := invoke(); got != "" {
		t.Fatalf("modified skill emitted %q", got)
	}
}

func TestOversizedClaudeSettingsArePreserved(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := bytes.Repeat([]byte("x"), (1<<20)+1)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := harnessCommand([]string{"connect", "claude"}); err == nil {
		t.Fatal("oversized settings accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("oversized settings changed: %v", err)
	}
}

func TestHermesConnectRequiresActivationWithoutChangingConfig(t *testing.T) {
	home := isolatedHarnessHome(t)
	path := filepath.Join(home, ".hermes", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("plugins:\n  enabled: [other]\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := harnessCommand([]string{"connect", "hermes"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Connected bool `json:"connected"`
	}
	if err := json.Unmarshal(data, &response); err != nil || response.Connected {
		t.Fatalf("activation falsely claimed: %s, %v", data, err)
	}
	for _, status := range statusesForTest(t) {
		if status.ID == "hermes" && (status.Status != "needs_action" || status.Connected || !strings.Contains(status.Detail, "hermes plugins enable ryoku-oni")) {
			t.Fatalf("unexpected Hermes status: %+v", status)
		}
	}
	if _, err := harnessCommand([]string{"disconnect", "hermes"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("Hermes config changed: %v", err)
	}
}
