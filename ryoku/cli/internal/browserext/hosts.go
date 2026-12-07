package browserext

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	launcher = !launcherCurrent(e.Launcher())
	for _, p := range e.HostManifestPaths(b) {
		if launcher || !manifestCurrent(p, e.HostManifest(b), e.Launcher()) {
			manifests = append(manifests, p)
		}
	}
	return manifests, launcher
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

func manifestCurrent(path string, want map[string]any, launcher string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var got map[string]any
	if json.Unmarshal(b, &got) != nil || got["path"] != launcher || got["name"] != want["name"] {
		return false
	}
	// An allow-list without the current id is stale (the signing key moved).
	gb, _ := json.Marshal(got["allowed_origins"])
	wb, _ := json.Marshal(want["allowed_origins"])
	return string(gb) == string(wb)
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
