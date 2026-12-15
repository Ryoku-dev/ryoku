package browserext

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// HostManifest is the native-messaging manifest body for b.
func (e Env) HostManifest(b Browser) map[string]any {
	m := map[string]any{
		"name": HostName, "description": "Ryoku desktop host",
		"path": e.Launcher(), "type": "stdio",
	}
	if b.Gecko {
		m["allowed_extensions"] = []string{FirefoxExtID}
	} else {
		m["allowed_origins"] = []string{
			"chrome-extension://" + ChromiumID + "/",
			"chrome-extension://" + LegacyChromiumID + "/",
		}
	}
	return m
}

// HostManifestPaths lists where b reads its native-host manifests.
func (e Env) HostManifestPaths(b Browser) []string {
	var out []string
	for _, d := range b.HomeHostDirs {
		out = append(out, filepath.Join(e.Home, d, HostName+".json"))
	}
	for _, d := range b.ConfigHostDirs {
		out = append(out, filepath.Join(e.ConfigHome, d, HostName+".json"))
	}
	return out
}

// HostPending lists the manifests of b that are missing or stale, and
// whether the launcher needs writing.
func (e Env) HostPending(b Browser) (manifests []string, launcher bool) {
	ready := launcherCurrent(e.Launcher())
	for _, p := range e.HostManifestPaths(b) {
		if !manifestCurrent(p, e.HostManifest(b), ready) {
			manifests = append(manifests, p)
		}
	}
	return manifests, !ready && len(manifests) > 0
}

// EnsureHost writes the launcher and b's manifests where they are missing or
// stale, and returns the manifests it wrote.
func (e Env) EnsureHost(b Browser) ([]string, error) {
	pending, launcher := e.HostPending(b)
	if launcher {
		if err := e.writeLauncher(); err != nil {
			return nil, err
		}
	}
	for _, p := range pending {
		if err := writeJSON(p, e.HostManifest(b), 0o644); err != nil {
			return nil, err
		}
	}
	return pending, nil
}

func manifestCurrent(path string, want map[string]any, launcherReady bool) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var got map[string]any
	if json.Unmarshal(b, &got) != nil || got["name"] != want["name"] {
		return false
	}
	if got["path"] != want["path"] {
		return oniHostCurrent(path, got, want["allowed_extensions"] != nil)
	}
	if !launcherReady {
		return false
	}
	// An allow-list without the current id is stale (the signing key moved).
	gb, _ := json.Marshal(got["allowed_origins"])
	wb, _ := json.Marshal(want["allowed_origins"])
	return string(gb) == string(wb)
}

// Oni's browser/register.py supplies both palette and helper through the same
// host. Recognize its shlex.quote output without ever executing the launcher.
var oniCommand = regexp.MustCompile("^#!/bin/sh\n# Managed by Oni Helper\nexec " +
	`(/[a-zA-Z0-9_@%+=:,./-]+|'/(?:[^']|'"'"')*') browser-host "\$@"` + "\n$")

func oniHostCurrent(path string, doc map[string]any, gecko bool) bool {
	launcher := filepath.Join(filepath.Dir(path), "oni-helper-browser-host")
	if len(doc) != 5 || doc["description"] != "Ryoku palette and Oni Helper" ||
		doc["type"] != "stdio" || doc["path"] != launcher || !filepath.IsAbs(launcher) {
		return false
	}
	key, id := "allowed_origins", "chrome-extension://"+ChromiumID+"/"
	if gecko {
		key, id = "allowed_extensions", FirefoxExtID
	}
	ids, _ := doc[key].([]any)
	if len(ids) != 1 || ids[0] != id {
		return false
	}
	for _, file := range []string{path, launcher} {
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	if _, err := exec.LookPath(launcher); err != nil {
		return false
	}
	body, err := os.ReadFile(launcher)
	if err != nil {
		return false
	}
	match := oniCommand.FindSubmatch(body)
	if match == nil {
		return false
	}
	bin := string(match[1])
	if bin[0] == '\'' {
		bin = strings.ReplaceAll(bin[1:len(bin)-1], `'"'"'`, "'")
	}
	info, err := os.Stat(bin)
	if err != nil || !info.Mode().IsRegular() || filepath.Base(bin) != "oni-helper" {
		return false
	}
	_, err = exec.LookPath(bin)
	return err == nil
}

func launcherCurrent(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), "browser-host")
}

// writeLauncher writes the exec shim the browser runs. It bakes ryoku-shell's
// absolute path (a browser spawns the host directly, not through a login
// shell, so PATH is not guaranteed), or a bare name if it is not on PATH yet.
func (e Env) writeLauncher() error {
	path := e.Launcher()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	bin := "ryoku-shell"
	if abs, err := e.LookPath("ryoku-shell"); err == nil {
		bin = abs
	}
	body := "#!/bin/sh\nexec " + bin + " browser-host \"$@\"\n"
	return writeFile(path, []byte(body), 0o755)
}

func writeJSON(path string, v any, mode os.FileMode) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(b, '\n'), mode)
}

// writeFile replaces path atomically.
func writeFile(path string, body []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ryoku-browser-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(body); err == nil {
		err = tmp.Chmod(mode)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
