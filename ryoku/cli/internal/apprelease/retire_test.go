package apprelease

import (
	"os"
	"path/filepath"
	"testing"

	"ryoku-cli/internal/host"
)

const chromiumWrapper = `#!/usr/bin/env bash
# ryotunes: YouTube Music as a focused Ryoku app. A dedicated Chromium app-window
# on music.youtube.com, single-instanced by a flock and isolated in its own
# profile so it carries its own login and its own MPRIS identity -- which is what
# the desktop now-playing widget (services/Media + Music) follows and retints to.
#
# Chromium is the wrap here because Ryoku already ships it and its built-in media
# session speaks MPRIS on Wayland out of the box; the Electron and Tauri YTM
# clients either crash on this compositor or publish no MPRIS at all, so neither
# could drive the widget. See ryoku/shell/CHANGELOG.md.
exec flock -n -o /tmp/ryotunes.lock chromium \
    --app=https://music.youtube.com \
    --class=ryotunes \
    --user-data-dir="${XDG_CONFIG_HOME:-$HOME/.config}/ryotunes" \
    --no-first-run \
    --no-default-browser-check \
    "$@"
`
const chromiumLauncher = `[Desktop Entry]
Type=Application
Name=ryotunes
GenericName=Music
Comment=YouTube Music as a focused Ryoku app, wired to the desktop now-playing widget
Exec=ryotunes
Terminal=false
Icon=ryotunes
Categories=AudioVideo;Audio;Player;
Keywords=music;youtube;ytmusic;player;ryotunes;
StartupWMClass=chrome-music.youtube.com__-Default
`
const oldPortLauncher = `[Desktop Entry]
Type=Application
Name=Ryoport
GenericName=Fleet Dashboard
Comment=Monitor and operate virtual machines, remote servers and SSH connections
Exec=flock -n -o /tmp/ryovm.lock qs -c ryovm
Terminal=false
Icon=ryovm
Categories=System;Utility;
Keywords=vm;virtual machine;qemu;quickemu;vps;ssh;remote;server;terminal;putty;hub;
`

type accountPackages struct {
	name, version   string
	binary, desktop string
	manager         host.PackageManager
}

func (p accountPackages) PackageManager() (host.PackageManager, error) { return p.manager, nil }
func (p accountPackages) PackageOwner(path string) (string, error) {
	if filepath.Ext(path) == ".desktop" {
		return p.desktop, nil
	}
	return p.binary, nil
}
func (p accountPackages) PackageVersion(name string) (string, error) {
	if name != p.name {
		return "", host.ErrRepoAbsent
	}
	return p.version, nil
}

func accountFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
}

func sameContents(t *testing.T, path, want string) {
	t.Helper()
	if body, err := os.ReadFile(path); err != nil || string(body) != want {
		t.Fatalf("%s changed: %q, %v", path, body, err)
	}
}

func TestStaleUserRyotunesSpotsTheWrapperOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	data := filepath.Join(home, "moved")
	t.Setenv("XDG_DATA_HOME", data)
	bin := filepath.Join(home, ".local/bin/ryotunes")
	original := filepath.Join(home, ".local/share")
	desktop := filepath.Join(data, "applications/ryotunes.desktop")
	override := filepath.Join(original, "applications/ryotunes.desktop")
	icon := filepath.Join(data, "icons/hicolor/32x32/apps/ryotunes.png")
	library := filepath.Join(original, "ryotunes/library.db")
	stamp := filepath.Join(original, "ryoku/ryotunes.commit")
	for path, body := range map[string]string{bin: chromiumWrapper, desktop: chromiumLauncher, override: chromiumLauncher + "Hidden=true\n", icon: "user icon", library: "music", stamp: tunesBuild + "\n"} {
		accountFile(t, path, body)
	}
	app := Ryotunes.OnLine("testing")
	packages := accountPackages{app.Name, "1:2.12.0-1", app.Name, app.Name, host.Pacman}
	root := t.TempDir()
	binary := filepath.Join(root, app.Binary)
	launcher := filepath.Join(root, "usr/share/applications/ryotunes.desktop")
	accountFile(t, binary, "new package")
	if changed, err := app.reconcile(false, packages, root); err != nil || changed {
		t.Fatalf("no launcher: %t, %v", changed, err)
	}
	accountFile(t, launcher, "[Desktop Entry]\nName=Ryotunes\nExec=ryotunes\n")
	for _, p := range []accountPackages{
		{app.Name, "1:2.12.0-1", "foreign", app.Name, host.Pacman},
		{app.Name, "1:2.12.0-1", app.Name, "foreign", host.Pacman},
		{app.Name, "1:1.2.7-1", app.Name, app.Name, host.Pacman},
		{app.Name, "2.4.1-1", app.Name, app.Name, host.Pacman},
		{app.Name, "", app.Name, app.Name, host.Pacman},
	} {
		if changed, err := app.reconcile(false, p, root); err != nil || changed {
			t.Fatalf("%+v touched account: %t, %v", p, changed, err)
		}
	}
	if changed, err := app.reconcile(true, packages, root); err != nil || !changed {
		t.Fatalf("preview: %t, %v", changed, err)
	}
	sameContents(t, bin, chromiumWrapper)
	sameContents(t, desktop, chromiumLauncher)
	if changed, err := app.reconcile(false, packages, root); err != nil || !changed {
		t.Fatalf("apply: %t, %v", changed, err)
	}
	for path, body := range map[string]string{bin: chromiumWrapper, desktop: chromiumLauncher} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still present", path)
		}
		sameContents(t, path+".before-ryoku-package", body)
	}
	sameContents(t, override, chromiumLauncher+"Hidden=true\n")
	sameContents(t, icon, "user icon")
	sameContents(t, library, "music")
	for _, body := range []string{chromiumWrapper + "# personal override\n", "\x7fELF...", "#!/bin/sh\nexec chromium --app=https://music.youtube.com\n"} {
		accountFile(t, bin, body)
		if changed, err := app.reconcile(false, packages, root); err != nil || changed {
			t.Fatalf("custom binary: %t, %v", changed, err)
		}
		sameContents(t, bin, body)
	}
	sameContents(t, stamp, tunesBuild+"\n")
}

func TestRyoportPackageTakeover(t *testing.T) {
	home := t.TempDir()
	data := filepath.Join(home, ".local/share")
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	app := Ryoport.OnLine("testing")
	root := t.TempDir()
	packages := accountPackages{app.Name, "2.0.0-1", app.Name, app.Name, host.Pacman}
	accountFile(t, filepath.Join(root, app.Binary), "new package")
	accountFile(t, filepath.Join(root, "usr/share/applications", CheckoutDesktopID), "[Desktop Entry]\nName=Ryoport\nExec=ryoport\n")
	desktop := filepath.Join(data, "applications", LegacyDesktopID)
	custom := filepath.Join(data, "applications", CheckoutDesktopID)
	accountFile(t, desktop, oldPortLauncher)
	accountFile(t, custom, "user launcher")
	accountFile(t, filepath.Join(home, ".local/bin/ryossh"), "user command")
	if changed, err := app.reconcile(false, packages, root); err != nil || !changed {
		t.Fatalf("old launcher: %t, %v", changed, err)
	}
	sameContents(t, desktop+".before-ryoku-package", oldPortLauncher)
	dir := checkoutDir(home)
	accountFile(t, filepath.Join(dir, "version"), "1.0.0-1\n")
	accountFile(t, filepath.Join(dir, "ryoport"), "v1 release")
	accountFile(t, filepath.Join(dir, "settings.json"), "unrelated data")
	accountFile(t, desktop, checkoutDesktop)
	if err := os.Symlink(filepath.Join(dir, "ryoport"), filepath.Join(home, ".local/bin/ryoport")); err != nil {
		t.Fatal(err)
	}
	packages.binary = "ryoku-desktop"
	if changed, err := app.reconcile(false, packages, root); err != nil || changed {
		t.Fatalf("legacy owner: %t, %v", changed, err)
	}
	if CheckoutRyoportVersion() != "1.0.0-1" {
		t.Fatal("lost old checkout before takeover")
	}
	packages.binary = app.Name
	if changed, err := app.reconcile(false, packages, root); err != nil || !changed {
		t.Fatalf("package takeover: %t, %v", changed, err)
	}
	for _, path := range []string{filepath.Join(home, ".local/bin/ryoport"), desktop, filepath.Join(dir, "ryoport"), filepath.Join(dir, "version")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still present", path)
		}
	}
	sameContents(t, custom, "user launcher")
	sameContents(t, filepath.Join(home, ".local/bin/ryossh"), "user command")
	sameContents(t, filepath.Join(dir, "settings.json"), "unrelated data")
	if changed, err := app.reconcile(false, packages, root); err != nil || changed {
		t.Fatalf("repeat: %t, %v", changed, err)
	}
}

func TestReplacementLineAndEpoch(t *testing.T) {
	for _, tc := range []struct {
		app     App
		manager host.PackageManager
		version string
		want    bool
	}{
		{Ryotunes, host.Pacman, "1:1.2.7-1", true},
		{Ryotunes, host.Pacman, "1:2.12.0-1", false},
		{Ryotunes.OnLine("testing"), host.Pacman, "2.4.1-1", false},
		{Ryotunes.OnLine("testing"), host.DNF, "1:2.12.0-1.fc45", true},
		{Ryotunes.OnLine("testing"), host.XBPS, "2.12.0_1", true},
		{Ryoport.OnLine("testing"), host.XBPS, "1.0.1_1", false},
		{Ryoport.OnLine("testing"), host.DNF, "2.0.0-1.fc45", true},
		{Ryoport.OnLine("testing"), host.Pacman, "1:2.0.0-1", false},
	} {
		if got := tc.app.matchesVersion(tc.manager, tc.version); got != tc.want {
			t.Errorf("%s %s %s = %t", tc.app.Name, tc.manager, tc.version, got)
		}
	}
}
