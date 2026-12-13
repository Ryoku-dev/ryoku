package updater

import (
	"path/filepath"
	"testing"

	"ryoku-cli/internal/sys"
)

func TestVersionReadsDesktopReleaseWithoutPacman(t *testing.T) {
	home := isolateHome(t)
	old := sys.ReleaseFile
	sys.ReleaseFile = filepath.Join(home, "ryoku-release")
	t.Cleanup(func() { sys.ReleaseFile = old })
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct{ manager, tag, revision string }{
		{"xbps", "v2.0.0.dev.311+gc2f0b90", "VERSION=2.0.0.r7334.gc2f0b90"},
		{"dnf", "v2.0.0.dev.285+gc2f0b90", "COMMIT=c2f0b90a2903763c11b392f83821a294b6ee5a06"},
		{"pacman", "v2.0.0", "VERSION=2.0.0.r7334.gc2f0b90"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			t.Setenv("RYOKU_HOST_PKGMGR", tc.manager)
			writeFile(t, sys.ReleaseFile, "NAME=Hyperion\nRELEASE="+tc.tag+"\n"+tc.revision+"\n")
			if tag, sha := versionParts(); tag != tc.tag || sha != "c2f0b90" {
				t.Errorf("versionParts = %q, %q", tag, sha)
			}
			got := captureUpdaterOutput(t, func() {
				if err := Version([]string{"--pretty"}); err != nil {
					t.Fatal(err)
				}
			})
			if want := "Hyperion " + tc.tag + "\n"; got != want {
				t.Errorf("pretty version = %q, want %q", got, want)
			}
		})
	}
}

func TestVersionPrefersCheckoutToDesktopRelease(t *testing.T) {
	home := isolateHome(t)
	old := sys.ReleaseFile
	sys.ReleaseFile = filepath.Join(home, "ryoku-release")
	t.Cleanup(func() { sys.ReleaseFile = old })
	writeFile(t, sys.ReleaseFile, "NAME=Amaterasu\nRELEASE=v1.1.0\n")
	repo := filepath.Join(home, "source")
	mustGit(t, home, "init", repo)
	writeFile(t, filepath.Join(repo, "CODENAME"), "Hyperion\n")
	writeFile(t, filepath.Join(repo, "VERSION"), "2.0.0\n")
	mustGit(t, repo, "add", "VERSION", "CODENAME")
	mustGit(t, repo, "commit", "-m", "version")
	t.Setenv("RYOKU_REPO", repo)
	if tag, sha := versionParts(); tag != "v2.0.0" || sha == "" || ReleaseName() != "Hyperion" {
		t.Fatalf("checkout version = %q, %q, %q", tag, sha, ReleaseName())
	}
}

// `ryoku version` falls back to this core on a box without /etc/ryoku-release;
// the monorepo packages carry epoch 1 from 1.0.9 on, and "v1:1.0.9" is wrong.
func TestPackagedVersionPartsDropsTheEpoch(t *testing.T) {
	cases := []struct{ installed, base, sha string }{
		{"1:1.0.9.r6200.gbbbbbbb-1", "1.0.9", "bbbbbbb"},
		{"1.11.4.r6100.gaaaaaaa-1", "1.11.4", "aaaaaaa"},
		{"1:1.1.0.r6300.gccccccc-5", "1.1.0", "ccccccc"},
	}
	for _, c := range cases {
		base, sha := packagedVersionParts(c.installed)
		if base != c.base || sha != c.sha {
			t.Errorf("packagedVersionParts(%q) = %q, %q; want %q, %q", c.installed, base, sha, c.base, c.sha)
		}
	}
}
