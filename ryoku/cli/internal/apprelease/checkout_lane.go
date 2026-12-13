package apprelease

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"ryoku-cli/internal/host"
)

// CheckoutRyoport reports the account release only while an older desktop
// package still owns Ryoport's system paths. A standalone package always wins.
func CheckoutRyoport() (version string, eligible bool) {
	if !RyoportCheckout() {
		return "", false
	}
	h := host.Default()
	if manager, err := h.PackageManager(); err != nil || manager != host.Pacman {
		return "", false
	}
	if defaultInstalledVersion(Ryoport.Name) != "" {
		return "", false
	}
	owner, err := h.PackageOwner(Ryoport.Binary)
	if err != nil || owner != Ryoport.LegacyOwner {
		return "", false
	}
	return CheckoutRyoportVersion(), true
}

// CheckoutWith can only install into the calling account. If the package
// owner changes during a download, retry from a refreshed Installed Apps row.
func (a App) CheckoutWith(ctx context.Context, update bool, opts Options) (Status, error) {
	if err := a.validate(); err != nil {
		return Status{}, err
	}
	if _, ok := CheckoutRyoport(); !ok || a.Name != Ryoport.Name || !a.Prerelease() {
		return Status{}, fmt.Errorf("Ryoport is not managed by this checkout")
	}
	c := defaultClient(a, opts)
	c.explicitCheckout = !update
	c.install = func(context.Context, string, []byte) error {
		return fmt.Errorf("Ryoport package ownership changed, refresh Installed Apps")
	}
	if update {
		return c.Upgrade(ctx)
	}
	return c.Ensure(ctx)
}

// pacman -U handles dependencies for a regular install. For the legacy
// checkout path, ask pacman about the verified package before extracting it.
func checkCheckoutDependencies(ctx context.Context, path string) error {
	out, err := exec.CommandContext(ctx, "bsdtar", "-xOf", path, ".PKGINFO").Output()
	if err != nil {
		return fmt.Errorf("read Ryoport dependencies: %w", err)
	}
	var deps []string
	for _, line := range strings.Split(string(out), "\n") {
		if dep, ok := strings.CutPrefix(line, "depend = "); ok && dep != "" {
			deps = append(deps, dep)
		}
	}
	if len(deps) == 0 {
		return nil
	}
	missing, err := exec.CommandContext(ctx, "pacman", append([]string{"-T", "--"}, deps...)...).Output()
	if err != nil {
		if len(missing) > 0 {
			return fmt.Errorf("missing Ryoport dependencies: %s", strings.Join(strings.Fields(string(missing)), ", "))
		}
		return fmt.Errorf("check Ryoport dependencies: %w", err)
	}
	return nil
}
