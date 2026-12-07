package config

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"ryoku/oni/app/internal/protocol"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
}

// validated is settings as a reader of the wire takes them: text over the
// defaults, then validated
func validated(t *testing.T, text string) protocol.Settings {
	t.Helper()
	s := Defaults()
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		t.Fatal(err)
	}
	Validate(&s)
	return s
}

func TestValidateFallsBackFromModelsTheRouterCannotRoute(t *testing.T) {
	settings := Defaults()
	settings.Ask.Model = "nonsense"
	settings.Agent.Model = "haiku"
	settings.Agent.Options = map[string]string{"": "high"}
	Validate(&settings)
	if settings.Ask.Model != protocol.RouteAuto || settings.Agent.Model != protocol.RouteAuto {
		t.Fatalf("models = %q, %q", settings.Ask.Model, settings.Agent.Model)
	}
	if settings.Agent.Options != nil {
		t.Fatalf("options = %#v", settings.Agent.Options)
	}
}

func TestMergeRejectsModelsTheRouterCannotRoute(t *testing.T) {
	current := Defaults()
	patches := []string{
		`{"ask":{"model":"nonsense"}}`,
		`{"agent":{"model":"haiku"}}`,
		`{"agent":{"options":{"effort":""}}}`,
	}
	for _, patch := range patches {
		_, err := Merge(current, json.RawMessage(patch))
		var protocolErr *protocol.Error
		if !errors.As(err, &protocolErr) || protocolErr.Code != protocol.CodeBadRequest {
			t.Fatalf("patch %s error = %#v", patch, err)
		}
	}
	next, err := Merge(current, json.RawMessage(`{"agent":{"model":"ryoni-models/lfm3-omni-2b","options":{"effort":"low"},"plan":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	if next.Agent.Model != "ryoni-models/lfm3-omni-2b" || next.Agent.Options["effort"] != "low" || !next.Agent.Plan {
		t.Fatalf("agent = %#v", next.Agent)
	}
}

func TestValidateAcceptsQualifiedNestedModelID(t *testing.T) {
	settings := Defaults()
	settings.Ask.Model = "kilo/nvidia/nemotron:free"
	Validate(&settings)
	if settings.Ask.Model != "kilo/nvidia/nemotron:free" {
		t.Fatalf("model = %q", settings.Ask.Model)
	}
}

func TestLocalAPIIsOffUntilAskedFor(t *testing.T) {
	if settings := Defaults(); settings.API.Enabled || settings.API.Port != protocol.DefaultAPIPort {
		t.Fatalf("a machine that never changed a setting has api = %#v", settings.API)
	}
}

func TestAPISettingsSurviveTheWire(t *testing.T) {
	next, err := Merge(Defaults(), json.RawMessage(`{"api":{"enabled":true,"port":4100}}`))
	if err != nil {
		t.Fatal(err)
	}
	if loaded := roundTrip(t, next); !loaded.API.Enabled || loaded.API.Port != 4100 {
		t.Fatalf("api after a trip over the wire = %#v", loaded.API)
	}
}

func TestAPIPortBelowWhatAUserCanBindIsRefused(t *testing.T) {
	for _, patch := range []string{`{"api":{"port":80}}`, `{"api":{"port":70000}}`} {
		if _, err := Merge(Defaults(), json.RawMessage(patch)); err == nil {
			t.Fatalf("patch %s was accepted", patch)
		}
	}
}

// roundTrip sends settings over the wire and reads them back validated.
func roundTrip(t *testing.T, s protocol.Settings) protocol.Settings {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	loaded := Defaults()
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	Validate(&loaded)
	return loaded
}
