package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapDryRunDoesNotInstallMissingTools(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"uname", "mktemp", "rm"} {
		if err := os.Symlink(filepath.Join("/usr/bin", name), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(dir, "sudo-was-run")
	for name, script := range map[string]string{
		"id":           "#!/bin/sh\nprintf '1000\\n'\n",
		"xbps-install": "#!/bin/sh\nexit 0\n",
		"curl":         "#!/bin/sh\nexit 1\n",
		"sudo":         "#!/bin/sh\nprintf invoked > \"$SUDO_MARKER\"\nexit 1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("/bin/bash", "install.sh", "--dry-run")
	cmd.Env = append(os.Environ(), "PATH="+dir, "SUDO_MARKER="+marker)
	out, _ := cmd.CombinedOutput()
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("dry run invoked sudo: %s", out)
	}
	if !strings.Contains(strings.ToLower(string(out)), "dry run") {
		t.Fatalf("missing dry-run explanation: %s", out)
	}
}
