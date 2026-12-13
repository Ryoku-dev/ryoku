package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTransitionCatalog(t *testing.T) {
	spec, _ := specFor("transition.shader")
	seen := map[string]bool{}
	families := map[string]int{}
	for _, opt := range spec.Transitions {
		if seen[opt.ID] || opt.ID == "" {
			t.Fatalf("duplicate or empty transition %q", opt.ID)
		}
		seen[opt.ID] = true
		if err := validateSetting("transition.shader", opt.ID); err != nil {
			t.Fatal(err)
		}
		families[opt.Family]++
		shader := opt.ID
		switch opt.Family {
		case "sand":
			shader = "sand-base"
		case "ryoku":
			if _, ok := lookupTransitionPreset(opt.ID); !ok || opt.Reveal == nil {
				t.Fatalf("missing reveal preview for %q", opt.ID)
			}
			continue
		}
		base := filepath.Join("../../quickshell/shell/modules/wallpaper/skwd", shader+".frag")
		for _, path := range []string{base, base + ".qsb"} {
			if st, err := os.Stat(path); err != nil || st.Size() == 0 {
				t.Errorf("missing shader %s", path)
			}
		}
	}
	if families["studio"] != 5 || families["sand"] != 9 || families["ryoku"] != len(transitionPresets) ||
		len(seen) != 53+len(transitionPresets) {
		t.Fatalf("incomplete catalog: %v", families)
	}
	if validateSetting("transition.shader", "sand-unknown") == nil {
		t.Fatal("accepted a shader without a renderer")
	}
}

func TestTransitionFamilySelectsUsableEffect(t *testing.T) {
	d := newSettingsDaemon(t)
	set := func(values map[string]any) {
		t.Helper()
		if r := d.settingsSet(&request{}, map[string]any{"values": values}); r.Error != nil {
			t.Fatal(r.Error)
		}
	}
	set(map[string]any{"transition.family": "studio", "transition.durationMs": float64(620), "transition.fps": float64(24)})
	if got := d.transitionFor("switch"); got == nil || got.Shader != "photo-cutout" || got.DurationMs != 3400 || got.FPS != 24 {
		t.Fatalf("first studio pick: %+v", got)
	}
	for name, duration := range map[string]int{"photo-cutout": 3400, "slat-turn": 3400, "crop-relay": 3000, "sunlit-arcade": 3100, "paper-heart": 3900} {
		set(map[string]any{"transition.shader": name})
		if got := d.transitionFor("switch"); got == nil || got.Shader != name || got.DurationMs != duration {
			t.Errorf("%s: %+v", name, got)
		}
	}
	set(map[string]any{"transition.presetTiming": false})
	if got := d.transitionFor("switch"); got.DurationMs != 620 {
		t.Errorf("custom duration: %+v", got)
	}
	set(map[string]any{"transition.shader": "sand-helix", "transition.sandFps": float64(20)})
	if got := d.transitionFor("switch"); got.DurationMs != 4000 || got.FPS != 20 || got.Sand == nil || got.Sand.Style != 11 || d.settingString("transition.family") != "sand" {
		t.Fatalf("sand pick: %+v", got)
	}
	set(map[string]any{"transition.family": "random"})
	if got := d.settingString("transition.shader"); got != "random" {
		t.Fatalf("stale pinned shader %s", got)
	}
	set(map[string]any{"transition.family": "fade", "transition.shader": "slat-turn"})
	if got := d.settingString("transition.family"); got != "studio" {
		t.Fatalf("explicit shader lost to family %s", got)
	}
	if r := d.settingsReset(&request{}, map[string]any{"keys": []any{"transition.family"}}); r.Error != nil {
		t.Fatal(r.Error)
	}
	if got := d.settingString("transition.shader"); got != "random" {
		t.Fatalf("reset left shader %s pinned", got)
	}
	set(map[string]any{"transition.shader": "paper-heart", "transition.enabled": false})
	if cut := d.transitionFor("switch"); cut == nil || cut.Kind != "cut" || revealMs(cut) != 0 {
		t.Fatalf("disabled transition should skip the startup fade and playback delay: %+v", cut)
	}
	set(map[string]any{"transition.enabled": true})
	if d.transitionFor("init") != nil || d.transitionFor("live-reload") != nil {
		t.Fatal("restore played a transition")
	}
}

func TestTransitionScopeAndPickerMigration(t *testing.T) {
	d := newSettingsDaemon(t)
	d.store = openStore(t.TempDir())
	if err := os.MkdirAll(ryokuConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath(), []byte(`{
        "general":{"filterBarAlwaysVisible":false},
        "transition":{"family":"random","shader":"sand","sandPrimary":"B","shaderScopes":{"sand-bloom":"primary"}}
    }`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.migratePickerState()
	d.migratePickerState()
	if d.settingString("general.filterBarVisibility") != "hidden" || d.settingString("transition.family") != "sand" || d.settingString("transition.shader") != "sand-bloom" {
		t.Fatal("old picker selections were not preserved")
	}
	if got := d.transitionFor("switch", "A", "B"); got.Primary != "B" {
		t.Fatalf("wrong primary: %+v", got)
	}
	if got := d.transitionFor("switch", "A"); got.Primary != "A" {
		t.Fatalf("unavailable primary: %+v", got)
	}
	if err := d.setSetting("transition.shaderScopes", map[string]any{"sand-bloom": "all"}); err != nil {
		t.Fatal(err)
	}
	if got := d.transitionFor("switch", "A", "B"); got.Primary != "" {
		t.Fatalf("all outputs unexpectedly restricted: %+v", got)
	}
}

func TestTransitionFamilyOnlyMigration(t *testing.T) {
	d := newSettingsDaemon(t)
	d.store = openStore(t.TempDir())
	if err := os.MkdirAll(ryokuConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath(), []byte(`{
        "general":{"filterBarAlwaysVisible":false,"filterBarVisibility":"hover"},
        "transition":{"family":"sand"}
    }`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.migratePickerState()
	if d.settingString("general.filterBarVisibility") != "hover" || d.settingString("transition.shader") != "sand-bloom" {
		t.Fatal("explicit visibility or family-only selection lost")
	}
}
