package doctor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// ---- reconciler: ii widget faces moved to RyoStore ---------------------------
//
// The ii desktop widget faces left the shell for RyoStore's ii-p3drovfx item,
// which ships them as a desktopWidgets set with the same `ii` prefix, so every
// placement key in widgets.json keeps working. Two stores still need carrying:
//
//   - widgets.json: the shell's own ii slot ignored <prefix>Style (always "ii")
//     and drew its plate from <prefix>Bg. A contributed set draws the plate only
//     in Ryoku style, so a face whose plate was on becomes "ryoku" and every
//     other face takes the set's original style.
//   - stage-editor.json: each face's own options lived under background.widgets
//     in the Stage Editor's store; the item reads them from its settings.json.
//     Each face object and the shared look keys are copied there where the item
//     has no value yet, the old subtree is kept beside stage-editor.json, and
//     only then dropped.
//
// shells-require installs the item for any face still switched on. Idempotent.

const (
	iiFacesItem          = "ii-p3drovfx"
	iiFacesOriginalStyle = "ii-p3drovfx-widgets"
	iiFacesLegacyStyle   = "ii"
)

// iiFaceSharedKeys are the background.widgets look switches only the faces read.
var iiFaceSharedKeys = []string{"colorScheme", "tintOpacityEnabled", "tintOpacity",
	"enableInnerShadow", "enableShadows", "enableGrid", "widgetsScale"}

var iiFaceStyleKey = regexp.MustCompile(`^(ii[A-Z][A-Za-z0-9]*)Style$`)

func iiFacesPaths() (widgets, stage, settings, backup string) {
	dir := filepath.Join(sys.ConfigHome(), "ryoku")
	return filepath.Join(dir, "widgets.json"),
		filepath.Join(dir, "stage", "stage-editor.json"),
		filepath.Join(dir, "subshells", iiFacesItem, "settings.json"),
		filepath.Join(dir, "stage", "ii-faces.json")
}

// readJSONObject parses a store keeping numbers exact. A missing file reads as
// an empty object with exists=false.
func readJSONObject(path string) (map[string]any, bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, true, err
	}
	if value == nil {
		value = map[string]any{}
	}
	return value, true, nil
}

func writeJSONObject(path string, value map[string]any) error {
	out, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return replaceFile(path, append(out, '\n'), 0o644)
}

func childObject(parent map[string]any, key string, create bool) map[string]any {
	if child, ok := parent[key].(map[string]any); ok {
		return child
	}
	if !create {
		return nil
	}
	child := map[string]any{}
	parent[key] = child
	return child
}

// migrateIiFaceStyles rewrites every legacy "ii" style in the shared widget
// keys: the top level and the item-provided `contributed` map. Per-output
// blocks never hold Style or Bg.
func migrateIiFaceStyles(widgets map[string]any) bool {
	maps := []map[string]any{widgets}
	if contributed := childObject(widgets, "contributed", false); contributed != nil {
		maps = append(maps, contributed)
	}
	plate := func(prefix string) bool {
		for _, m := range maps {
			if bg, ok := m[prefix+"Bg"].(string); ok {
				return bg == "card" || bg == "glass"
			}
		}
		return false
	}
	changed := false
	for _, m := range maps {
		for key, value := range m {
			match := iiFaceStyleKey.FindStringSubmatch(key)
			if match == nil || value != iiFacesLegacyStyle {
				continue
			}
			if plate(match[1]) {
				m[key] = "ryoku"
			} else {
				m[key] = iiFacesOriginalStyle
			}
			changed = true
		}
	}
	return changed
}

// takeIiFaceOptions removes the faces' options from the Stage Editor store:
// every object under background.widgets is one face's options, plus the shared
// look switches. The editor's own scalars stay.
func takeIiFaceOptions(stage map[string]any) map[string]any {
	background := childObject(stage, "background", false)
	if background == nil {
		return nil
	}
	widgets := childObject(background, "widgets", false)
	if widgets == nil {
		return nil
	}
	taken := map[string]any{}
	for key, value := range widgets {
		if _, isObject := value.(map[string]any); isObject || slices.Contains(iiFaceSharedKeys, key) {
			taken[key] = value
		}
	}
	for key := range taken {
		delete(widgets, key)
	}
	if len(taken) == 0 {
		return nil
	}
	return taken
}

// mergeAbsent copies into dst every leaf of src that dst lacks.
func mergeAbsent(dst, src map[string]any) bool {
	changed := false
	for key, value := range src {
		existing, present := dst[key]
		if !present {
			dst[key] = value
			changed = true
			continue
		}
		dstObject, dstIsObject := existing.(map[string]any)
		srcObject, srcIsObject := value.(map[string]any)
		if dstIsObject && srcIsObject && mergeAbsent(dstObject, srcObject) {
			changed = true
		}
	}
	return changed
}

func reconcileIiFacesStore(checkOnly bool) recResult {
	widgetsPath, stagePath, settingsPath, backupPath := iiFacesPaths()

	widgets, widgetsExists, err := readJSONObject(widgetsPath)
	if err != nil {
		return warnRes(i18n.T("widgets.json does not parse (%v); the desktop falls back to defaults"), err).
			withFix(i18n.T("delete %s to start fresh"), widgetsPath)
	}
	stylesChanged := widgetsExists && migrateIiFaceStyles(widgets)

	stage, stageExists, err := readJSONObject(stagePath)
	if err != nil {
		return warnRes(i18n.T("stage-editor.json does not parse (%v); Stage falls back to defaults"), err).
			withFix(i18n.T("delete %s to re-seed it"), stagePath)
	}
	var options map[string]any
	if stageExists {
		options = takeIiFaceOptions(stage)
	}

	if !stylesChanged && options == nil {
		return okRes(i18n.T("ii widget faces use the ii-p3drovfx item's stores"))
	}
	if checkOnly {
		return wouldRes(i18n.T("ii widget face settings still sit in the shell's stores")).
			withFix(i18n.T("ryoku doctor carries them to the ii-p3drovfx item"))
	}

	if options != nil {
		settings, _, err := readJSONObject(settingsPath)
		if err != nil {
			return failRes(i18n.T("%s does not parse (%v); the ii face settings stay in stage-editor.json"), settingsPath, err)
		}
		target := childObject(childObject(settings, "background", true), "widgets", true)
		if mergeAbsent(target, options) {
			if err := writeJSONObject(settingsPath, settings); err != nil {
				return failRes(i18n.T("could not write %s: %v"), settingsPath, err)
			}
		}
		backup, _, err := readJSONObject(backupPath)
		if err != nil {
			backup = map[string]any{}
		}
		backupTarget := childObject(childObject(backup, "background", true), "widgets", true)
		if mergeAbsent(backupTarget, options) {
			if err := writeJSONObject(backupPath, backup); err != nil {
				return failRes(i18n.T("could not write %s: %v"), backupPath, err)
			}
		}
		if err := writeJSONObject(stagePath, stage); err != nil {
			return failRes(i18n.T("could not write %s: %v"), stagePath, err)
		}
	}
	if stylesChanged {
		if err := writeJSONObject(widgetsPath, widgets); err != nil {
			return failRes(i18n.T("could not write %s: %v"), widgetsPath, err)
		}
	}
	return fixedRes(i18n.T("carried the ii widget face settings to the ii-p3drovfx item"))
}
