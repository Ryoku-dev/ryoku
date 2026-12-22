package ryokuapps

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

// resetChoices gives a test an empty choices file.
func resetChoices(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "apps.json")
	t.Setenv("RYOKU_APPS_FILE", path)
}

func TestChoiceDefaultsAndHeld(t *testing.T) {
	resetChoices(t)
	if ChoiceOf("ryofiles") != On || len(HeldPackages()) != 0 {
		t.Fatal("a missing file must read as every app on")
	}
	for id, c := range map[string]Choice{"ryofiles": Removed, "prowl": Off, "ryomanager": Off, "ryostore": Off} {
		if err := setChoice(id, c); err != nil {
			t.Fatal(err)
		}
	}
	if c, held := Held("prowl-engine"); !held || c != Off {
		t.Fatalf("prowl-engine held=%v %s, want off", held, c)
	}
	// Ryostore is ryoku-desktop: holding it would hold the whole desktop.
	if _, held := Held("ryoku-desktop"); held {
		t.Fatal("ryoku-desktop must never be held")
	}
	if got := HeldPackages(); !slices.Equal(got, []string{"ryofiles", "prowl-engine", "ryomanager"}) {
		t.Fatalf("held %v", got)
	}
	if err := setChoice("ryofiles", On); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(os.Getenv("RYOKU_APPS_FILE"))
	if strings.Contains(string(data), "ryofiles") {
		t.Fatalf("On must drop the entry: %s", data)
	}
	if info, _ := os.Stat(os.Getenv("RYOKU_APPS_FILE")); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v: every account must read the file", info.Mode().Perm())
	}
}

// A finished removal marks the app removed and a finished install clears it,
// so an update never brings back what Settings removed. A failed removal
// leaves the app on.
func TestHelperMarksRemoveAndInstall(t *testing.T) {
	resetChoices(t)
	ok := fakeGpk(t, `echo '{"event":"done","ok":true,"exit":0,"error":""}'`)
	h, _, _ := testHelper(t, host.DNF, ok)
	if code := h.Run([]string{"ryoku", "remove", "ryofiles"}); code != 0 {
		t.Fatalf("remove exit %d", code)
	}
	if ChoiceOf("ryofiles") != Removed {
		t.Fatal("remove did not mark ryofiles removed")
	}
	h, _, _ = testHelper(t, host.DNF, ok)
	if code := h.Run([]string{"ryoku", "on", "ryofiles"}); code == 0 {
		t.Fatal("on must refuse a removed app: it has to be installed again")
	}
	h, _, _ = testHelper(t, host.DNF, ok)
	if code := h.Run([]string{"ryoku", "install", "ryofiles"}); code != 0 {
		t.Fatalf("install exit %d", code)
	}
	if ChoiceOf("ryofiles") != On {
		t.Fatal("install did not clear the removed mark")
	}
	failed := fakeGpk(t, `echo '{"event":"done","ok":false,"exit":1,"error":"no"}'; exit 1`)
	h, _, _ = testHelper(t, host.DNF, failed)
	h.Run([]string{"ryoku", "remove", "prowl"})
	if ChoiceOf("prowl") != On {
		t.Fatal("a failed removal marked prowl removed")
	}
}

func TestHelperTurnsAppsOnAndOff(t *testing.T) {
	resetChoices(t)
	h, stdout, _ := testHelper(t, host.Pacman, "/nonexistent/gpk")
	if code := h.Run([]string{"ryoku", "off", "ryomanager"}); code != 0 {
		t.Fatalf("off exit %d", code)
	}
	if done := lastDone(t, readEvents(t, stdout)); !done.OK {
		t.Fatalf("off ended %+v", done)
	}
	if ChoiceOf("ryomanager") != Off {
		t.Fatal("RyoManager is built in but can be turned off")
	}
	h, _, _ = testHelper(t, host.Pacman, "/nonexistent/gpk")
	if code := h.Run([]string{"ryoku", "on", "ryomanager"}); code != 0 || ChoiceOf("ryomanager") != On {
		t.Fatalf("on exit %d, choice %s", code, ChoiceOf("ryomanager"))
	}
	h, _, _ = testHelper(t, host.Pacman, "/nonexistent/gpk")
	if code := h.Run([]string{"ryoku", "off", "ryostore"}); code != exitRefused {
		t.Fatalf("Ryostore off exit %d, want refused", code)
	}
}

// deploy.sh reads the file with grep; it must match what setChoice writes.
func TestDeployReadsChoicesFile(t *testing.T) {
	resetChoices(t)
	script, err := os.ReadFile("../../../shell/deploy.sh")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`(?m)^\s*(_ryotunes_held\(\) \{.*\})$`).FindSubmatch(script)
	if line == nil {
		t.Fatal("deploy.sh has no _ryotunes_held check")
	}
	held := func() bool {
		return exec.Command("bash", "-c", string(line[1])+"\n_ryotunes_held").Run() == nil
	}
	if held() {
		t.Fatal("a missing file must leave ryotunes to deploy")
	}
	for c, want := range map[Choice]bool{Off: true, Removed: true, On: false} {
		if err := setChoice("ryotunes", c); err != nil {
			t.Fatal(err)
		}
		if held() != want {
			t.Errorf("deploy.sh held=%v for %s", !want, c)
		}
	}
}

func TestApplyHidesAndStopsOffApps(t *testing.T) {
	resetChoices(t)
	config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "launcher.json")
	_ = os.MkdirAll(filepath.Dir(config), 0o755)
	if err := os.WriteFile(config, []byte(`{"style":"orpheus","hiddenApps":["firefox"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []string
	record := func(args ...string) error { calls = append(calls, strings.Join(args, " ")); return nil }
	tunes, _ := Lookup("ryotunes")
	_ = setChoice("ryotunes", Off)
	if err := apply(tunes, record); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Style      string   `json:"style"`
		HiddenApps []string `json:"hiddenApps"`
	}
	data, _ := os.ReadFile(config)
	_ = json.Unmarshal(data, &got)
	if got.Style != "orpheus" || !slices.Equal(got.HiddenApps, []string{"firefox", "ryotunes"}) {
		t.Fatalf("launcher.json after off: %s", data)
	}
	_ = setChoice("ryotunes", On)
	if err := apply(tunes, record); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(config)
	_ = json.Unmarshal(data, &got)
	if !slices.Equal(got.HiddenApps, []string{"firefox"}) {
		t.Fatalf("launcher.json after on: %s", data)
	}
	want := []string{"--user disable --now ryotunesd.socket ryotunesd.service", "--user enable --now ryotunesd.socket"}
	if !slices.Equal(calls, want) {
		t.Fatalf("systemctl calls %q, want %q", calls, want)
	}
}

// The package takes the unit files with it, but not the links an account made when it enabled them.
func TestApplyStopsRemovedApps(t *testing.T) {
	resetChoices(t)
	_ = setChoice("ryoni", Removed)
	ryoni, _ := Lookup("ryoni")
	var calls []string
	err := apply(ryoni, func(args ...string) error {
		calls = append(calls, strings.Join(args, " "))
		// what systemctl answers when the unit is gone and was never enabled
		return errors.New("exit status 1")
	})
	if err != nil {
		t.Fatal("a unit that was never enabled made a clean removal fail:", err)
	}
	if want := []string{"--user disable --now ryoni-runtime.service"}; !slices.Equal(calls, want) {
		t.Fatalf("systemctl calls %q, want %q", calls, want)
	}
}

func TestListReportsChoiceAndUsedBy(t *testing.T) {
	resetChoices(t)
	_ = setChoice("ryofiles", Off)
	_ = setChoice("ryotunes", Removed)
	lister := Lister{
		Packages: fakePackages{manager: host.DNF, installed: map[string]string{"ryofiles": "1", "ryoni": "1"}},
		Latest:   func(context.Context, apprelease.App) (string, error) { return "", nil },
	}
	report, err := lister.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if row := rowByID(t, report, "ryofiles"); row.State != Off || !row.CanTurnOff {
		t.Errorf("ryofiles %+v", row)
	}
	if row := rowByID(t, report, "ryotunes"); row.State != Removed || row.Installed {
		t.Errorf("ryotunes %+v", row)
	}
	if row := rowByID(t, report, "ryoport"); !row.InUse || !strings.Contains(row.UsedBy, "Ryoni") {
		t.Errorf("ryoport must say Ryoni uses it: %+v", row)
	}
	if row := rowByID(t, report, "prowl"); row.InUse || !strings.Contains(row.UsedBy, "own copy") {
		t.Errorf("prowl %+v", row)
	}
	if row := rowByID(t, report, "ryostore"); row.CanTurnOff {
		t.Error("Ryostore is ryoku-desktop and cannot be turned off")
	}
}
