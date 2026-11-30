package main

import (
	"encoding/json"
	"testing"
)

func TestFullSceneSettingsAvailabilitySurvivesTransport(t *testing.T) {
	assertScope := func(t *testing.T, settings ShellSettings) {
		t.Helper()
		encoded, err := json.Marshal(settings)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		if err := json.Unmarshal(encoded, &result); err != nil {
			t.Fatal(err)
		}
		if result["requiresSubshell"] != true {
			t.Fatalf("full-scene settings availability lost: %s", encoded)
		}
	}
	t.Run("manifest", func(t *testing.T) {
		var manifest ShellManifest
		if err := json.Unmarshal([]byte(`{"settings":{"ipc":"phone","call":"settings","requiresSubshell":true}}`), &manifest); err != nil {
			t.Fatal(err)
		}
		assertScope(t, manifest.Settings)
	})
	t.Run("shipped", func(t *testing.T) {
		f := newShellFixture(t)
		f.addShipped("phone", shippedTOML("phone")+"requiresSubshell = true\n")
		items, problems, err := discoverShippedShells()
		if err != nil || len(problems) != 0 || len(items) != 1 {
			t.Fatalf("discover settings availability: items=%d problems=%v err=%v", len(items), problems, err)
		}
		assertScope(t, items[0].Shell.Settings)
	})
}
