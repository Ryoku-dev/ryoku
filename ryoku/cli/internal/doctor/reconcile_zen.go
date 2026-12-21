package doctor

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/browserext"
	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// zenPolicies is the base Ryoku Zen policy, embedded in the ryoku binary. It is a
// Firefox enterprise policies.json (Zen is a Firefox fork and honours it on
// Linux): the Wayland / hardware-decode / privacy pref defaults, set as defaults
// the user can still override. Oni sets up the extension separately. The
// policy merges into what Zen already ships, so the packager's keys survive.
//
//go:embed zen_policies.json
var zenPolicies []byte

func zenPolicyBytes(current []byte, oniXPI string) []byte {
	base := bytes.TrimSpace(zenPolicies)
	// Only an exact legacy Ryoku policy migrates. Keep an administrator's
	// policy and leave new Zen installs for the explicit Oni setup path.
	if upgrade := browserext.OniZenPolicyUpgrade(current, oniXPI); upgrade != nil {
		if merged, err := browserext.MergePolicy(base, upgrade); err == nil {
			return merged
		}
	}
	return base
}

// zenInstallRoots lists the Zen installs, each holding application.ini. The
// policy belongs in <root>/distribution/policies.json, where it applies to
// every profile without touching the user's own settings. The browser table
// covers the AUR package (zen-browser-bin), a plain /opt drop, a per-user
// tarball, and whatever dir a zen binary on PATH resolves into.
func zenInstallRoots() []string {
	return doctorBrowserEnv().ZenRoots()
}

// reconcileZen merges the Ryoku Zen policy into every Zen install it finds. It
// is a no-op when Zen is absent, so an update never installs Zen or touches the
// browser for a user who does not have it; Zen ships only on the ISO and the
// install script. When Zen is present the policy converges idempotently. It
// merges its keys onto whatever policies.json already holds rather than
// replacing the file, so the Zen packager's own policies are kept. It never sets
// the default browser and never edits a user profile, so a Zen user's own
// choices stand.
func reconcileZen(checkOnly bool) recResult {
	return reconcileZenInto(zenInstallRoots(), checkOnly, doctorBrowserEnv().OniPackage())
}

// recordOniPolicy notes a migrated entry in the record the root browser verb
// reads, so `ryoku browser remove zen` takes the add-on back with the rest. It is
// a var so the reconciler's test can watch it without writing to /var.
var recordOniPolicy = recordOniRecord

func recordOniRecord(browser, path string) error {
	env := doctorBrowserEnv()
	env.Record = browserext.OniRecord
	file := env.Sys(env.Record)
	body, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next, changed, err := browserext.RecordSystemPolicy(body, browser, path)
	if err != nil || !changed {
		return err
	}
	return sys.WriteRootFile(file, string(next), "0644")
}

// systemInstall reports whether a Zen install sits outside the person's own
// home, which is the case the root verb's record takes back. A Zen unpacked in
// the home belongs to Oni Helper's disconnect, and doctor writes it as the user.
func systemInstall(root string) bool {
	home := homeDir()
	return home == "" || !strings.HasPrefix(filepath.Clean(root)+string(filepath.Separator),
		filepath.Clean(home)+string(filepath.Separator))
}

func reconcileZenInto(roots []string, checkOnly bool, oniXPI string) recResult {
	var present, pending, did []string
	seen := map[string]bool{}
	for _, root := range roots {
		if root == "" || seen[root] || !sys.Exists(filepath.Join(root, "application.ini")) {
			continue
		}
		seen[root] = true
		present = append(present, root)
		dst := filepath.Join(root, "distribution", "policies.json")
		cur, _ := os.ReadFile(dst)
		merged, err := browserext.MergePolicy(cur, zenPolicyBytes(cur, oniXPI))
		if err != nil {
			return failRes(i18n.T("could not merge the Zen policy at %s: %v"), dst, err).
				withFix(i18n.T("ryoku doctor"))
		}
		if bytes.Equal(bytes.TrimSpace(cur), bytes.TrimSpace(merged)) {
			continue
		}
		if checkOnly {
			pending = append(pending, root)
			continue
		}
		// Only a migrated entry is Ryoku's to take back, and it is noted before the
		// policy lands so no removal can miss it.
		if systemInstall(root) && browserext.OniZenPolicyUpgrade(cur, oniXPI) != nil {
			if err := recordOniPolicy("zen", dst); err != nil {
				return failRes(i18n.T("could not record the Zen policy at %s: %v"), dst, err).
					withFix(i18n.T("ryoku doctor"))
			}
		}
		if err := writeZenPolicy(dst, append(merged, '\n')); err != nil {
			return failRes(i18n.T("could not write the Zen policy at %s: %v"), dst, err).
				withFix(i18n.T("ryoku doctor"))
		}
		did = append(did, root)
	}
	switch {
	case len(present) == 0:
		return okRes(i18n.T("Zen not installed"))
	case checkOnly && len(pending) > 0:
		return wouldRes(i18n.T("apply the Ryoku Zen policy in: %s"), strings.Join(pending, ", "))
	case len(did) > 0:
		return fixedRes(i18n.T("applied the Ryoku Zen policy in: %s"), strings.Join(did, ", "))
	default:
		return okRes(i18n.T("Zen policy up to date"))
	}
}

// writeZenPolicy lands the policy as the user when the install dir is theirs
// (a tarball under ~/.local), and through sudo when it is a package's under
// /opt or /usr, which is the common case and used to fail with EACCES.
func writeZenPolicy(dst string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
		if err := os.WriteFile(dst, body, 0o644); err == nil {
			return nil
		} else if !os.IsPermission(err) {
			return err
		}
	} else if !os.IsPermission(err) {
		return err
	}
	if err := sys.Sudo("install", "-d", "-m", "0755", filepath.Dir(dst)); err != nil {
		return err
	}
	return sys.WriteRootFile(dst, string(body), "0644")
}
