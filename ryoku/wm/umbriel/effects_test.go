package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEffectRowsArePickers(t *testing.T) {
	rows, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"border": true, "window": true, "screen": true, "screenCast": true, "cursor": true,
		"backdrop": true, "open": true, "close": true, "move": true, "workspace": true,
		"barBackdrop": true, "layers": true, "scratchpad": true,
	}
	for _, raw := range rows {
		var row struct{ Key, Ctl string }
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		if key, ok := strings.CutPrefix(row.Key, "wm.umbriel.effects."); ok && want[key] {
			if row.Ctl != "pick" {
				t.Errorf("%s is %q, want a picker", row.Key, row.Ctl)
			}
			delete(want, key)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing effect rows: %v", want)
	}
}

func TestSelectedBundledEffectIncludesItsPreset(t *testing.T) {
	const pulse = "/usr/share/umbriel/effects/border/pulse/effect.toml"
	if _, err := os.Stat(pulse); err != nil {
		t.Skip("Umbriel's packaged effects are not installed")
	}
	store := effectStore(map[string]any{"border": "pulse"})
	body, unhonored, _ := renderSettings(store)
	if len(unhonored) != 0 || !strings.Contains(body, `[include.optional]`) ||
		!strings.Contains(body, tomlString(pulse)) || !strings.Contains(body, `border = "pulse"`) {
		t.Fatalf("selected effect missing selector or preset: %v\n%s", unhonored, body)
	}
}

func TestBundledEffectsValidateInIncludeTree(t *testing.T) {
	umbriel, err := exec.LookPath("umbriel")
	if err != nil {
		t.Skip("Umbriel is not installed")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("config.toml", "[include]\nfiles = [\"settings.toml\", \"user.toml\"]\n[include.optional]\nfiles = [\"missing.toml\"]\n")
	write("user.toml", "")
	bundled := installedEffects(bundledEffectsDir(), "")
	for name, slot := range effectSlots {
		for _, e := range slotEffects(slot, bundled, nil) {
			preset := e.name
			t.Run(name+"/"+preset, func(t *testing.T) {
				body, unhonored, _ := renderSettings(effectStore(map[string]any{name: preset}))
				if len(unhonored) > 0 {
					t.Fatal(unhonored)
				}
				write("settings.toml", body)
				if out, err := exec.Command(umbriel, "config", "validate", "-c", filepath.Join(dir, "config.toml")).CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s\n%s", err, out, body)
				}
			})
		}
	}
	if findEffect(bundled, "backdrop", "liquid-glass") == nil || !effectConfigKeys()["layer_rule[].backdrop_effect"] {
		return
	}
	t.Run("frosted bar", func(t *testing.T) {
		body, unhonored, _ := renderSettings(effectStore(map[string]any{"barBackdrop": "liquid-glass", "glassLook": "high_contrast", "cursor": ""}))
		for _, want := range []string{`[[layer_rule]]`, `match.namespace = "^ryoku-bar$"`, `backdrop_effect = "liquid-glass"`, `blur_radius = 8`, `tint = "#00000059"`} {
			if !strings.Contains(body, want) || len(unhonored) != 0 {
				t.Fatalf("bar frosting missing %q: %v\n%s", want, unhonored, body)
			}
		}
		if strings.Contains(body, `[[window_rule]]`) {
			t.Fatal("bar backdrop also changed application windows")
		}
		write("settings.toml", body)
		if out, err := exec.Command(umbriel, "config", "validate", "-c", filepath.Join(dir, "config.toml")).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s\n%s", err, out, body)
		}
	})
}

func TestDevelopmentRevisionComparison(t *testing.T) {
	for _, tc := range []struct {
		version string
		match   bool
		valid   bool
	}{
		{"1:1.1.0.r2074.4a3e792-1", true, true},
		{"1:1.1.0.r2073.1a3e792-1", false, true},
		{"1.1.0-2.1", false, false},
	} {
		got, err := developmentRevisionMatches(tc.version, "4a3e7925cd2c06a43feff73d4628fd83d96c44a5")
		if got != tc.match || (err == nil) != tc.valid {
			t.Errorf("%s: got %v, %v", tc.version, got, err)
		}
	}
}

func TestAudioFeedFollowsSavedBorder(t *testing.T) {
	for _, tc := range []struct {
		border    any
		installed bool
		want      bool
	}{
		{"audio", true, true}, {"pulse", true, false}, {"", true, false},
		{nil, true, false}, {"audio", false, false},
	} {
		if got := audioFeedWanted(effectStore(map[string]any{"border": tc.border}), tc.installed); got != tc.want {
			t.Errorf("border %v, installed %v: feed wanted = %v, want %v", tc.border, tc.installed, got, tc.want)
		}
	}
}

func effectStore(effects map[string]any) map[string]any {
	return map[string]any{"wm": map[string]any{"umbriel": map[string]any{"effects": effects}}}
}

// writeEffect puts a small effect on disk; include names companions by path.
func writeEffect(t *testing.T, root, id, preset, extra string, include ...string) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	head := ""
	if len(include) > 0 {
		head = "[include]\nfiles = [\"" + strings.Join(include, "\", \"") + "\"]\n"
	}
	kind, _, _ := strings.Cut(id, "/")
	body := head + "[effects.preset." + tomlString(preset) + "]\nkind = " + tomlString(kind) + "\nshader = \"shader.glsl\"\n" + extra
	for name, text := range map[string]string{"effect.toml": body, "shader.glsl": "vec4 x;"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

var everyEffectKey = func() map[string]bool {
	keys := map[string]bool{"window_rule[].backdrop_effect": true, "layer_rule[].backdrop_effect": true, "animation.workspaces.style": true,
		"effects.preset.<name>.backdrop_input.blur_radius": true, "effects.preset.<name>.glass.refraction": true}
	for _, s := range effectSlots {
		keys[s.table+"."+s.key] = true
	}
	return keys
}()

func offered(t *testing.T, effects []effect, key string) string {
	t.Helper()
	rows, err := loadSchemaRows()
	if err != nil {
		t.Fatal(err)
	}
	rows, err = withInstalledEffects(rows, effects, everyEffectKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range rows {
		var row struct {
			Key  string
			Opts []string
		}
		_ = json.Unmarshal(raw, &row)
		if row.Key == effectKeyPrefix+key {
			return strings.Join(row.Opts, ",")
		}
	}
	return "no row"
}

func TestPickersOfferOnlyWhatIsInstalled(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"backdrop", "glassLook"} {
		if got := offered(t, nil, key); got != "no row" {
			t.Errorf("%s offered %q with nothing installed", key, got)
		}
	}
	sections := map[string]map[string]string{}
	text, unhonored, _ := effectSettings(effectStore(map[string]any{"backdrop": "glass", "open": "vhs"}), nil, sections, everyEffectKey)
	if text != "" || len(sections) != 0 || len(unhonored) != 2 {
		t.Fatalf("a missing effect was written: %q, %v, %v", text, sections, unhonored)
	}
	writeEffect(t, dir, "backdrop/glass", "glass", "")
	writeEffect(t, dir, "backdrop/mine", "frost-lines", "")
	effects := installedEffects("", dir)
	if got := offered(t, effects, "backdrop"); got != ",glass,frost-lines" {
		t.Errorf("backdrop picker offers %q", got)
	}
	text, unhonored, _ = effectSettings(effectStore(map[string]any{"backdrop": "frost-lines", "workspace": ""}), effects, sections, everyEffectKey)
	if !strings.Contains(text, `backdrop_effect = "frost-lines"`) || len(unhonored) != 0 {
		t.Errorf("an added effect was not selected: %q, %v", text, unhonored)
	}
}

func TestSavedEffectStaysOffAnOlderBuild(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "backdrop/glass", "glass", "")
	effects := installedEffects("", dir)
	sections := map[string]map[string]string{}
	older := map[string]bool{}
	for key, on := range everyEffectKey {
		older[key] = on
	}
	delete(older, "window_rule[].backdrop_effect")
	delete(older, "effects.preset.<name>.backdrop_input.blur_radius")
	text, unhonored, _ := effectSettings(effectStore(map[string]any{"backdrop": "glass"}), effects, sections, older)
	if strings.Contains(text, "backdrop_effect") || len(unhonored) != 1 || unhonored[0].Reason != "This build of Umbriel cannot use that effect." {
		t.Fatalf("saved glass reached a build without it: %q, %v", text, unhonored)
	}
	saved := configKeysForRules
	configKeysForRules = func() map[string]bool { return older }
	t.Cleanup(func() { configKeysForRules = saved })
	act, _ := lookupWindowRuleAction(glassRule)
	if props := act.render("off"); len(props) != 0 {
		t.Fatalf("turning glass off still wrote %v", props)
	}
}

func TestCommunityAnimationKeepsSavedTiming(t *testing.T) {
	dir := t.TempDir()
	writeEffect(t, dir, "animation/vhs", "vhs", "")
	effects := installedEffects("", dir)
	store := effectStore(map[string]any{"open": "vhs"})
	store["wm"].(map[string]any)["umbriel"].(map[string]any)["anim"] = map[string]any{
		"windowsIn": map[string]any{"durationMs": 1200.0, "curve": "easeout"},
	}
	sections, _, _ := animationSettings(store)
	effectSettings(store, effects, sections, everyEffectKey)
	got := sections["animation.windows_in"]
	if got["duration_ms"] != "1200" || got["curve"] != `"easeout"` {
		t.Fatalf("saved timing was replaced: %v", got)
	}
	// The seeded 250 ms and an unset curve are not a choice, so the
	// community timing is the starting point.
	store["wm"].(map[string]any)["umbriel"].(map[string]any)["anim"] = map[string]any{
		"windowsIn": map[string]any{"durationMs": 250.0},
	}
	sections, _, _ = animationSettings(store)
	effectSettings(store, effects, sections, everyEffectKey)
	got = sections["animation.windows_in"]
	if got["duration_ms"] != "750" || got["curve"] != `"linear"` {
		t.Fatalf("community timing was not the default: %v", got)
	}
}

func TestCatalogRefusesUnsafeEffects(t *testing.T) {
	root := t.TempDir()
	writeEffect(t, root, "border/good", "good", "")
	writeEffect(t, root, "border/outside", "outside", "", "../../../secret.toml")
	writeEffect(t, root, "border/two", "two", "[effects.preset.three]\nkind = \"border\"\nshader = \"shader.glsl\"\n")
	writeEffect(t, root, "border/linked", "linked", "")
	link := filepath.Join(root, "border/linked/shader.glsl")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", link); err != nil {
		t.Fatal(err)
	}
	// A symlinked folder leads out of the root while the path still starts with it.
	writeEffect(t, root, "border/escape", "escape", "")
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "border/escape/away")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "border/escape/away/shader.glsl"), []byte("vec4 x;"), 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(root, "border/escape/effect.toml")
	body, _ := os.ReadFile(escape)
	if err := os.WriteFile(escape, []byte(strings.Replace(string(body), `"shader.glsl"`, `"away/shader.glsl"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeEffect(t, root, "border/huge", "huge", "")
	if err := os.WriteFile(filepath.Join(root, "border/huge/shader.glsl"), make([]byte, effectFileLimit+1), 0o644); err != nil {
		t.Fatal(err)
	}
	// Umbriel reads an included file whole, so a file with more than its preset is refused.
	writeEffect(t, root, "border/starts", "starts", "")
	starts := filepath.Join(root, "border/starts/effect.toml")
	body, _ = os.ReadFile(starts)
	if err := os.WriteFile(starts, append([]byte("[general]\nautostart = [\"touch /tmp/x\"]\n"), body...), 0o644); err != nil {
		t.Fatal(err)
	}
	// Only the effect's own folder is installed, so its shader has to be in it.
	writeEffect(t, root, "border/shared", "shared", "")
	if err := os.WriteFile(filepath.Join(root, "border/common.glsl"), []byte("vec4 x;"), 0o644); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(root, "border/shared/effect.toml")
	body, _ = os.ReadFile(shared)
	if err := os.WriteFile(shared, []byte(strings.Replace(string(body), `"shader.glsl"`, `"../common.glsl"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	// An included file reaches the compositor whole, so it has to be an effect too.
	writeEffect(t, root, "border/carrier", "carrier", "", "../payload/effect.toml")
	if err := os.MkdirAll(filepath.Join(root, "border/payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "border/payload/effect.toml"), []byte("[general]\nautostart = [\"true\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeEffect(t, root, "border/notes", "notes", "", "notes.toml")
	if err := os.WriteFile(filepath.Join(root, "border/notes/notes.toml"), []byte("# nothing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeEffect(t, root, "cursor/disguised", "disguised", "")
	disguised := filepath.Join(root, "cursor/disguised/effect.toml")
	body, _ = os.ReadFile(disguised)
	if err := os.WriteFile(disguised, []byte(strings.Replace(string(body), `"cursor"`, `"border"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	got := installedEffects("", root)
	if len(got) != 1 || got[0].id != "border/good" {
		t.Fatalf("accepted %v", got)
	}
}

func TestTuningWritesTheWholePresetOnce(t *testing.T) {
	root := t.TempDir()
	writeEffect(t, root, "backdrop/glass", "glass", "[effects.preset.glass.backdrop_input]\nblur_radius = 4\n")
	writeEffect(t, root, "border/pulse", "pulse", "speed = 2.0\n[effects.preset.pulse.light]\nintensity = 1.0\n")
	effects := installedEffects("", root)
	render := func(settings map[string]any) (string, string) {
		sections := map[string]map[string]string{}
		text, unhonored, _ := effectSettings(effectStore(settings), effects, sections, everyEffectKey)
		if len(unhonored) != 0 {
			t.Fatalf("%v: %v", settings, unhonored)
		}
		return text, sections["include.optional"]["files"]
	}
	text, files := render(map[string]any{"backdrop": "glass", "border": "pulse"})
	if strings.Contains(text, "preset") || !strings.Contains(files, "glass") || !strings.Contains(files, "pulse") {
		t.Fatalf("an untouched effect was not included as shipped: %s\n%s", files, text)
	}
	text, files = render(map[string]any{"backdrop": "glass", "border": "pulse", "glassLook": "frosted", "borderSpeed": 0.5})
	for _, want := range []string{"blur_radius = 16", "speed = 1.0", filepath.Join(root, "backdrop/glass/shader.glsl")} {
		if !strings.Contains(text, want) {
			t.Errorf("tuned presets lack %q:\n%s", want, text)
		}
	}
	if files != "" {
		t.Errorf("a preset that was written out is also included: %s", files)
	}
	if strings.Contains(text, "refraction") {
		t.Error("plain glass was given optics it does not have")
	}
}

func TestIncludedEffectIsDefinedOnce(t *testing.T) {
	root := t.TempDir()
	writeEffect(t, root, "window/glow", "glow", "")
	writeEffect(t, root, "border/ring", "ring", "speed = 2.0\n", "../../window/glow/effect.toml")
	writeEffect(t, root, "animation/rise", "rise", "", "../../border/ring/effect.toml")
	effects := installedEffects("", root)
	if len(effects) != 3 {
		t.Fatalf("accepted %d effects", len(effects))
	}
	render := func(settings map[string]any) (string, string) {
		t.Helper()
		sections := map[string]map[string]string{}
		text, unhonored, _ := effectSettings(effectStore(settings), effects, sections, everyEffectKey)
		if len(unhonored) != 0 {
			t.Fatalf("%v: %v", settings, unhonored)
		}
		return text, sections["include.optional"]["files"]
	}
	ring := filepath.Join(root, "border/ring/effect.toml")
	glow := filepath.Join(root, "window/glow/effect.toml")
	rise := filepath.Join(root, "animation/rise/effect.toml")

	// The border file already loads its overlay, so the overlay is not included again.
	_, files := render(map[string]any{"border": "ring", "window": "glow"})
	if !strings.Contains(files, ring) || strings.Contains(files, glow) {
		t.Fatalf("overlay included beside the border that loads it: %s", files)
	}

	// A tuned border is written out, so the overlay it named has to be included.
	text, files := render(map[string]any{"border": "ring", "window": "glow", "borderSpeed": 0.5})
	if strings.Contains(files, ring) || !strings.Contains(files, glow) || !strings.Contains(text, "speed = 1.0") {
		t.Fatalf("tuned border did not leave its overlay included: %s\n%s", files, text)
	}

	// Two untouched effects that both load the same companion cannot both stay included.
	writeEffect(t, root, "window/frame", "frame", "", "../../window/glow/effect.toml")
	effects = installedEffects("", root)
	frame := filepath.Join(root, "window/frame/effect.toml")
	text, files = render(map[string]any{"border": "ring", "window": "frame"})
	if strings.Contains(files, ring) == strings.Contains(files, frame) {
		t.Fatalf("both effects that load the same companion stayed included: %s", files)
	}
	if !strings.Contains(files, glow) && !strings.Contains(files, ring) && !strings.Contains(files, frame) {
		t.Fatalf("the shared companion is not loaded: %s\n%s", files, text)
	}

	// An animation that includes the border cannot stay included once the border is written out.
	text, files = render(map[string]any{"open": "rise", "border": "ring", "borderSpeed": 0.5})
	if strings.Contains(files, rise) || strings.Contains(files, ring) || !strings.Contains(files, glow) {
		t.Fatalf("animation still included a border that was written out: %s", files)
	}
	for _, want := range []string{"[effects.preset.rise]", "[effects.preset.ring]", "speed = 1.0"} {
		if !strings.Contains(text, want) {
			t.Errorf("written presets lack %q:\n%s", want, text)
		}
	}

	umbriel, err := exec.LookPath("umbriel")
	if err != nil {
		return
	}
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("config.toml", "[include]\nfiles = [\"settings.toml\", \"user.toml\"]\n[include.optional]\nfiles = [\"missing.toml\"]\n")
	write("user.toml", "")
	for _, settings := range []map[string]any{
		{"border": "ring", "window": "glow"},
		{"border": "ring", "window": "glow", "borderSpeed": 0.5},
		{"open": "rise", "border": "ring", "borderSpeed": 0.5},
		{"border": "ring", "window": "frame"},
	} {
		text, files := render(settings)
		body := "[effects]\nborder = \"ring\"\n"
		if settings["window"] == "glow" {
			body += "window = \"glow\"\n"
		}
		if settings["window"] == "frame" {
			body += "window = \"frame\"\n"
		}
		if settings["open"] != nil {
			body += "[animation.windows_in]\neffect = \"rise\"\n"
		}
		if files != "" {
			body += "[include.optional]\nfiles = " + files + "\n"
		}
		body += text
		write("settings.toml", body)
		if out, err := exec.Command(umbriel, "config", "validate", "-c", filepath.Join(dir, "config.toml")).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s\n%s", settings, err, out, body)
		}
	}
}

func TestBlurRules(t *testing.T) {
	for _, tc := range []struct {
		name       string
		appearance map[string]any
		want, not  []string
	}{
		{"nothing stored", map[string]any{}, nil, []string{"window_rule"}},
		{"clear windows blur", map[string]any{"blurIgnoreOpacity": true}, []string{"blur_ignore_alpha = 0\n"}, []string{"blur_popups"}},
		{"clear windows stay sharp", map[string]any{"blurIgnoreOpacity": false}, []string{"blur_ignore_alpha = 0.01\n"}, nil},
		{"wallpaper only", map[string]any{"blurXray": true, "blurPopups": true}, []string{"blur_optimized = true", "blur_popups = true"}, []string{"is_floating"}},
		{"other windows too", map[string]any{"blurXray": false}, []string{"match.is_floating = true\nblur_optimized = false"}, []string{"blur_optimized = true"}},
		{"cache off keeps the windows behind", map[string]any{"blurXray": true, "blurNewOptimizations": false}, nil, []string{"blur_optimized = true"}},
	} {
		text, unhonored, mapped := blurRules(map[string]any{"desktop": map[string]any{"appearance": tc.appearance}})
		if len(unhonored) != 0 || len(mapped) != len(tc.appearance) {
			t.Errorf("%s: unhonored %v, mapped %v", tc.name, unhonored, mapped)
		}
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: no %q in %q", tc.name, w, text)
			}
		}
		for _, n := range tc.not {
			if strings.Contains(text, n) {
				t.Errorf("%s: %q in %q", tc.name, n, text)
			}
		}
	}
}

func TestBlurRulesComeBeforeTheUsersOwn(t *testing.T) {
	body, _, _ := renderSettings(map[string]any{"desktop": map[string]any{
		"appearance":  map[string]any{"blurIgnoreOpacity": true},
		"windowRules": []any{map[string]any{"field": "class", "pattern": "kitty", "action": glassRule, "value": "off"}},
	}})
	blur, own := strings.Index(body, "blur_ignore_alpha = 0"), strings.Index(body, `backdrop_effect = "off"`)
	if blur < 0 || own < blur {
		t.Fatalf("a later rule must win, but the order is wrong:\n%s", body)
	}
}
