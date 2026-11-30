package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// The Hub's theme.colours used to be the family the shell actually wore. Move
// that one choice into theme.policy once, so the Hub and Ryogami share it from
// then on. This never invents a colour: it reads the choice already in effect
// and writes it into the new home. A fixed palette stays fixed, because that
// is an explicit choice and its family is already Wallpaper. The marker keeps
// a later change of policy authoritative on the next start.

func colourPolicyMarker() string {
	return filepath.Join(stateHome(), "ryoku", "migrations", "colour-policy-family")
}

func (d *daemon) migrateColourPolicy() {
	if _, err := os.Stat(colourPolicyMarker()); err == nil {
		return
	}

	family := "ryoku"
	if b, err := os.ReadFile(filepath.Join(ryokuConfigDir(), "shell.json")); err == nil {
		var s struct {
			Theme struct {
				Colours string `json:"colours"`
			} `json:"theme"`
		}
		if json.Unmarshal(b, &s) == nil && s.Theme.Colours == "wallpaper" {
			family = "wallpaper"
		}
	}

	tree := loadRyogamiTree()
	if tree != nil {
		if cur, exists := lookupDotted(tree, "theme.policy"); exists {
			switch cur {
			case "fixed":
				family = "fixed"
			case "off":
				family = "ryoku"
			}
		}
	}
	if tree == nil && family == "wallpaper" {
		tree = map[string]interface{}{}
	}
	if tree != nil {
		setDotted(tree, "theme.policy", family)
		out, err := json.MarshalIndent(tree, "", "  ")
		if err != nil {
			return
		}
		if err := os.MkdirAll(ryokuConfigDir(), 0o755); err != nil {
			return
		}
		if err := settingsAtomicWrite(configPath(), out); err != nil {
			return
		}
		setSettingsBaseline(flattenSettings(tree))
		d.reloadConfig()
	}

	if err := os.MkdirAll(filepath.Dir(colourPolicyMarker()), 0o755); err == nil {
		_ = os.WriteFile(colourPolicyMarker(), []byte("1\n"), 0o644)
	}
}
