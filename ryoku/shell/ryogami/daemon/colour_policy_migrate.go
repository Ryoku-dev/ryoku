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

func loadRyogamiTreeChecked() (tree map[string]interface{}, ok bool) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, true
		}
		return nil, false
	}
	var m map[string]interface{}
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

func resolveMigratedColourPolicy(tree map[string]interface{}) string {
	family := "ryoku"
	if shellColoursName() == "wallpaper" {
		family = "wallpaper"
	}
	if tree == nil {
		return family
	}
	cur, exists := lookupDotted(tree, "theme.policy")
	if !exists {
		return family
	}
	switch cur {
	case "fixed":
		return "fixed"
	case "off":
		return family
	}
	return family
}

func (d *daemon) migrateColourPolicy() {
	marker := colourPolicyMarker()
	if _, err := os.Stat(marker); err == nil {
		return
	}

	tree, ok := loadRyogamiTreeChecked()
	if !ok {
		// Leave malformed or unreadable configs intact for manual repair and retry later.
		return
	}
	family := resolveMigratedColourPolicy(tree)
	if tree == nil && family == "wallpaper" {
		tree = map[string]interface{}{}
	}
	if tree != nil {
		setDotted(tree, "theme.policy", family)
		if !d.saveMigratedTree(tree) {
			return
		}
	}

	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err == nil {
		_ = os.WriteFile(marker, []byte("1\n"), 0o644)
	}
}
