package doctor

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
	"ryoku-cli/internal/sys"
	"ryoku-cli/internal/updater"

	i18n "ryoku-i18n"
)

// ---- reconciler: stale dev/recovery residue ------------------------------------

// reconcileDevResidue clears home-installed Ryoku artifacts off a packaged box.
// deploy.sh (the dev loop, and `ryoku recovery`) installs binaries into
// ~/.local/bin and QML modules into ~/.local/lib/qt6/qml; both outrank the
// packaged copies on PATH and the QML import path, so once the box is back on
// the pacman channel the leftovers pin it to whatever vintage last deployed
// them and every later package update is silently shadowed. a checkout box
// (git channel) IS the dev loop: left alone.
//
// The binaries are only half of it. Every user unit the deploy pointed at
// ~/.local/bin still shadows the packaged service. Clearing the binaries alone
// leaves the shell unit failing at its first ExecStartPre and the desktop comes
// up with no shell after the next login. Retired Rashin 1 and Prowl units are
// removed in the same pass.

var (
	devPackageInstalled = func(name string) bool {
		return host.Default().Package([]string{"installed", name}) == host.ExitOK
	}
	devPackageOwner = func(path string) (string, error) {
		return host.Default().PackageOwner(path)
	}
	devPathExists  = sys.Exists
	devRepo        = sys.ResolveRepo
	devService     = func(args []string) int { return host.Default().Service(args) }
	reloadDevUnits = func(units []string) []string {
		if devService([]string{"--user", "daemon-reload"}) != host.ExitOK {
			return units
		}
		if devService(append([]string{"--user", "reset-failed"}, units...)) != host.ExitOK {
			return units
		}
		var failed []string
		for _, unit := range units {
			switch unit {
			case legacyAppUnit, legacyProwlUnit:
				// A retired unit has no packaged replacement to restart into.
				if devService([]string{"--user", "is-active", unit}) == host.ExitOK &&
					devService([]string{"--user", "stop", unit}) != host.ExitOK {
					failed = append(failed, unit)
				}
			case "ryoku-palette-bridge.service":
				// The bridge is opt-in and has no later doctor check to start it.
				// Resetting a failed unit alone leaves wallpaper clients disconnected.
				if devService([]string{"--user", "is-enabled", unit}) == host.ExitOK ||
					devService([]string{"--user", "is-active", unit}) == host.ExitOK {
					if devService([]string{"--user", "restart", unit}) != host.ExitOK {
						failed = append(failed, unit)
					}
				}
			default:
				// A unit still running the cleared home binary keeps that deleted
				// inode alive until restarted. Refresh the active ones now so the
				// packaged executable takes over without a relogin; inactive ones
				// start from the healed unit next time.
				if devService([]string{"--user", "is-active", unit}) == host.ExitOK {
					if devService([]string{"--user", "restart", unit}) != host.ExitOK {
						failed = append(failed, unit)
					}
				}
			}
		}
		// Keep going after a failure: the drop-ins are already gone, so a unit
		// this pass leaves stale would not be selected for repair again. Report
		// every survivor so the next run or a manual restart can target them.
		return failed
	}
)

func reconcileDevResidue(checkOnly bool) recResult {
	retire := false
	if repo := devRepo(); repo != "" {
		if !packageBaseLaidOverCheckout() {
			return okRes(i18n.T("checkout box; home-deployed artifacts are the live desktop"))
		}
		if ch := sys.TrackedChannel(); ch != "" {
			return warnRes(i18n.T("the packaged base replaced the tracked %s checkout config; the source lane was left alone"), ch).
				withFix(i18n.T("run `ryoku update` to redeploy the checkout, or `ryoku track stable` to move onto packages"))
		}
		retire = true
	}
	if !devPackageInstalled("ryoku-desktop") {
		return okRes(i18n.T("not a packaged install"))
	}
	l := residueLayout{
		localBin:       filepath.Join(sys.Home(), ".local", "bin"),
		configHome:     sys.ConfigHome(),
		editsDir:       sys.UserEditsDir(),
		baseDir:        sys.BaseConfigDir(),
		usrUnits:       "/usr/lib/systemd/user",
		qmlDir:         filepath.Join(sys.Home(), ".local", "lib", "qt6", "qml"),
		dataHome:       sys.Xdg("XDG_DATA_HOME", ".local/share"),
		usrRoot:        "/",
		ryoportRelease: apprelease.CheckoutDir(),
	}
	seen := map[string]bool{}
	twin := func(name string) bool {
		v, ok := seen[name]
		if !ok {
			v = packagedTwin(name)
			seen[name] = v
		}
		return v
	}

	residue := l.planResidue(twin)
	heals := l.planDevUnits(twin)
	if len(residue) == 0 && len(heals) == 0 && !retire {
		return okRes(i18n.T("no home-deployed artifacts shadowing the packages"))
	}
	if checkOnly {
		what := residue
		for _, h := range heals {
			what = append(what, h.path)
		}
		if retire {
			what = append(what, i18n.T("stale checkout pointer"))
		}
		return wouldRes(i18n.T("stale home-deployed artifacts shadow the packaged install: %s"), strings.Join(what, ", ")).
			withFix(i18n.T("ryoku doctor removes them; the packaged copies take over on the next reload"))
	}
	// report what could not be removed: a survivor keeps shadowing the packaged
	// install (Hyprland's autostart relaunches it by PATH at next login), so
	// claiming "removed" while it lives would hide the very drift this heals.
	var kept []string
	for _, p := range residue {
		if err := os.RemoveAll(p); err != nil {
			kept = append(kept, p)
		}
	}
	units, failed := l.applyDevUnits(heals)
	kept = append(kept, failed...)
	restart := units
	if slices.Contains(residue, filepath.Join(l.dataHome, "ryogami", "shell.qml")) && !slices.Contains(restart, ryogamiUserUnit) {
		restart = append(restart, ryogamiUserUnit)
	}
	if len(restart) > 0 {
		kept = append(kept, reloadDevUnits(restart)...)
	}
	var retireErr error
	if retire {
		retireErr = sys.RetireSourceTracking()
	}
	if len(kept) > 0 || retireErr != nil {
		what := strings.Join(kept, ", ")
		if retireErr != nil {
			if what != "" {
				what += ", "
			}
			what += retireErr.Error()
		}
		return failRes(i18n.T("could not remove home-deployed artifact(s), reload repaired user units or retire the checkout: %s"), what).
			withFix(i18n.T("remove them by hand (check ownership/permissions), then `ryoku reload`"))
	}
	if retire {
		return fixedRes(i18n.T("removed %d home-deployed artifact(s) shadowing the packaged install, pointed %d user unit file(s) back at the packaged binaries and retired the stale checkout; `ryoku reload` switches to the packaged shell"), len(residue), len(heals))
	}
	return fixedRes(i18n.T("removed %d home-deployed artifact(s) shadowing the packaged install and pointed %d user unit file(s) back at the packaged binaries; `ryoku reload` switches to the packaged shell"), len(residue), len(heals))
}

// packageBaseLaidOverCheckout reports whether the packaged base was
// materialized after the last dev deploy. The CLI leaves a checkout box alone,
// so a newer manifest only counts when its recorded base is the package base,
// or, for manifests from older CLIs, its hashes match the package base or were
// superseded by a later package update. An explicit RYOKU_CONFIG_BASE
// materialize from a checkout refreshes the manifest without replacing the
// checkout config.
func packageBaseLaidOverCheckout() bool {
	if strings.TrimSpace(os.Getenv("RYOKU_REPO")) != "" {
		return false
	}
	state := sys.StateDir()
	deploy := filepath.Join(state, "deployed")
	if _, err := os.Stat(deploy); err != nil {
		deploy = filepath.Join(state, "repo")
	}
	manifest := filepath.Join(state, "materialized")
	laid, err := os.Stat(manifest)
	if err != nil {
		return false
	}
	deployed, err := os.Stat(deploy)
	if err != nil || !laid.ModTime().After(deployed.ModTime()) {
		return false
	}
	base := sys.BaseConfigDir()
	origin := updater.MaterializeBasePath()
	if oi, err := os.Stat(origin); err == nil && !oi.ModTime().Before(laid.ModTime()) {
		if recorded, err := os.ReadFile(origin); err == nil {
			return sameBasePath(string(recorded), base)
		}
	}
	return manifestLaidFromPackageBase(manifest, base, laid.ModTime())
}

func sameBasePath(recorded, base string) bool {
	recorded = strings.TrimSpace(recorded)
	if recorded == "" {
		return false
	}
	return filepath.Clean(recorded) == filepath.Clean(base)
}

func manifestLaidFromPackageBase(manifestPath, base string, laidAt time.Time) bool {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}
	overlays := map[string]bool{}
	if rels, err := sys.UserEditFiles(); err == nil {
		for _, rel := range rels {
			overlays[rel] = true
		}
	}
	compared := 0
	for _, line := range strings.Split(string(b), "\n") {
		rel, want, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || rel == "" || want == "" || overlays[rel] || iconThemeLaidRels[rel] {
			continue
		}
		shippedPath := filepath.Join(base, filepath.FromSlash(rel))
		shipped, err := os.ReadFile(shippedPath)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(shipped)
		if hex.EncodeToString(sum[:]) != want {
			info, err := os.Stat(shippedPath)
			if err != nil || !fileChangedAfter(info, laidAt) {
				return false
			}
		}
		compared++
	}
	return compared > 0
}

// fileChangedAfter reports whether a package base file was installed or edited
// after laidAt. An upgrade extracts the file again, which bumps its ctime even
// when the archive preserves an older mtime. A mismatch against a base that
// predates the manifest came from another base, such as an explicit checkout
// base, and must not be mistaken for a later package update.
func fileChangedAfter(info os.FileInfo, laidAt time.Time) bool {
	if info.ModTime().After(laidAt) {
		return true
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return time.Unix(st.Ctim.Sec, st.Ctim.Nsec).After(laidAt)
	}
	return false
}

// iconThemeLaidRels carry a projection of the chosen icon theme, so their
// manifest hashes differ from the shipped base even when the package laid them.
var iconThemeLaidRels = map[string]bool{
	"gtk-3.0/settings.ini": true,
	"gtk-4.0/settings.ini": true,
	"qt6ct/qt6ct.conf":     true,
}

// packagedTwin reports whether a ~/.local/bin entry of this name shadows a
// /usr/bin binary a Ryoku package ships. ryogami and ryoport are the packages
// outside the ryoku-* names whose builds a dev box laid in ~/.local/bin (the
// deploy and Ryoport's make install, with its ryovm and ryossh links).
var packagedTwin = func(name string) bool {
	usr := "/usr/bin/" + name
	if !devPathExists(usr) {
		return false
	}
	owner, err := devPackageOwner(usr)
	if err != nil {
		return false
	}
	owner = strings.TrimSpace(owner)
	return strings.HasPrefix(owner, "ryoku") || owner == "ryogami" || owner == "ryoport"
}

// homeRyokuCall matches a shell function that runs the CLI from ~/.local/bin,
// not a ryoku-shell or ryoku-hub path that merely shares the prefix.
var homeRyokuCall = regexp.MustCompile(`\.local/bin/ryoku(\s|$)`)

// homeRyokuWrapper names the fish function the retired dev-switch installed to
// route `ryoku` to the home build. Once that build is cleared it turns every
// `ryoku` command into "Unknown command", update included, so it goes with it.
func homeRyokuWrapper(configHome string) string {
	p := filepath.Join(configHome, "fish", "functions", "ryoku.fish")
	if b, err := os.ReadFile(p); err == nil && homeRyokuCall.Match(b) {
		return p
	}
	return ""
}

// devBinDropIn is the drop-in deploy.sh writes to point a shipped unit's Exec
// lines at ~/.local/bin.
const devBinDropIn = "ryoku-dev-bin.conf"

// Retired service units a dev deploy may have left in the user's systemd
// directory; no package provides a replacement, so the heal removes them
// outright.
const (
	legacyAppUnit   = "ryoku-rashin.service"
	legacyProwlUnit = "ryoku-prowl.service"
)

// residueLayout is where a box keeps what the dev deploy laid, lifted out so
// the unit plan runs against a temp tree.
type residueLayout struct {
	localBin   string // ~/.local/bin
	configHome string // ~/.config
	editsDir   string // ~/.config/ryoku/user_edits
	baseDir    string // the packaged base config materialize lays
	usrUnits   string // /usr/lib/systemd/user
	qmlDir     string // ~/.local/lib/qt6/qml
	dataHome   string // ~/.local/share
	usrRoot    string // / on a box, where the packaged twins live
	// ryoportRelease holds the Ryoport checkout release its ~/.local/bin links
	// name; the Ryoport reconciler retires those links with their launchers.
	ryoportRelease string
}

// planResidue lists what the dev deploy left in the home that a package now
// ships: the home copy outranks the packaged one, so it goes.
func (l residueLayout) planResidue(twin func(string) bool) []string {
	var residue []string
	// The QML modules come first on the session's import path, the catalog
	// first in every surface's i18n lookup, and the dev deploy's picker entry
	// in the data home outranks the packaged /usr/share/ryogami copy. Its app
	// launchers outrank the packaged ones too: a v1 ryostore.desktop still runs
	// the retired `qs -c ryostore`, so the Store never opens from the launcher.
	for _, t := range [][2]string{
		{filepath.Join(l.qmlDir, "Ryoku"), "usr/lib/qt6/qml/Ryoku"},
		{filepath.Join(l.qmlDir, "Lithic"), "usr/lib/qt6/qml/Lithic"},
		{filepath.Join(l.dataHome, "ryoku", "i18n"), "usr/share/ryoku/i18n"},
		{filepath.Join(l.dataHome, "ryogami", "shell.qml"), "usr/share/ryogami/shell.qml"},
		{filepath.Join(l.dataHome, "applications", "ryostore.desktop"), "usr/share/applications/ryostore.desktop"},
		{filepath.Join(l.dataHome, "applications", "ryoku-hub.desktop"), "usr/share/applications/ryoku-hub.desktop"},
		{filepath.Join(l.dataHome, "applications", "ryoku-card-studio.desktop"), "usr/share/applications/ryoku-card-studio.desktop"},
	} {
		if sys.Exists(t[0]) && sys.Exists(filepath.Join(l.usrRoot, t[1])) {
			residue = append(residue, t[0])
		}
	}
	// The dev launcher selects Electron even before the package ships.
	// Only the deploy's link and bundle belong to us.
	studio := filepath.Join(l.localBin, "..", "lib", "ryoku-card-studio")
	launcher := filepath.Join(l.localBin, "ryoku-card-studio")
	if target, err := os.Readlink(launcher); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(l.localBin, target)
		}
		if strings.HasPrefix(filepath.Clean(target), studio+string(filepath.Separator)) {
			residue = append(residue, launcher)
		}
	}
	if info, err := os.Lstat(studio); err == nil && info.IsDir() {
		residue = append(residue, studio)
	}
	// Every ~/.local/bin entry that shadows a Ryoku-packaged /usr/bin binary.
	// deploy.sh installs a wide, release-dependent set, so the package database
	// is the manifest. Anything the packages never shipped is left alone.
	entries, _ := os.ReadDir(l.localBin)
	for _, e := range entries {
		p := filepath.Join(l.localBin, e.Name())
		if p == launcher {
			continue
		}
		if target, err := os.Readlink(p); err == nil && filepath.Dir(target) == l.ryoportRelease {
			continue
		}
		if twin(e.Name()) {
			residue = append(residue, p)
		}
	}
	if w := homeRyokuWrapper(l.configHome); w != "" {
		residue = append(residue, w)
	}
	return residue
}

// unitHeal is one file to put back: relay set lays the packaged base copy over
// path; relay empty removes path. wants set repoints the .wants links that
// named the removed home unit at the packaged one, so the unit stays enabled.
type unitHeal struct {
	path, relay, wants string
}

func (l residueLayout) userUnits() string { return filepath.Join(l.configHome, "systemd", "user") }

// planDevUnits lists every user unit file that still runs a home build of a
// packaged binary: the deploy's drop-ins, user_edits forks of a deploy-rewritten
// unit (an older materialize read the rewrite as a hand edit) with the live
// copy they keep re-laying, and live units the deploy rewrote or wrote whole.
// A live unit with neither a base copy nor a packaged twin is the user's own
// and is left alone.
func (l residueLayout) planDevUnits(twin func(string) bool) []unitHeal {
	var heals []unitHeal
	planned := map[string]bool{}
	add := func(h unitHeal) {
		if !planned[h.path] {
			planned[h.path] = true
			heals = append(heals, h)
		}
	}
	dropIns, _ := filepath.Glob(filepath.Join(l.userUnits(), "*.d", devBinDropIn))
	for _, p := range dropIns {
		add(unitHeal{path: p})
	}
	forkRoot := filepath.Join(l.editsDir, "systemd", "user")
	_ = filepath.WalkDir(forkRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !l.execsDevBin(p, twin) {
			return nil
		}
		rel, _ := filepath.Rel(forkRoot, p)
		add(unitHeal{path: p})
		if base := filepath.Join(l.baseDir, "systemd", "user", rel); sys.Exists(base) {
			add(unitHeal{path: filepath.Join(l.userUnits(), rel), relay: base})
		}
		return nil
	})
	live, _ := os.ReadDir(l.userUnits())
	for _, e := range live {
		p := filepath.Join(l.userUnits(), e.Name())
		legacyUnit := e.Name() == legacyAppUnit || e.Name() == legacyProwlUnit
		if planned[p] || !e.Type().IsRegular() || (!legacyUnit && !l.execsDevBin(p, twin)) {
			continue
		}
		if legacyUnit {
			add(unitHeal{path: p})
		} else if base := filepath.Join(l.baseDir, "systemd", "user", e.Name()); sys.Exists(base) {
			add(unitHeal{path: p, relay: base})
		} else if pkg := filepath.Join(l.usrUnits, e.Name()); sys.Exists(pkg) {
			add(unitHeal{path: p, wants: pkg})
		}
	}
	return heals
}

// execsDevBin reports whether a unit file's Exec lines run a ~/.local/bin build
// of a packaged binary, present or already cleared.
func (l residueLayout) execsDevBin(path string, twin func(string) bool) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || !strings.HasPrefix(key, "Exec") {
			continue
		}
		fields := strings.Fields(strings.TrimLeft(val, "-@:+!"))
		if len(fields) == 0 {
			continue
		}
		bin := fields[0]
		// The standalone palette bridge installer used systemd's home specifier.
		if strings.HasPrefix(bin, "%h/") {
			bin = filepath.Join(filepath.Dir(filepath.Dir(l.localBin)), strings.TrimPrefix(bin, "%h/"))
		}
		if filepath.Dir(bin) == l.localBin && twin(filepath.Base(bin)) {
			return true
		}
	}
	return false
}

// applyDevUnits carries out the plan and returns the live unit names it touched
// (for the reload) and the paths it could not fix.
func (l residueLayout) applyDevUnits(heals []unitHeal) (units, failed []string) {
	seen := map[string]bool{}
	for _, h := range heals {
		var err error
		if h.relay != "" {
			err = sys.CopyFile(h.relay, h.path)
		} else {
			err = os.Remove(h.path)
			if err == nil {
				_ = os.Remove(filepath.Dir(h.path)) // only when that left it empty
			}
		}
		if err == nil && h.wants != "" {
			err = l.repointWants(h.path, h.wants)
		}
		if err != nil {
			failed = append(failed, h.path)
			continue
		}
		rel, rerr := filepath.Rel(l.userUnits(), h.path)
		if rerr != nil || strings.HasPrefix(rel, "..") {
			continue // a user_edits fork, not a live unit
		}
		unit := strings.TrimSuffix(strings.Split(rel, string(filepath.Separator))[0], ".d")
		if !seen[unit] {
			seen[unit] = true
			units = append(units, unit)
		}
	}
	return units, failed
}

// repointWants moves every .wants link that named the removed home unit onto
// the packaged unit, keeping it enabled without asking systemctl to re-enable.
func (l residueLayout) repointWants(removed, pkg string) error {
	links, _ := filepath.Glob(filepath.Join(l.userUnits(), "*.wants", filepath.Base(removed)))
	for _, link := range links {
		if target, err := os.Readlink(link); err != nil || target != removed {
			continue
		}
		if err := os.Remove(link); err != nil {
			return err
		}
		if err := os.Symlink(pkg, link); err != nil {
			return err
		}
	}
	return nil
}
