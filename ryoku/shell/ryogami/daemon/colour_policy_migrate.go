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

// migrateFlagKey marks a settings save as carrying a completed colour-policy
// migration. It rides the same atomic write as the migrated policy, so its
// presence proves that save happened even when the marker file was lost.
func migrateFlagKey() string { return "theme.policyMigrated" }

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
	family := "wallpaper"
	if shellColoursName() == "ryoku" {
		family = "ryoku"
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

// pinRyokuColours names the choice of a desktop that wore Ryoku's colours only
// because they were the default, before the wallpaper's became it.
func (d *daemon) pinRyokuColours() {
	tree, ok := loadRyogamiTreeChecked()
	if !ok || shellColoursName() != "ryoku" {
		return
	}
	if _, set := lookupDotted(tree, "theme.policy"); set {
		return
	}
	if tree == nil {
		tree = map[string]interface{}{}
	}
	setDotted(tree, "theme.policy", "ryoku")
	d.saveMigratedTree(tree)
}

func (d *daemon) migrateColourPolicy() {
	marker := colourPolicyMarker()
	if _, err := os.Stat(marker); err == nil {
		d.pinRyokuColours()
		return
	}

	tree, ok := loadRyogamiTreeChecked()
	if !ok {
		// Leave malformed or unreadable configs intact for manual repair and retry later.
		return
	}

	// A previous run that saved its settings but lost the marker rename is
	// recovered from the flag written in that same save: commit the marker
	// and never re-derive, so choices made since survive. Legacy files carry
	// no flag, so a first upgrade still infers from the visible family.
	if cur, exists := lookupDotted(tree, migrateFlagKey()); exists {
		if flag, ok := cur.(bool); ok && flag {
			tmpMarker, err := stageColourPolicyMarker(marker)
			if err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: could not stage colour-policy migration marker: %v\n", err)
				return
			}
			if err := os.Rename(tmpMarker, marker); err != nil {
				_ = os.Remove(tmpMarker)
				fmt.Fprintf(os.Stderr, "ryogami: could not commit colour-policy migration marker: %v\n", err)
			}
			return
		}
	}

	// Stage the marker before writing ryogami.json so an unwritable or full state
	// directory aborts before mutating settings rather than saving a migrated
	// policy without a marker (which could re-run and overwrite later choices).
	tmpMarker, err := stageColourPolicyMarker(marker)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ryogami: could not stage colour-policy migration marker: %v\n", err)
		return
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
	if tree == nil {
		tree = map[string]interface{}{}
	}
	setDotted(tree, "theme.policy", family)
	setDotted(tree, migrateFlagKey(), true)
	if !d.saveMigratedTree(tree) {
		_ = os.Remove(tmpMarker)
		return
	}

	if err := os.Rename(tmpMarker, marker); err != nil {
		_ = os.Remove(tmpMarker)
		fmt.Fprintf(os.Stderr, "ryogami: could not commit colour-policy migration marker: %v\n", err)
	}
}
