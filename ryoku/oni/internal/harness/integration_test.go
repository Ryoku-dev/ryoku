package harness

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/wire"
)

func builtin(t *testing.T, id string) Record {
	t.Helper()
	for _, r := range Defaults() {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no built-in %s", id)
	return Record{}
}

func files(t *testing.T, id, home string) []ManagedFile {
	t.Helper()
	rec := builtin(t, id)
	return DriverFor(rec).Files(rec, home)
}

func statusOf(t *testing.T, id string) wire.Harness {
	t.Helper()
	h, err := Status(id)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func mustConnect(t *testing.T, id string) {
	t.Helper()
	if err := Connect(id, Deps{}); err != nil {
		t.Fatalf("connect %s: %v", id, err)
	}
}

// aclFixture is a Linux little-endian POSIX ACL xattr whose named user entry
// makes it an extended access ACL.
func aclFixture() []byte {
	acl := make([]byte, 4+5*8)
	binary.LittleEndian.PutUint32(acl, 2)
	for i, entry := range []struct {
		tag, perm uint16
		id        uint32
	}{
		{1, 6, ^uint32(0)}, {2, 4, uint32(os.Getuid()) + 1}, {4, 0, ^uint32(0)},
		{16, 4, ^uint32(0)}, {32, 0, ^uint32(0)},
	} {
		binary.LittleEndian.PutUint16(acl[4+i*8:], entry.tag)
		binary.LittleEndian.PutUint16(acl[6+i*8:], entry.perm)
		binary.LittleEndian.PutUint32(acl[8+i*8:], entry.id)
	}
	return acl
}

func setACL(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Setxattr(path, "system.posix_acl_access", aclFixture(), 0); err != nil {
		if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
			t.Skipf("filesystem does not support ACLs: %v", err)
		}
		t.Fatal(err)
	}
}

func TestConnectDisconnectPreservesUserData(t *testing.T) {
	home := harnesstest.Home(t)
	config := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`{"model":"mine","apiKey":"private"}`), 0600); err != nil {
		t.Fatal(err)
	}
	ids := []string{"omp", "pi", "claude", "hermes"}
	for _, id := range ids {
		for range 2 {
			mustConnect(t, id)
		}
	}
	list, err := Harnesses()
	if err != nil {
		t.Fatal(err)
	}
	// Codex was not connected; Hermes waits for its plugin to be enabled.
	want := map[string]string{"omp": wire.ConnectedYes, "pi": wire.ConnectedYes, "claude": wire.ConnectedYes, "codex": wire.ConnectedNo, "hermes": wire.ConnectedPartial}
	for _, s := range list.Harnesses {
		if !s.Installed {
			t.Errorf("%s not detected", s.ID)
		}
		if s.Connected != want[s.ID] {
			t.Errorf("%s: connected %q, want %q (%s)", s.ID, s.Connected, want[s.ID], s.Note)
		}
	}
	for _, id := range ids {
		for range 2 {
			if err := Disconnect(id, Deps{}); err != nil {
				t.Fatalf("disconnect %s: %v", id, err)
			}
		}
		for _, f := range files(t, id, home) {
			if f.entry != nil {
				continue
			}
			if _, err := os.Lstat(f.Path); !os.IsNotExist(err) {
				t.Errorf("integration still exists: %s", f.Path)
			}
		}
	}
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var got, kept any
	if json.Unmarshal(data, &got) != nil || json.Unmarshal([]byte(`{"model":"mine","apiKey":"private"}`), &kept) != nil {
		t.Fatal("invalid user settings")
	}
	if !reflect.DeepEqual(got, kept) {
		t.Fatalf("user settings changed: %q", data)
	}
}

func TestConnectPreservesConflictingAndModifiedFiles(t *testing.T) {
	home := harnesstest.Home(t)
	fs := files(t, "omp", home)
	if err := os.MkdirAll(filepath.Dir(fs[1].Path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fs[1].Path, []byte("user hook"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Connect("omp", Deps{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting hook accepted: %v", err)
	}
	if _, err := os.Lstat(fs[0].Path); !os.IsNotExist(err) {
		t.Fatal("partially installed despite conflict")
	}
	if err := os.Remove(fs[1].Path); err != nil {
		t.Fatal(err)
	}
	mustConnect(t, "omp")
	if err := os.WriteFile(fs[0].Path, []byte("user edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Disconnect("omp", Deps{}); err == nil {
		t.Fatal("modified skill removed")
	}
	data, err := os.ReadFile(fs[0].Path)
	if err != nil || string(data) != "user edits" {
		t.Fatalf("skill modified: %q %v", data, err)
	}
	// The edited skill stays and is reported; the hook still as Oni wrote
	// it goes all the same.
	if _, err := os.Lstat(fs[1].Path); !os.IsNotExist(err) {
		t.Fatal("an intact hook was left behind because the skill was edited")
	}
	if s := statusOf(t, "omp"); s.Connected != wire.ConnectedConflict {
		t.Fatalf("edited skill reported as %q", s.Connected)
	}
}

func TestConnectRefusesSymlinkAndMissingProgram(t *testing.T) {
	home := harnesstest.Home(t)
	file := files(t, "omp", home)[0].Path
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
	if err := Connect("omp", Deps{}); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := Disconnect("omp", Deps{}); err == nil {
		t.Fatal("removed symlink")
	}
	data, err := os.ReadFile(victim)
	if err != nil || string(data) != "untouched" {
		t.Fatalf("victim changed: %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(home, "bin", "pi")); err != nil {
		t.Fatal(err)
	}
	if err := Connect("pi", Deps{}); err == nil {
		t.Fatal("connected absent program")
	}
}

func TestCodexHookPreservesOtherConfiguration(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	initial := `{"description":"mine","hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"my-hook"}]}],"Stop":[{"hooks":[{"type":"command","command":"other-hook"}]}]}}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mustConnect(t, "codex")
	}
	if present, current, err := (hookEntry{codexHook}).state(path); err != nil || !present || !current {
		t.Fatalf("hook not connected: %v", err)
	}
	skill := codexSkill(home)
	data, err := os.ReadFile(skill.Path)
	if err != nil || string(data) != Skill {
		t.Fatalf("private skill missing or incorrect: %v", err)
	}
	for range 2 {
		if err := Disconnect("codex", Deps{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(skill.Path); !os.IsNotExist(err) {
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

func TestOlderIntegrationNeedsRefreshAndCanBeRemoved(t *testing.T) {
	home := harnesstest.Home(t)
	for _, id := range []string{"omp", "codex"} {
		mustConnect(t, id)
		skill := files(t, id, home)[0]
		old := []byte("old Ryoku guidance\n")
		for range 2 {
			if err := os.WriteFile(skill.Path, old, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(skill.Path+receiptSuffix, []byte(integrationDigest(old)), 0600); err != nil {
				t.Fatal(err)
			}
			if s := statusOf(t, id); s.Connected != wire.ConnectedPartial || !strings.Contains(s.Note, "refresh") {
				t.Fatalf("old integration status: %+v", s)
			}
			if err := Connect(id, Deps{}); !errors.Is(err, errIntegrationUpdate) {
				t.Fatalf("connect over an older release: %v", err)
			}
			if _, err := Refresh(id, Deps{}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(skill.Path)
			if err != nil || string(data) != Skill {
				t.Fatalf("refresh did not update: %v", err)
			}
			if s := statusOf(t, id); s.Connected != wire.ConnectedYes {
				t.Fatalf("after refresh: %+v", s)
			}
		}
		if err := os.WriteFile(skill.Path, old, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(skill.Path+receiptSuffix, []byte(integrationDigest(old)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Disconnect(id, Deps{}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{skill.Path, skill.Path + receiptSuffix} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("old integration not removed: %s: %v", path, err)
			}
		}
	}
}

func TestRefreshReplacesAnOlderHookCommand(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"ryoku-oni harness-hook claude"}]}]},"theme":"dark"}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	mustConnect(t, "claude")
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "ryoku-oni harness-hook") || !strings.Contains(string(data), claudeHookCommand) || !strings.Contains(string(data), `"dark"`) {
		t.Fatalf("legacy hook not replaced: %s %v", data, err)
	}
}

func TestReceiptRefusesEditedOrUnownedFiles(t *testing.T) {
	home := harnesstest.Home(t)
	mustConnect(t, "claude")
	skill := files(t, "claude", home)[0]
	if err := os.WriteFile(skill.Path, []byte("user change"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Connect("claude", Deps{}); err == nil {
		t.Fatal("connect accepted a changed file")
	}
	if err := Disconnect("claude", Deps{}); err == nil {
		t.Fatal("disconnect accepted a changed file")
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil || string(data) != "user change" {
		t.Fatal("user file was changed")
	}
	if err := os.Remove(skill.Path + receiptSuffix); err != nil {
		t.Fatal(err)
	}
	if err := Connect("claude", Deps{}); err == nil {
		t.Fatal("accepted file without receipt")
	}
}

func TestConnectRejectsSymlinkedParents(t *testing.T) {
	for _, id := range []string{"omp", "codex"} {
		t.Run(id, func(t *testing.T) {
			home := harnesstest.Home(t)
			outside := t.TempDir()
			dir := map[string]string{"omp": ".omp", "codex": ".codex"}[id]
			if err := os.Symlink(outside, filepath.Join(home, dir)); err != nil {
				t.Fatal(err)
			}
			if err := Connect(id, Deps{}); err == nil {
				t.Fatal("connect followed a symlinked parent")
			}
			if err := Disconnect(id, Deps{}); err == nil {
				t.Fatal("disconnect followed a symlinked parent")
			}
			entries, err := os.ReadDir(outside)
			if err != nil || len(entries) != 0 {
				t.Fatalf("outside directory changed: %v %v", entries, err)
			}
		})
	}
}

func TestDirectoryDescriptorSurvivesParentSwap(t *testing.T) {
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
	f := ManagedFile{Path: filepath.Join(home, "skill"), Content: "guidance"}
	if err := os.WriteFile(f.Path+receiptSuffix, []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installIntegration(f, false, nil); err == nil {
		t.Fatal("accepted conflicting receipt")
	}
	if _, err := os.Lstat(f.Path); !os.IsNotExist(err) {
		t.Fatal("partial skill remains")
	}
	data, err := os.ReadFile(f.Path + receiptSuffix)
	if err != nil || string(data) != "user data" {
		t.Fatal("receipt changed")
	}
}

func TestConnectRollsBackFirstFileOnLaterUpdateConflict(t *testing.T) {
	home := harnesstest.Home(t)
	fs := files(t, "omp", home)
	old := []byte("old hook")
	if err := os.MkdirAll(filepath.Dir(fs[1].Path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fs[1].Path, old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fs[1].Path+receiptSuffix, []byte(integrationDigest(old)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Connect("omp", Deps{}); err == nil {
		t.Fatal("expected update-needed error")
	}
	for _, path := range []string{fs[0].Path, fs[0].Path + receiptSuffix} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("partial install remains at %s", path)
		}
	}
	data, err := os.ReadFile(fs[1].Path)
	if err != nil || !bytes.Equal(data, old) {
		t.Fatal("old hook changed")
	}
}

func TestRemovalPreservesChangedFileAndLeavesNothingBehind(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "skill")
	if err := os.WriteFile(path, []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeIntegrationPath(path, []byte("installed")); err == nil {
		t.Fatal("removed changed file")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "user edit" {
		t.Fatal("changed file was not preserved")
	}
	if err := removeIntegrationPath(path, []byte("user edit")); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("removal left files behind: %v", entries)
	}
}

func TestCodexHooksLeaveNoTemporaryFiles(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(codexHome(home), "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{\"hooks\":{},\"secret\":\"private-value\"}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, connect := range []bool{true, false} {
		if err := (hookEntry{codexHook}).set(path, connect); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(filepath.Dir(path))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				t.Fatalf("temporary file remains after update: %s (%v)", e.Name(), err)
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0644 {
		t.Fatalf("mode not kept: %v %v", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("private-value")) {
		t.Fatalf("user configuration lost: %s: %v", data, err)
	}
}

func TestHookEditRefusesAccessACL(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(codexHome(home), "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"secret\":\"private-value\",\"hooks\":{}}\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	setACL(t, path)
	if err := (hookEntry{codexHook}).set(path, true); err == nil || !strings.Contains(err.Error(), "ACL") {
		t.Fatalf("expected ACL refusal, got %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("configuration changed on refusal: %s: %v", data, err)
	}
	actual := make([]byte, 64)
	n, err := syscall.Getxattr(path, "system.posix_acl_access", actual)
	if err != nil || !bytes.Equal(actual[:n], aclFixture()) {
		t.Fatalf("ACL changed on refusal: %v", err)
	}
}

func TestHookEditRefusesSymlink(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(codexHome(home), "hooks.json")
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
	if err := (hookEntry{codexHook}).set(path, true); err == nil {
		t.Fatal("expected the symlink to be refused")
	}
	if data, err := os.ReadFile(target); err != nil || !bytes.Equal(data, original) {
		t.Fatalf("symlink target changed: %s: %v", data, err)
	}
}

func TestOversizedClaudeSettingsArePreserved(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := bytes.Repeat([]byte("x"), (1<<20)+1)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Connect("claude", Deps{}); err == nil {
		t.Fatal("oversized settings accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("oversized settings changed: %v", err)
	}
}

func TestClaudeIntegrationKeepsSettingsAndOrder(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := `{"apiKeyHelper":"secret-command","env":{"TOKEN":"private"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"echo existing"}]}],"Stop":[{"hooks":[{"type":"command","command":"echo stop"}]}]},"zeta":1e400}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mustConnect(t, "claude")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "echo existing") || !strings.Contains(text, "echo stop") || !strings.Contains(text, claudeHookCommand) || !strings.Contains(text, "1e400") {
		t.Fatalf("connect lost settings: %s", text)
	}
	if strings.Index(text, "apiKeyHelper") > strings.Index(text, `"env"`) || strings.Index(text, `"hooks"`) > strings.Index(text, `"zeta"`) {
		t.Fatalf("connect reordered keys: %s", text)
	}
	if strings.Count(text, claudeHookCommand) != 1 {
		t.Fatal("hook added twice")
	}
	if err := Disconnect("claude", Deps{}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), claudeHookCommand) || !strings.Contains(string(data), "echo existing") || !strings.Contains(string(data), "private") {
		t.Fatalf("disconnect changed unrelated settings: %s", data)
	}
}

func TestClaudeCustomConfigAndEditedHook(t *testing.T) {
	home := harnesstest.Home(t)
	custom := filepath.Join(home, "custom")
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	mustConnect(t, "claude")
	skill := filepath.Join(custom, "skills", "ryoku-oni", "SKILL.md")
	if _, err := os.Stat(skill); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(custom, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(data, []byte(`"type": "command"`), []byte(`"type": "command", "timeout": 3`), 1)
	if bytes.Equal(changed, data) {
		t.Fatalf("fixture did not apply: %s", data)
	}
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Disconnect("claude", Deps{}); err == nil {
		t.Fatal("edited hook accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, changed) {
		t.Fatalf("edited settings not preserved: %v", err)
	}
	if _, err := os.Lstat(skill); !os.IsNotExist(err) {
		t.Fatal("an intact skill was left behind because the hook was edited", err)
	}
}

func TestClaudeMalformedOrACLSettingsPreserved(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{`, `{"hooks":null}`, `{"hooks":{"UserPromptSubmit":{}}}`, `[]`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Connect("claude", Deps{}); err == nil {
			t.Fatalf("accepted %s", bad)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != bad {
			t.Fatalf("settings changed: %v", err)
		}
		if err := Disconnect("claude", Deps{}); err == nil {
			t.Fatalf("disconnect accepted %s", bad)
		}
	}
	original := []byte(`{"env":{"TOKEN":"private"}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	setACL(t, path)
	if err := Connect("claude", Deps{}); err == nil {
		t.Fatal("accepted settings with an access ACL")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("ACL-bearing settings changed: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Fatalf("temporary file remains: %s", e.Name())
		}
	}
	if _, err := os.Stat(files(t, "claude", home)[0].Path); !os.IsNotExist(err) {
		t.Fatal("the skill stayed after the refused connect")
	}
}

func TestHermesConnectNeedsActivationAndLeavesConfig(t *testing.T) {
	home := harnesstest.Home(t)
	path := filepath.Join(home, ".hermes", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("plugins:\n  enabled: [other]\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	mustConnect(t, "hermes")
	if s := statusOf(t, "hermes"); s.Connected != wire.ConnectedPartial || !strings.Contains(s.Note, "hermes plugins enable ryoku-oni") {
		t.Fatalf("activation falsely claimed: %+v", s)
	}
	if err := Connected(t.Context(), builtin(t, "hermes")); err == nil || !strings.Contains(err.Error(), "plugins enable") {
		t.Fatalf("an inactive plugin passed: %v", err)
	}
	if err := Disconnect("hermes", Deps{}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("Hermes config changed: %v", err)
	}
}

func TestHermesProfileAndExistingPlugin(t *testing.T) {
	home := harnesstest.Home(t)
	profile := filepath.Join(t.TempDir(), "profile")
	t.Setenv("HERMES_HOME", profile)
	fs := files(t, "hermes", home)
	if !strings.HasPrefix(fs[0].Path, profile+string(filepath.Separator)) {
		t.Fatalf("plugin is outside the selected profile: %s", fs[0].Path)
	}
	if err := os.MkdirAll(filepath.Dir(fs[1].Path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fs[1].Path, []byte("user plugin"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Connect("hermes", Deps{}); err == nil {
		t.Fatal("connect overwrote an existing plugin")
	}
	if got, err := os.ReadFile(fs[1].Path); err != nil || string(got) != "user plugin" {
		t.Fatalf("user plugin changed: %q, %v", got, err)
	}
	if _, err := os.Stat(fs[0].Path); !os.IsNotExist(err) {
		t.Fatalf("partial installation left behind: %v", err)
	}
}
