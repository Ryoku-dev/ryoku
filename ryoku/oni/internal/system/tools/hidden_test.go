package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

func TestShieldedDiskUsageStaysOutOfHiddenPaths(t *testing.T) {
	home := t.TempDir()
	toolTestFile(t, filepath.Join(home, ".ssh", "id_ed25519"), "secret key bytes", 0o600)
	toolTestFile(t, filepath.Join(home, "project", ".env.local"), "TOKEN=1", 0o600)
	toolTestFile(t, filepath.Join(home, "project", "main.go"), "package main", 0o644)
	toolTestFile(t, filepath.Join(home, "notes"), "abc", 0o644)
	hidden := []string{filepath.Join(home, ".ssh"), filepath.Join(home, "project", ".env.*"), "relative/is/ignored"}
	shielded := allowAll
	shielded.Requester = wire.Requester{Shielded: true}
	shielded.Hidden = hidden
	open := allowAll
	open.Hidden = hidden

	for _, path := range []string{filepath.Join(home, ".ssh"), filepath.Join(home, ".ssh", "id_ed25519"), filepath.Join(home, "project", ".env.local")} {
		_, err := Execute(context.Background(), []string{"system", "disk-usage", "--", path}, shielded)
		if wire.CodeOf(err) != wire.CodeDenied || strings.Contains(err.Error(), home) {
			t.Fatalf("shielded measure of %s: %v", path, err)
		}
	}

	value, err := Execute(context.Background(), []string{"system", "disk-usage", "--", home}, shielded)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]uint64{}
	for _, e := range value.(toolDiskUsageResult).Entries {
		sizes[e.Name] = e.Bytes
	}
	if _, listed := sizes[".ssh"]; listed || sizes["project"] != uint64(len("package main")) || sizes["notes"] != 3 {
		t.Fatalf("a shielded measure showed hidden paths: %v", sizes)
	}

	value, err = Execute(context.Background(), []string{"system", "disk-usage", "--", filepath.Join(home, ".ssh")}, open)
	if err != nil {
		t.Fatalf("an unshielded caller lost access: %v", err)
	}
	if entries := value.(toolDiskUsageResult).Entries; len(entries) != 1 || entries[0].Name != "id_ed25519" {
		t.Fatalf("unshielded measure: %+v", entries)
	}
}

func TestPartialDiskUsageSaysWhyInAFixedSentence(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not stop root")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	toolTestFile(t, filepath.Join(locked, "inside"), "x", 0o644)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	value, err := Execute(context.Background(), []string{"system", "disk-usage", "--", root}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolDiskUsageResult)
	if !result.Partial || result.Reason != "Some entries could not be read because access was denied." {
		t.Fatalf("partial result %+v", result)
	}
}
