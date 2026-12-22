// Package browserext installs and removes Ryoku's browser palette extension and
// its native-messaging host, `ryoku-shell browser-host`.
//
// Two layers, kept apart so each runs with only the rights it needs:
//
//   - the user layer (native-host manifests, the host launcher, Chromium's
//     per-user external-extension file) runs as the person;
//   - the system layer (Firefox-family enterprise policies, Google Chrome's
//     external-extension file) runs as root and records what it added so
//     removal takes back exactly that.
//
// The extension files themselves are the package's, under /usr/share, so a
// same-user process cannot swap what a browser installs.
package browserext

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The native-messaging host name and the extension ids that may reach it.
// The Chromium id is derived from the public key pinned in the manifest's
// "key"; LegacyChromiumID is the id before the signing key was replaced, kept
// in the host's allow-list so a copy loaded unpacked earlier still connects.
const (
	HostName         = "ryoku_theme"
	FirefoxExtID     = "ryoku-theme@ryoku.arch"
	ChromiumID       = "anelliohcjmclnbdmacmnnbjoogpifaa"
	LegacyChromiumID = "mcmfbdeecgccbnlekdmalihgmpbplcij"
)

// Browser is one browser Ryoku knows how to reach.
type Browser struct {
	ID   string
	Name string
	// Gecko is the Firefox family: policy installs, allowed_extensions.
	Gecko bool
	// HomeProfiles and ConfigProfiles are profile roots, relative to HOME and
	// to XDG_CONFIG_HOME; one existing means the person uses this browser.
	HomeProfiles   []string
	ConfigProfiles []string
	// HomeHostDirs and ConfigHostDirs are where its native-host manifests go.
	HomeHostDirs   []string
	ConfigHostDirs []string
	// Bins are executable names whose presence on PATH means it is installed.
	Bins []string
	// InstallRoots are Gecko install directories (holding application.ini);
	// policies go into <root>/distribution/policies.json.
	InstallRoots []string
	// PolicyEtc is the system-wide Gecko policy file.
	PolicyEtc string
	// UserExternal is Chromium's per-user external-extension directory,
	// relative to XDG_CONFIG_HOME (read by Chromium-branded builds only).
	UserExternal string
	// SystemExternal is a system external-extension directory (root).
	SystemExternal string
	// ThemePolicy marks a browser whose policy entry the theme feature keeps
	// (Zen); installation adds it when missing but never removes one it found.
	ThemePolicy bool
}

// Browsers is every browser the extension supports, in display order.
var Browsers = []Browser{
	{
		ID: "firefox", Name: "Firefox", Gecko: true,
		// Firefox 147 and later create new profiles under XDG_CONFIG_HOME,
		// but still read native-host manifests from ~/.mozilla.
		HomeProfiles: []string{".mozilla/firefox"}, ConfigProfiles: []string{"mozilla/firefox"},
		HomeHostDirs: []string{".mozilla/native-messaging-hosts"},
		Bins:         []string{"firefox", "firefox-esr"},
		InstallRoots: []string{"/usr/lib/firefox", "/usr/lib64/firefox", "/usr/lib/firefox-esr", "/opt/firefox"},
		PolicyEtc:    "/etc/firefox/policies/policies.json",
	},
	{
		ID: "librewolf", Name: "LibreWolf", Gecko: true,
		HomeProfiles: []string{".librewolf"}, ConfigProfiles: []string{"librewolf"},
		// Current LibreWolf reads ~/.mozilla; older builds read ~/.librewolf.
		HomeHostDirs: []string{".mozilla/native-messaging-hosts", ".librewolf/native-messaging-hosts"},
		Bins:         []string{"librewolf"},
		InstallRoots: []string{"/usr/lib/librewolf", "/usr/lib64/librewolf", "/opt/librewolf"},
		PolicyEtc:    "/etc/librewolf/policies/policies.json",
	},
	{
		ID: "zen", Name: "Zen", Gecko: true,
		// Zen keeps profiles under XDG but reads manifests from ~/.mozilla only.
		ConfigProfiles: []string{"zen"}, HomeProfiles: []string{".zen"},
		HomeHostDirs: []string{".mozilla/native-messaging-hosts"},
		Bins:         []string{"zen", "zen-browser", "zen-bin"},
		InstallRoots: []string{"/usr/lib/zen-browser", "/usr/lib64/zen-browser", "/opt/zen-browser-bin", "/opt/zen"},
		ThemePolicy:  true,
	},
	{
		ID: "chromium", Name: "Chromium",
		ConfigProfiles: []string{"chromium"}, ConfigHostDirs: []string{"chromium/NativeMessagingHosts"},
		Bins:         []string{"chromium", "chromium-browser"},
		UserExternal: "chromium/External Extensions",
	},
	{
		ID: "google-chrome", Name: "Google Chrome",
		ConfigProfiles: []string{"google-chrome"}, ConfigHostDirs: []string{"google-chrome/NativeMessagingHosts"},
		Bins:           []string{"google-chrome-stable", "google-chrome"},
		SystemExternal: "/usr/share/google-chrome/extensions",
	},
	{
		ID: "brave", Name: "Brave",
		ConfigProfiles: []string{"BraveSoftware/Brave-Browser"}, ConfigHostDirs: []string{"BraveSoftware/Brave-Browser/NativeMessagingHosts"},
		Bins: []string{"brave", "brave-browser"},
	},
	{
		ID: "vivaldi", Name: "Vivaldi",
		ConfigProfiles: []string{"vivaldi"}, ConfigHostDirs: []string{"vivaldi/NativeMessagingHosts"},
		Bins: []string{"vivaldi", "vivaldi-stable"},
	},
	{
		ID: "microsoft-edge", Name: "Microsoft Edge",
		ConfigProfiles: []string{"microsoft-edge"}, ConfigHostDirs: []string{"microsoft-edge/NativeMessagingHosts"},
		Bins: []string{"microsoft-edge-stable", "microsoft-edge"},
	},
}

// ByID returns the browser with that id.
func ByID(id string) (Browser, bool) {
	for _, b := range Browsers {
		if b.ID == id {
			return b, true
		}
	}
	return Browser{}, false
}

// Env is where things live. Root prefixes every system path, so tests run in
// a temporary tree.
type Env struct {
	Home       string
	ConfigHome string
	DataHome   string
	RuntimeDir string
	Root       string
	// Share is the packaged extension directory.
	Share string
	// signedXPI overrides the legacy palette package with the packaged Oni add-on.
	signedXPI string
	// Record is where the system layer notes what it added.
	Record string
	// UnsignedDir is the root-owned directory for the xpi Ryoku packs for a
	// system browser that takes unsigned add-ons.
	UnsignedDir string
	LookPath    func(string) (string, error)
	// RootOwned reports whether a path (or its nearest existing parent)
	// belongs to root, so only the system layer may write it.
	RootOwned func(string) bool
	// Procs lists the person's running browser processes.
	Procs func() []Proc
}

// Proc is one running browser process.
type Proc struct {
	Browser string
	Start   time.Time
}

// DefaultEnv reads the process environment.
func DefaultEnv() Env {
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	e := Env{
		Home:       home,
		ConfigHome: os.Getenv("XDG_CONFIG_HOME"),
		DataHome:   os.Getenv("XDG_DATA_HOME"),
		RuntimeDir: os.Getenv("XDG_RUNTIME_DIR"),
		Share:      packagedShare(),
		Record:     "/var/lib/ryoku/browser.json",
		LookPath:   exec.LookPath,
	}
	return e.Defaults()
}

// packagedShare finds the packaged extension: /usr/share on the package
// editions, an XDG_DATA_DIRS entry (a store path) on NixOS.
func packagedShare() string {
	const usr = "/usr/share/ryoku/browser"
	if exists(usr) {
		return usr
	}
	for _, d := range filepath.SplitList(os.Getenv("XDG_DATA_DIRS")) {
		if d != "" && filepath.IsAbs(d) && exists(filepath.Join(d, "ryoku", "browser", "dist")) {
			return filepath.Join(d, "ryoku", "browser")
		}
	}
	return usr
}

// Defaults fills the XDG fallbacks.
func (e Env) Defaults() Env {
	if e.ConfigHome == "" && e.Home != "" {
		e.ConfigHome = filepath.Join(e.Home, ".config")
	}
	if e.DataHome == "" && e.Home != "" {
		e.DataHome = filepath.Join(e.Home, ".local", "share")
	}
	if e.Share == "" {
		e.Share = "/usr/share/ryoku/browser"
	}
	if e.Record == "" {
		e.Record = "/var/lib/ryoku/browser.json"
	}
	if e.UnsignedDir == "" {
		e.UnsignedDir = "/var/lib/ryoku/browser"
	}
	if e.LookPath == nil {
		e.LookPath = exec.LookPath
	}
	if e.RootOwned == nil {
		e.RootOwned = rootOwned
	}
	if e.Procs == nil {
		e.Procs = runningBrowsers
	}
	return e
}

// Sys maps an absolute system path into the environment's root.
func (e Env) Sys(p string) string {
	if e.Root == "" {
		return p
	}
	return filepath.Join(e.Root, p)
}

func (e Env) CRX() string { return e.Sys(filepath.Join(e.Share, "ryoku-theme.crx")) }
func (e Env) XPI() string { return e.Sys(e.xpiPath()) }

func (e Env) xpiPath() string {
	if e.signedXPI != "" {
		return e.signedXPI
	}
	return filepath.Join(e.Share, "ryoku-theme.xpi")
}

// The package paths as a browser sees them (never under Root).
func (e Env) crxURL() string { return filepath.Join(e.Share, "ryoku-theme.crx") }
func (e Env) xpiURL() string { return "file://" + e.xpiPath() }

// Manual is the path a person gives the browser's developer mode: the
// unpacked directory for Chromium's "Load unpacked", the manifest for
// Firefox's about:debugging "Load Temporary Add-on".
func (e Env) Manual(b Browser) string {
	if b.Gecko {
		return filepath.Join(e.Share, "dist", "firefox", "manifest.json")
	}
	return filepath.Join(e.Share, "dist", "chromium")
}

// Launcher is the host shim browsers start.
func (e Env) Launcher() string {
	return filepath.Join(e.DataHome, "ryoku", "ryoku-browser-host")
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// UsesProfile reports whether the person has a profile for b.
func (e Env) UsesProfile(b Browser) bool {
	for _, p := range b.HomeProfiles {
		if e.Home != "" && exists(filepath.Join(e.Home, p)) {
			return true
		}
	}
	for _, p := range b.ConfigProfiles {
		if e.ConfigHome != "" && exists(filepath.Join(e.ConfigHome, p)) {
			return true
		}
	}
	return false
}

// Present reports whether b is installed or used here.
func (e Env) Present(b Browser) bool {
	if e.UsesProfile(b) || len(e.geckoRoots(b)) > 0 {
		return true
	}
	for _, name := range b.Bins {
		if _, err := e.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

// geckoRoots lists b's install directories that hold application.ini,
// including the one a binary on PATH resolves into.
func (e Env) geckoRoots(b Browser) []string {
	if !b.Gecko {
		return nil
	}
	var cands []string
	for _, r := range b.InstallRoots {
		cands = append(cands, e.Sys(r))
	}
	if b.ID == "zen" && e.Home != "" {
		cands = append(cands, filepath.Join(e.Home, ".local", "opt", "zen"))
	}
	for _, name := range b.Bins {
		if p, err := e.LookPath(name); err == nil {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				cands = append(cands, filepath.Dir(real))
			}
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range cands {
		if seen[p] || !exists(filepath.Join(p, "application.ini")) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// ZenRoots lists the Zen installs; the theme feature writes Zen's policy.
func (e Env) ZenRoots() []string {
	b, _ := ByID("zen")
	return e.geckoRoots(b)
}

// Connected reports whether a host started by b is running now: the host
// leaves a mark named <browser>-<pid> while its extension is connected.
func (e Env) Connected(b Browser) bool {
	if e.RuntimeDir == "" {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(e.RuntimeDir, "ryoku", "browser", "browsers"))
	if err != nil {
		return false
	}
	for _, ent := range entries {
		i := strings.LastIndexByte(ent.Name(), '-')
		if i <= 0 || ent.Name()[:i] != b.ID {
			continue
		}
		if n, err := strconv.Atoi(ent.Name()[i+1:]); err == nil && n > 0 && exists(filepath.Join("/proc", strconv.Itoa(n))) {
			return true
		}
	}
	return false
}

// rootOwned reports whether p, or its nearest existing parent, is root's.
func rootOwned(p string) bool {
	for {
		fi, err := os.Lstat(p)
		if err == nil {
			st, ok := fi.Sys().(*syscall.Stat_t)
			return !ok || st.Uid == 0
		}
		parent := filepath.Dir(p)
		if parent == p {
			return true
		}
		p = parent
	}
}

// personal reports whether the person may write p themselves.
func (e Env) personal(p string) bool { return !e.RootOwned(p) }

// allPersonal reports whether every path is the person's (and there is one).
func (e Env) allPersonal(paths []string) bool {
	for _, p := range paths {
		if !e.personal(p) {
			return false
		}
	}
	return len(paths) > 0
}

// runningBrowsers lists the browser processes this user runs, from /proc.
// A process's start is its /proc entry's time.
func runningBrowsers() []Proc {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []Proc
	for _, ent := range entries {
		if _, err := strconv.Atoi(ent.Name()); err != nil {
			continue
		}
		dir := filepath.Join("/proc", ent.Name())
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil {
			continue
		}
		id := ExeBrowser(exe)
		if id == "" {
			continue
		}
		fi, err := os.Stat(dir)
		if err != nil {
			continue
		}
		out = append(out, Proc{Browser: id, Start: fi.ModTime()})
	}
	return out
}

// ExeBrowser maps a browser executable to its id here ("" for anything
// else). It matches what the host reports, see ryoku/shell/ipc
// browserIDFromExe.
func ExeBrowser(exe string) string {
	exe = strings.TrimSuffix(exe, " (deleted)")
	base := filepath.Base(exe)
	dir := strings.ToLower(filepath.Dir(exe))
	switch {
	case base == "librewolf" || base == "librewolf-bin":
		return "librewolf"
	case base == "zen" || base == "zen-bin" || ((base == "firefox" || base == "firefox-bin") && strings.Contains(dir, "zen")):
		return "zen"
	case base == "firefox" || base == "firefox-bin" || base == "firefox-esr":
		return "firefox"
	case base == "brave" || (base == "chrome" && strings.Contains(dir, "brave")):
		return "brave"
	case strings.HasPrefix(base, "vivaldi"):
		return "vivaldi"
	case base == "msedge":
		return "microsoft-edge"
	case base == "chrome" && strings.Contains(dir, "google"):
		return "google-chrome"
	case base == "chromium" || base == "chromium-browser" || (base == "chrome" && strings.Contains(dir, "chromium")):
		return "chromium"
	}
	return ""
}

// Running reports whether b runs now, and when its oldest process started.
func (e Env) Running(b Browser) (bool, time.Time) {
	var oldest time.Time
	found := false
	for _, p := range e.Procs() {
		if p.Browser != b.ID {
			continue
		}
		if !found || p.Start.Before(oldest) {
			oldest = p.Start
		}
		found = true
	}
	return found, oldest
}
