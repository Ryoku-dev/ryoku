package updater

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func pointLauncherAt(t *testing.T, content *string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher.json")
	if content != nil {
		if err := os.WriteFile(path, []byte(*content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := launcherConfigPath
	launcherConfigPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { launcherConfigPath = old })
}

func TestRyotunesShownByDefault(t *testing.T) {
	pointLauncherAt(t, nil)
	if ryotunesHidden() {
		t.Fatal("no launcher.json means the toggle stands on: shown")
	}
	if externalRelease("ryotunes") {
		t.Fatal("a shown Ryotunes moves with the Ryoku set")
	}
}

func TestRyotunesHiddenLeavesTheLane(t *testing.T) {
	body := `{"hiddenApps":["ryotunes","gtk-app"]}`
	pointLauncherAt(t, &body)
	if !ryotunesHidden() {
		t.Fatal("the hidden list names ryotunes")
	}
	if !externalRelease("ryotunes") {
		t.Fatal("a hidden Ryotunes updates only from inside itself")
	}
}

func TestOtherAppsAreNotTheLaneGate(t *testing.T) {
	body := `{"hiddenApps":["ryotunes"]}`
	pointLauncherAt(t, &body)
	if externalRelease("firefox") {
		t.Fatal("the gate names only Ryotunes")
	}
}

func TestRyotunesHiddenSurvivesJunk(t *testing.T) {
	broken := `{"hiddenApps": [`
	pointLauncherAt(t, &broken)
	if ryotunesHidden() {
		t.Fatal("an unreadable launcher.json reads as shown")
	}
	other, err := json.Marshal(map[string]any{"hiddenApps": []string{"something-else"}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(other)
	pointLauncherAt(t, &text)
	if ryotunesHidden() {
		t.Fatal("a list without ryotunes leaves it shown")
	}
}
