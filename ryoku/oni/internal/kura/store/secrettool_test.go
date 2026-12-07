package store

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSecretTool records its arguments and keeps one secret in its own
// directory, the way secret-tool keeps one item per attribute set.
const fakeSecretTool = `#!/bin/sh
dir=$(dirname "$0")
echo "$@" >> "$dir/args"
case "$1" in
store) cat > "$dir/secret" ;;
lookup) [ -f "$dir/secret" ] || exit 1; cat "$dir/secret" ;;
clear) rm -f "$dir/secret" ;;
esac
`

func TestSecretToolKeepsTheKeyOffItsArguments(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "secret-tool")
	if err := os.WriteFile(tool, []byte(fakeSecretTool), 0o755); err != nil {
		t.Fatal(err)
	}
	kr := SecretTool{Path: tool}
	id := strings.Repeat("ab", 16)
	key := bytes.Repeat([]byte{0x5a}, keySize)
	if _, err := kr.Lookup(id); !errors.Is(err, ErrKeyringMissing) {
		t.Fatalf("lookup of nothing: %v", err)
	}
	if err := kr.Store(id, key); err != nil {
		t.Fatal(err)
	}
	got, err := kr.Lookup(id)
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("lookup: %x %v", got, err)
	}
	if err := kr.Clear(id); err != nil {
		t.Fatal(err)
	}
	if _, err := kr.Lookup(id); !errors.Is(err, ErrKeyringMissing) {
		t.Fatalf("lookup after clear: %v", err)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(args), hex.EncodeToString(key)) {
		t.Fatal("the key reached secret-tool's arguments")
	}
	if !strings.Contains(string(args), "store --label=Ryoku Oni Kura service dev.ryoku.oni kura "+id) {
		t.Fatalf("secret-tool arguments %q", args)
	}
	if err := kr.Store("../../etc", key); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a malformed store id reached secret-tool: %v", err)
	}
	missing := SecretTool{Path: filepath.Join(dir, "absent")}
	if err := missing.Store(id, key); err == nil || errors.Is(err, ErrKeyringMissing) {
		t.Fatalf("an absent secret-tool: %v", err)
	}
}

func TestSecretToolIsNeverFoundThroughPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(fakeSecretTool), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	saved := SecretToolPath
	defer func() { SecretToolPath = saved }()
	for _, kr := range []SecretTool{{Path: "secret-tool"}, {}} {
		SecretToolPath = "secret-tool"
		if err := kr.Store(strings.Repeat("cd", 16), bytes.Repeat([]byte{1}, keySize)); err == nil {
			t.Fatalf("%+v ran a secret-tool found through PATH", kr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "args")); !os.IsNotExist(err) {
		t.Fatal("the secret-tool on PATH was run")
	}
}

// TestSecretToolUnlocksAStore runs through SecretToolPath, the way a build
// that sets it at link time does.
func TestSecretToolUnlocksAStore(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "secret-tool")
	if err := os.WriteFile(tool, []byte(fakeSecretTool), 0o755); err != nil {
		t.Fatal(err)
	}
	saved := SecretToolPath
	defer func() { SecretToolPath = saved }()
	SecretToolPath = tool
	kr := SecretTool{}
	path, v, _ := newStore(t)
	if err := v.SetAutoUnlock(true, kr); err != nil {
		t.Fatal(err)
	}
	_ = v.Lock()
	sealed, err := Open(path, memoryOf(path))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := sealed.UnlockKeyring(kr)
	if err != nil {
		t.Fatalf("unlock through secret-tool: %v", err)
	}
	_ = opened.Lock()
}
