package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/sys"
)

// Version prints the running Ryoku version. Plain form feeds fastfetch's OS
// line ("Ryoku v0.1.0-beta.14"); `--branch` feeds its BRANCH line as
// "<channel> · <sha>" (e.g. "main · dcd7b80"). Deliberately fast: it runs on
// every shell launch, so it never touches the network.
func Version(args []string) error {
	branch, pretty := false, false
	for _, a := range args {
		switch a {
		case "--branch":
			branch = true
		case "--pretty":
			pretty = true
		}
	}
	version, sha := versionParts()
	// --pretty: the line's name in front ("Onogoro v0.56.0-beta.19"); on a
	// terminal the line's art above it. fastfetch and scripts read a pipe, so
	// they get the one line.
	if pretty {
		name := ReleaseName()
		if name != "" {
			if sys.StdoutIsTTY() {
				fmt.Print(sys.Brand(releaseArt(name)))
				fmt.Println()
			}
			fmt.Printf("%s ", name)
		}
	}

	if branch {
		ch := sys.DisplayChannel(ryokuChannel())
		if sha != "" {
			fmt.Printf("%s · %s\n", ch, sha)
		} else {
			fmt.Println(ch)
		}
		return nil
	}

	fmt.Println(version)
	return nil
}

// ReleaseName is the name of the line this box runs: /etc/ryoku-release on a
// packaged box, the checkout's CODENAME on a dev box, "" when neither says.
func ReleaseName() string {
	if sys.ResolveRepo() == "" {
		return sys.ReadRelease().Name
	}
	b, err := os.ReadFile(filepath.Join(sys.ResolveRepo(), "CODENAME"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// versionParts returns the display version and short revision. All packaged
// editions ship the same release marker, including hosts without pacman.
func versionParts() (version, sha string) {
	var base string
	if repo := sys.ResolveRepo(); repo != "" {
		if b, err := os.ReadFile(filepath.Join(repo, "VERSION")); err == nil {
			base = strings.TrimSpace(string(b))
		}
		if out, err := sys.RunOut("git", "-C", repo, "rev-parse", "--short=7", "HEAD"); err == nil {
			sha = strings.TrimSpace(out)
		}
	} else {
		rel := sys.ReadRelease()
		if rel.Release == "" && rel.Version == "" {
			// Older Arch installs predate the release marker.
			rel.Version = sys.InstalledVersion()
		}
		base, sha = packagedVersionParts(rel.Version)
		if sha == "" && len(rel.Commit) >= 7 && isHex(rel.Commit) {
			sha = rel.Commit[:7]
		}
		if rel.Release != "" {
			return rel.Release, sha
		}
	}
	if base == "" {
		return "dev", sha
	}
	return "v" + base, sha
}

// packagedVersionParts splits the pacman version the repo build embeds,
// "[<epoch>:]<core>.r<count>.g<sha>-<rel>", into the core and the sha; the
// epoch, the r<count> token and the pkgrel are dropped.
func packagedVersionParts(installed string) (base, sha string) {
	ver := strings.SplitN(installed, "-", 2)[0]
	if _, rest, ok := strings.Cut(ver, ":"); ok {
		ver = rest
	}
	var core []string
	seen := false
	for _, tok := range strings.Split(ver, ".") {
		switch {
		case len(tok) >= 2 && tok[0] == 'r' && isDigits(tok[1:]):
			seen = true
		case len(tok) >= 8 && tok[0] == 'g' && isHex(tok[1:]):
			sha = tok[1:]
			seen = true
		default:
			if !seen {
				core = append(core, tok)
			}
		}
	}
	return strings.Join(core, "."), sha
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
