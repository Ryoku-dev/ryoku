package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubshellExtrasStayInUseWithAnotherBar(t *testing.T) {
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	metadata := strings.Replace(shippedTOML("demo"), `entry = "qml/Scene.qml"`, "entry = \"qml/Scene.qml\"\nbarEntry = \"qml/bar/Main.qml\"\nsubshellOwns = [\"widgets\"]", 1)
	f.addShipped("demo", metadata)
	f.writeConfig("shell.json", map[string]any{"subshell": "demo", "barStyle": "orpheus"})
	result, err := runShellsSync(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Problems) != 0 {
		t.Fatal(result.Problems)
	}
	demo := indexItem(t, f.readIndex(), "subshells", "demo")
	if !demo.InUse {
		t.Fatal("selecting another bar discarded the complete subshell")
	}
	raw, _ := json.Marshal(demo)
	var record map[string]any
	_ = json.Unmarshal(raw, &record)
	if record["entry"] != "subshells/demo/qml/bar/Main.qml" || record["subshellEntry"] != "subshells/demo/qml/Scene.qml" {
		t.Fatalf("bar and subshell entries were conflated: %s", raw)
	}
	if len(f.readIndex().ActiveOwns) != 1 || f.readIndex().ActiveOwns[0] != "widgets" {
		t.Fatalf("subshell ownership lost with another bar: %v", f.readIndex().ActiveOwns)
	}
}

func presetFixture(t *testing.T) *shellFixture {
	t.Helper()
	f := newShellFixture(t)
	f.addShipped("orpheus", shippedTOML("orpheus"))
	f.addShipped("demo", shippedTOML("demo")+`
[shell.preset]
launcher = "demo-search"
[[provides.launcher]]
id = "demo-search"
name = "Demo Search"
entry = "qml/launcher/Main.qml"
`)
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "unrelated": 42, "dock": map[string]any{"design": "ryoku", "enabled": true}})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus", "hiddenApps": []string{"private.desktop"}})
	return f
}

func TestSubshellPresetAppliesDeclaredPartsAndPreservesOtherChoices(t *testing.T) {
	presetFixture(t)
	if err := runInternal([]string{"shells-apply", "demo"}); err != nil {
		t.Fatal(err)
	}
	shell, _ := readConfigState(defaultShellConfigPath())
	launcher, _ := readConfigState(defaultLauncherConfigPath())
	if shell["subshell"] != "demo" || shell["barStyle"] != "demo" || launcher["variant"] != "demo-search" {
		t.Fatalf("preset not applied: shell=%v launcher=%v", shell, launcher)
	}
	if shell["unrelated"] != float64(42) || shell["dock"].(map[string]any)["design"] != "ryoku" || len(launcher["hiddenApps"].([]any)) != 1 {
		t.Fatalf("unrelated settings changed: shell=%v launcher=%v", shell, launcher)
	}
}

func TestSubshellPresetRejectsMalformedLauncherBeforeChangingBar(t *testing.T) {
	presetFixture(t)
	if err := os.WriteFile(defaultLauncherConfigPath(), []byte("broken json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runInternal([]string{"shells-apply", "demo"}); err == nil {
		t.Fatal("accepted corrupt launcher config")
	}
	if got := readConfigString(defaultShellConfigPath(), "barStyle"); got != "orpheus" {
		t.Fatalf("partially applied preset: bar=%q", got)
	}
}

func TestSubshellPresetMissingItemPreservesSelections(t *testing.T) {
	presetFixture(t)
	if err := runInternal([]string{"shells-apply", "missing"}); err == nil {
		t.Fatal("applied a missing item")
	}
	if readConfigString(defaultShellConfigPath(), "barStyle") != "orpheus" || readConfigString(defaultLauncherConfigPath(), "variant") != "orpheus" {
		t.Fatal("missing item changed selections")
	}
}

func TestSubshellPresetCannotSelectAnotherItemsLauncher(t *testing.T) {
	f := presetFixture(t)
	f.addShipped("invalid", shippedTOML("invalid")+"\n[shell.preset]\nlauncher = \"foreign-launcher\"\n")
	if _, err := shellItemFromTOML(filepath.Join(shellConfigRoot(), "subshells", "invalid", "item.toml"), "subshells", "invalid"); err == nil {
		t.Fatal("accepted a preset naming an undeclared launcher")
	}
}

func TestShippedSubshellPresetSelectsItsLauncher(t *testing.T) {
	f := newShellFixture(t)
	for _, id := range []string{"kairos", "orpheus"} {
		path := filepath.Join("..", "..", "..", "shell", "quickshell", "shell", "subshells", id, "item.toml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f.addShipped(id, string(raw))
	}
	f.writeConfig("shell.json", map[string]any{"barStyle": "orpheus", "dock": map[string]any{"design": "ryoku"}, "unrelated": "keep"})
	f.writeConfig("launcher.json", map[string]any{"variant": "orpheus", "hiddenApps": []string{"private.desktop"}})
	for _, id := range []string{"kairos", "orpheus"} {
		other := "orpheus"
		if id == other {
			other = "kairos"
		}
		f.writeConfig("launcher.json", map[string]any{"variant": other, "hiddenApps": []string{"private.desktop"}})
		if err := applySubshellPreset(id); err != nil {
			t.Fatal(err)
		}
		shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json")
		if shell["barStyle"] != id || shell["subshell"] != id || launcher["variant"] != id {
			t.Errorf("%s preset selections: shell=%v launcher=%v", id, shell, launcher)
		}
		if shell["unrelated"] != "keep" || shell["dock"].(map[string]any)["design"] != "ryoku" || len(launcher["hiddenApps"].([]any)) != 1 {
			t.Fatalf("%s preset changed independent choices: shell=%v launcher=%v", id, shell, launcher)
		}
		if err := writeBarStyleSelection(defaultShellConfigPath(), other); err != nil {
			t.Fatal(err)
		}
		if _, err := runShellsSync(false); err != nil {
			t.Fatal(err)
		}
		if shell, launcher := f.readConfig("shell.json"), f.readConfig("launcher.json"); shell["barStyle"] != other || shell["subshell"] != id || launcher["variant"] != id {
			t.Errorf("bar-only switch changed full preset choices: shell=%v launcher=%v", shell, launcher)
		}
	}
}
