package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// studioCLIHome gives the commands a sandbox and the checkout's own studio files
func studioCLIHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	shell, err := filepath.Abs("../../shell")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_SHELL_DIR", shell)
	return home
}

// studioSay runs one command and answers what it would print
func studioSay(t *testing.T, args ...string) string {
	t.Helper()
	v, err := studioCommand(args, strings.NewReader(""))
	if err != nil {
		t.Fatalf("studio %s: %v", strings.Join(args, " "), err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestStudioEditsEverySettingByName(t *testing.T) {
	home := studioCLIHome(t)
	id, dir, err := studioCreate("Test", "", false)
	if err != nil {
		t.Fatal(err)
	}
	studioSay(t, "set", id, "card.palette.accent=#00ffaa", "loop=3", "card.effects.foil.strength=0.7", "planes.art1.blend=add")
	var layer studioLayer
	if err = json.Unmarshal([]byte(studioSay(t, "add", id, "shape", "src=shape/circle", "color=accent", "w=0.3", "motion=bob:0.5:2,spin")), &layer); err != nil {
		t.Fatal(err)
	}
	if layer.Color != "#00ffaa" || len(layer.Motion) != 2 || layer.Motion[0].Speed != 2 {
		t.Fatalf("layer = %+v", layer)
	}
	// a circle stays round on the wide art plane
	if ratio := layer.W * 1120 / (layer.H * 780); ratio < 0.99 || ratio > 1.01 {
		t.Fatalf("circle is %.2f wide for its height", ratio)
	}
	studioSay(t, "update", id, "all", "shadow.blur=0.9", "fill.kind=radial", "name=Sun")
	studioSay(t, "add", id, "text", "text=2026", "plane=frame")
	studioSay(t, "order", id, layer.ID, "front")
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	if l := p.Layers[0]; l.Name != "Sun" || l.Shadow == nil || l.Shadow.Blur != 0.9 || l.Fill == nil || l.Fill.Kind != "radial" {
		t.Fatalf("layer = %+v", l)
	}
	if p.Layers[1].Text != "2026" || p.Loop != 3 || p.Card.Effects[0].Strength != 0.7 || p.Planes.Art1.Blend != "add" {
		t.Fatalf("project = %+v", p)
	}
	studioSay(t, "unset", id, "layers."+layer.ID+".shadow")
	studioSay(t, "unset", id, "card.effects.foil")
	if got := studioSay(t, "get", id, "card.effects"); got != "[]" {
		t.Fatalf("effects = %s", got)
	}

	for name, args := range map[string][]string{
		"unknown setting":  {"get", id, "card.pallete"},
		"unknown shape":    {"add", id, "shape", "src=shape/circl"},
		"unknown layer":    {"update", id, "nope", "x=1"},
		"out of type":      {"set", id, "loop=long"},
		"no such field":    {"set", id, "card.sparkle=1"},
		"kind is fixed":    {"update", id, layer.ID, "kind=text"},
		"unknown template": {"create", "--template", "../x"},
	} {
		if _, err := studioCommand(args, strings.NewReader("")); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err = studioCommand([]string{"add", id, "shape", "src=shape/circl"}, nil); err == nil || !strings.Contains(err.Error(), "shape/circle") {
		t.Errorf("no suggestion: %v", err)
	}

	// QML of the reader's own: a layer, then the whole face, and what a submission says of them
	qml := filepath.Join(home, "Rain.qml")
	if err = os.WriteFile(qml, []byte("import QtQuick\nItem {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	studioSay(t, "import", id, qml)
	studioSay(t, "add", id, "qml", "src=Rain.qml")
	studioSay(t, "set", id, "face=Rain.qml")
	if _, err = os.Stat(filepath.Join(dir, "qml", "Rain.qml")); err != nil {
		t.Fatal(err)
	}
	check, err := studioCheck(id)
	if err != nil || !check.CanSubmit || check.Frames["art0"] != 36 || len(check.Notes) != 3 {
		t.Fatalf("check = %+v, %v", check, err)
	}
	studioSay(t, "set", id, "card.palette.ink=#222222")
	if check, _ = studioCheck(id); check.CanSubmit {
		t.Fatal("low contrast passed the check")
	}

	// a pasted drawing and a picture land in the project itself
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 0h10v10z"/></svg>`
	if _, err = studioCommand([]string{"paste", id, "--add", "--plane", "frame"}, strings.NewReader(svg)); err != nil {
		t.Fatal(err)
	}
	if p, _, _ = studioLoad(id); p.Layers[len(p.Layers)-1].Plane != "frame" || len(p.Assets) != 1 {
		t.Fatalf("pasted = %+v", p.Layers)
	}

	studioSay(t, "wear", id)
	if live := studioWornLive(); live == nil || live.ID != id {
		t.Fatalf("worn = %+v", live)
	}
	studioSay(t, "delete", id)
	if studioWornLive() != nil {
		t.Fatal("a deleted design is still worn")
	}
}

// every template opens, uses library shapes that exist, has its picture and can be submitted
func TestStudioTemplatesCanBeSubmitted(t *testing.T) {
	studioCLIHome(t)
	list, err := studioTemplates()
	if err != nil || len(list) == 0 {
		t.Fatalf("templates = %v, %v", list, err)
	}
	for _, one := range list {
		id, _, err := studioCreate("", one.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		check, err := studioCheck(id)
		if err != nil || !check.CanSubmit {
			t.Errorf("%s: %+v, %v", one.ID, check.Problems, err)
		}
		p, _, _ := studioLoad(id)
		doc, _ := studioDoc(p)
		if err = studioKnownSources(doc); err != nil {
			t.Errorf("%s: %v", one.ID, err)
		}
		if !studioRegular(one.Thumb) {
			t.Errorf("%s has no picture", one.ID)
		}
	}
}

func TestStudioGuideHasEveryTopic(t *testing.T) {
	for _, topic := range studioGuideOrder {
		if v, err := studioCommand([]string{"guide", topic}, nil); err != nil || len(v.(studioText)) < 400 {
			t.Errorf("guide %s: %v", topic, err)
		}
	}
	schema := studioSchema().(map[string]any)
	caps, _ := schema["capabilities"].([]string)
	for _, name := range []string{"save-base", "save-copy", "save-copy-missing", "import-file-only", "render-base", "render-copy", "pack-lease", "depth-patch", "cloud-patch"} {
		if !slices.Contains(caps, name) {
			t.Errorf("missing capability %s", name)
		}
	}
	// Sharing is the owner's own step; every other example checks a plane,
	// since a whole card carries its ID, profile and system specs.
	for _, topic := range studioGuideOrder {
		for _, line := range strings.Split(studioSay(t, "guide", topic), "\\n") {
			whole := strings.Contains(line, "studio render ") && !strings.Contains(line, "--plane")
			if whole && (topic == "agent" || topic != "share" && strings.HasPrefix(line, "    ")) {
				t.Errorf("guide %s renders a whole card to look at: %s", topic, line)
			}
		}
	}
	if len(schema["planes"].(map[string]any)) != len(studioPlaneSizes) {
		t.Error("the schema misses a plane")
	}
}

// A usage error is its command's help line, so it names every flag the help does
func TestStudioPatchUsageMatchesHelp(t *testing.T) {
	var help []string
	for _, line := range strings.Split(studioUsage, "\n") {
		command, _, _ := strings.Cut(strings.TrimSpace(line), "   ")
		help = append(help, command)
	}
	for _, command := range []string{"depth", "cloud"} {
		_, err := studioCommand([]string{command}, nil)
		if err == nil || !slices.Contains(help, strings.TrimPrefix(err.Error(), "usage: ")) {
			t.Errorf("studio %s answers %v, not its help line", command, err)
		}
	}
}

func TestProfileSettingsByName(t *testing.T) {
	studioCLIHome(t)
	if err := profileSet([]string{"hero.zoom=1.5", "text.name=2026", "homeView=card", `text.epithets=["One","Two"]`}); err != nil {
		t.Fatal(err)
	}
	if v, err := profileGet("text.name"); err != nil || v != "2026" {
		t.Fatalf("name = %v, %v", v, err)
	}
	for _, bad := range []string{"hero.zoom=9", "hero.colour=red", "text.epithets=One", "homeView=wall", "zoom"} {
		if profileSet([]string{bad}) == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if err := profileUnset("hero.zoom"); err != nil {
		t.Fatal(err)
	}
	if v, _ := profileGet("hero"); len(v.(map[string]any)) != 0 {
		t.Fatalf("hero = %v", v)
	}
}
