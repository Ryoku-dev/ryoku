package installerplan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadInstallerDryRunDoesNotCreateFiles(t *testing.T) {
	home := t.TempDir()
	cmd := exec.Command("bash", "install-downloads.sh", "--dry-run", "hyakki", "valen", "codex")
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_STATE_HOME="+filepath.Join(home, "state"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dry run failed: %v: %s", err, out)
	}
	for _, name := range []string{"hyakki", "valen", "codex"} {
		if !strings.Contains(string(out), name) {
			t.Fatalf("dry run did not report %s: %s", name, out)
		}
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("dry run wrote to the home: %v %v", entries, err)
	}
}

func TestDownloadInstallerRejectsUnknownChoice(t *testing.T) {
	cmd := exec.Command("bash", "install-downloads.sh", "--dry-run", "unknown")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("unknown choice accepted: %s", out)
	}
}

func TestDownloadInstallerRejectsWrongChecksum(t *testing.T) {
	home := t.TempDir()
	mockBin := t.TempDir()
	curl := "#!/bin/sh\nwhile [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then shift; output=$1; fi; shift; done\nprintf bad > \"$output\"\n"
	if err := os.WriteFile(filepath.Join(mockBin, "curl"), []byte(curl), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "install-downloads.sh", "codex")
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_STATE_HOME="+filepath.Join(home, "state"), "PATH="+mockBin+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Checksum failed") {
		t.Fatalf("bad download accepted: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, "data/ryoku/optional-apps/codex")); !os.IsNotExist(err) {
		t.Fatalf("bad release was installed: %v", err)
	}
}

func TestDownloadInstallerKeepsItsAlreadyInstalledVersion(t *testing.T) {
	home := t.TempDir()
	data := filepath.Join(home, "data")
	app := filepath.Join(data, "ryoku/optional-apps/codex")
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(filepath.Join(app, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(app, "bin/codex")
	if err := os.WriteFile(exe, []byte("existing"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, ".ryoku-installed"), []byte("codex\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(bin, "codex")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "install-downloads.sh", "codex")
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_DATA_HOME="+data, "XDG_STATE_HOME="+filepath.Join(home, "state"))
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "already installed") {
		t.Fatalf("retry: %v %s", err, out)
	}
	if contents, err := os.ReadFile(exe); err != nil || string(contents) != "existing" {
		t.Fatalf("retry changed existing app: %q %v", contents, err)
	}
}

func TestExistingUserLauncherIsKept(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(bin, "codex")
	if err := os.WriteFile(launcher, []byte("existing user install"), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "install-downloads.sh", "codex")
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_STATE_HOME="+filepath.Join(home, "state"))
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "already exists") {
		t.Fatalf("existing launcher rejected: %v %s", err, out)
	}
	if got, _ := os.ReadFile(launcher); string(got) != "existing user install" {
		t.Fatalf("existing launcher replaced: %q", got)
	}
}
