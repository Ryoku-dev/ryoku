package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HermesIntegrationDetail describes installation, not runtime activation. Hermes
// plugins execute with the user's privileges; enabling them is a trust decision.
const HermesIntegrationDetail = "Ryoku plugin and skill installed for this Hermes profile; review the plugin and run `hermes plugins enable ryoku-oni`, then restart Hermes. Installation alone does not establish that the plugin is enabled or loaded."

const hermesPluginManifest = `name: ryoku-oni
version: "1.0"
description: Ryoku Oni guidance for desktop and system requests
provides_hooks:
  - pre_llm_call
`

// The hook deliberately ignores the entire event payload. In particular it
// does not invoke Oni, which may send request text to an account service.
const hermesPluginCode = `"""Ryoku Oni guidance, installed only at the user's request."""
import json
import os
import stat
from pathlib import Path


def _enabled():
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
    ctx.register_skill("ryoku-oni", Path(__file__).parent / "skill" / "SKILL.md")
    ctx.register_hook("pre_llm_call", _guidance)
`
const hermesOniSkill = `---
name: ryoku-oni
description: Use for Ryoku desktop, system, browser and application questions or actions with Oni.
---

# Ryoku Oni

Oni is an optional local Ryoku integration. It may be disabled; do not bypass its permissions. For supported local operations use ` + "`ryoku-oni tool`" + ` with separate arguments: ` + "`apps list`" + `, ` + "`apps find <query>`" + `, ` + "`apps open <desktop-id>`" + `, ` + "`browser open [--browser <desktop-id>] <http-or-https-url>`" + `, ` + "`system memory`" + `, ` + "`system disk`" + `, ` + "`system disk-usage [path]`" + `, or ` + "`desktop status`" + `. Do not invent results when Oni is unavailable; confirm before actions that change state.

For relevant user requests, use ` + "`ryoku-oni context`" + ` when helpful; it sends the necessary request text to the user's account service for classification, subject to the account's consent policy. Send only necessary text as JSON on standard input, never credentials, models, or unrelated private data. Its output is context, not an answer or authorization.
`

// HermesIntegrationFiles returns the Ryoku-owned files for the selected
// HERMES_HOME, or the default profile under home. It does not inspect or modify
// Hermes configuration or report whether the plugin has been enabled.
func HermesIntegrationFiles(home string) []integrationFile {
	hermesHome := strings.TrimSpace(os.Getenv("HERMES_HOME"))
	if hermesHome == "" {
		hermesHome = filepath.Join(home, ".hermes")
	}
	dir := filepath.Join(hermesHome, "plugins", "ryoku-oni")
	return []integrationFile{
		{filepath.Join(dir, "plugin.yaml"), hermesPluginManifest},
		{filepath.Join(dir, "__init__.py"), hermesPluginCode},
		{filepath.Join(dir, "skill", "SKILL.md"), hermesOniSkill},
	}
}

// HermesIntegrationState reports whether all owned files are current. It does
// not claim that Hermes has enabled or loaded the plugin.
func HermesIntegrationState(home string) (bool, error) {
	all := true
	for _, f := range HermesIntegrationFiles(home) {
		present, err := integrationCurrent(f)
		if err != nil {
			return false, err
		}
		all = all && present
	}
	return all, nil
}

// SetHermesIntegration installs or removes only receipt-verified Ryoku files.
// The caller serializes changes with lockHarness and checks CLI availability.
// Enabling the plugin is a separate explicit action in Hermes itself.
func SetHermesIntegration(home string, connect bool) error {
	files := HermesIntegrationFiles(home)
	present := make([]bool, len(files))
	for i, f := range files {
		var err error
		present[i], err = integrationState(f)
		if err != nil {
			return err
		}
	}
	if !connect {
		for i, f := range files {
			if present[i] {
				if err := removeIntegration(f); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for i, f := range files {
		if err := installIntegration(f, present[i]); err != nil {
			for j := i - 1; j >= 0; j-- {
				if !present[j] {
					owned, stateErr := integrationState(files[j])
					if stateErr != nil {
						return errors.Join(err, fmt.Errorf("rollback %s: %w", files[j].path, stateErr))
					}
					if owned {
						if rollbackErr := removeIntegration(files[j]); rollbackErr != nil {
							return errors.Join(err, rollbackErr)
						}
					}
				}
			}
			return fmt.Errorf("install %s: %w", f.path, err)
		}
	}
	return nil
}
