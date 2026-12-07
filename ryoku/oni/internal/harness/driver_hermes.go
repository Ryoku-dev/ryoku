package harness

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// hermesDriver is Hermes. Oni's integration is a plugin that the user must
// enable in Hermes itself, because a Hermes plugin runs with the user's
// rights and enabling it is the user's decision. Hermes runs asks over ACP
// and picks its model in its own config.
type hermesDriver struct{}

const hermesSkillDir = ".hermes/skills"

// hermesNotEnabled says what installation alone does not do.
const hermesNotEnabled = "Oni's plugin is installed for this Hermes profile; review it, run `hermes plugins enable ryoku-oni`, then restart Hermes."

const hermesPluginManifest = `name: ryoku-oni
version: "2.0"
description: Ryoku Oni guidance for desktop and system requests
provides_hooks:
  - pre_llm_call
`

// The hook ignores the whole event payload: it never reads, stores or
// forwards the prompt, the model or any credential.
const hermesPluginCode = `"""Ryoku Oni guidance, installed only at the user's request."""
# ryoku-oni integration 3
import json
import os
import stat
from pathlib import Path

_PLUGIN = Path(__file__).parent


def _connected():
    return all((_PLUGIN / name).is_file() for name in ("plugin.yaml", "__init__.py", "skill/SKILL.md"))


def _enabled():
    if not _connected():
        return False
    try:
        config = os.environ.get("XDG_CONFIG_HOME") or str(Path.home() / ".config")
        fd = os.open(Path(config) / "ryoku" / "shell.json", os.O_RDONLY | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as settings:
            if not stat.S_ISREG(os.fstat(settings.fileno()).st_mode):
                return False
            data = settings.read(1024 * 1024 + 1)
        if len(data) > 1024 * 1024:
            return False
        parsed = json.loads(data)
        return isinstance(parsed, dict) and isinstance(parsed.get("oni"), dict) and parsed["oni"].get("on") is True
    except (OSError, ValueError, TypeError, RecursionError, RuntimeError):
        return False


def _guidance(**kwargs):
    if not _enabled():
        return None
    return {"context": "For Ryoku desktop, system, browser or application requests, load the ryoku-oni:ryoku-oni skill with skill_view when appropriate. Oni may be disabled; do not assume it is available or bypass permissions."}


def register(ctx):
    if not _connected():
        return
    ctx.register_skill("ryoku-oni", _PLUGIN / "skill" / "SKILL.md")
    ctx.register_hook("pre_llm_call", _guidance)
`

func hermesHome(rec Record, home string) string {
	return agentDir(rec, home, hermesSkillDir, "HERMES_HOME")
}

func (hermesDriver) Name() string                { return DriverHermes }
func (hermesDriver) Detect(rec Record) Detection { return detect(rec) }

// Files are the plugin's own files. Hermes's config is not touched by the
// integration; only Gate wiring adds a provider there.
func (hermesDriver) Files(rec Record, home string) []ManagedFile {
	dir := filepath.Join(hermesHome(rec, home), "plugins", "ryoku-oni")
	return []ManagedFile{
		{Path: filepath.Join(dir, "plugin.yaml"), Content: hermesPluginManifest},
		{Path: filepath.Join(dir, "__init__.py"), Content: hermesPluginCode},
		{Path: filepath.Join(dir, "skill", "SKILL.md"), Content: Skill},
	}
}

// Ready asks Hermes whether the user enabled the plugin; files on disk do
// not prove that it loads.
func (hermesDriver) Ready(rec Record, home string) (bool, string) {
	if hermesPluginEnabled(context.Background(), rec, home) {
		return true, ""
	}
	return false, hermesNotEnabled
}

func hermesPluginEnabled(ctx context.Context, rec Record, home string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, rec.Command, "plugins", "list", "--json")
	cmd.Env = append(os.Environ(), "HERMES_HOME="+hermesHome(rec, home))
	killGroup(cmd)
	var out OutputBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil || out.Overflowed() {
		return false
	}
	var plugins []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Source string `json:"source"`
	}
	if json.Unmarshal(out.Bytes(), &plugins) != nil {
		return false
	}
	for _, p := range plugins {
		if p.Name == "ryoku-oni" && p.Status == "enabled" && p.Source == "user" {
			return true
		}
	}
	return false
}

func (hermesDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	return baseRunArgs(rec, sel)
}

// Answer is unused while Hermes runs over ACP; a record that gives it a
// one-shot recipe gets its plain output.
func (hermesDriver) Answer(out []byte) (string, error) { return answerRaw(out) }

func (hermesDriver) Models(_ context.Context, rec Record) (ModelList, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return ModelList{}, errors.New("cannot determine the home folder")
	}
	return ModelList{
		Models: hermesModels(filepath.Join(hermesHome(rec, home), "config.yaml")),
		Source: SourceConfig,
	}, nil
}

func (hermesDriver) StateDirs(rec Record, home string) []string {
	return stateDirs(rec, home, hermesHome(rec, home))
}

func (hermesDriver) SessionEnv(Record, Endpoint) []string  { return nil }
func (hermesDriver) SessionArgs(Record, Endpoint) []string { return nil }

// hermesEntry is providers.oni in config.yaml on Chat Completions.
func hermesEntry(g Endpoint, _ string) []string {
	lines := []string{
		"oni:",
		"  name: " + quote("Oni"),
		"  base_url: " + quote(gateBase(g)+"/v1"),
		"  api_key: " + quote(g.Token),
		"  api_mode: chat_completions",
		"  default_model: " + quote(defaultGateModel(g)),
		"  models:",
	}
	for _, m := range gateModels(g) {
		lines = append(lines, "    - "+quote(m))
	}
	return lines
}

func hermesGateFiles(rec Record, home string) []editFile {
	return []editFile{{path: filepath.Join(hermesHome(rec, home), "config.yaml"), format: yamlProviderFormat{entry: hermesEntry}}}
}

func (hermesDriver) Wire(rec Record, home string, g Endpoint) ([]Change, error) {
	return wireFiles(rec.ID, hermesGateFiles(rec, home), g)
}

func (hermesDriver) Unwire(rec Record, home string) ([]Change, error) {
	return unwireFiles(hermesGateFiles(rec, home))
}

func (hermesDriver) WireState(rec Record, home string) string {
	return filesWireState(rec.ID, hermesGateFiles(rec, home))
}
