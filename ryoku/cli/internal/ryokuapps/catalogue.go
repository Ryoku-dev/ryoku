// Package ryokuapps is the table of Ryoku's own apps and the two seams that
// read it: the user's read-only report (`ryoku apps list --json`) and the
// root helper's package verbs (`ryoku-host apps ...`) that Settings and
// Ryostore call through pkexec.
package ryokuapps

import (
	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

// Lane is how an app reaches a box.
type Lane string

const (
	// LaneAppRelease is a GitHub-released Arch package Ryoku downloads and
	// verifies itself (Arch and CachyOS).
	LaneAppRelease Lane = "apprelease"
	// LaneRepo is a package from Ryoku's repository: [ryoku] on Arch and
	// CachyOS, the native RPM or XBPS package on Fedora and Void.
	LaneRepo    Lane = "repo"
	LaneAccount Lane = "account"
)

// App is one Ryoku-owned app.
type App struct {
	ID        string
	Name      string
	Summary   string
	Package   string
	DesktopID string
	Homepage  string
	// Builtin apps ship with the desktop, as part of ryoku-desktop or as one of
	// its dependencies, and are never removed on their own.
	Builtin bool
	// Release is the GitHub release lane the app takes on pacman boxes, nil
	// when it only comes from Ryoku's repository.
	Release *apprelease.App
	// UsedBy says which other Ryoku parts rely on the app. NeededBy names the
	// packages that make it true here, so Settings warns before removing it.
	UsedBy   string
	NeededBy []string
	// StopUnits are the user units Off stops and disables; StartUnits are the
	// ones On enables again.
	StopUnits  []string
	StartUnits []string
}

var catalogue = [...]App{
	{
		ID: "ryotunes", Name: "Ryotunes", Package: "ryotunes",
		Summary:   "The music player, in your Ryoku style and colours.",
		DesktopID: "ryotunes.desktop", Homepage: "https://github.com/ryoku-dev/ryotunes",
		Release:    &apprelease.Ryotunes,
		StopUnits:  []string{"ryotunesd.socket", "ryotunesd.service"},
		StartUnits: []string{"ryotunesd.socket"},
	},
	{
		ID: "ryoport", Name: "Ryoport", Package: "ryoport",
		Summary:   "The fleet dashboard for virtual machines, SSH servers and remote consoles.",
		DesktopID: apprelease.CheckoutDesktopID, Homepage: "https://github.com/ryoku-dev/ryoport",
		Release:  &apprelease.Ryoport,
		UsedBy:   "Used with Ryoni's machine and SSH features: virtual machines, saved SSH servers and containers.",
		NeededBy: []string{"ryoni"},
	},
	{
		ID: "ryoni", Name: "Ryoni", Package: "ryoni",
		Summary:   "Chat with agents, manage bots and schedule work.",
		DesktopID: "ryoku-ryoni.desktop", Homepage: "https://github.com/Ryoku-dev/ryoni",
		Release:  &apprelease.Ryoni,
		UsedBy:   "Ryoku's default coding agent. Oni Helper and Ember use it.",
		NeededBy: []string{"oni-helper"},
		// Ryoni's own setting switches its background service back on.
		StopUnits: []string{"ryoni-runtime.service"},
	},
	{
		ID: "oni-helper", Name: "Oni Helper",
		Summary:   "Ask about selected text, translate it or rewrite it. Set up with Ryoni.",
		DesktopID: "dev.ryoku.OniHelper.desktop", Homepage: "https://github.com/Ryoku-dev/oni-helper",
	},
	{
		ID: "hikari", Name: "Hikari", Package: "hikari",
		Summary:   "The game launcher for Steam, Epic, GOG, Amazon, Heroic and more, plus mods.",
		DesktopID: "hikari.desktop", Homepage: "https://github.com/Ryoku-dev/hikari",
		Release:    &apprelease.Hikari,
		StopUnits:  []string{"hikarid.service"},
		StartUnits: []string{"hikarid.service"},
	},
	{
		ID: "ryofiles", Name: "Ryofiles (experimental)", Package: "ryofiles",
		Summary:   "A file manager in your Ryoku style. It is at an early stage and has not had a security review, so keep backups.",
		DesktopID: "ryofiles.desktop", Homepage: "https://github.com/Ryoku-dev/ryofiles",
	},
	{
		// A command, so it has no launcher entry. Ryoni carries its own copy.
		ID: "prowl", Name: "Prowl", Package: "prowl-engine",
		Summary:  "Code search for the terminal and coding agents. Ryoni already has its own copy.",
		Homepage: "https://github.com/neur0map/prowl-engine",
		UsedBy:   "Ryoni has its own copy; install this for the terminal and other coding agents.",
	},
	{
		ID: "ryomanager", Name: "RyoManager", Package: "ryomanager",
		Summary:   "The system manager: performance, drives, apps, connections and startup. Part of the Ryoku desktop.",
		DesktopID: "ryomanager.desktop", Homepage: "https://github.com/Ryoku-dev/ryomanager",
		Builtin: true,
	},
	{
		ID: "ryostore", Name: "Ryostore", Package: "ryoku-desktop",
		Summary:   "The store for desktop looks: subshells, bars, docks, lock screens, colour themes, widgets and more. Part of the Ryoku desktop.",
		DesktopID: "ryostore.desktop", Homepage: "https://github.com/Ryoku-dev/ryostore",
		Builtin: true,
	},
}

// All lists the catalogue in display order.
func All() []App { return catalogue[:] }

// Lookup finds an app by id.
func Lookup(id string) (App, bool) {
	for _, app := range catalogue {
		if app.ID == id {
			return app, true
		}
	}
	return App{}, false
}

// Removable reports whether the app may be removed on its own.
func (a App) Removable() bool { return !a.Builtin && a.Package != "" }

// CanTurnOff is false for an app that is ryoku-desktop itself (Ryostore):
// holding that package would hold the whole desktop back.
func (a App) CanTurnOff() bool { return a.Package != "" && a.Package != desktopRoot }

// LaneOn is the lane the app takes on a box with this package manager.
func (a App) LaneOn(manager host.PackageManager) Lane {
	if a.Package == "" {
		return LaneAccount
	}
	if a.Release != nil && manager == host.Pacman {
		return LaneAppRelease
	}
	return LaneRepo
}

// ReleaseOn is the app's GitHub release as the given Ryoku line follows it.
func (a App) ReleaseOn(line string) apprelease.App {
	return a.Release.OnLine(line)
}

// Channel names the releases the app follows on this box.
func (a App) Channel(manager host.PackageManager, line string) string {
	if a.LaneOn(manager) == LaneAppRelease && a.ReleaseOn(line).Prerelease() {
		return "prerelease"
	}
	return "stable"
}
