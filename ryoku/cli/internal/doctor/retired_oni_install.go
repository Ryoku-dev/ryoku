package doctor

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ryoku-cli/internal/sys"
)

// Ryoku-dev/ryoni at 28d6ade installed a service, browser registrations and
// a checksum inventory. Only that installer's non-purge uninstall understands
// all of those integrations. Never guess from the package name or from PATH.
const oniInstallerDigest = "e6efb319fdbafc8b79947713c96312d806ba1f6995a2b1608c91e68d2ab3defd"

func retireOniInstall(checkOnly bool) (bool, error) {
	prefix := filepath.Join(sys.Home(), ".local")
	path := filepath.Join(prefix, "share/ryoni/install-receipt.json")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return false, nil
	}
	b, err := oniRead(path)
	if err != nil {
		return false, err
	}
	var receipt struct {
		Version int
		Prefix  string
		Files   map[string]string
	}
	if json.Unmarshal(b, &receipt) != nil || receipt.Version != 1 || receipt.Prefix != prefix {
		return false, fmt.Errorf("unrecognized receipt %s", path)
	}
	script := filepath.Join(prefix, "share/ryoni/lifecycle.py")
	content, err := oniRead(script)
	if err != nil || oniDigest(content) != oniInstallerDigest || receipt.Files[script] != oniInstallerDigest {
		return false, fmt.Errorf("unrecognized installer %s", script)
	}
	for name, main := range map[string]string{"onid": "ryoku/oni/cmd/onid", "ryoni-service": "ryoku/oni/runtime"} {
		bin := filepath.Join(prefix, "bin", name)
		if receipt.Files[bin] == "" || !oniProgram(bin, main) {
			return false, fmt.Errorf("unrecognized program %s", bin)
		}
	}
	// A newer user install can share the prefix. Refuse a mixed inventory
	// before the old installer stops services or removes its first file.
	for name, digest := range receipt.Files {
		if !oniInstallPath(prefix, name) {
			return false, fmt.Errorf("unexpected receipt entry %s", name)
		}
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			continue
		}
		if !oniMatchesDigest(name, digest) {
			return false, fmt.Errorf("changed file %s", name)
		}
	}
	if checkOnly {
		return true, nil
	}
	if os.Getuid() == 0 || os.Geteuid() != os.Getuid() {
		return false, fmt.Errorf("run as the desktop user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-S", script, "uninstall", "--prefix", prefix)
	cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin")
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("legacy Ryoni uninstall: %w", err)
	}
	return true, nil
}

func oniMatchesDigest(path, digest string) bool {
	if !oniRegular(path) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	return err == nil && fmt.Sprintf("%x", hash.Sum(nil)) == digest
}

func oniInstallPath(prefix, path string) bool {
	if filepath.Clean(path) != path {
		return false
	}
	data := sys.Xdg("XDG_DATA_HOME", ".local/share")
	config := sys.ConfigHome()
	switch path {
	case filepath.Join(data, "applications/ryoni.desktop"), filepath.Join(data, "icons/hicolor/scalable/apps/ryoni.svg"),
		filepath.Join(config, "autostart/ryoni.desktop"), filepath.Join(config, "systemd/user/ryoni.service"), filepath.Join(config, "service/ryoni/run"):
		return true
	}
	rel, err := filepath.Rel(prefix, path)
	if err != nil {
		return false
	}
	switch rel {
	case "bin/onid", "bin/ryoni", "bin/ryoni-app", "bin/onid-pointer", "bin/onid-keyboard",
		"bin/ryoni-service", "bin/ryoni-session-start", "bin/ryoni-uninstall", "share/ryoni/lifecycle.py":
		return true
	}
	for _, dir := range []string{"share/licenses/ryoni/", "share/ryoni/desktop/", "share/ryoni/browser/", "share/ryoni/knowledge/", "share/ryoni/qml/", "share/ryoni/i18n/"} {
		if strings.HasPrefix(rel, dir) {
			return true
		}
	}
	return false
}
