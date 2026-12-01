package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// The Hub's theme.colours used to be the family the shell actually wore. Move
// that one choice into theme.policy once, so the Hub and Ryogami share it from
// then on. This never invents a colour: it reads the choice already in effect
// and writes it into the new home. A fixed palette stays fixed when shell.json
// wears Wallpaper colours or a named scheme is still applied, and the legacy
// "keep current colours" policy counts too; the applied scheme becomes the
// authoritative staticTheme, so no update changes the desktop's visible
// surfaces. The marker keeps a later change of policy authoritative on the
// next start.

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
	policy, ok := cur.(string)
	if !ok {
		return family
	}
	// A named scheme the desktop still wears survives the migration even when
	// the colours mirror moved to Ryoku; ensureWallpaperTheme would otherwise
	// replace it with Wallpaper on the next apply. Legacy "off" meant keep the
	// current colours, so it migrates to fixed once a scheme is applied.
	name := shellThemeName()
	switch policy {
	case "fixed":
		if family == "wallpaper" || !themeNameFollowsWallpaper(name) {
			return "fixed"
		}
	case "off":
		if !themeNameFollowsWallpaper(name) {
			return "fixed"
		}
	}
	return family
}

func stageColourPolicyMarker(marker string) (string, error) {
	dir := filepath.Dir(marker)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".colour-policy-family-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	if _, err := f.WriteString("1\n"); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return tmp, nil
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

	// Stage the marker before writing ryogami.json so an unwritable or full state
	// directory aborts before mutating settings rather than saving a migrated
	// policy without a marker (which could re-run and overwrite later choices).
	tmpMarker, err := stageColourPolicyMarker(marker)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ryogami: could not stage colour-policy migration marker: %v\n", err)
		return
	}

	// A policy already saved in the new spelling proves a previous migration
	// wrote its settings and only the marker commit is missing. Re-deriving
	// could overwrite choices made since, so just finish the marker commit.
	if cur, exists := lookupDotted(tree, "theme.policy"); exists {
		if policy, ok := cur.(string); ok && (policy == "wallpaper" || policy == "ryoku") {
			if err := os.Rename(tmpMarker, marker); err != nil {
				_ = os.Remove(tmpMarker)
				fmt.Fprintf(os.Stderr, "ryogami: could not commit colour-policy migration marker: %v\n", err)
			}
			return
		}
	}

	family := resolveMigratedColourPolicy(tree)
	if family == "fixed" && tree != nil {
		// The scheme the desktop actually wears becomes the authoritative
		// fixed choice, so a later apply wears the same palette instead of a
		// stale stored name or the schema default.
		if name := shellThemeName(); !themeNameFollowsWallpaper(name) {
			setDotted(tree, "theme.staticTheme", name)
		}
	}
	if tree == nil && family == "wallpaper" {
		tree = map[string]interface{}{}
	}
	if tree != nil {
		setDotted(tree, "theme.policy", family)
		if !d.saveMigratedTree(tree) {
			_ = os.Remove(tmpMarker)
			return
		}
	}

	if err := os.Rename(tmpMarker, marker); err != nil {
		_ = os.Remove(tmpMarker)
		fmt.Fprintf(os.Stderr, "ryogami: could not commit colour-policy migration marker: %v\n", err)
	}
}
