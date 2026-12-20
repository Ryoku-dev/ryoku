// Package apprelease consumes official Arch packages for independently released Ryoku apps.
package apprelease

import (
	"context"
	"fmt"
	"io"
	"time"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
)

// App describes one independently released app package.
type App struct {
	Name        string
	DisplayName string
	Repo        string
	Epoch       string
	Binary      string
	// LegacyOwner is the package that shipped the app's files before the app
	// had a package of its own.
	LegacyOwner string
	// Line is the Ryoku release line the app follows; "" is the stable line.
	Line string
}

// UnstableLine is the branch every app builds its prereleases from.
const UnstableLine = "unstable-dev"

// RyoManagerNativeVersion is the first native build that hands off a second
// launch without opening a duplicate when the running window is busy.
const RyoManagerNativeVersion = "0.6.1"

var (
	Ryotunes = App{
		Name: "ryotunes", DisplayName: "Ryotunes", Repo: "ryoku-dev/ryotunes",
		Epoch: "1", Binary: "/usr/bin/ryotunes",
	}
	Ryoni = App{
		Name: "ryoni", DisplayName: "Ryoni", Repo: "ryoku-dev/ryoni", Binary: "/usr/bin/ryoni",
	}
	Ryoport = App{
		Name: "ryoport", DisplayName: "Ryoport", Repo: "ryoku-dev/ryoport",
		Binary: "/usr/bin/ryoport", LegacyOwner: "ryoku-desktop",
	}
	RyoManager = App{
		Name: "ryomanager", DisplayName: "RyoManager", Repo: "ryoku-dev/ryomanager",
		Binary: "/usr/bin/ryomanager",
	}
	Hikari = App{
		Name: "hikari", DisplayName: "Hikari", Repo: "ryoku-dev/hikari",
		Binary: "/usr/bin/hikari-ui",
	}
)

// CurrentLine follows the configured package channel or the deployed checkout.
func CurrentLine() string { return LineAt("") }

// LineAt also works for a helper whose caller's session environment was stripped.
func LineAt(home string) string {
	channel, _ := host.Default().RepoChannel()
	return sys.AppReleaseLine(home, channel)
}

// OnLine returns the app as the box's release line follows it.
func (a App) OnLine(line string) App {
	a.Line = ""
	switch line {
	case UnstableLine, sys.ChannelTesting, sys.ChannelUnstable, "hyperion": // hyperion is unstable-dev's former name
		a.Line = UnstableLine
	}
	return a
}

// Prerelease reports whether the app takes prereleases on its line.
func (a App) Prerelease() bool { return a.Line == UnstableLine }

// Options steer one install or upgrade. Output receives pacman's output (the
// terminal when nil). Resolved, when set, hears the installed and target
// versions once the release is known and before anything is downloaded.
type Options struct {
	Output   io.Writer
	Resolved func(installed, latest string)
}

// Status is the outcome of a Check, Upgrade or Ensure.
type Status struct {
	Installed string
	Latest    string
	Available bool
	Updated   bool
}

const (
	wantArch      = "x86_64"
	checkCacheTTL = time.Hour
)

func (a App) validate() error {
	if a.Line != "" && a.Line != UnstableLine {
		return fmt.Errorf("unsupported release line %q for %q", a.Line, a.Name)
	}
	switch {
	case a.Name == "ryotunes" && a.DisplayName == "Ryotunes" &&
		a.Repo == "ryoku-dev/ryotunes" && a.Epoch == "1" && a.Binary == "/usr/bin/ryotunes" &&
		a.LegacyOwner == "":
		return nil
	case a.Name == "ryoni" && a.DisplayName == "Ryoni" &&
		a.Repo == "ryoku-dev/ryoni" && a.Epoch == "" && a.Binary == "/usr/bin/ryoni" &&
		a.LegacyOwner == "":
		return nil
	case a.Name == "ryoport" && a.DisplayName == "Ryoport" &&
		a.Repo == "ryoku-dev/ryoport" && a.Epoch == "" && a.Binary == "/usr/bin/ryoport" &&
		a.LegacyOwner == "ryoku-desktop":
		return nil
	case a.Name == "ryomanager" && a.DisplayName == "RyoManager" &&
		a.Repo == "ryoku-dev/ryomanager" && a.Epoch == "" && a.Binary == "/usr/bin/ryomanager" &&
		a.LegacyOwner == "":
		return nil
	case a.Name == "hikari" && a.DisplayName == "Hikari" &&
		a.Repo == "ryoku-dev/hikari" && a.Epoch == "" && a.Binary == "/usr/bin/hikari-ui" &&
		a.LegacyOwner == "":
		return nil
	default:
		return fmt.Errorf("unsupported app release configuration for %q", a.Name)
	}
}

// Check reports installed and latest versions without mutating packages.
func (a App) Check(ctx context.Context) (Status, error) {
	if err := a.validate(); err != nil {
		return Status{}, err
	}
	if manager, _ := host.Default().PackageManager(); manager != host.Pacman {
		return Status{}, nil
	}
	return defaultClient(a, Options{}).Check(ctx)
}

// Upgrade installs a strictly newer release and respects an absent app.
func (a App) Upgrade(ctx context.Context) (Status, error) {
	return a.UpgradeWith(ctx, Options{})
}

// Ensure installs an absent app or moves an installed app strictly forward.
func (a App) Ensure(ctx context.Context) (Status, error) {
	return a.EnsureWith(ctx, Options{})
}

// EnsureWith is Ensure with the output and progress hooks of opts.
func (a App) EnsureWith(ctx context.Context, opts Options) (Status, error) {
	if err := a.validate(); err != nil {
		return Status{}, err
	}
	if manager, _ := host.Default().PackageManager(); manager != host.Pacman {
		return Status{}, nil
	}
	return defaultClient(a, opts).Ensure(ctx)
}

// UpgradeWith is Upgrade with the output and progress hooks of opts.
func (a App) UpgradeWith(ctx context.Context, opts Options) (Status, error) {
	if err := a.validate(); err != nil {
		return Status{}, err
	}
	if manager, _ := host.Default().PackageManager(); manager != host.Pacman {
		return Status{}, nil
	}
	return defaultClient(a, opts).Upgrade(ctx)
}

// Latest reports the newest release on the app's line, installed or not,
// through the same one-hour cache Check uses.
func (a App) Latest(ctx context.Context) (string, error) {
	if err := a.validate(); err != nil {
		return "", err
	}
	if manager, _ := host.Default().PackageManager(); manager != host.Pacman {
		return "", nil
	}
	rel, err := defaultClient(a, Options{}).latestRelease(ctx, false)
	if err != nil {
		return "", err
	}
	return rel.Version, nil
}

// Check is the Client-scoped implementation behind App.Check.
func (c *Client) Check(ctx context.Context) (Status, error) {
	installed := c.installedVersion(c.app.Name)
	if installed == "" {
		return Status{}, nil
	}
	rel, err := c.latestRelease(ctx, false)
	if err != nil {
		return Status{Installed: installed}, err
	}
	newer, err := c.isNewer(rel.Version, installed)
	if err != nil {
		return Status{Installed: installed, Latest: rel.Version}, err
	}
	return Status{Installed: installed, Latest: rel.Version, Available: newer}, nil
}

// Upgrade is the Client-scoped implementation behind App.Upgrade.
func (c *Client) Upgrade(ctx context.Context) (Status, error) {
	installed := c.installedVersion(c.app.Name)
	if installed == "" {
		return Status{}, nil
	}
	rel, err := c.latestRelease(ctx, true)
	if err != nil {
		return Status{Installed: installed}, err
	}
	newer, err := c.isNewer(rel.Version, installed)
	if err != nil {
		return Status{Installed: installed, Latest: rel.Version}, err
	}
	if !newer {
		return Status{Installed: installed, Latest: rel.Version}, nil
	}
	if err := c.installRelease(ctx, rel, installed, false); err != nil {
		return Status{Installed: installed, Latest: rel.Version, Available: true}, err
	}
	return Status{Installed: rel.Version, Latest: rel.Version, Updated: true}, nil
}

// Ensure is the Client-scoped implementation behind App.Ensure.
func (c *Client) Ensure(ctx context.Context) (Status, error) {
	installed := c.installedVersion(c.app.Name)
	rel, err := c.latestRelease(ctx, true)
	if err != nil {
		return Status{Installed: installed}, err
	}
	if installed != "" {
		newer, err := c.isNewer(rel.Version, installed)
		if err != nil {
			return Status{Installed: installed, Latest: rel.Version}, err
		}
		if !newer {
			return Status{Installed: installed, Latest: rel.Version}, nil
		}
	}
	if err := c.installRelease(ctx, rel, installed, true); err != nil {
		return Status{Installed: installed, Latest: rel.Version, Available: true}, err
	}
	return Status{Installed: rel.Version, Latest: rel.Version, Updated: true}, nil
}

func (c *Client) isNewer(latest, installed string) (bool, error) {
	cmp, err := c.vercmp(latest, installed)
	if err != nil {
		return false, err
	}
	return cmp > 0, nil
}
