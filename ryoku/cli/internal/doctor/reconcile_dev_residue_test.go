package doctor

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// manifestLine writes body into base at rel and returns the materialize
// manifest line that records the shipped hash.
func manifestLine(t *testing.T, base, rel, body string) string {
	t.Helper()
	writeFile(t, filepath.Join(base, filepath.FromSlash(rel)), body)
	return fmt.Sprintf("%s\t%x\n", rel, sha256.Sum256([]byte(body)))
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func residueFixture(t *testing.T) residueLayout {
	root := t.TempDir()
	l := residueLayout{
		localBin:   filepath.Join(root, "home", ".local", "bin"),
		configHome: filepath.Join(root, "home", ".config"),
		baseDir:    filepath.Join(root, "base"),
		usrUnits:   filepath.Join(root, "usr-units"),
		qmlDir:     filepath.Join(root, "home", ".local", "lib", "qt6", "qml"),
		dataHome:   filepath.Join(root, "home", ".local", "share"),
		usrRoot:    filepath.Join(root, "usr-root"),
	}
	l.ryoportRelease = filepath.Join(l.dataHome, "ryoku", "ryoport-release")
	l.editsDir = filepath.Join(l.configHome, "ryoku", "user_edits")
	return l
}

var packagedNames = func(name string) bool {
	switch name {
	case "ryoku-shell", "ryoku-qylock-activate", "ryoku-palette-bridge", "ryogami":
		return true
	}
	return false
}

// A box that went dev -> packaged: the overlay holds a fork of the deploy's
// rewritten shell unit, materialize keeps laying it, and the home binary it
// names is already gone. The heal must drop the fork and put the shipped unit
// back, or the shell never starts after the next login.
func TestDevUnitsForkAndLiveCopyReturnToTheShippedUnit(t *testing.T) {
	l := residueFixture(t)
	shipped := "[Service]\nExecStartPre=/usr/bin/ryoku-qylock-activate\nExecStart=/usr/bin/ryoku-shell daemon\n"
	dev := "[Service]\nExecStartPre=" + l.localBin + "/ryoku-qylock-activate\nExecStart=" + l.localBin + "/ryoku-shell daemon\n"
	writeFile(t, filepath.Join(l.baseDir, "systemd/user/ryoku-shell.service"), shipped)
	fork := filepath.Join(l.editsDir, "systemd/user/ryoku-shell.service")
	writeFile(t, fork, dev)
	live := filepath.Join(l.userUnits(), "ryoku-shell.service")
	writeFile(t, live, dev)

	units, failed := l.applyDevUnits(l.planDevUnits(packagedNames))
	if len(failed) > 0 {
		t.Fatalf("failed: %v", failed)
	}
	if _, err := os.Stat(fork); !os.IsNotExist(err) {
		t.Fatalf("the fork survived: %v", err)
	}
	if got := readFile(t, live); got != shipped {
		t.Fatalf("live unit = %q, want the shipped unit", got)
	}
	if len(units) != 1 || units[0] != "ryoku-shell.service" {
		t.Fatalf("touched units = %v", units)
	}
	if again := l.planDevUnits(packagedNames); len(again) != 0 {
		t.Fatalf("a healed box still plans %v", again)
	}
}

// Whole units written by deploy shadow packaged units. Retired Rashin 1 and
// Prowl units are removed even though no package provides a replacement.
func TestDevUnitsHomeUnitYieldsToPackagedUnit(t *testing.T) {
	cases := []struct {
		name, unit, homeExec, packagedExec string
		enabled                            bool
	}{
		{
			name:     "Rashin 1 unit is removed",
			unit:     legacyAppUnit,
			homeExec: "/home/dev/bin/ryoku-rashin serve --if-enabled",
		},
		{
			name:     "Prowl unit is removed",
			unit:     legacyProwlUnit,
			homeExec: "/home/dev/bin/prowl gateway serve --port 8788",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := residueFixture(t)
			home := filepath.Join(l.userUnits(), c.unit)
			writeFile(t, home, "[Service]\nExecStart="+c.homeExec+"\n")
			var pkg string
			if c.packagedExec != "" {
				pkg = filepath.Join(l.usrUnits, c.unit)
				writeFile(t, pkg, "[Service]\nExecStart="+c.packagedExec+"\n")
			}

			var link string
			if c.enabled {
				link = filepath.Join(l.userUnits(), "default.target.wants", c.unit)
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(home, link); err != nil {
					t.Fatal(err)
				}
			}

			units, failed := l.applyDevUnits(l.planDevUnits(packagedNames))
			if len(failed) > 0 {
				t.Fatalf("failed: %v", failed)
			}
			if _, err := os.Lstat(home); !os.IsNotExist(err) {
				t.Fatalf("the home unit survived: %v", err)
			}
			if c.enabled {
				if target, err := os.Readlink(link); err != nil || target != pkg {
					t.Fatalf("wants link -> %q (%v), want %q", target, err, pkg)
				}
			}
			if len(units) != 1 || units[0] != c.unit {
				t.Fatalf("touched units = %v, want [%s]", units, c.unit)
			}
			if again := l.planDevUnits(packagedNames); len(again) != 0 {
				t.Fatalf("a healed box still plans %v", again)
			}
		})
	}
}

func TestDevUnitsDropInIsRemoved(t *testing.T) {
	l := residueFixture(t)
	dropIn := filepath.Join(l.userUnits(), "ryogami.service.d", devBinDropIn)
	writeFile(t, dropIn, "[Service]\nExecStart=\nExecStart="+l.localBin+"/ryogami\n")
	keep := filepath.Join(l.userUnits(), "ryoku-shell.service.d", "media.conf")
	writeFile(t, keep, "[Service]\nEnvironment=QT_MEDIA_BACKEND=ffmpeg\n")

	units, failed := l.applyDevUnits(l.planDevUnits(packagedNames))
	if len(failed) > 0 {
		t.Fatalf("failed: %v", failed)
	}
	if _, err := os.Stat(dropIn); !os.IsNotExist(err) {
		t.Fatalf("the dev drop-in survived: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("an unrelated drop-in went too: %v", err)
	}
	if len(units) != 1 || units[0] != "ryogami.service" {
		t.Fatalf("touched units = %v", units)
	}
}

func TestDevUnitsPaletteBridgeHomeSpecifier(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			l := residueFixture(t)
			unit := "ryoku-palette-bridge.service"
			home := filepath.Join(l.userUnits(), unit)
			writeFile(t, home, "[Service]\nExecStart=%h/.local/bin/ryoku-palette-bridge\n")
			pkg := filepath.Join(l.usrUnits, unit)
			writeFile(t, pkg, "[Service]\nExecStart=/usr/bin/ryoku-palette-bridge\n")
			link := filepath.Join(l.userUnits(), "default.target.wants", unit)
			if enabled {
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(home, link); err != nil {
					t.Fatal(err)
				}
			}
			plan := l.planDevUnits(packagedNames)
			if len(plan) != 1 {
				t.Fatalf("plan = %v, want the stale bridge unit even with its binary absent", plan)
			}
			if got := readFile(t, home); got != "[Service]\nExecStart=%h/.local/bin/ryoku-palette-bridge\n" {
				t.Fatal("planning changed the unit")
			}
			units, failed := l.applyDevUnits(plan)
			if len(failed) != 0 || !reflect.DeepEqual(units, []string{unit}) {
				t.Fatalf("units = %v, failed = %v", units, failed)
			}
			if _, err := os.Lstat(home); !os.IsNotExist(err) {
				t.Fatalf("stale home unit survived: %v", err)
			}
			if enabled {
				if target, err := os.Readlink(link); err != nil || target != pkg {
					t.Fatalf("wants link = %q (%v), want %q", target, err, pkg)
				}
			} else if _, err := os.Lstat(link); !os.IsNotExist(err) {
				t.Fatalf("disabled bridge was enabled: %v", err)
			}
			if again := l.planDevUnits(packagedNames); len(again) != 0 {
				t.Fatalf("healed bridge still plans %v", again)
			}
		})
	}
}

func TestDevUnitsHomeSpecifierPreservesUnrelatedUnits(t *testing.T) {
	l := residueFixture(t)
	for _, unit := range []string{"mika.service", "custom-shell.service", "ryoku-palette-bridge.service"} {
		writeFile(t, filepath.Join(l.userUnits(), unit), "[Service]\nExecStart=%h/.local/bin/ryoku-palette-bridge\n")
	}
	if plan := l.planDevUnits(packagedNames); len(plan) != 0 {
		t.Fatalf("planned %v without a packaged unit to return to", plan)
	}
}

func TestReloadDevUnitsRestartsActiveAndOptedInPaletteBridge(t *testing.T) {
	for _, state := range []string{"enabled", "active", "disabled"} {
		t.Run(state, func(t *testing.T) {
			old := devService
			t.Cleanup(func() { devService = old })
			var restarted []string
			devService = func(args []string) int {
				switch args[1] {
				case "is-enabled":
					if state != "enabled" {
						return 1
					}
				case "is-active":
					if state != "active" {
						return 1
					}
				case "restart":
					restarted = append(restarted, args[2:]...)
				}
				return 0
			}
			reloadDevUnits([]string{"ryoku-shell.service", "ryoku-palette-bridge.service"})
			var want []string
			switch state {
			case "enabled":
				want = []string{"ryoku-palette-bridge.service"}
			case "active":
				want = []string{"ryoku-shell.service", "ryoku-palette-bridge.service"}
			}
			if !reflect.DeepEqual(restarted, want) {
				t.Fatalf("restarted = %v, want %v", restarted, want)
			}
		})
	}
}

func TestReloadDevUnitsStopsRetiredLegacyUnits(t *testing.T) {
	old := devService
	t.Cleanup(func() { devService = old })
	var calls [][]string
	devService = func(args []string) int {
		calls = append(calls, append([]string(nil), args...))
		return 0
	}
	if failed := reloadDevUnits([]string{legacyAppUnit, legacyProwlUnit}); len(failed) != 0 {
		t.Fatalf("failed = %v, want no failure", failed)
	}
	want := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "reset-failed", legacyAppUnit, legacyProwlUnit},
		{"--user", "is-active", legacyAppUnit},
		{"--user", "stop", legacyAppUnit},
		{"--user", "is-active", legacyProwlUnit},
		{"--user", "stop", legacyProwlUnit},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("service calls = %v, want %v", calls, want)
	}
}

func TestDevUnitsHomeSpecifierPreservesCustomBridge(t *testing.T) {
	l := residueFixture(t)
	unit := "ryoku-palette-bridge.service"
	writeFile(t, filepath.Join(l.userUnits(), unit), "[Service]\nExecStart=%h/custom/ryoku-palette-bridge\n")
	writeFile(t, filepath.Join(l.usrUnits, unit), "[Service]\nExecStart=/usr/bin/ryoku-palette-bridge\n")
	if plan := l.planDevUnits(packagedNames); len(plan) != 0 {
		t.Fatalf("planned %v for a custom executable", plan)
	}
}

func TestReloadDevUnitsContinuesAfterRestartFailure(t *testing.T) {
	cases := []struct {
		name       string
		fail       map[string]bool
		wantFailed []string
	}{
		{
			name:       "first fails, later unit still restarts",
			fail:       map[string]bool{"ryoku-shell.service": true},
			wantFailed: []string{"ryoku-shell.service"},
		},
		{
			name:       "every failure is reported",
			fail:       map[string]bool{"ryoku-shell.service": true, "ryogami.service": true},
			wantFailed: []string{"ryoku-shell.service", "ryogami.service"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			old := devService
			t.Cleanup(func() { devService = old })
			var restarted []string
			devService = func(args []string) int {
				switch args[1] {
				case "is-active":
					return 0
				case "restart":
					restarted = append(restarted, args[2])
					if c.fail[args[2]] {
						return 1
					}
				}
				return 0
			}
			units := []string{"ryoku-shell.service", "ryogami.service"}
			if failed := reloadDevUnits(units); !reflect.DeepEqual(failed, c.wantFailed) {
				t.Fatalf("failed = %v, want %v", failed, c.wantFailed)
			}
			if !reflect.DeepEqual(restarted, units) {
				t.Fatalf("restarted = %v, want every unit attempted: %v", restarted, units)
			}
		})
	}
}

func TestReloadDevUnitsReportsServiceFailures(t *testing.T) {
	for _, failAt := range []string{"daemon-reload", "reset-failed", "restart"} {
		t.Run(failAt, func(t *testing.T) {
			old := devService
			t.Cleanup(func() { devService = old })
			devService = func(args []string) int {
				if args[1] == failAt {
					return 1
				}
				return 0
			}
			units := []string{"ryoku-palette-bridge.service"}
			if failed := reloadDevUnits(units); !reflect.DeepEqual(failed, units) {
				t.Fatalf("failed = %v, want %v", failed, units)
			}
		})
	}
}

// A user's own unit running their own ~/.local/bin tool, and one naming a
// packaged binary with nothing packaged to fall back on, are theirs to keep.
func TestDevUnitsLeavesUnitsWithNothingPackagedToReturnTo(t *testing.T) {
	l := residueFixture(t)
	writeFile(t, filepath.Join(l.userUnits(), "mika.service"), "[Service]\nExecStart="+l.localBin+"/mika\n")
	writeFile(t, filepath.Join(l.userUnits(), "custom-shell.service"), "[Service]\nExecStart="+l.localBin+"/ryoku-shell daemon\n")
	if heals := l.planDevUnits(packagedNames); len(heals) != 0 {
		t.Fatalf("planned %v for units with no packaged counterpart", heals)
	}
}

func TestHomeRyokuWrapperMatchesOnlyTheHomeCLI(t *testing.T) {
	cfg := t.TempDir()
	p := filepath.Join(cfg, "fish", "functions", "ryoku.fish")
	writeFile(t, p, "function ryoku\n    command $HOME/.local/bin/ryoku-shell $argv\nend\n")
	if got := homeRyokuWrapper(cfg); got != "" {
		t.Fatalf("a wrapper for another binary matched: %q", got)
	}
	writeFile(t, p, "function ryoku\n    command $HOME/.local/bin/ryoku $argv\nend\n")
	if got := homeRyokuWrapper(cfg); got != p {
		t.Fatalf("homeRyokuWrapper = %q, want %q", got, p)
	}
}

func TestPackagedTwinUsesNativeOwnershipOnXBPS(t *testing.T) {
	oldOwner, oldExists := devPackageOwner, devPathExists
	t.Cleanup(func() { devPackageOwner, devPathExists = oldOwner, oldExists })
	devPathExists = func(path string) bool { return path == "/usr/bin/ryoku-shell" }
	called := ""
	devPackageOwner = func(path string) (string, error) {
		called = path
		return "ryoku-shell", nil
	}
	if !packagedTwin("ryoku-shell") || called != "/usr/bin/ryoku-shell" {
		t.Fatalf("native ownership not consulted: called=%q", called)
	}
}

func TestReloadDevUnitsUsesUserServiceSeam(t *testing.T) {
	old := devService
	var calls [][]string
	devService = func(args []string) int {
		calls = append(calls, append([]string(nil), args...))
		return 0
	}
	t.Cleanup(func() { devService = old })

	reloadDevUnits([]string{"ryoku-shell.service"})
	if len(calls) != 4 {
		t.Fatalf("service calls = %v, want daemon-reload, reset-failed, is-active and restart", calls)
	}
	if len(calls[0]) != 2 || calls[0][0] != "--user" || calls[0][1] != "daemon-reload" {
		t.Fatalf("daemon reload = %v, want user service seam", calls[0])
	}
	if len(calls[1]) != 3 || calls[1][0] != "--user" || calls[1][1] != "reset-failed" || calls[1][2] != "ryoku-shell.service" {
		t.Fatalf("reset failed = %v, want user service seam", calls[1])
	}
	if len(calls[2]) != 3 || calls[2][0] != "--user" || calls[2][1] != "is-active" || calls[2][2] != "ryoku-shell.service" {
		t.Fatalf("is-active = %v, want user service seam", calls[2])
	}
	if len(calls[3]) != 3 || calls[3][0] != "--user" || calls[3][1] != "restart" || calls[3][2] != "ryoku-shell.service" {
		t.Fatalf("restart = %v, want user service seam", calls[3])
	}
}

// A box that leaves the source lane keeps deploy.sh's Lithic module and i18n
// catalog, and a home Ryoport build with its command links. Each shadows a
// packaged copy, so each goes with the rest of the residue.
func TestDevResidueClearsEveryHomeCopyWithAPackagedTwin(t *testing.T) {
	l := residueFixture(t)
	for _, p := range []string{"usr/lib/qt6/qml/Ryoku/Ui/qmldir", "usr/lib/qt6/qml/Lithic/qmldir", "usr/share/ryoku/i18n/langs.json", "usr/share/ryogami/shell.qml"} {
		writeFile(t, filepath.Join(l.usrRoot, p), "")
	}
	ryoku := filepath.Join(l.qmlDir, "Ryoku")
	lithic := filepath.Join(l.qmlDir, "Lithic")
	i18n := filepath.Join(l.dataHome, "ryoku", "i18n")
	ryogamiEntry := filepath.Join(l.dataHome, "ryogami", "shell.qml")
	writeFile(t, filepath.Join(ryoku, "Ui", "qmldir"), "")
	writeFile(t, filepath.Join(lithic, "qmldir"), "")
	writeFile(t, filepath.Join(i18n, "langs.json"), "")
	writeFile(t, ryogamiEntry, "import Quickshell\nimport Ryoku.Ryogami\n")
	writeFile(t, filepath.Join(l.dataHome, "ryogami", "trash", "wallpaper.png"), "keep")
	writeFile(t, filepath.Join(l.localBin, "ryoport"), "")
	if err := os.Symlink("ryoport", filepath.Join(l.localBin, "ryossh")); err != nil {
		t.Fatal(err)
	}
	twin := func(name string) bool { return name == "ryoport" || name == "ryossh" }

	want := []string{ryoku, lithic, i18n, ryogamiEntry, filepath.Join(l.localBin, "ryoport"), filepath.Join(l.localBin, "ryossh")}
	if got := l.planResidue(twin); !reflect.DeepEqual(got, want) {
		t.Fatalf("residue = %v, want %v", got, want)
	}
}

// What has no packaged twin is the user's: their own QML module, a home
// Lithic or catalog on a box whose packages ship none, their own tools, and
// the Ryoport checkout release, which its own reconciler retires.
func TestDevResidueLeavesWhatHasNoPackagedTwin(t *testing.T) {
	l := residueFixture(t)
	writeFile(t, filepath.Join(l.qmlDir, "Lithic", "qmldir"), "")
	writeFile(t, filepath.Join(l.qmlDir, "Mine", "qmldir"), "")
	writeFile(t, filepath.Join(l.dataHome, "ryoku", "i18n", "langs.json"), "")
	writeFile(t, filepath.Join(l.localBin, "mika"), "")
	writeFile(t, filepath.Join(l.ryoportRelease, "ryoport"), "")
	if err := os.Symlink(filepath.Join(l.ryoportRelease, "ryoport"), filepath.Join(l.localBin, "ryoport")); err != nil {
		t.Fatal(err)
	}
	twin := func(name string) bool { return name == "ryoport" }
	if got := l.planResidue(twin); len(got) != 0 {
		t.Fatalf("planned %v with no packaged twin to fall back on", got)
	}
}

// A v1 deploy left per-user launchers that outrank the packaged ones; the
// Store's still ran `qs -c ryostore`, so it never opened. They go only when the
// package ships the same entry.
func TestDevResidueClearsHomeLaunchersWithAPackagedTwin(t *testing.T) {
	l := residueFixture(t)
	apps := filepath.Join(l.dataHome, "applications")
	store := filepath.Join(apps, "ryostore.desktop")
	hub := filepath.Join(apps, "ryoku-hub.desktop")
	studio := filepath.Join(apps, "ryoku-card-studio.desktop")
	writeFile(t, store, "[Desktop Entry]\nExec=env DISABLE_MANGOHUD=1 flock -n -o /tmp/ryostore.lock qs -c ryostore\n")
	writeFile(t, hub, "[Desktop Entry]\n")
	writeFile(t, studio, "[Desktop Entry]\n")
	writeFile(t, filepath.Join(apps, "mine.desktop"), "[Desktop Entry]\n")
	twin := func(string) bool { return false }

	if got := l.planResidue(twin); len(got) != 0 {
		t.Fatalf("planned %v with no packaged launcher to fall back on", got)
	}
	for _, name := range []string{"ryostore.desktop", "ryoku-hub.desktop", "ryoku-card-studio.desktop"} {
		writeFile(t, filepath.Join(l.usrRoot, "usr", "share", "applications", name), "[Desktop Entry]\n")
	}
	if got, want := l.planResidue(twin), []string{store, hub, studio}; !reflect.DeepEqual(got, want) {
		t.Fatalf("residue = %v, want %v", got, want)
	}
}

func TestPackagedTwinCoversRyoportButNotTheOwnersDevApps(t *testing.T) {
	oldOwner, oldExists := devPackageOwner, devPathExists
	t.Cleanup(func() { devPackageOwner, devPathExists = oldOwner, oldExists })
	devPathExists = func(string) bool { return true }
	owners := map[string]string{"/usr/bin/ryossh": "ryoport", "/usr/bin/ryoni": "ryoni", "/usr/bin/prowl": "prowl-engine"}
	devPackageOwner = func(path string) (string, error) { return owners[path], nil }
	for name, want := range map[string]bool{"ryossh": true, "ryoni": false, "prowl": false} {
		if got := packagedTwin(name); got != want {
			t.Errorf("packagedTwin(%q) = %v, want %v", name, got, want)
		}
	}
}

// A source-lane box runs the dev deploy: nothing it laid is residue.
func TestDevResidueIsANoOpOnASourceLaneBox(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	t.Cleanup(func() { devRepo, devPackageInstalled = oldRepo, oldInstalled })
	devRepo = func() string { return filepath.Join(home, "ryoku-arch") }
	devPackageInstalled = func(string) bool { return true }
	lithic := filepath.Join(home, ".local", "lib", "qt6", "qml", "Lithic", "qmldir")
	writeFile(t, lithic, "")
	if res := reconcileDevResidue(false); res.status != recOK {
		t.Fatalf("status = %v (%s), want ok", res.status, res.detail)
	}
	if _, err := os.Stat(lithic); err != nil {
		t.Fatalf("a source-lane box lost its deploy: %v", err)
	}
}

// A dev deploy whose config the packaged base laid over is not a live
// checkout desktop: the home binaries and QML modules now shadow a package
// whose config they cannot host. The doctor clears them and retires the stale
// pointer so the packaged desktop takes over.
func TestDevResidueHealsCheckoutConfigReplacedByPackagedBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_CHANNEL", "")
	state := filepath.Join(home, ".local", "state", "ryoku")
	repoFile := filepath.Join(state, "repo")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	oldExists, oldOwner, oldService := devPathExists, devPackageOwner, devService
	t.Cleanup(func() {
		devRepo, devPackageInstalled = oldRepo, oldInstalled
		devPathExists, devPackageOwner, devService = oldExists, oldOwner, oldService
	})
	devRepo = func() string {
		if _, err := os.Stat(repoFile); err == nil {
			return filepath.Join(home, "ryoku")
		}
		return ""
	}
	devPackageInstalled = func(string) bool { return true }
	devPathExists = func(p string) bool { return p == "/usr/bin/ryoku-shell" }
	devPackageOwner = func(p string) (string, error) {
		if p == "/usr/bin/ryoku-shell" {
			return "ryoku-shell", nil
		}
		return "", errors.New("not a ryoku package")
	}
	devService = func([]string) int { return 0 }

	base := filepath.Join(home, "package-base")
	t.Setenv("RYOKU_CONFIG_BASE", base)
	writeFile(t, repoFile, filepath.Join(home, "ryoku")+"\n")
	deployed := filepath.Join(state, "deployed")
	materialized := filepath.Join(state, "materialized")
	writeFile(t, deployed, "old\n")
	writeFile(t, materialized, manifestLine(t, base, "quickshell/shell/ShellBody.qml", "package qml\n"))
	laidAt := time.Now().Add(-time.Hour)
	if err := os.Chtimes(deployed, laidAt, laidAt); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(materialized, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, ".local", "bin", "ryoku-shell")
	writeFile(t, bin, "")
	dropIn := filepath.Join(home, ".config", "systemd", "user", "ryoku-shell.service.d", devBinDropIn)
	writeFile(t, dropIn, "[Service]\nExecStart=\nExecStart=%h/.local/bin/ryoku-shell daemon\n")

	if r := reconcileDevResidue(true); r.status != recWouldFix {
		t.Fatalf("check-only = %s (%s), want would-fix", r.status.label(), r.detail)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("check-only removed the home binary: %v", err)
	}

	if r := reconcileDevResidue(false); r.status != recFixed {
		t.Fatalf("heal = %s (%s), want fixed", r.status.label(), r.detail)
	}
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Fatalf("home binary survived the heal: %v", err)
	}
	if _, err := os.Stat(dropIn); !os.IsNotExist(err) {
		t.Fatalf("dev drop-in survived the heal: %v", err)
	}
	if _, err := os.Stat(repoFile); !os.IsNotExist(err) {
		t.Fatalf("stale checkout pointer survived the heal: %v", err)
	}
	if r := reconcileDevResidue(false); r.status != recOK {
		t.Fatalf("second heal = %s (%s), want ok", r.status.label(), r.detail)
	}
}

// A tracked source lane chose its checkout deliberately; when the package base
// lands over it, warn and let `ryoku update` redeploy instead of retiring it.
func TestDevResidueWarnsOnTrackedCheckoutConfigReplacedByPackagedBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_CHANNEL", "")
	state := filepath.Join(home, ".local", "state", "ryoku")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	oldExists, oldOwner := devPathExists, devPackageOwner
	t.Cleanup(func() {
		devRepo, devPackageInstalled = oldRepo, oldInstalled
		devPathExists, devPackageOwner = oldExists, oldOwner
	})
	devRepo = func() string { return filepath.Join(home, "ryoku") }
	devPackageInstalled = func(string) bool { return true }
	devPathExists = func(p string) bool { return p == "/usr/bin/ryoku-shell" }
	devPackageOwner = func(p string) (string, error) {
		if p == "/usr/bin/ryoku-shell" {
			return "ryoku-shell", nil
		}
		return "", errors.New("not a ryoku package")
	}
	base := filepath.Join(home, "package-base")
	t.Setenv("RYOKU_CONFIG_BASE", base)
	writeFile(t, filepath.Join(home, ".config", "environment.d", "ryoku.conf"), "RYOKU_CHANNEL=unstable-dev\n")
	writeFile(t, filepath.Join(state, "repo"), filepath.Join(home, "ryoku")+"\n")
	deployed := filepath.Join(state, "deployed")
	materialized := filepath.Join(state, "materialized")
	writeFile(t, deployed, "old\n")
	writeFile(t, materialized, manifestLine(t, base, "quickshell/shell/ShellBody.qml", "package qml\n"))
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(deployed, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(materialized, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, ".local", "bin", "ryoku-shell")
	writeFile(t, bin, "")

	r := reconcileDevResidue(false)
	if r.status != recWarn {
		t.Fatalf("tracked lane = %s (%s), want warn", r.status.label(), r.detail)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("tracked lane lost its home binary: %v", err)
	}
	if _, err := os.Stat(filepath.Join(state, "repo")); err != nil {
		t.Fatalf("tracked lane lost its checkout pointer: %v", err)
	}
}

// A checkout deployed after the last materialize still owns its config.
func TestDevResidueLeavesCheckoutWithNewerDeployThanMaterialize(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_CHANNEL", "")
	state := filepath.Join(home, ".local", "state", "ryoku")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	t.Cleanup(func() { devRepo, devPackageInstalled = oldRepo, oldInstalled })
	devRepo = func() string { return filepath.Join(home, "ryoku") }
	devPackageInstalled = func(string) bool { return true }
	writeFile(t, filepath.Join(state, "repo"), filepath.Join(home, "ryoku")+"\n")
	deployed := filepath.Join(state, "deployed")
	materialized := filepath.Join(state, "materialized")
	writeFile(t, deployed, "new\n")
	writeFile(t, materialized, "old\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(materialized, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(deployed, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(home, ".local", "bin", "ryoku-shell")
	writeFile(t, bin, "")
	if r := reconcileDevResidue(false); r.status != recOK {
		t.Fatalf("checkout = %s (%s), want ok", r.status.label(), r.detail)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("checkout lost its home binary: %v", err)
	}
}

// An explicit base can be a checkout's config: materialize refreshes the
// manifest without packages taking over, so its deploy must stay live.
func TestDevResidueLeavesCheckoutMaterializedFromExplicitBase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_CHANNEL", "")
	state := filepath.Join(home, ".local", "state", "ryoku")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	t.Cleanup(func() { devRepo, devPackageInstalled = oldRepo, oldInstalled })
	devRepo = func() string { return filepath.Join(home, "ryoku") }
	devPackageInstalled = func(string) bool { return true }
	writeFile(t, filepath.Join(state, "repo"), filepath.Join(home, "ryoku")+"\n")
	deployed := filepath.Join(state, "deployed")
	materialized := filepath.Join(state, "materialized")
	old := time.Now().Add(-time.Hour)
	writeFile(t, deployed, "old\n")
	if err := os.Chtimes(deployed, old, old); err != nil {
		t.Fatal(err)
	}

	packageBase := filepath.Join(home, "package-base")
	checkoutBase := filepath.Join(home, "checkout-base")
	t.Setenv("RYOKU_CONFIG_BASE", packageBase)
	for _, tc := range []struct {
		name        string
		base        string
		body        string
		writeOrigin bool
	}{
		{"new materialize from checkout base", checkoutBase, "checkout qml\n", true},
		{"old manifest from checkout base", checkoutBase, "checkout qml\n", false},
		{"recorded checkout base with matching bytes", checkoutBase, "package qml\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			packageBody := "package qml\n"
			writeFile(t, filepath.Join(packageBase, "quickshell/shell/ShellBody.qml"), packageBody)
			line := manifestLine(t, tc.base, "quickshell/shell/ShellBody.qml", tc.body)
			writeFile(t, materialized, line)
			if tc.writeOrigin {
				writeFile(t, filepath.Join(state, "materialized-base"), tc.base+"\n")
			} else if err := os.Remove(filepath.Join(state, "materialized-base")); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			bin := filepath.Join(home, ".local", "bin", "ryoku-shell")
			writeFile(t, bin, "")
			if r := reconcileDevResidue(false); r.status != recOK {
				t.Fatalf("explicit base = %s (%s), want ok", r.status.label(), r.detail)
			}
			if _, err := os.Stat(bin); err != nil {
				t.Fatalf("explicit base lost its home binary: %v", err)
			}
		})
	}
}

// A package upgrade after the package base was laid over a stale checkout
// changes files in today's base while the checkout guard leaves the old
// manifest untouched. The doctor still has to recognize the package copy and
// clear the home deploy instead of leaving its stale binaries in front.
func TestDevResidueHealsOldManifestAfterPackageBaseChanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("RYOKU_CHANNEL", "")
	state := filepath.Join(home, ".local", "state", "ryoku")
	repoFile := filepath.Join(state, "repo")
	oldRepo, oldInstalled := devRepo, devPackageInstalled
	oldExists, oldOwner, oldService := devPathExists, devPackageOwner, devService
	t.Cleanup(func() {
		devRepo, devPackageInstalled = oldRepo, oldInstalled
		devPathExists, devPackageOwner, devService = oldExists, oldOwner, oldService
	})
	devRepo = func() string {
		if _, err := os.Stat(repoFile); err == nil {
			return filepath.Join(home, "ryoku")
		}
		return ""
	}
	devPackageInstalled = func(string) bool { return true }
	devPathExists = func(p string) bool { return p == "/usr/bin/ryoku-shell" }
	devPackageOwner = func(p string) (string, error) {
		if p == "/usr/bin/ryoku-shell" {
			return "ryoku-shell", nil
		}
		return "", errors.New("not a ryoku package")
	}
	devService = func([]string) int { return 0 }

	base := filepath.Join(home, "package-base")
	t.Setenv("RYOKU_CONFIG_BASE", base)
	writeFile(t, repoFile, filepath.Join(home, "ryoku")+"\n")
	deployed := filepath.Join(state, "deployed")
	materialized := filepath.Join(state, "materialized")
	writeFile(t, deployed, "old\n")
	if err := os.Chtimes(deployed, time.Now().Add(-2*time.Hour), time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rel := "quickshell/shell/ShellBody.qml"
	writeFile(t, filepath.Join(base, filepath.FromSlash(rel)), "package 2.0.0 qml\n")
	laidHash := manifestLine(t, base, rel, "package 2.0.0 qml\n")
	if err := os.WriteFile(materialized, []byte(laidHash), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(materialized, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(base, filepath.FromSlash(rel)), "package 2.0.1 qml\n")
	bin := filepath.Join(home, ".local", "bin", "ryoku-shell")
	writeFile(t, bin, "")

	if r := reconcileDevResidue(false); r.status != recFixed {
		t.Fatalf("heal after base update = %s (%s), want fixed", r.status.label(), r.detail)
	}
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Fatalf("home binary survived the heal: %v", err)
	}
	if _, err := os.Stat(repoFile); !os.IsNotExist(err) {
		t.Fatalf("stale checkout pointer survived the heal: %v", err)
	}
}

func TestDevResidueCardStudio(t *testing.T) {
	for _, target := range []string{"absolute", "relative", "dangling", "other", "regular", "absent"} {
		t.Run(target, func(t *testing.T) {
			l := residueFixture(t)
			link := filepath.Join(l.localBin, "ryoku-card-studio")
			bundle := filepath.Join(l.localBin, "..", "lib", "ryoku-card-studio")
			dest := filepath.Join(bundle, "current", "bin", "ryoku-card-studio")
			if err := os.MkdirAll(l.localBin, 0700); err != nil {
				t.Fatal(err)
			}
			if target != "dangling" {
				writeFile(t, dest, "dev")
			}
			switch target {
			case "regular":
				writeFile(t, link, "my launcher")
			case "absent":
			default:
				if target == "relative" {
					dest = "../lib/ryoku-card-studio/current/bin/ryoku-card-studio"
				} else if target == "other" {
					dest = bundle + "-mine/bin/ryoku-card-studio"
				}
				if err := os.Symlink(dest, link); err != nil {
					t.Fatal(err)
				}
			}
			for _, packaged := range []bool{false, true} {
				got := l.planResidue(func(string) bool { return packaged })
				want := []string{}
				if target == "absolute" || target == "relative" || target == "dangling" {
					want = append(want, link)
				}
				if target != "dangling" {
					want = append(want, bundle)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("packaged=%t: residue = %v, want %v", packaged, got, want)
				}
			}
		})
	}
}
