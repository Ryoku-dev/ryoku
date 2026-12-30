package main

import (
	"embed"
	"encoding/json"
	"sort"
	"strings"

	wm "ryoku-wm"
)

//go:embed schema*.json
var schemaFS embed.FS

// runSchema prints Umbriel's exclusive settings rows, in the shape the Hub's
// settings renderer already consumes. The rows live in topical files
// (schema.json plus schema_layout.json, schema_input.json, schema_anim.json
// and schema_rules.json), one concern each; this concatenates them into the
// single rows array the Hub expects, so Umbriel's exclusives surface without
// a Hub edit. Only rows with a real writer or action are listed.
func runSchema() error {
	rows, err := loadSchemaRows()
	if err != nil {
		return err
	}
	rows = wm.WithInstalledKeysounds(rows, profileRowKey, wm.KeysoundsUserDir(), wm.KeysoundsShippedDir)
	rows, err = withInstalledEffects(rows, installedEffects(bundledEffectsDir(), userEffectsDir()), effectConfigKeys())
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(rows)
}

const profileRowKey = "wm.umbriel.keysounds.profile"

// loadSchemaRows reads every embedded schema*.json array and concatenates
// them in a stable filename order, so the row set is deterministic across
// builds.
func loadSchemaRows() ([]json.RawMessage, error) {
	entries, err := schemaFS.ReadDir(".")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasPrefix(n, "schema") && strings.HasSuffix(n, ".json") {
			names = append(names, n)
		}
	}
	sort.Strings(names)

	rows := []json.RawMessage{}
	for _, n := range names {
		b, err := schemaFS.ReadFile(n)
		if err != nil {
			return nil, err
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(b, &arr); err != nil {
			return nil, err
		}
		rows = append(rows, arr...)
	}
	return rows, nil
}
