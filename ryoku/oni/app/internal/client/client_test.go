package client

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateClient(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	return root
}

func TestVerifySocketDirRequiresPrivateOwnedDirectory(t *testing.T) {
	root := isolateClient(t)
	dir := filepath.Join(root, "socket")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := verifySocketDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := verifySocketDir(dir); err == nil {
		t.Fatal("public socket directory was accepted")
	}
}
