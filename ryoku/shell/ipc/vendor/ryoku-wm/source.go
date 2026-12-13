package wm

import (
	"os"
	"os/exec"
	"strings"
)

type VariantInstall string

const (
	VariantUnavailable VariantInstall = ""
	VariantLocal       VariantInstall = "install"
	VariantRefresh     VariantInstall = "refresh"
	VariantUpgrade     VariantInstall = "upgrade"
)

// VariantInstallFor is shared by the Hub's preview and the CLI's final
// check. An absent provider binary says nothing about package availability.
// A working deployment never needs a network probe or a system upgrade.
func VariantInstallFor(name string, deployed bool) VariantInstall {
	pkg := VariantPackage(name)
	if pkg == "" {
		return VariantUnavailable
	}
	if deployed {
		if exec.Command("ryoku-host", "pkg", "available", pkg).Run() == nil {
			return VariantLocal
		}
		return VariantUnavailable
	}
	out, err := exec.Command("ryoku-host", "pkg", "install-plan", pkg).Output()
	if err != nil {
		// A checkout may still have an older host helper without install-plan.
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 2 &&
			exec.Command("ryoku-host", "pkg", "available", pkg).Run() == nil {
			return VariantLocal
		}
		return VariantUnavailable
	}
	switch plan := VariantInstall(strings.TrimSpace(string(out))); plan {
	case VariantLocal, VariantRefresh, VariantUpgrade:
		return plan
	}
	return VariantUnavailable
}

// PackageSource describes where a compositor's own packages come from on
// this host. Ryoku ships the provider and desktop around each compositor;
// the compositor itself is packaged by its distribution (or a repo the
// distribution's users already trust), and the switch flows say so instead
// of letting an install read as a Ryoku build.
type PackageSource struct {
	// Description names the source in user copy, completing the sentence
	// "comes from …". Empty when this host has no packaged source to name.
	Description string
	// Repo is the host repository id `ryoku-host repo enable` understands,
	// or empty when the distribution's configured repositories already
	// carry the compositor.
	Repo string
}

// CompositorPackageSource answers PackageSource for a provider on this
// host. The seam owns the table because it is the one place allowed to know
// how each compositor is packaged; callers render the description and
// enable the repo by id, never a compositor name.
func CompositorPackageSource(name string) PackageSource {
	switch name {
	case ProviderUmbriel:
		switch distroID() {
		case "fedora":
			return PackageSource{Description: "Terra's nightly repository", Repo: "terra"}
		case "void":
			return PackageSource{Description: "the UniversalRepository third-party repository", Repo: "universal"}
		case "arch":
			return PackageSource{Description: "the Arch Linux extra repository"}
		}
	case ProviderHyprland:
		switch distroID() {
		case "fedora":
			return PackageSource{Description: "a Fedora COPR maintained by its project"}
		case "arch":
			return PackageSource{Description: "the Arch Linux extra repository"}
		}
	case ProviderNiri:
		switch distroID() {
		case "arch":
			return PackageSource{Description: "the Arch Linux extra repository"}
		case "fedora":
			return PackageSource{Description: "Fedora's repositories"}
		case "void":
			return PackageSource{Description: "Void's repositories"}
		}
	}
	return PackageSource{}
}

// distroID collapses /etc/os-release to the packaging families the source
// table distinguishes. Derivatives follow their parent (CachyOS reads as
// arch through ID_LIKE).
func distroID() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok {
			fields[key] = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	id := fields["ID"]
	like := fields["ID_LIKE"]
	switch {
	case id == "fedora":
		return "fedora"
	case id == "void":
		return "void"
	case id == "arch" || id == "cachyos" || strings.Contains(like, "arch"):
		return "arch"
	}
	return ""
}
