package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

func TestRyotunesUsesNativeRepositoryOutsidePacman(t *testing.T) {
	for _, manager := range []host.PackageManager{host.DNF, host.XBPS} {
		t.Run(string(manager), func(t *testing.T) {
			oldManager := doctorPackageManager
			oldInstalled := doctorPackageInstalled
			oldAdvice := doctorInstallAdvice
			oldEnsure := ryotunesEnsure
			t.Cleanup(func() {
				doctorPackageManager = oldManager
				doctorPackageInstalled = oldInstalled
				doctorInstallAdvice = oldAdvice
				ryotunesEnsure = oldEnsure
			})
			isolateProvisioned(t)

			t.Setenv("HOME", t.TempDir())
			bin := t.TempDir()
			sudoLog := filepath.Join(bin, "sudo.log")
			if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >\"$RYOTUNES_SUDO_LOG\"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("RYOTUNES_SUDO_LOG", sudoLog)
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			doctorPackageManager = func() (host.PackageManager, error) { return manager, nil }
			doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
			doctorInstallAdvice = func(names ...string) string {
				return fmt.Sprintf("native-%s-install %s", manager, strings.Join(names, " "))
			}
			ryotunesEnsure = func(context.Context) (apprelease.Status, error) {
				t.Fatal("native repository package used the standalone pacman release lane")
				return apprelease.Status{}, nil
			}

			result := reconcileRyotunes(false)
			got, err := os.ReadFile(sudoLog)
			if err != nil {
				t.Fatal(err)
			}
			if command := strings.TrimSpace(string(got)); command != "ryoku-host pkg install ryotunes" {
				t.Fatalf("sudo command = %q", command)
			}
			if result.status != recFixed {
				t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
			}
			if strings.Contains(result.remedy+result.detail, "pacman") {
				t.Fatalf("native result mentions pacman: %#v", result)
			}
		})
	}
}

func TestRyoportUsesNativeRepositoryOutsidePacman(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	log := filepath.Join(bin, "sudo.log")
	if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >\"$RYOPORT_SUDO_LOG\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RYOPORT_SUDO_LOG", log)
	doctorPackageManager = func() (host.PackageManager, error) { return host.DNF, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		t.Fatal("native repository package used the standalone pacman release lane")
		return apprelease.Status{}, nil
	}

	result := reconcileRyoport(false)
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if command := strings.TrimSpace(string(got)); command != "ryoku-host pkg install ryoport" {
		t.Fatalf("sudo command = %q", command)
	}
	if result.status != recFixed {
		t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
	}
}

func TestRyotunesNativeRepositoryCheckOnlyUsesHostAdvice(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldInstall := doctorPackageInstall
	oldAdvice := doctorInstallAdvice
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		doctorPackageInstall = oldInstall
		doctorInstallAdvice = oldAdvice
	})
	isolateProvisioned(t)

	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	doctorPackageManager = func() (host.PackageManager, error) { return host.DNF, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	doctorPackageInstall = func(...string) int {
		t.Fatal("check-only reconciliation installed a package")
		return host.ExitFailure
	}
	doctorInstallAdvice = func(...string) string { return "sudo dnf install -y ryotunes" }

	result := reconcileRyotunes(true)
	if result.status != recWouldFix {
		t.Fatalf("status = %s, want todo", result.status.label())
	}
	if result.remedy != "sudo dnf install -y ryotunes" {
		t.Fatalf("remedy = %q", result.remedy)
	}
}

func TestRyoportLegacyHiddenEntryRecordsRemoval(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	desktop := filepath.Join(home, ".local/share/applications", legacyRyoportDesktopFile)
	if err := os.MkdirAll(filepath.Dir(desktop), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, []byte("[Desktop Entry]\nName=Ryoport\n# installer opt-out\nHidden=true\nExec=ryoport\n\n[Desktop Action Open]\nHidden=false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		t.Fatal("legacy deselection reinstalled Ryoport")
		return apprelease.Status{}, nil
	}

	result := reconcileRyoport(false)
	if result.status != recFixed {
		t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
	}
	if !provisioned()["ryoport"] {
		t.Fatal("legacy deselection was not recorded in the provisioned ledger")
	}
	if data, err := os.ReadFile(desktop); err != nil || !ryoportDesktopOptedOut(data) {
		t.Fatalf("legacy hide entry was lost: %v", err)
	}
}

func TestRyoportLegacyNoDisplayEntryRecordsRemoval(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	desktop := filepath.Join(home, ".local/share/applications", legacyRyoportDesktopFile)
	if err := os.MkdirAll(filepath.Dir(desktop), 0o755); err != nil {
		t.Fatal(err)
	}
	override, err := host.NoDisplayDesktopEntry([]byte("[Desktop Entry]\nName=Ryoport\nExec=ryoport\nActions=Open;\n\n[Desktop Action Open]\nName=Open\nExec=ryoport\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktop, override, 0o644); err != nil {
		t.Fatal(err)
	}
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		t.Fatal("legacy deselection reinstalled Ryoport")
		return apprelease.Status{}, nil
	}

	result := reconcileRyoport(false)
	if result.status != recFixed {
		t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
	}
	if !provisioned()["ryoport"] {
		t.Fatal("legacy deselection was not recorded in the provisioned ledger")
	}
	if data, err := os.ReadFile(desktop); err != nil || !ryoportDesktopOptedOut(data) {
		t.Fatalf("legacy hide entry was lost: %v", err)
	}
}

func TestRyoportLegacyEntryWithoutHideKeyIsNotRemoval(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	desktop := filepath.Join(home, ".local/share/applications", legacyRyoportDesktopFile)
	if err := os.MkdirAll(filepath.Dir(desktop), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte("[Desktop Entry]\nName=Ryoport\nExec=ryoport\nActions=Open;\n\n[Desktop Action Open]\nName=Open\nExec=ryoport\n")
	if err := os.WriteFile(desktop, body, 0o644); err != nil {
		t.Fatal(err)
	}
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	called := false
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		called = true
		return apprelease.Status{Installed: "1.0.0-1", Latest: "1.0.0-1", Updated: true}, nil
	}

	result := reconcileRyoport(false)
	if result.status != recFixed || !called {
		t.Fatalf("result = %#v, release lane called = %v", result, called)
	}
	if got, err := os.ReadFile(desktop); err != nil || string(got) != string(body) {
		t.Fatalf("user desktop entry changed: body = %q, error = %v", got, err)
	}
}

func TestRyoportMissingManagedPackageUsesReleaseLane(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	t.Setenv("HOME", t.TempDir())
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	called := false
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		called = true
		return apprelease.Status{Installed: "1.0.0-1", Latest: "1.0.0-1", Updated: true}, nil
	}

	result := reconcileRyoport(false)
	if result.status != recFixed || !called {
		t.Fatalf("result = %#v, release lane called = %v", result, called)
	}
	if !provisioned()["ryoport"] {
		t.Fatal("installed Ryoport was not recorded in the provisioned ledger")
	}
}

func stubAppOwner(t *testing.T, owner string) {
	t.Helper()
	old := appPackageOwner
	t.Cleanup(func() { appPackageOwner = old })
	appPackageOwner = func(string) (string, error) {
		if owner == "" {
			return "", fmt.Errorf("no package owns it")
		}
		return owner, nil
	}
}

// A box on a newer checkout that still carries the v1 ryoku-desktop package has
// Ryoport inside that package. Doctor leaves it there with a note instead of
// failing every update on pacman's file conflict.
func TestRyoportHeldByLegacyDesktopIsANote(t *testing.T) {
	for _, test := range []struct {
		manager   host.PackageManager
		checkOnly bool
	}{
		{host.Pacman, false},
		{host.Pacman, true},
		{host.DNF, false},
		{host.XBPS, false},
	} {
		t.Run(fmt.Sprintf("%s check-only=%v", test.manager, test.checkOnly), func(t *testing.T) {
			oldManager := doctorPackageManager
			oldInstalled := doctorPackageInstalled
			oldEnsure := ryoportEnsure
			t.Cleanup(func() {
				doctorPackageManager = oldManager
				doctorPackageInstalled = oldInstalled
				ryoportEnsure = oldEnsure
			})
			isolateProvisioned(t)
			stubAppOwner(t, "ryoku-desktop")
			t.Setenv("HOME", t.TempDir())
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			doctorPackageManager = func() (host.PackageManager, error) { return test.manager, nil }
			doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
			ryoportEnsure = func(context.Context) (apprelease.Status, error) {
				t.Fatal("doctor installed Ryoport over files ryoku-desktop owns")
				return apprelease.Status{}, nil
			}

			result := reconcileRyoport(test.checkOnly)
			if result.status != recNote {
				t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
			}
			if !strings.Contains(result.detail, "ryoku-desktop") {
				t.Fatalf("note does not name the package that ships Ryoport: %q", result.detail)
			}
		})
	}
}

func TestRyoportReleaseHeldByLegacyDesktopIsANote(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "")
	t.Setenv("HOME", t.TempDir())
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		return apprelease.Status{}, fmt.Errorf("ryoport install: %w",
			&apprelease.HeldError{App: "ryoport", Owner: "ryoku-desktop", Paths: []string{"/usr/bin/ryovm"}})
	}

	if result := reconcileRyoport(false); result.status != recNote {
		t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
	}
	if provisioned()["ryoport"] {
		t.Fatal("a skipped install was recorded as provisioned")
	}
}

func TestRyoportForeignOwnerStillFails(t *testing.T) {
	oldManager := doctorPackageManager
	oldInstalled := doctorPackageInstalled
	oldEnsure := ryoportEnsure
	t.Cleanup(func() {
		doctorPackageManager = oldManager
		doctorPackageInstalled = oldInstalled
		ryoportEnsure = oldEnsure
	})
	isolateProvisioned(t)
	stubAppOwner(t, "ryovm-git")
	t.Setenv("HOME", t.TempDir())
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		return apprelease.Status{}, fmt.Errorf("ryoport install: files owned by other packages: /usr/bin/ryoport (ryovm-git)")
	}

	if result := reconcileRyoport(false); result.status != recFailed {
		t.Fatalf("status = %s, detail = %q", result.status.label(), result.detail)
	}
}

func TestRyoportCheckoutReplacesLegacyLauncherWithoutTakingOwnership(t *testing.T) {
	oldManager, oldInstalled, oldEnsure := doctorPackageManager, doctorPackageInstalled, ryoportEnsure
	oldCheckout, oldVersion := ryoportCheckout, ryoportCheckoutVersion
	t.Cleanup(func() {
		doctorPackageManager, doctorPackageInstalled, ryoportEnsure = oldManager, oldInstalled, oldEnsure
		ryoportCheckout, ryoportCheckoutVersion = oldCheckout, oldVersion
	})
	isolateProvisioned(t)
	stubAppOwner(t, "ryoku-desktop")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
	packaged, version, installs := false, "", 0
	doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" || name == "ryoport" && packaged }
	ryoportCheckout = func() bool { return true }
	ryoportCheckoutVersion = func() string { return version }
	ryoportEnsure = func(context.Context) (apprelease.Status, error) {
		installs++
		version = "1.0.0-1"
		return apprelease.Status{Installed: version, Updated: true}, nil
	}
	if result := reconcileRyoport(true); result.status != recWouldFix || installs != 0 {
		t.Fatalf("check = %+v, installs=%d", result, installs)
	}
	if result := reconcileRyoport(false); result.status != recFixed || installs != 1 {
		t.Fatalf("apply = %+v, installs=%d", result, installs)
	}
	if result := reconcileRyoport(false); result.status != recOK || installs != 1 {
		t.Fatalf("second apply = %+v, installs=%d", result, installs)
	}
	dir := filepath.Join(home, ".local/share/ryoku/ryoport-release")
	writeFile(t, filepath.Join(dir, "version"), "1.0.0-1\n")
	version = ""
	if result := reconcileRyoport(false); result.status != recFixed || installs != 1 {
		t.Fatalf("user removal was not respected: %+v, installs=%d", result, installs)
	}
	data, err := os.ReadFile(filepath.Join(home, ".local/share/applications/ryovm.desktop"))
	if err != nil || !ryoportDesktopOptedOut(data) {
		t.Fatalf("user removal exposed the old launcher: %q, %v", data, err)
	}
	if result := reconcileRyoport(false); result.status != recOK || installs != 1 {
		t.Fatalf("user removal repeated: %+v, installs=%d", result, installs)
	}
	packaged = true
	oldReconcile := reconcileAccount
	t.Cleanup(func() { reconcileAccount = oldReconcile })
	reconcileAccount = func(app apprelease.App, checkOnly bool) (bool, error) {
		if !checkOnly {
			return true, apprelease.RemoveCheckoutRyoport()
		}
		return true, nil
	}
	writeFile(t, filepath.Join(dir, "version"), "1.0.0-1\n")
	if result := reconcileRyoport(false); result.status != recFixed {
		t.Fatalf("package takeover = %+v", result)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("package takeover left user deployment: %v", err)
	}
}

func TestIndependentAppRetiresOnlyAfterVerifiedInstall(t *testing.T) {
	for _, mode := range []string{"missing", "present", "failed", "held", "absent after install"} {
		t.Run(mode, func(t *testing.T) {
			oldManager, oldInstalled, oldReconcile := doctorPackageManager, doctorPackageInstalled, reconcileAccount
			t.Cleanup(func() {
				doctorPackageManager, doctorPackageInstalled, reconcileAccount = oldManager, oldInstalled, oldReconcile
			})
			isolateProvisioned(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			doctorPackageManager = func() (host.PackageManager, error) { return host.Pacman, nil }
			packaged := mode == "present"
			doctorPackageInstalled = func(name string) bool { return name == "ryoku-desktop" || name == "ryotunes" && packaged }
			steps := ""
			reconcileAccount = func(app apprelease.App, checkOnly bool) (bool, error) {
				if !packaged || app.Name != "ryotunes" || !app.Prerelease() {
					t.Fatalf("unexpected reconciliation %+v, installed=%t", app, packaged)
				}
				if !checkOnly {
					steps += "retire"
				}
				return true, nil
			}
			spec := appReconcileSpec{app: apprelease.Ryotunes.OnLine("testing"), ensure: func(context.Context) (apprelease.Status, error) {
				steps += "install "
				switch mode {
				case "held":
					return apprelease.Status{}, &apprelease.HeldError{App: "ryotunes", Owner: "other"}
				case "failed":
					return apprelease.Status{}, fmt.Errorf("download failed")
				case "present":
					t.Fatal("reinstalled an existing package")
				case "missing":
					packaged = true
				}
				return apprelease.Status{Installed: "1:2.12.0-1"}, nil
			}}
			if got := reconcileIndependentApp(spec, true); got.status != recWouldFix || steps != "" {
				t.Fatalf("dry run %+v, %q", got, steps)
			}
			got := reconcileIndependentApp(spec, false)
			want := map[string]string{"missing": "install retire", "present": "retire", "failed": "install ", "held": "install ", "absent after install": "install "}[mode]
			if steps != want {
				t.Fatalf("actions %q, want %q (result %+v)", steps, want, got)
			}
		})
	}
}
