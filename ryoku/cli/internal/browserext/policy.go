package browserext

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// Gecko enterprise policies (policies.json) are shared files: the browser's
// packager, the admin and Ryoku each put keys there. Every write here merges
// onto what is there and removal takes out only Ryoku's key.

// MergePolicy folds want onto existing. Nested objects (policies,
// Preferences, ExtensionSettings) merge key by key; a scalar want names wins,
// and every other key the file had is kept. An empty or unparseable existing
// file starts from an empty base. Output is stable (indented, sorted keys) so
// a second run is a no-op.
func MergePolicy(existing, want []byte) ([]byte, error) {
	base := map[string]any{}
	if trimmed := bytes.TrimSpace(existing); len(trimmed) > 0 {
		var cur map[string]any
		if err := json.Unmarshal(trimmed, &cur); err == nil && cur != nil {
			base = cur
		}
	}
	var overlay map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(want), &overlay); err != nil {
		return nil, err
	}
	DeepMerge(base, overlay)
	return json.MarshalIndent(base, "", "  ")
}

// DeepMerge writes every key of src into dst, recursing where both sides hold
// a JSON object so sibling keys are preserved, and overwriting otherwise.
func DeepMerge(dst, src map[string]any) {
	for k, sv := range src {
		if sm, ok := sv.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				DeepMerge(dm, sm)
				continue
			}
		}
		dst[k] = sv
	}
}

// ExtensionPolicy is the ExtensionSettings entry that installs the signed
// extension from the package path, as a normal install the person may
// disable. It never forces it and never enables it in private windows.
func (e Env) ExtensionPolicy() map[string]any {
	return map[string]any{
		"installation_mode": "normal_installed",
		"install_url":       e.xpiURL(),
	}
}

func (e Env) policyOverlay() []byte {
	b, _ := json.Marshal(map[string]any{"policies": map[string]any{
		"ExtensionSettings": map[string]any{FirefoxExtID: e.ExtensionPolicy()},
	}})
	return b
}

// policyHasEntry reports whether the policy file at path installs the
// extension from the package.
func (e Env) policyHasEntry(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var doc struct {
		Policies struct {
			ExtensionSettings map[string]struct {
				Mode string `json:"installation_mode"`
				URL  string `json:"install_url"`
			} `json:"ExtensionSettings"`
		} `json:"policies"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return false
	}
	ent, ok := doc.Policies.ExtensionSettings[FirefoxExtID]
	return ok && ent.URL == e.xpiURL() && (ent.Mode == "normal_installed" || ent.Mode == "force_installed")
}

// PolicyTargets lists the policy files that install b: every policy file
// already present for it (the system file and each install's
// distribution/policies.json), or, when there is none, the first install's
// distribution file, to be created. Merging into every present file avoids
// depending on which one the browser reads first.
func (e Env) PolicyTargets(b Browser) []string {
	if !b.Gecko {
		return nil
	}
	var present, roots []string
	if b.PolicyEtc != "" && exists(e.Sys(b.PolicyEtc)) {
		present = append(present, e.Sys(b.PolicyEtc))
	}
	for _, r := range e.geckoRoots(b) {
		p := filepath.Join(r, "distribution", "policies.json")
		roots = append(roots, p)
		if exists(p) {
			present = append(present, p)
		}
	}
	if len(present) > 0 {
		return present
	}
	if len(roots) > 0 {
		return roots[:1]
	}
	return nil
}

// addPolicy merges the extension entry into path. It reports whether the file
// existed and whether the entry did.
func (e Env) addPolicy(path string) (created, had bool, err error) {
	cur, rerr := os.ReadFile(path)
	created = os.IsNotExist(rerr)
	if rerr != nil && !created {
		return false, false, rerr
	}
	had = e.policyHasEntry(path)
	if had {
		return created, true, nil
	}
	merged, err := MergePolicy(cur, e.policyOverlay())
	if err != nil {
		return created, false, err
	}
	return created, false, writeFile(path, append(merged, '\n'), 0o644)
}

// removePolicy takes the extension entry out of path, and deletes the file
// when Ryoku created it and nothing else is left in it.
func removePolicy(path string, created bool) error {
	cur, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc map[string]any
	if json.Unmarshal(cur, &doc) != nil {
		return nil // not ours to repair
	}
	pol, _ := doc["policies"].(map[string]any)
	ext, _ := pol["ExtensionSettings"].(map[string]any)
	if _, ok := ext[FirefoxExtID]; !ok {
		return nil
	}
	delete(ext, FirefoxExtID)
	if len(ext) == 0 {
		delete(pol, "ExtensionSettings")
	}
	if created && len(pol) == 0 && len(doc) == 1 {
		return os.Remove(path)
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(out, '\n'), 0o644)
}
