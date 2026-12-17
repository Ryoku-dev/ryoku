package doctor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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

func TestReloadDevUnitsRestartsOnlyOptedInPaletteBridge(t *testing.T) {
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
			if state != "disabled" {
				want = []string{"ryoku-palette-bridge.service"}
			}
			if !reflect.DeepEqual(restarted, want) {
				t.Fatalf("restarted = %v, want %v", restarted, want)
			}
		})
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
	if len(calls) != 2 {
		t.Fatalf("service calls = %v, want daemon-reload and reset-failed", calls)
	}
	if len(calls[0]) != 2 || calls[0][0] != "--user" || calls[0][1] != "daemon-reload" {
		t.Fatalf("daemon reload = %v, want user service seam", calls[0])
	}
	if len(calls[1]) != 3 || calls[1][0] != "--user" || calls[1][1] != "reset-failed" || calls[1][2] != "ryoku-shell.service" {
		t.Fatalf("reset failed = %v, want user service seam", calls[1])
	}
}

// A box that leaves the source lane keeps deploy.sh's Lithic module and i18n
// catalog, and a home Ryoport build with its command links. Each shadows a
// packaged copy, so each goes with the rest of the residue.
func TestDevResidueClearsEveryHomeCopyWithAPackagedTwin(t *testing.T) {
	l := residueFixture(t)
	for _, p := range []string{"usr/lib/qt6/qml/Ryoku/Ui/qmldir", "usr/lib/qt6/qml/Lithic/qmldir", "usr/share/ryoku/i18n/langs.json"} {
		writeFile(t, filepath.Join(l.usrRoot, p), "")
	}
	ryoku := filepath.Join(l.qmlDir, "Ryoku")
	lithic := filepath.Join(l.qmlDir, "Lithic")
	i18n := filepath.Join(l.dataHome, "ryoku", "i18n")
	writeFile(t, filepath.Join(ryoku, "Ui", "qmldir"), "")
	writeFile(t, filepath.Join(lithic, "qmldir"), "")
	writeFile(t, filepath.Join(i18n, "langs.json"), "")
	writeFile(t, filepath.Join(l.localBin, "ryoport"), "")
	if err := os.Symlink("ryoport", filepath.Join(l.localBin, "ryossh")); err != nil {
		t.Fatal(err)
	}
	twin := func(name string) bool { return name == "ryoport" || name == "ryossh" }

	want := []string{ryoku, lithic, i18n, filepath.Join(l.localBin, "ryoport"), filepath.Join(l.localBin, "ryossh")}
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
