package ryokuapps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

// Hikari is a catalogue app on the GitHub release lane, off and on through its
// hikarid user service, and never installed by default.
func TestHikariCatalogue(t *testing.T) {
	app, ok := Lookup("hikari")
	if !ok {
		t.Fatal("hikari missing from the catalogue")
	}
	if app.Builtin || !app.Removable() || !app.CanTurnOff() {
		t.Fatalf("hikari must be optional, removable and turnable off: %+v", app)
	}
	if app.Release != &apprelease.Hikari || app.Package != "hikari" || app.DesktopID != "hikari.desktop" {
		t.Fatalf("hikari release wiring = %+v", app)
	}
	if !slices.Equal(app.StopUnits, []string{"hikarid.service"}) || !slices.Equal(app.StartUnits, []string{"hikarid.service"}) {
		t.Fatalf("hikari units = %v / %v", app.StopUnits, app.StartUnits)
	}
	if app.LaneOn(host.Pacman) != LaneAppRelease || app.LaneOn(host.DNF) != LaneRepo || app.LaneOn(host.XBPS) != LaneRepo {
		t.Fatalf("hikari lanes wrong: %+v", app)
	}
}

// No default-install path may carry Hikari: not the installer's components and
// not a ryoku-desktop dependency.
func TestHikariNotInstalledByDefault(t *testing.T) {
	components, err := os.ReadFile("../../../../installation/installerplan/components.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(components), "\n") {
		if strings.HasPrefix(line, "hikari\t") {
			t.Fatalf("the installer selects hikari by default: %s", line)
		}
	}
	pkgbuild, err := os.ReadFile("../../../../release/packages/ryoku-desktop/PKGBUILD")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"'hikari'", "\"hikari\"", "hikari:", "hikari>=", "hikari="} {
		if strings.Contains(string(pkgbuild), entry) {
			t.Fatalf("ryoku-desktop depends on hikari (%s)", entry)
		}
	}
}

// Off hides Hikari's launcher and stops hikarid; On puts both back.
func TestApplyHikariOffAndOn(t *testing.T) {
	resetChoices(t)
	config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "launcher.json")
	_ = os.MkdirAll(filepath.Dir(config), 0o755)
	if err := os.WriteFile(config, []byte(`{"hiddenApps":["firefox"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []string
	record := func(args ...string) error { calls = append(calls, strings.Join(args, " ")); return nil }
	app, _ := Lookup("hikari")
	_ = setChoice("hikari", Off)
	if err := apply(app, record); err != nil {
		t.Fatal(err)
	}
	var got struct {
		HiddenApps []string `json:"hiddenApps"`
	}
	data, _ := os.ReadFile(config)
	_ = json.Unmarshal(data, &got)
	if !slices.Equal(got.HiddenApps, []string{"firefox", "hikari"}) {
		t.Fatalf("launcher.json after off: %s", data)
	}
	_ = setChoice("hikari", On)
	if err := apply(app, record); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(config)
	_ = json.Unmarshal(data, &got)
	if !slices.Equal(got.HiddenApps, []string{"firefox"}) {
		t.Fatalf("launcher.json after on: %s", data)
	}
	want := []string{"--user disable --now hikarid.service", "--user enable --now hikarid.service"}
	if !slices.Equal(calls, want) {
		t.Fatalf("systemctl calls %q, want %q", calls, want)
	}
}
