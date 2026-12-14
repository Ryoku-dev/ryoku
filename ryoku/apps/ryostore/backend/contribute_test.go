package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestContributeKitFollowsTheStoreAndWorksOffline(t *testing.T) {
	store := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", store, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(store, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", contributeBranch)
	git("config", "uploadpack.allowFilter", "true")
	write("tools/contribute.py", "one")
	write("subshells/registry.json", "{}")
	write("subshells/big/item.toml", "big")
	git("add", "-A")
	git("commit", "-q", "-m", "one")

	dir := filepath.Join(t.TempDir(), "kit")
	read := func() string {
		t.Helper()
		kit, err := fetchContributeKit(dir, "file://"+store)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(kit, "tools", "contribute.py"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := read(); got != "one" {
		t.Fatalf("first fetch = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "subshells", "registry.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "subshells", "big")); !os.IsNotExist(err) {
		t.Fatal("the kit fetched a catalogue item")
	}
	write("tools/contribute.py", "two")
	git("add", "-A")
	git("commit", "-q", "-m", "two")
	if got := read(); got != "two" {
		t.Fatalf("after a change = %q", got)
	}
	if err := os.RemoveAll(store); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "two" {
		t.Fatalf("offline = %q", got)
	}
}
