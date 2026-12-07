package shield

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests build profiles over fake homes, and the real account's home is no
// part of them unless a test says so.
func init() { accountHome = func() string { return "" } }

func TestDefaultHideAgainstAFakeHome(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	home := mkdir(t, root, "home")
	for _, dir := range []string{".ssh", ".aws", ".config/rclone", ".config/gh", ".config/Bitwarden", ".mozilla", ".config/Signal", ".local/share/TelegramDesktop", ".config/ryoku/oni", ".local/state/ryoku/oni", ".local/share/ryoku/oni/kura", ".local/share/ryoku/kura", ".codex"} {
		mkdir(t, home, dir)
	}
	for _, file := range []string{".npmrc", ".cargo/credentials.toml", ".vault-token", ".bash_history", ".git-credentials", ".local/share/ryoku/oni/AGENTS.md"} {
		writeFile(t, filepath.Join(home, file), "x")
	}
	xdgConfig := mkdir(t, root, "xdg-config")
	mkdir(t, xdgConfig, "ryoku", "oni")
	t.Setenv("XDG_CONFIG_HOME", xdgConfig)

	got := DefaultHide(home, []string{filepath.Join(home, ".codex"), filepath.Join(home, ".hermes")}, []string{filepath.Join(home, ".ssh"), "relative"})
	j := func(rel string) string { return filepath.Join(home, rel) }
	want := []string{
		j(".ssh"),
		j(".aws"), j(".config/rclone"), j(".vault-token"),
		j(".git-credentials"), j(".npmrc"), j(".cargo/credentials.toml"), j(".config/gh"),
		j(".config/Bitwarden"),
		j(".mozilla"),
		j(".config/Signal"), j(".local/share/TelegramDesktop"),
		j(".bash_history"),
		j(".config/ryoku/oni"), j(".local/state/ryoku/oni"), j(".local/share/ryoku/oni/kura"), j(".local/share/ryoku/kura"),
		filepath.Join(xdgConfig, "ryoku/oni"),
		j(".codex"), "relative",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("hidden\n%q\nwant\n%q", got, want)
	}
	// Oni's knowledge file stays readable; only the Kura store is hidden.
	if slices.Contains(got, j(".local/share/ryoku/oni")) {
		t.Fatal("the whole Oni data directory was hidden, not only Kura")
	}
}

// With $HOME pointed away from the account's own home, the keys in the
// account's home are hidden too.
func TestDefaultHideCoversTheAccountHomeToo(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	home := mkdir(t, root, "session-home")
	mkdir(t, home, ".ssh")
	real := mkdir(t, root, "account-home")
	mkdir(t, real, ".ssh")
	mkdir(t, real, ".aws")
	accountHome = func() string { return real }
	t.Cleanup(func() { accountHome = func() string { return "" } })

	got := DefaultHide(home, nil, nil)
	want := []string{filepath.Join(home, ".ssh"), filepath.Join(real, ".ssh"), filepath.Join(real, ".aws")}
	if !slices.Equal(got, want) {
		t.Fatalf("hidden\n%q\nwant\n%q", got, want)
	}
	accountHome = func() string { return home }
	if got := DefaultHide(home, nil, nil); !slices.Equal(got, want[:1]) {
		t.Fatalf("the same home twice: %q", got)
	}
}

// Groups lists exactly what DefaultHide hides once every path exists, so
// the list the app shows cannot drift from the one the shield applies.
func TestGroupsMatchDefaultHide(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	home := mkdir(t, root, "home")
	xdgState := mkdir(t, root, "state")
	t.Setenv("XDG_STATE_HOME", xdgState)
	sock := filepath.Join(root, "daemon.sock")
	systemSockets = []string{sock}

	groups := Groups(home)
	var listed []string
	for _, g := range groups {
		if g.Why == "" || len(g.Paths) == 0 {
			t.Errorf("group %+v has no reason or no paths", g)
		}
		for _, p := range g.Paths {
			full := p
			if rest, ok := strings.CutPrefix(p, "~/"); ok {
				full = filepath.Join(home, rest)
			} else if !filepath.IsAbs(p) {
				t.Fatalf("path %q is neither under ~ nor absolute", p)
			}
			mkdir(t, full)
			listed = append(listed, full)
		}
	}
	if got := DefaultHide(home, nil, nil); !slices.Equal(got, listed) {
		t.Fatalf("DefaultHide\n%q\nGroups\n%q", got, listed)
	}
	if !slices.Contains(groups[0].Paths, "~/.ssh") || !slices.Contains(groups[len(groups)-1].Paths, sock) {
		t.Fatalf("groups %+v", groups)
	}
	if !slices.ContainsFunc(groups, func(g Group) bool { return slices.Contains(g.Paths, filepath.Join(xdgState, "ryoku/oni")) }) {
		t.Fatal("Oni's folder moved by XDG_STATE_HOME is not listed")
	}
}
