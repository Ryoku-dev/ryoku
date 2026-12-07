package shield

import (
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
)

// homeSecrets are the paths under the home a shielded run never sees, in
// groups, each with why it is there, said to the person who reads it in
// the Oni app. A harness needs none of them to work in its workspace.
var homeSecrets = []struct {
	why   string
	paths []string
}{
	{"Keys that log in to other machines or sign as you.", []string{
		".ssh", ".gnupg", ".pki",
	}},
	{"Cloud and deploy credentials that reach your servers and bills.", []string{
		".aws", ".azure", ".config/gcloud", ".kube", ".docker", ".config/rclone",
		".vault-token", ".terraform.d", ".config/.wrangler", ".config/wrangler",
		".config/doctl", ".config/hcloud",
	}},
	{"Tokens that publish packages or push code as you.", []string{
		".netrc", ".git-credentials", ".npmrc", ".pypirc",
		".cargo/credentials.toml", ".cargo/credentials", ".config/gh",
	}},
	{"Password managers and the login keyring.", []string{
		".config/op", ".password-store", ".local/share/keyrings",
		".config/Bitwarden", ".config/1Password",
	}},
	{"Browser profiles, whose cookies and saved logins open every signed-in site.", []string{
		".mozilla", ".librewolf", ".zen", ".floorp", ".waterfox",
		".config/google-chrome", ".config/google-chrome-beta", ".config/google-chrome-unstable",
		".config/chromium", ".config/BraveSoftware", ".config/vivaldi",
		".config/microsoft-edge", ".config/opera", ".var/app",
	}},
	{"Chat sessions that read your messages and post as you.", []string{
		".config/discord", ".config/vesktop", ".config/Vencord", ".config/Slack",
		".config/Signal", ".config/Element", ".local/share/TelegramDesktop",
	}},
	{"Mail profiles and the account files that hold mail passwords.", []string{
		".thunderbird", ".local/share/evolution", ".config/evolution",
		".local/share/geary", ".config/aerc", ".mbsyncrc", ".msmtprc", ".config/msmtp",
	}},
	{"Shell and tool history, where pasted secrets linger.", []string{
		".bash_history", ".zsh_history", ".zhistory", ".histfile",
		".local/share/fish/fish_history", ".python_history", ".node_repl_history",
		".psql_history", ".mysql_history", ".sqlite_history", ".lesshst",
	}},
}

// oniOwn are Oni's own folders under the home's default layout; oniXDGDirs
// adds them where an XDG variable moves them.
var oniOwn = struct {
	why   string
	paths []string
}{"Oni's own config, state and Kura store, which only Oni itself may read.", []string{
	".config/ryoku/oni", ".local/state/ryoku/oni",
	".local/share/ryoku/oni/kura", ".local/share/ryoku/kura",
}}

// systemSockets are daemon sockets outside /run that hand out root or the
// machine to any connecting user; a read-only bind does not stop connect.
var systemSockets = []string{
	"/nix/var/nix/daemon-socket",
	"/var/lib/incus",
	"/var/lib/lxd/unix.socket",
	"/var/snap/lxd/common/lxd/unix.socket",
}

const systemSocketsWhy = "Daemon sockets that hand root or the whole machine to anyone who connects."

// Group is one kind of path the shield always hides, and why.
type Group struct {
	Why   string
	Paths []string
}

// alwaysHidden is the always-hidden list in its groups, every path whether
// it exists or not: each home path under each of homes, Oni's own folders
// with those an XDG variable moves, then the daemon sockets. DefaultHide
// and Groups are both built from it, so what the app shows is what the
// shield applies.
func alwaysHidden(homes []string) []Group {
	var out []Group
	add := func(why string, rels []string, more ...string) {
		var paths []string
		for _, home := range homes {
			for _, rel := range rels {
				paths = append(paths, filepath.Join(home, rel))
			}
		}
		out = append(out, Group{Why: why, Paths: append(paths, more...)})
	}
	for _, s := range homeSecrets {
		add(s.why, s.paths)
	}
	add(oniOwn.why, oniOwn.paths, oniXDGDirs()...)
	return append(out, Group{Why: systemSocketsWhy, Paths: slices.Clone(systemSockets)})
}

// Groups is the always-hidden list as the shield applies it for home, in
// its groups with the reason for each, paths under home written from it as
// ~/.ssh, every path listed whether or not it exists here.
func Groups(home string) []Group {
	home = filepath.Clean(home)
	groups := alwaysHidden([]string{home})
	for i := range groups {
		for j, path := range groups[i].Paths {
			if inside(path, home) {
				groups[i].Paths[j] = "~" + strings.TrimPrefix(path, home)
			}
		}
	}
	return groups
}

// oniXDGDirs are Oni's own directories where an XDG variable moves them out
// of the default layout homeSecrets already covers.
func oniXDGDirs() []string {
	bases := []struct {
		env  string
		subs []string
	}{
		{"XDG_CONFIG_HOME", []string{"ryoku/oni"}},
		{"XDG_STATE_HOME", []string{"ryoku/oni"}},
		{"XDG_DATA_HOME", []string{"ryoku/oni/kura", "ryoku/kura"}},
	}
	var out []string
	for _, b := range bases {
		dir := os.Getenv(b.env)
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, sub := range b.subs {
			out = append(out, filepath.Join(filepath.Clean(dir), sub))
		}
	}
	return out
}

// accountHome is the home the user database gives this user. Where $HOME
// points somewhere else, that directory still holds the person's keys, and
// a shielded run can read it like any other path, so its secrets are
// hidden as well.
var accountHome = func() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return u.HomeDir
}

// DefaultHide is the list of paths a shielded run never sees, resolved
// against home and against the account's own home where that is another
// directory: the user's secrets, Oni's own config, state and Kura
// directories, the daemon sockets outside /run, the state directories of
// the other registered harnesses, and extra. Only paths that exist are
// listed. An entry of otherHarnessDirs or extra that is not absolute is
// kept as given, so Command refuses it instead of it being dropped
// unnoticed.
func DefaultHide(home string, otherHarnessDirs []string, extra []string) []string {
	var homes []string
	for _, dir := range []string{home, accountHome()} {
		if filepath.IsAbs(dir) && !slices.Contains(homes, filepath.Clean(dir)) {
			homes = append(homes, filepath.Clean(dir))
		}
	}
	var candidates []string
	for _, g := range alwaysHidden(homes) {
		candidates = append(candidates, g.Paths...)
	}
	candidates = append(candidates, otherHarnessDirs...)
	candidates = append(candidates, extra...)

	var out []string
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if filepath.IsAbs(path) {
			if _, err := os.Stat(path); err != nil {
				continue
			}
		}
		if !slices.Contains(out, path) {
			out = append(out, path)
		}
	}
	return out
}
