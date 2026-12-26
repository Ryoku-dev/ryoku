package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var communityTimings = map[string][2]string{
	"shattered-glass": {"900", "800"}, "old-tv": {"850", "900"}, "vhs": {"750", "650"},
	"workspace-iris": {"1800", ""}, "workspace-burn": {"1000", ""},
}

func userEffectsDir() string {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "ryoku", "umbriel-effects")
}

func effectConfigKeys() map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "umbriel", "config", "schema", "--json").Output()
	if err != nil {
		return nil
	}
	var schema struct{ Options []struct{ Path string } }
	if json.Unmarshal(b, &schema) != nil {
		return nil
	}
	keys := map[string]bool{}
	for _, o := range schema.Options {
		keys[o.Path] = true
	}
	return keys
}

// supportsPreset reports whether this build can run a preset in this setting.
// An empty name asks about the setting itself.
func supportsPreset(keys map[string]bool, slot effectSlot, preset string) bool {
	if slot.kind == "backdrop" {
		need := "effects.preset.<name>.backdrop_input.blur_radius"
		if preset == "liquid-glass" {
			need = "effects.preset.<name>.glass.refraction"
		}
		return keys["window_rule[].backdrop_effect"] && keys[need]
	}
	return keys[slot.table+"."+slot.key] && (!slot.swaps() || keys["animation.workspaces.style"])
}

// effectReceipt records where a downloaded copy came from, so an update can
// tell which copies changed upstream.
type effectReceipt struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	At     string `json:"at"`
}

const effectReceiptFile = "source.json"

func readEffectReceipt(dir string) *effectReceipt {
	b, err := os.ReadFile(filepath.Join(dir, effectReceiptFile))
	if err != nil {
		return nil
	}
	var r effectReceipt
	if json.Unmarshal(b, &r) != nil || r.Repo == "" {
		return nil
	}
	return &r
}

func writeEffectReceipt(dir, repo, commit string) error {
	b, err := json.MarshalIndent(effectReceipt{Repo: repo, Commit: commit, At: time.Now().UTC().Format(time.RFC3339)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, effectReceiptFile), append(b, '\n'), 0o644)
}

// effectSource is a pinned upstream copy of one known effect.
type effectSource struct {
	repo, commit string
	files        map[string]string // name on disk to path in the repository
}

const (
	umbrielRepo   = "https://github.com/noctalia-dev/umbriel"
	communityRepo = "https://github.com/noctalia-dev/community-umbriel-shaders"

	stablePin    = "612abd99c7713c36c07567bd1126533b5c75dc48"
	glassPin     = "dc9eae2c04813bec98616341fc8c83bafe70387a"
	communityPin = "3b373b2a04a1976ca434c41a808c27726f07e41b"
)

func (s effectSource) url(path string) string {
	return "https://raw.githubusercontent.com/" + strings.TrimPrefix(s.repo, "https://github.com/") + "/" + s.commit + "/" + path
}

// pinnedEffect is where a known effect can be downloaded from, or false for
// an id Ryoku does not know.
func pinnedEffect(id string) (effectSource, bool) {
	if id == audioFeedID {
		return effectSource{communityRepo, communityPin, map[string]string{
			"audio-analyzer.py": "tools/audio-analyzer.py", "LICENSE.txt": "LICENSES/Barrulus-MIT.txt",
		}}, true
	}
	kind, name, _ := strings.Cut(id, "/")
	if !knownEffect(kind, name) {
		return effectSource{}, false
	}
	if _, community := communityTimings[name]; community {
		files := map[string]string{
			"effect.toml": id + "/effect.toml", "shader.glsl": id + "/shader.glsl",
			"LICENSE.txt": "LICENSES/Barrulus-MIT.txt", "README.md": id + "/README.md",
		}
		if name == "workspace-iris" {
			files["Noctalia-MIT.txt"] = "LICENSES/Noctalia-MIT.txt"
		}
		return effectSource{communityRepo, communityPin, files}, true
	}
	pin := stablePin
	if kind == "backdrop" {
		pin = glassPin
	}
	return effectSource{umbrielRepo, pin, map[string]string{
		"effect.toml": "examples/effects/" + id + "/effect.toml",
		"shader.glsl": "examples/effects/" + id + "/shader.glsl",
		"LICENSE.txt": "LICENSE",
	}}, true
}

// installPinned downloads a known effect, replacing any copy already there.
func installPinned(id, dir string, fetch func(string) ([]byte, error)) error {
	source, ok := pinnedEffect(id)
	if !ok {
		return fmt.Errorf("there is no known download for %s", id)
	}
	return publishEffect(dir, id, func(staged string) error {
		for name, path := range source.files {
			data, err := fetch(source.url(path))
			if err != nil {
				return fmt.Errorf("download %s: %w", name, err)
			}
			if err := os.WriteFile(filepath.Join(staged, name), data, 0o644); err != nil {
				return err
			}
		}
		return writeEffectReceipt(staged, source.repo, source.commit)
	})
}

// publishEffect fills a new directory and swaps it into place, so a failed
// download leaves the copy that was there.
func publishEffect(root, id string, fill func(staged string) error) error {
	if !filepath.IsAbs(root) {
		return fmt.Errorf("no user data directory for effects")
	}
	target := filepath.Join(root, id)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	staged, err := os.MkdirTemp(filepath.Dir(target), ".effect-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	if err := fill(staged); err != nil {
		return err
	}
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	old := staged + "-old"
	switch err := os.Rename(target, old); {
	case err == nil:
		defer os.RemoveAll(old)
	case !os.IsNotExist(err):
		return err
	}
	if err := os.Rename(staged, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return nil
}

func downloadEffect(url string) ([]byte, error) {
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream replied %s", r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, effectFileLimit+1))
	if err == nil && (len(b) == 0 || len(b) > effectFileLimit) {
		err = fmt.Errorf("upstream file is empty or too large")
	}
	return b, err
}

const effectFileLimit = 256 << 10
