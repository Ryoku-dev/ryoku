package main

// engine.go runs the install: ordered steps, each an idempotent shell-out
// sequence streamed line by line to the UI and the log file. The recipe is
// installation/backend/lib/deploy.sh translated from chroot to live system,
// plus the migration work (backup, rival shells, DM/network switch) that an
// existing machine needs and a blank ISO target never did.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ryoku-i18n"
	installerplan "ryoku-installerplan"
	wm "ryoku-wm"
)

// line-anchored so a commented-out "#[ryoku]" stanza does not count.
var ryokuStanzaRe = regexp.MustCompile(`(?m)^\[ryoku\]`)

const repoURL = "https://github.com/ryoku-dev/ryoku.git"

// The Ryoku channels an installer payload ref belongs to. unstable-dev is what
// each testing repository rebuilds on every push; everything else matches the
// stable repository.
const (
	stableServer         = "https://repo.ryoku.dev/stable/$arch"
	testingServer        = "https://repo.ryoku.dev/stable/channels/testing/$arch"
	voidStableRepo       = "https://repo.ryoku.dev/stable/void/x86_64"
	voidTestingRepo      = "https://repo.ryoku.dev/stable/void/channels/testing/x86_64"
	voidRepoConfig       = "/etc/xbps.d/20-ryoku.conf"
	voidSystemRepo       = "/usr/share/xbps.d/20-ryoku.conf"
	voidTrustedKeyDir    = "/var/db/xbps/keys"
	fedoraStableRepo     = "https://repo.ryoku.dev/stable/fedora/$releasever/x86_64"
	fedoraTestingRepo    = "https://repo.ryoku.dev/stable/fedora/$releasever/channels/testing/x86_64"
	fedoraRepoConfig     = "/etc/yum.repos.d/ryoku.repo"
	fedoraRepoDir        = "/etc/yum.repos.d"
	fedoraKeyPath        = "/etc/pki/rpm-gpg/RPM-GPG-KEY-ryoku"
	fedoraKeyURL         = "https://repo.ryoku.dev/stable/ryoku-release-key.pub.asc"
	fedoraKeyFingerprint = "EB6D3C0F55A7B3CABA6B2838847B274F025DD6E3"
	cachyosMirrorDB      = "https://mirror.cachyos.org/repo/x86_64_v3/cachyos-v3/cachyos-v3.db"
)

// channelForRef names the [ryoku] channel a payload ref belongs to (the value
// `ryoku track` records as the channel intent) and its pacman Server.
func channelForRef(ref string) (channel, server string) {
	if ref == "unstable-dev" {
		return "testing", testingServer
	}
	return "stable", stableServer
}

func voidRepository(ref string) (channel, repository string, writeOverride bool) {
	channel = "stable"
	repository = voidStableRepo
	if ref == "unstable-dev" {
		channel = "testing"
		repository = voidTestingRepo
		writeOverride = true
	}
	if override := os.Getenv("RYOKU_XBPS_REPO"); override != "" {
		repository = override
		writeOverride = true
	}
	return
}

var fedoraReleaseTagRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z][0-9A-Za-z.-]*)?$`)

func fedoraRepository(ref string) (channel, repository string) {
	switch {
	case ref == "unstable-dev":
		channel, repository = "testing", fedoraTestingRepo
	case fedoraReleaseTagRe.MatchString(ref):
		channel = ref
		repository = "https://repo.ryoku.dev/stable/fedora/$releasever/releases/" + ref + "/x86_64"
	default:
		channel, repository = "stable", fedoraStableRepo
	}
	if override := os.Getenv("RYOKU_RPM_REPO"); override != "" {
		repository = override
	}
	return
}

func fedoraRepoConfigPath() string {
	if path := os.Getenv("RYOKU_DNF_REPO_CONFIG"); path != "" {
		return path
	}
	return fedoraRepoConfig
}

func fedoraRepoContent(repository string) string {
	return "[ryoku]\n" +
		"name=Ryoku\n" +
		"baseurl=" + repository + "\n" +
		"enabled=1\n" +
		"gpgcheck=1\n" +
		"repo_gpgcheck=1\n" +
		"gpgkey=file://" + fedoraKeyPath + "\n"
}

func pacmanStanza(server string) string {
	return "\n[ryoku]\nSigLevel = Required\nServer = " + server + "\n"
}

// setRyokuServer points the [ryoku] stanza's Server at server and returns the
// rewritten config with the Server it replaced ("" when the stanza has none).
// other sections' Server lines are never touched.
func setRyokuServer(conf, server string) (string, string) {
	lines := strings.Split(conf, "\n")
	inRyoku := false
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "[") {
			inRyoku = t == "[ryoku]"
			continue
		}
		if !inRyoku {
			continue
		}
		k, v, ok := strings.Cut(t, "=")
		if ok && strings.TrimSpace(k) == "Server" {
			lines[i] = "Server = " + server
			return strings.Join(lines, "\n"), strings.TrimSpace(v)
		}
	}
	return conf, ""
}

// ryokuPkgs mirrors the ISO's deploy.sh: the keyring plus the ryoku-desktop
// umbrella. The umbrella version-pins and pulls every monorepo component and
// the desktop's runtime tools (recorder, night light, dictation, OCR/QR, LED,
// external-monitor brightness, ...) as hard depends, so installing just these
// two -- exactly what the ISO installs -- is the single source of truth for the
// Ryoku desktop set. Everything else (session, base OS, fonts) comes from
// base.packages via readBasePackages: the same manifest the ISO pacstraps.
var ryokuPkgs = []string{"ryoku-keyring", "ryoku-desktop"}

var comparePackageVersions = func(available, installed string) (int, error) {
	out, err := exec.Command("vercmp", available, installed).Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func newerRyokuRepoTargets(d *distro, installed, served map[string]string) ([]string, error) {
	if d.id != "arch" {
		return nil, nil
	}
	names := make([]string, 0, len(served))
	for name := range served {
		names = append(names, name)
	}
	sort.Strings(names)

	var targets []string
	for _, name := range names {
		installedVersion, ok := installed[name]
		if !ok {
			continue
		}
		comparison, err := comparePackageVersions(served[name], installedVersion)
		if err != nil {
			return nil, fmt.Errorf("compare package version for %s: %w", name, err)
		}
		if comparison > 0 {
			targets = append(targets, "ryoku/"+name)
		}
	}
	return targets, nil
}

func pacmanVersionMap(args []string, nameField, versionField int) (map[string]string, error) {
	out, err := exec.Command("pacman", args...).Output()
	if err != nil {
		return nil, err
	}
	versions := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) > versionField {
			versions[fields[nameField]] = fields[versionField]
		}
	}
	return versions, scanner.Err()
}

func alignNewerRyokuPackages(e *engine, d *distro) error {
	if d.id != "arch" {
		return nil
	}
	if e.dry {
		e.say(i18n.T("DRYRUN: after installation, align installed packages that [ryoku] serves at a newer version"))
		return nil
	}
	installed, err := pacmanVersionMap([]string{"-Q"}, 0, 1)
	if err != nil {
		return fmt.Errorf("read installed package versions: %w", err)
	}
	served, err := pacmanVersionMap([]string{"-Sl", "ryoku"}, 1, 2)
	if err != nil {
		return fmt.Errorf("read [ryoku] package versions: %w", err)
	}
	targets, err := newerRyokuRepoTargets(d, installed, served)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return nil
	}
	e.say(i18n.Tf("Aligning %d newer package(s) from [ryoku]", len(targets)))
	args := append([]string{"pacman", "-S", "--noconfirm", "--needed"}, targets...)
	return e.sudo(args...)
}

// ryokuOverwriteGlob names the ryoku-desktop-owned paths that a prior partial
// install, a dev deploy, or the ISO installer can leave unowned on disk: the
// privileged helpers, their polkit rules, and the Plymouth splash theme. The
// desktop transaction --overwrites them so a resume or a conversion never aborts
// on "exists in filesystem". Mirrors the ISO installer and `ryoku update`
// (updater.ryokuOverwriteGlob); keep the three in sync.
const ryokuOverwriteGlob = "/usr/bin/ryoku-*," +
	"/usr/share/polkit-1/rules.d/*ryoku*.rules," +
	"/usr/share/plymouth/themes/ryoku/*"

// bootChainSkip: base.packages entries a shell-converted box must NOT get -- it
// already owns its bootloader, initramfs, encryption and snapshot stack, and
// (re)installing these would rewrite its boot. Everything else in base.packages
// installs, so a shell box matches the ISO's set with no second hand-kept list
// to drift out of sync.
var bootChainSkip = map[string]bool{
	"base": true, "base-devel": true, "linux": true, "linux-firmware": true,
	"linux-headers": true, "mkinitcpio": true, "sudo": true, "btrfs-progs": true,
	"dosfstools": true, "efibootmgr": true, "limine": true, "plymouth": true,
	"snapper": true, "snap-pac": true,
	// the limine hook packages pull limine + mkinitcpio back as depends and ship
	// /etc/pacman.d/hooks entries that collide with a host keeping its own boot
	// stack (Garuda's garuda-hooks owns 90-mkinitcpio-install.hook, #58).
	"limine-mkinitcpio-hook": true, "limine-snapper-sync": true,
}

// the standard Ryoku extras, all best-effort here. ryogami (the wallpaper
// daemon, from the [ryoku] repo) and matugen (the palette generator, from the
// official repo) are hard ryoku-desktop depends the packages step already
// pulled; no AUR build is needed.
var aurPkgs = []string{"bibata-cursor-theme-bin", "localsend-bin"}

var browserChoices = installerplan.IDs(installerplan.Browser)
var loginShellChoices = installerplan.IDs(installerplan.LoginShell)
var fileManagerChoices = installerplan.IDs(installerplan.FileManager)

var browserPackage = func() map[string]string {
	packages := make(map[string]string, len(browserChoices))
	for _, choice := range installerplan.Choices(installerplan.Browser) {
		// None installs nothing, so it has no package to name and stays out of
		// the map. Its only reader asks for "zen" by name.
		if len(choice.Packages) == 0 {
			continue
		}
		packages[choice.ID] = choice.Packages[0]
	}
	return packages
}()

var fileManagerDesktop = map[string]string{
	"nautilus": "org.gnome.Nautilus.desktop",
	"dolphin":  "org.kde.dolphin.desktop",
	"thunar":   "thunar.desktop",
}

var loginShellPath = func() map[string]string {
	paths := make(map[string]string, len(loginShellChoices))
	for _, choice := range installerplan.Choices(installerplan.LoginShell) {
		paths[choice.ID] = choice.Executable
	}
	return paths
}()

var shellStackPackages = func() map[string][]string {
	packages := make(map[string][]string, len(loginShellChoices))
	for _, choice := range installerplan.Choices(installerplan.LoginShell) {
		packages[choice.ID] = append([]string(nil), choice.Packages...)
	}
	return packages
}()

// system/packages/dev.packages; ryoku recovery builds from source and needs go.
var devPkgs = []string{"go", "nodejs", "npm", "python", "python-pip", "python-pipx", "mise"}

var sparsePaths = []string{
	"ryoku/lockscreen", "ryoku/assets", "ryoku/apps",
	"system/hardware/drivers", "system/hardware/input",
	"system/packages", "release/packages/ryoku-keyring", "installation/installerplan",
}

type plan struct {
	nvidia      bool   // proprietary NVIDIA driver setup
	switchDM    bool   // disable current DM, enable SDDM
	switchNet   bool   // disable other network stacks, enable NetworkManager
	rivals      bool   // remove rival shell packages
	softOff     bool   // disable conflicting user daemons
	aur         bool   // AUR extras
	devtools    bool   // dev.packages toolchains (go/rust/node/python; recovery needs go)
	omarchy     bool   // retire the [omarchy] repo and mirror pin
	monPins     bool   // pin the salvaged monitor layout in monitors_user.lua
	greeter     bool   // point SDDM at the Ryoku greeter theme
	resume      bool   // skip steps a previous interrupted run already finished
	azertyFR    bool   // force the French AZERTY layout (fr) on desktop, console, greeter
	azertyBE    bool   // force the Belgian AZERTY layout (be) on desktop, console, greeter
	compositor  string // window manager to install (selects ryoku-desktop-<name>)
	browser     string // firefox, chromium, zen or none
	shell       string // fish, zsh or bash
	fileManager string
	edition     installerplan.EditionPlan
	components  map[string]*bool
}

func defaultPlan(f *facts, compositorChoices ...[]string) *plan {
	edition := "Arch"
	if f.distroID != "" {
		edition = f.distroID
	} else if f.distro != nil {
		edition = f.distro.name
	}
	return defaultPlanWithEdition(f, sourceEditionChoices(edition), compositorChoices...)
}

func defaultPlanWithEdition(f *facts, edition editionCompositorPlan, compositorChoices ...[]string) *plan {
	availableShells := edition.choices.AvailableIDs(installerplan.LoginShell)
	shell := installerplan.ExistingLoginShell(f.userShell, availableShells)
	availableFiles := edition.choices.AvailableIDs(installerplan.FileManager)
	fileManager := installerplan.ExistingFileManager(f.fileManager, availableFiles)
	availableCompositors := edition.choices.AvailableIDs(installerplan.Compositor)
	if len(compositorChoices) > 0 && len(compositorChoices[0]) > 0 {
		availableCompositors = compositorChoices[0]
	}
	compositor := installerplan.FreshSelection(installerplan.Compositor, availableCompositors)
	nvidia := f.hasNvidia && !(f.secureBoot && !f.sbctlSigned)
	aur := true
	if f.distro != nil && f.distro.id == "fedora" {
		nvidia = false
		aur = false
	}
	p := &plan{
		nvidia:      nvidia,
		switchDM:    true,
		switchNet:   netSwitchUseful(f),
		rivals:      true,
		softOff:     true,
		aur:         aur,
		omarchy:     f.omarchyRepo || f.omarchyMirror || len(f.omarchyGuards) > 0,
		monPins:     len(f.monOutputs) > 0,
		greeter:     !f.kdeSddmConf,
		resume:      f.prevRun != nil,
		compositor:  compositor,
		browser:     installerplan.FreshDefault(installerplan.Browser),
		shell:       shell,
		fileManager: fileManager,
		edition:     edition.choices,
		components:  map[string]*bool{},
	}
	for id, selected := range edition.choices.DefaultComponents() {
		value := selected
		p.components[id] = &value
	}
	return p
}

func defaultPlanForEdition(f *facts, edition editionCompositorPlan) *plan {
	return defaultPlanWithEdition(f, edition)
}

func validateBrowser(choice string) error {
	if _, ok := installerplan.ChoiceByID(installerplan.Browser, choice); !ok {
		return fmt.Errorf(i18n.T("unknown browser %q; choose one of: %s"), choice, strings.Join(browserChoices, ", "))
	}
	return nil
}

func validateLoginShell(choice string) error {
	if _, ok := installerplan.ChoiceByID(installerplan.LoginShell, choice); !ok {
		return fmt.Errorf(i18n.T("unknown shell %q; choose one of: %s"), choice, strings.Join(loginShellChoices, ", "))
	}
	return nil
}

func validateFileManager(choice string) error {
	if _, ok := installerplan.ChoiceByID(installerplan.FileManager, choice); !ok {
		return fmt.Errorf(i18n.T("unknown file manager %q; choose one of: %s"), choice, strings.Join(fileManagerChoices, ", "))
	}
	return nil
}

func applyPlanChoices(p *plan, browser, shell, fileManager string) {
	if browser != "" {
		p.browser = browser
	}
	if shell != "" {
		p.shell = shell
	}
	if fileManager != "" {
		p.fileManager = fileManager
	}
	if p.browser == "zen" {
		p.aur = true
	}
}

// devToolchainGroup is the catalogue group the Developer toolchain toggle owns:
// on an existing box it stays opt-in, as it was before the shared catalogue.
const devToolchainGroup = "developer"

func (p *plan) componentOn(id string) bool {
	if availability, ok := p.edition.Component(id); ok {
		if availability.Locked {
			return true
		}
		if availability.Component.Group == devToolchainGroup {
			return p.devtools
		}
	}
	if selected := p.components[id]; selected != nil {
		return *selected
	}
	return false
}

func (p *plan) setComponent(id string, selected bool) {
	if p.components == nil {
		p.components = map[string]*bool{}
	}
	if current := p.components[id]; current != nil {
		*current = selected
		return
	}
	value := selected
	p.components[id] = &value
}

func (p *plan) componentSelections() map[string]bool {
	selected := make(map[string]bool, len(p.components))
	for id, value := range p.components {
		selected[id] = value != nil && *value
	}
	// Leaving the toolchain off is not a removal, so it never reaches the ledger.
	for _, availability := range p.edition.Components() {
		if availability.Component.Group == devToolchainGroup {
			selected[availability.Component.ID] = true
		}
	}
	return selected
}

func (p *plan) choiceEdition() installerplan.EditionPlan {
	if p.edition.Edition == "" {
		return installerplan.ResolveSource("Arch")
	}
	return p.edition
}

func choiceDropPackages(p *plan) []string {
	browser, shell, fileManager := p.browser, p.shell, p.fileManager
	if browser == "" {
		browser = installerplan.FreshDefault(installerplan.Browser)
	}
	if shell == "" {
		shell = installerplan.FreshDefault(installerplan.LoginShell)
	}
	if fileManager == "" {
		fileManager = installerplan.FreshDefault(installerplan.FileManager)
	}
	drop := installerplan.DropPackages(browser, shell)
	drop = append(drop, installerplan.DropPackagesFor(installerplan.FileManager, fileManager)...)
	drop = append(drop, p.choiceEdition().DropComponentPackages(p.componentSelections())...)
	return uniquePackages(drop)
}

func filterChoicePackages(pkgs []string, p *plan) []string {
	drop := map[string]bool{}
	for _, pkg := range choiceDropPackages(p) {
		drop[pkg] = true
	}
	out := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		if !drop[pkg] {
			out = append(out, pkg)
		}
	}
	return out
}

// monitorPinFile is the hand-pinned display file for a compositor, relative to
// ~/.config, taken from the seam's own user-owned list so the installer never
// spells a compositor's file name or its config directory.
func monitorPinFile(provider string) string {
	for _, rel := range wm.ConfigUserOwned(provider) {
		if strings.Contains(filepath.Base(rel), "monitors_user") {
			return rel
		}
	}
	return ""
}

// azertyExclusive keeps the two AZERTY toggles mutually exclusive: switching
// one on switches the other off. just is the toggle that was just flipped.
func (p *plan) azertyExclusive(just *bool) {
	if !*just {
		return
	}
	switch just {
	case &p.azertyFR:
		p.azertyBE = false
	case &p.azertyBE:
		p.azertyFR = false
	}
}

type evStep struct {
	idx   int
	title string
}
type evLine struct {
	line string
	// a live progress repaint (\r-terminated): the UI replaces the previous
	// transient line instead of appending, and the log file skips it
	transient bool
}
type evDone struct {
	err error
	idx int
}

type estep struct {
	id    string
	title string
	fn    func(*engine) error
}

type engine struct {
	f   *facts
	p   *plan
	dry bool
	ref string

	events  chan any
	logf    *os.File
	logPath string
	logMu   sync.Mutex

	payloadOverride string
	payload         string
	backupDir       string
	restorePath     string
	prevBackups     int
	pendingRestore  []string // undo lines queued before restore.sh exists
	state           *runState
	freshAccount    bool
	installedPkg    func(string) bool
	availablePkg    func(string) bool
	steps           []estep
}

func newEngine(f *facts, p *plan, dry bool, ref, payloadOverride string) *engine {
	_, shellErr := os.Stat(filepath.Join(f.homeDir, ".config/ryoku/shell.json"))
	e := &engine{
		f: f, p: p, dry: dry, ref: ref, payloadOverride: payloadOverride,
		freshAccount: !f.ryokuOnBox && os.IsNotExist(shellErr),
	}
	e.resolvePayload()
	e.openLog()
	// resuming continues the previous run's backup dir so restore.sh stays
	// one script; declining starts a fresh state (the file is rewritten at
	// the first completed step).
	if p.resume && f.prevRun != nil {
		e.state = f.prevRun
		e.state.adoptRef(ref)
		if e.d().id == "void" {
			e.state.adoptPackagedVoid()
		}
		if f.prevRun.BackupDir != "" {
			if fi, err := os.Stat(f.prevRun.BackupDir); err == nil && fi.IsDir() {
				e.backupDir = f.prevRun.BackupDir
				e.restorePath = filepath.Join(e.backupDir, "restore.sh")
			}
		}
	}
	// repo trust comes before conflict removal on purpose: nothing gets
	// uninstalled until the Ryoku package database has actually been fetched.
	// Legacy sources go first on Arch so its full upgrade uses clean mirrors.
	archOnly := map[string]bool{"legacy": true, "aur": true, "cachyos-layer": true}
	sourceOnly := map[string]bool{"fonts": true, "build": true}
	all := []estep{
		{"legacy", i18n.T("Retiring the previous distro's package sources"), stepLegacy},
		{"sysupgrade", i18n.T("Updating the system"), stepSysupgrade},
		{"tools", i18n.T("Installing installer tools (git, build tools)"), stepTools},
		{"payload", i18n.T("Fetching the Ryoku payload"), stepPayload},
		{"backup", i18n.T("Backing up your configs"), stepBackup},
		{"repo", i18n.T("Trusting the [ryoku] package repository"), stepRepo},
		{"conflicts", i18n.T("Clearing conflicting shells and daemons"), stepConflicts},
		{"packages", i18n.T("Installing the Ryoku desktop"), stepPackages},
		{"cachyos-layer", i18n.T("Gaming with CachyOS (Steam + Proton-CachyOS)"), stepCachyosLayer},
		{"fonts", i18n.T("Installing Ryoku fonts and cursors"), stepFonts},
		{"drivers", i18n.T("Setting up GPU drivers"), stepDrivers},
		{"build", i18n.T("Building the Ryoku desktop from source"), stepBuild},
		{"session", i18n.T("Wiring the login session (SDDM, network)"), stepSession},
		{"configs", i18n.T("Laying down your Ryoku configs"), stepConfigs},
		{"aur", i18n.T("Building the AUR extras"), stepAUR},
		{"shell", i18n.T("Setting your browser and login shell"), stepLoginShell},
		{"doctor", i18n.T("Converging the system (ryoku doctor)"), stepDoctor},
		{"optional-downloads", i18n.T("Installing optional apps"), stepOptionalDownloads},
		{"verify", i18n.T("Verifying the install"), stepVerify},
	}
	src := f.distro != nil && f.distro.fromSource
	arch := f.distro == nil || f.distro.id == "arch"
	for _, s := range all {
		if s.id == "optional-downloads" && len(p.choiceEdition().SelectedDownloads(p.componentSelections())) == 0 {
			continue
		}
		if s.id == "cachyos-layer" && !p.componentOn("cachyos-layer") {
			continue
		}
		if !arch && archOnly[s.id] {
			continue
		}
		if src && (s.id == "repo" || s.id == "drivers") {
			continue
		}
		if sourceOnly[s.id] && !src {
			continue
		}
		e.steps = append(e.steps, s)
	}
	return e
}

func (e *engine) openLog() {
	// dry runs must not touch the filesystem beyond a throwaway log.
	dir := os.TempDir()
	if !e.dry {
		dir = filepath.Join(e.f.homeDir, ".local/state/ryoku")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			dir = os.TempDir()
		}
	}
	e.logPath = filepath.Join(dir, "shell-install.log")
	e.logf, _ = os.OpenFile(e.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	e.log(fmt.Sprintf("---- ryoku-shell-install run %s (dry=%v ref=%s) ----", time.Now().Format(time.RFC3339), e.dry, e.ref))
}

func (e *engine) log(s string) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	if e.logf != nil {
		fmt.Fprintln(e.logf, s)
	}
}

func (e *engine) say(s string) {
	e.log(s)
	if e.events != nil {
		e.events <- evLine{line: s}
	}
}

func (e *engine) sayf(format string, a ...any) { e.say(fmt.Sprintf(format, a...)) }

func (e *engine) sayTransient(s string) {
	if e.events != nil {
		e.events <- evLine{line: s, transient: true}
	}
}

// runFrom executes steps starting at idx (retry re-enters at the failed one).
func (e *engine) runFrom(idx int) chan any {
	e.events = make(chan any, 256)
	go func() {
		for i := idx; i < len(e.steps); i++ {
			s := e.steps[i]
			e.events <- evStep{idx: i, title: s.title}
			e.log("==== step " + s.id + " ====")
			if e.p.resume && e.state != nil && e.state.has(s.id) && s.id != "optional-downloads" {
				e.say(i18n.T("finished in the previous run, resuming past it"))
				continue
			}
			if err := s.fn(e); err != nil {
				e.sayf(i18n.T("step %s failed: %v"), s.id, err)
				e.events <- evDone{err: err, idx: i}
				return
			}
			e.markStepDone(s.id)
		}
		e.clearState()
		e.events <- evDone{idx: len(e.steps)}
	}()
	return e.events
}

// cleanTermLine reduces raw child output to what a terminal would leave
// visible: text after the last \r, tabs spaced, control bytes dropped. A bare
// \r (curl's progress meter) rendered inside the TUI panel jumps the cursor
// to column 0 and tears the frame.
func cleanTermLine(s string) string {
	s = strings.TrimRight(s, "\r\n")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 {
		s = s[i+1:]
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("  ")
		case r < 0x20 || r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func shellJoin(name string, args []string) string {
	parts := []string{name}
	for _, a := range args {
		if strings.ContainsAny(a, " \t\"'$") {
			a = fmt.Sprintf("%q", a)
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// cmd runs a command streaming merged stdout/stderr into the UI and the log.
func (e *engine) cmd(dir string, env []string, name string, args ...string) error {
	line := shellJoin(name, args)
	if e.dry {
		e.say("DRYRUN: " + line)
		return nil
	}
	e.say("$ " + line)
	c := exec.Command(name, args...)
	c.Dir = dir
	if len(env) > 0 {
		c.Env = append(os.Environ(), env...)
	}
	pr, pw := io.Pipe()
	c.Stdout, c.Stderr = pw, pw
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// byte loop, not a Scanner: a Scanner stops at its buffer cap and the
		// write side of the pipe then blocks forever. \r ends a token too, so
		// pacman's download progress surfaces live instead of buffering until
		// each file's final newline; a panel that ticks during long downloads
		// is the difference between "working" and "waiting for my password".
		rd := bufio.NewReader(pr)
		var buf []byte
		var lastProgress time.Time
		for {
			b, err := rd.ReadByte()
			if err != nil {
				if ln := cleanTermLine(string(buf)); ln != "" {
					e.say("  " + ln)
				}
				return
			}
			switch b {
			case '\n':
				if ln := cleanTermLine(string(buf)); ln != "" {
					e.say("  " + ln)
				}
				buf = buf[:0]
			case '\r':
				if nxt, perr := rd.Peek(1); perr == nil && nxt[0] == '\n' {
					continue // \r\n: the \n case finishes the line
				}
				// a progress repaint: replaced in place in the UI, rate-capped,
				// never written to the log file
				if ln := cleanTermLine(string(buf)); ln != "" && time.Since(lastProgress) > 80*time.Millisecond {
					lastProgress = time.Now()
					e.sayTransient("  " + ln)
				}
				buf = buf[:0]
			default:
				buf = append(buf, b)
			}
		}
	}()
	err := c.Run()
	pw.Close()
	wg.Wait()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// sudoArgv: what `sudo -n` gets. Omarchy's guard hook aborts a pacman -Syu it did
// not start, and both updateCmd and installCmd are -Syu, so until stepLegacy
// retires the hook every package step needs the escape the guard documents.
func sudoArgv(args []string, guarded bool) []string {
	if !guarded || len(args) == 0 || args[0] != "pacman" {
		return args
	}
	return append([]string{"env", "OMARCHY_ALLOW_DIRECT_PACMAN=1"}, args...)
}

func (e *engine) sudo(args ...string) error {
	guarded := e.f != nil && len(e.f.omarchyGuards) > 0
	return e.cmd("", nil, "sudo", append([]string{"-n"}, sudoArgv(args, guarded)...)...)
}

// sudoSh runs a fixed shell snippet as root; only static strings go in here.
func (e *engine) sudoSh(script string) error {
	return e.cmd("", nil, "sudo", "-n", "sh", "-c", script)
}

// sudoWrite replaces a root-owned file with the given content via tee.
func (e *engine) sudoWrite(path, content string) error {
	if e.dry {
		e.say(i18n.Tf("DRYRUN: write %s", path))
		return nil
	}
	e.say("$ sudo tee " + path)
	c := exec.Command("sudo", "-n", "tee", path)
	c.Stdin = strings.NewReader(content)
	c.Stdout, c.Stderr = io.Discard, io.Discard
	if err := c.Run(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

const sddmStatePath = "/var/lib/sddm/state.conf"

func compositorWaylandSessionPath(compositor string) string {
	return filepath.Join("/usr/share/wayland-sessions", compositor+".desktop")
}

func updateSDDMLastSession(content, session string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines)+2)
	inLast := false
	foundLast := false
	wroteSession := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if inLast && !wroteSession {
				out = append(out, "Session="+session)
				wroteSession = true
			}
			inLast = strings.EqualFold(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")), "Last")
			foundLast = foundLast || inLast
		}
		if inLast {
			key, _, hasValue := strings.Cut(trimmed, "=")
			if hasValue && strings.EqualFold(strings.TrimSpace(key), "Session") {
				if !wroteSession {
					out = append(out, "Session="+session)
					wroteSession = true
				}
				continue
			}
		}
		out = append(out, line)
	}
	if foundLast {
		if !wroteSession {
			out = append(out, "Session="+session)
		}
	} else {
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, "[Last]", "Session="+session)
	}
	return strings.Join(out, "\n") + "\n"
}

func sudoPathExists(path string) (bool, error) {
	err := exec.Command("sudo", "-n", "sh", "-c", `test -e "$1" || exit 3`, "sh", path).Run()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return false, nil
	}
	return false, err
}

func sudoReadFile(path string) ([]byte, error) {
	return exec.Command("sudo", "-n", "cat", path).Output()
}

func (e *engine) configureSDDMLastSessionAt(statePath, sessionPath string) error {
	if !e.p.switchDM {
		return nil
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: set SDDM's remembered session to %s", sessionPath))
		return nil
	}
	if e.backupDir == "" {
		return errors.New(i18n.T("cannot preserve SDDM state without an install backup directory"))
	}
	backup := filepath.Join(e.backupDir, "sddm-state.conf")
	absent := filepath.Join(e.backupDir, "sddm-state.absent")
	_, backupErr := os.Stat(backup)
	_, absentErr := os.Stat(absent)
	if errors.Is(backupErr, os.ErrNotExist) && errors.Is(absentErr, os.ErrNotExist) {
		exists, err := sudoPathExists(statePath)
		if err != nil {
			return fmt.Errorf(i18n.T("inspect SDDM state: %w"), err)
		}
		if exists {
			if err := e.sudo("cp", "-a", statePath, backup); err != nil {
				return err
			}
		} else if err := os.WriteFile(absent, nil, 0o600); err != nil {
			return err
		}
	} else if backupErr != nil && !errors.Is(backupErr, os.ErrNotExist) {
		return backupErr
	} else if absentErr != nil && !errors.Is(absentErr, os.ErrNotExist) {
		return absentErr
	}

	var current []byte
	exists, err := sudoPathExists(statePath)
	if err != nil {
		return fmt.Errorf(i18n.T("inspect SDDM state: %w"), err)
	}
	if exists {
		current, err = sudoReadFile(statePath)
		if err != nil {
			return fmt.Errorf(i18n.T("read SDDM state: %w"), err)
		}
	}
	tmp, err := os.CreateTemp(e.backupDir, "sddm-state-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(updateSDDMLastSession(string(current), sessionPath)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := e.sudo("install", "-Dm600", "-o", "sddm", "-g", "sddm", tmpPath, statePath); err != nil {
		return err
	}
	if _, err := os.Stat(absent); err == nil {
		e.recordRestore("sudo rm -f " + fmt.Sprintf("%q", statePath))
	} else {
		e.recordRestore(`sudo install -Dm600 -o sddm -g sddm "$DIR/sddm-state.conf" ` + fmt.Sprintf("%q", statePath))
	}
	return nil
}

func (e *engine) configureSDDMLastSession() error {
	return e.configureSDDMLastSessionAt(sddmStatePath, compositorWaylandSessionPath(e.p.compositor))
}

func (e *engine) configureSDDMMainTheme(enabled bool) error {
	const path = "/etc/sddm.conf"
	original, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	next, changed := updateRyokuSDDMMainTheme(string(original), enabled)
	if !changed {
		return nil
	}
	if enabled && !e.dry {
		if e.backupDir == "" {
			return errors.New(i18n.T("cannot preserve /etc/sddm.conf without an install backup directory"))
		}
		backup := filepath.Join(e.backupDir, "sddm.conf")
		if _, statErr := os.Stat(backup); errors.Is(statErr, os.ErrNotExist) {
			if err := os.WriteFile(backup, original, 0o644); err != nil {
				return err
			}
		} else if statErr != nil {
			return statErr
		}
	}
	if err := e.sudoWrite(path, next); err != nil {
		return err
	}
	if enabled {
		e.recordRestore(`sudo cp "$DIR/sddm.conf" /etc/sddm.conf`)
	}
	return nil
}

// stripPacmanSection drops one [section] and its body from pacman.conf text.
func stripPacmanSection(conf, section string) string {
	var out []string
	skip := false
	for _, ln := range strings.Split(conf, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			skip = t == "["+section+"]"
		}
		if !skip {
			out = append(out, ln)
		}
	}
	return strings.Join(out, "\n")
}

// ---- steps ----

// an ex-Omarchy machine still trusts the [omarchy] repo and routes core/extra
// through Omarchy's own mirror; a Ryoku box must depend on neither. originals
// are kept as *.pre-ryoku and the undo lands in restore.sh.
func stepLegacy(e *engine) error {
	if !e.p.omarchy || (!e.f.omarchyRepo && !e.f.omarchyMirror && len(e.f.omarchyGuards) == 0) {
		e.say(i18n.T("no previous distro package sources to retire"))
		return nil
	}
	if e.f.omarchyRepo {
		conf, err := os.ReadFile("/etc/pacman.conf")
		if err != nil {
			return err
		}
		stripped := stripPacmanSection(string(conf), "omarchy")
		if stripped != string(conf) {
			if err := e.sudo("cp", "/etc/pacman.conf", "/etc/pacman.conf.pre-ryoku"); err != nil {
				return err
			}
			if err := e.sudoWrite("/etc/pacman.conf", stripped); err != nil {
				return err
			}
			e.say(i18n.T("dropped the [omarchy] repository (original at /etc/pacman.conf.pre-ryoku)"))
			e.pendingRestore = append(e.pendingRestore,
				"sudo cp /etc/pacman.conf.pre-ryoku /etc/pacman.conf")
		}
	}
	if e.f.omarchyMirror {
		if err := e.sudo("cp", "/etc/pacman.d/mirrorlist", "/etc/pacman.d/mirrorlist.pre-ryoku"); err != nil {
			return err
		}
		ml := "# restored by ryoku-shell-install: the previous Omarchy install pinned its\n" +
			"# own package mirror here. original at mirrorlist.pre-ryoku; rank your own\n" +
			"# mirrors with reflector if you want more than the worldwide CDN.\n" +
			"Server = https://geo.mirror.pkgbuild.com/$repo/os/$arch\n"
		if err := e.sudoWrite("/etc/pacman.d/mirrorlist", ml); err != nil {
			return err
		}
		e.say(i18n.T("restored a standard Arch mirrorlist (original at /etc/pacman.d/mirrorlist.pre-ryoku)"))
		e.pendingRestore = append(e.pendingRestore,
			"sudo cp /etc/pacman.d/mirrorlist.pre-ryoku /etc/pacman.d/mirrorlist")
	}
	for _, hook := range e.f.omarchyGuards {
		aside := hook + ".pre-ryoku"
		if err := e.sudo("mv", hook, aside); err != nil {
			return err
		}
		e.say(i18n.Tf("retired Omarchy's pacman guard hook, which aborts every -Syu (moved to %s)", aside))
		e.pendingRestore = append(e.pendingRestore, "sudo mv "+aside+" "+hook)
	}
	if !e.dry && pacmanHas("omarchy-keyring") {
		if err := e.sudo("pacman", "-R", "--noconfirm", "omarchy-keyring"); err != nil {
			e.say(i18n.T("warning: could not remove omarchy-keyring (continuing)"))
		}
	}
	return nil
}

func stepSysupgrade(e *engine) error {
	d := e.d()
	if d.id != "arch" {
		if err := e.sudo(d.refreshCmd...); err != nil {
			return err
		}
	}
	// Fedora stops at the cache refresh: a full upgrade can replace the kernel
	// and move the default boot entry even when the install later fails. The
	// install guide asks users to upgrade Fedora themselves first.
	if d.id == "fedora" {
		return nil
	}
	if d.id == "void" {
		if err := e.sudo(append(append([]string{}, d.updateCmd...), "xbps")...); err != nil {
			return err
		}
	}
	return e.sudo(d.updateCmd...)
}

func stepTools(e *engine) error {
	d := e.d()
	pkgs := []string{"git"}
	if d.id == "fedora" {
		pkgs = append(pkgs, "gnupg2")
		if filepath.Base(d.installCmd[0]) == "dnf" {
			pkgs = append(pkgs, "dnf-plugins-core")
		}
	} else if d.id != "void" {
		pkgs = append(pkgs, d.local("base-devel"))
	}
	return e.sudo(d.installArgs(pkgs)...)
}

// resolvePayload anchors the payload checkout path. It runs when the engine is
// built, not only when the fetch step runs: a resume skips the completed
// payload step, and every later step joins e.payload to find scripts. Source
// installs use the durable checkout that deploy.sh records for `ryoku update`;
// packaged installs retain a throwaway sparse payload cache.
func (e *engine) resolvePayload() {
	if e.payloadOverride != "" {
		e.payload = e.payloadOverride
		return
	}
	if e.d().fromSource {
		e.payload = filepath.Join(e.f.homeDir, "ryoku-arch")
		return
	}
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		cache = filepath.Join(e.f.homeDir, ".cache")
	}
	e.payload = filepath.Join(cache, "ryoku-shell-install/repo")
}

func (e *engine) payloadSparsePaths() []string {
	switch e.d().id {
	case "void", "fedora":
		return append(append([]string{}, sparsePaths...), "system/packages", e.d().id+"/packages")
	default:
		return sparsePaths
	}
}

func stepPayload(e *engine) error {
	if e.payloadOverride != "" {
		if _, err := os.Stat(filepath.Join(e.payload, "ryoku/lockscreen/install-qylock")); err != nil && !e.dry {
			return errors.New(i18n.Tf("payload override %s does not look like a ryoku-arch checkout", e.payload))
		}
		e.say(i18n.Tf("using payload checkout %s", e.payload))
		return nil
	}

	if e.d().fromSource {
		if _, err := os.Stat(filepath.Join(e.payload, ".git")); err == nil {
			if err := e.cmd(e.payload, nil, "git", "remote", "set-url", "origin", repoURL); err != nil {
				return err
			}
			if err := e.cmd(e.payload, nil, "git", "fetch", "--prune", "origin", e.ref); err != nil {
				return err
			}
			if _, err := os.Stat(filepath.Join(e.payload, ".git", "info", "sparse-checkout")); err == nil {
				if err := e.cmd(e.payload, nil, "git", "sparse-checkout", "disable"); err != nil {
					return err
				}
			}
			return e.cmd(e.payload, nil, "git", "checkout", "-f", "FETCH_HEAD")
		}
		if !e.dry {
			if err := os.MkdirAll(filepath.Dir(e.payload), 0o755); err != nil {
				return err
			}
		}
		return e.cmd("", nil, "git", "clone", "--filter=blob:none", "--branch", e.ref, repoURL, e.payload)
	}

	if _, err := os.Stat(filepath.Join(e.payload, ".git")); err == nil {
		if err := e.cmd(e.payload, nil, "git", "fetch", "--depth=1", "origin", e.ref); err != nil {
			return err
		}
		if err := e.cmd(e.payload, nil, "git", "checkout", "-f", "FETCH_HEAD"); err != nil {
			return err
		}
	} else {
		if !e.dry {
			if err := os.MkdirAll(filepath.Dir(e.payload), 0o755); err != nil {
				return err
			}
		}
		if err := e.cmd("", nil, "git", "clone", "--depth=1", "--filter=blob:none", "--sparse",
			"--branch", e.ref, repoURL, e.payload); err != nil {
			return err
		}
	}
	paths := e.payloadSparsePaths()
	if err := e.cmd(e.payload, nil, "git", append([]string{"sparse-checkout", "set"}, paths...)...); err != nil {
		return err
	}
	// a cache from an older installer can come out of the update missing paths
	// the current engine needs; a broken cache is worth less than a fresh clone.
	required := filepath.Join(e.payload, "system/packages/base.packages")
	if e.d().id == "void" || e.d().id == "fedora" {
		required = filepath.Join(e.payload, "system/packages/resolve")
	}
	if _, err := os.Stat(required); err != nil && !e.dry {
		e.say(i18n.T("payload cache is incomplete; recloning it fresh"))
		if err := os.RemoveAll(e.payload); err != nil {
			return err
		}
		if err := e.cmd("", nil, "git", "clone", "--depth=1", "--filter=blob:none", "--sparse",
			"--branch", e.ref, repoURL, e.payload); err != nil {
			return err
		}
		return e.cmd(e.payload, nil, "git", append([]string{"sparse-checkout", "set"}, paths...)...)
	}
	return nil
}

// paths under $HOME that materialize or the seeds will touch. hypr, quickshell
// and the lockscreen dirs are moved aside wholesale: a stale hyprland.conf or a
// foreign quickshell tree next to the Ryoku one is exactly the breakage a
// migration must avoid. the rest are copied, then clobbered in place.
// xdg-desktop-portal moves aside too: a user-level portals.conf outranks the
// packaged hyprland one and breaks screenshare under the new session.
var backupMove = []string{
	".config/hypr", ".config/quickshell", ".config/xdg-desktop-portal",
	".local/share/quickshell-lockscreen", ".local/share/qylock",
}
var backupCopy = []string{
	".config/niri", ".config/" + wm.ConfigDir(wm.ProviderUmbriel), ".config/sway", ".config/kitty", ".config/fish", ".config/nvim",
	".config/fastfetch", ".config/yazi", ".config/matugen", ".config/qt6ct",
	".config/starship.toml", ".config/mimeapps.list",
	".config/systemd/user", // raw symlink tree, restore.sh puts wants wiring back as-was
	".config/gtk-3.0", ".config/gtk-4.0", ".config/btop", ".config/pip", ".config/ghostty",
	".config/bash", ".config/zsh", ".config/ryoku-terminal", ".config/starship",
	".config/environment.d", ".config/wireplumber", ".config/xkb",
	".config/hyprland-preview-share-picker", ".config/xfce4/helpers.rc",
	".config/chromium-flags.conf", ".config/chrome-flags.conf",
	// single files: a Discord client keeps its whole cache beside them
	".config/vesktop/settings/settings.json", ".config/vesktop/themes/ryoku-discord.theme.css",
	".config/equibop/settings/settings.json", ".config/equibop/themes/ryoku-discord.theme.css",
	".config/ryoku/desktop.json",
	".bashrc", ".bash_profile", ".zshrc",
	".local/share/ryoku/assets/brand", ".local/share/applications/ryoku-nvim.desktop",
}

// restore.sh deletes nothing: what stands in the way may be newer than the
// backup, so it moves aside.
const restoreAside = `OLD="$DIR/replaced-$(date +%Y%m%d-%H%M%S)-$$"
aside() {
  [ -e "$HOME/$1" ] || [ -L "$HOME/$1" ] || return 0
  mkdir -p "$(dirname "$OLD/$1")"
  mv -T "$HOME/$1" "$OLD/$1"
}
trap '[ ! -d "$OLD" ] || echo "what was there before this restore is in $OLD"' EXIT`

func stepBackup(e *engine) error {
	root := filepath.Join(e.f.homeDir, ".local/state/ryoku/shell-install")
	if prev, _ := filepath.Glob(filepath.Join(root, "backup-*")); len(prev) > 0 {
		e.prevBackups = len(prev)
		e.say(i18n.Tf("note: %d earlier backup(s) exist under %s; the oldest holds your pre-Ryoku configs", len(prev), root))
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: back up %s", strings.Join(append(append([]string{}, backupMove...), backupCopy...), ", ")))
		return nil
	}
	// a retry in the same run reuses the dir: items already saved are skipped
	// instead of being re-captured into a second, half-empty backup.
	if e.backupDir == "" {
		e.backupDir = filepath.Join(root, "backup-"+time.Now().Format("20060102-150405"))
	}
	e.restorePath = filepath.Join(e.backupDir, "restore.sh")
	if err := os.MkdirAll(e.backupDir, 0o755); err != nil {
		return err
	}
	// restore.sh exists before the first item moves, and grows a line per
	// saved item, so a kill at any point leaves a script that undoes exactly
	// what happened so far.
	if _, err := os.Stat(e.restorePath); err != nil {
		hdr := "#!/usr/bin/env bash\n" +
			"# restore configs saved by ryoku-shell-install. undo lines are appended as\n" +
			"# the installer changes things; run the whole script to roll back.\n" +
			"set -euo pipefail\nDIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\n"
		if err := os.WriteFile(e.restorePath, []byte(hdr), 0o755); err != nil {
			return err
		}
	}
	// a resumed run may carry a restore.sh from before this helper
	if b, _ := os.ReadFile(e.restorePath); !strings.Contains(string(b), "aside()") {
		e.recordRestore(restoreAside)
	}
	// undo lines queued by steps that ran before this file existed (legacy
	// package-source retirement runs first).
	for _, ln := range e.pendingRestore {
		e.recordRestore(ln)
	}
	e.pendingRestore = nil
	saveOne := func(rel string, move bool) error {
		src := filepath.Join(e.f.homeDir, rel)
		dst := filepath.Join(e.backupDir, rel)
		if _, err := os.Lstat(dst); err == nil {
			return nil // already saved by a previous attempt of this run
		}
		if _, err := os.Lstat(src); err != nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if move {
			if err := os.Rename(src, dst); err != nil {
				// cross-device home layouts (bind mounts, separate subvolume
				// mounts): fall back to copy + delete.
				if err := copyTree(src, dst); err != nil {
					return err
				}
				if err := os.RemoveAll(src); err != nil {
					return err
				}
			}
			e.say(i18n.Tf("moved aside %s", rel))
		} else {
			if err := copyTree(src, dst); err != nil {
				return err
			}
			e.say(i18n.Tf("backed up %s", rel))
		}
		e.recordRestore(fmt.Sprintf("aside %q && mkdir -p %q && cp -a %q %q",
			rel, filepath.Dir("$HOME/"+rel), "$DIR/"+rel, "$HOME/"+rel))
		return nil
	}
	for _, rel := range backupMove {
		if err := saveOne(rel, true); err != nil {
			return err
		}
	}
	// moving the hypr/quickshell trees is what disarms a rice's exec-once
	// autostart chain; name it so the log explains the disappearing bar.
	for _, r := range e.f.riceFound {
		e.say(i18n.Tf("rice %s: its autostart lives in the trees moved above; extra configs (waybar, swaync, ...) stay untouched in place", r))
	}
	for _, rel := range backupCopy {
		if err := saveOne(rel, false); err != nil {
			return err
		}
		// systemd reads the links to its units as links
		if err := unlinkConfig(filepath.Join(e.f.homeDir, rel), rel != ".config/systemd/user", nil); err != nil {
			return err
		}
	}
	e.say(i18n.Tf("backup at %s (restore.sh inside)", e.backupDir))
	return nil
}

// recordRestore appends an undo line to restore.sh.
func (e *engine) recordRestore(line string) {
	if e.dry || e.restorePath == "" {
		return
	}
	fh, err := os.OpenFile(e.restorePath, os.O_APPEND|os.O_WRONLY, 0o755)
	if err != nil {
		return
	}
	defer fh.Close()
	fmt.Fprintln(fh, line)
}

func stepConflicts(e *engine) error {
	// units first, while their unit files still exist. disable only, never
	// stop: running daemons die with the old session.
	if e.p.softOff {
		for _, u := range e.f.softUnits {
			if e.usesRunit() {
				service := filepath.Join(e.f.homeDir, ".config/service", runitServiceName(u))
				if _, err := os.Lstat(service); err != nil {
					continue
				}
				// moved, not removed: a service of one's own exists nowhere else
				kept := filepath.Join(e.backupDir, ".config/service", runitServiceName(u))
				err := e.cmd("", nil, "mkdir", "-p", filepath.Dir(kept))
				if err == nil {
					err = e.cmd("", nil, "mv", "-T", service, kept)
				}
				if err != nil {
					e.say(i18n.Tf("warning: could not disable %s", u))
					continue
				}
				rel := ".config/service/" + runitServiceName(u)
				e.recordRestore(fmt.Sprintf("[ -e %q ] || { mkdir -p %q && cp -a %q %q; }",
					"$HOME/"+rel, "$HOME/.config/service", "$DIR/"+rel, "$HOME/"+rel))
				continue
			}
			if err := e.cmd("", nil, "systemctl", "--user", "disable", u); err != nil {
				e.say(i18n.Tf("warning: could not disable %s", u))
				continue
			}
			// || true: add-wants units have no [Install] and refuse a bare enable
			e.recordRestore("systemctl --user enable " + u + " || true")
		}
	}
	if e.p.rivals && len(e.f.rivalPkgs) > 0 {
		// plain -R, no -ns cascade: -Rns on a meta like cachyos-niri-noctalia
		// would drag niri itself out, and the plan promises niri survives as a
		// fallback session. leftover deps become orphans doctor can report.
		e.say(i18n.Tf("removing rival shell packages: %s", strings.Join(e.f.rivalPkgs, " ")))
		if err := e.sudo(e.d().removeArgs(e.f.rivalPkgs)...); err != nil {
			e.say(i18n.T("bulk removal failed, retrying one by one"))
			for _, p := range e.f.rivalPkgs {
				if err := e.sudo(e.d().removeArgs([]string{p})...); err != nil {
					e.say(i18n.Tf("warning: could not remove %s (continuing)", p))
				}
			}
		}
	}
	if e.d().id == "arch" && e.p.shell == "zsh" && len(e.f.zshFrameworkPkgs) > 0 {
		// ryoku-oh-my-zsh provides and replaces both upstream frameworks, but a
		// plain -R under --noconfirm refuses while an installed plugin package
		// depends on oh-my-zsh-git, and the dependency conflict then aborts the
		// whole desktop transaction. -Rdd drops the framework alone; its plugins
		// re-resolve against ryoku-oh-my-zsh's provides in the install step.
		e.say(i18n.Tf("replacing %s with the Ryoku zsh framework", strings.Join(e.f.zshFrameworkPkgs, " ")))
		if err := e.sudo(append([]string{"pacman", "-Rdd", "--noconfirm"}, e.f.zshFrameworkPkgs...)...); err != nil {
			e.say(i18n.Tf("warning: could not remove %s; the package step may abort on a dependency conflict", strings.Join(e.f.zshFrameworkPkgs, " ")))
		} else {
			for _, p := range e.f.zshFrameworkPkgs {
				e.recordRestore("sudo pacman -S --asdeps " + p)
			}
		}
	}
	if len(e.f.blockerPkgs) > 0 {
		// pacman --noconfirm answers conflict prompts with No and aborts, so
		// packages that conflict with the desktop set (pulseaudio vs
		// pipewire-pulse, quickshell-git vs quickshell) must go first.
		e.say(i18n.Tf("removing packages that block the desktop install: %s", strings.Join(e.f.blockerPkgs, " ")))
		if err := e.sudo(e.d().removeArgs(e.f.blockerPkgs)...); err != nil {
			for _, p := range e.f.blockerPkgs {
				if err := e.sudo(e.d().removeArgs([]string{p})...); err != nil {
					e.say(i18n.Tf("warning: could not remove %s; the package step may abort on a conflict", p))
				}
			}
		}
	}
	return nil
}

func voidKeyringSource(e *engine) string {
	if dir := os.Getenv("RYOKU_XBPS_KEYRING_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(e.payload, "void/packages/srcpkgs/ryoku-keyring/files")
}

func voidKeyPlists(e *engine) ([]string, error) {
	dir := voidKeyringSource(e)
	plists, err := filepath.Glob(filepath.Join(dir, "*.plist"))
	if err != nil {
		return nil, fmt.Errorf("read XBPS keyring %s: %w", dir, err)
	}
	if len(plists) == 0 && !e.dry {
		return nil, fmt.Errorf("XBPS keyring %s contains no .plist keys", dir)
	}
	return plists, nil
}

func stepVoidRepo(e *engine) error {
	plists, err := voidKeyPlists(e)
	if err != nil {
		return err
	}
	if len(plists) == 0 {
		e.say(i18n.Tf("DRYRUN: seed XBPS key plists from %s into %s", voidKeyringSource(e), voidTrustedKeyDir))
	}
	for _, plist := range plists {
		dst := filepath.Join(voidTrustedKeyDir, filepath.Base(plist))
		if err := e.sudo("install", "-Dm644", plist, dst); err != nil {
			return err
		}
	}

	channel, repository, writeOverride := voidRepository(e.ref)
	if strings.ContainsAny(repository, "\r\n") ||
		!filepath.IsAbs(repository) && !strings.Contains(repository, "://") {
		return fmt.Errorf("invalid RYOKU_XBPS_REPO %q: expected a URL or absolute path", repository)
	}
	if writeOverride {
		if err := e.sudo("mkdir", "-p", filepath.Dir(voidRepoConfig)); err != nil {
			return err
		}
		if err := e.sudoWrite(voidRepoConfig, "repository="+repository+"\n"); err != nil {
			return err
		}
		if err := e.sudo("chmod", "644", voidRepoConfig); err != nil {
			return err
		}
		e.say(i18n.Tf("configured the Ryoku XBPS repository (%s channel) in %s", channel, voidRepoConfig))
	} else {
		if err := e.sudo("rm", "-f", voidRepoConfig); err != nil {
			return err
		}
		e.say(i18n.T("using the stable Ryoku XBPS repository; ryoku-keyring will install its system default"))
	}

	if err := e.sudoSh(`umask 022 && mkdir -p /var/lib/ryoku && ` +
		`printf '%s\n' '` + channel + `' > /var/lib/ryoku/channel-intent.new && ` +
		`mv -f /var/lib/ryoku/channel-intent.new /var/lib/ryoku/channel-intent`); err != nil {
		return err
	}
	// Sync without automatic key acceptance before installing the signed host.
	sync := []string{"xbps-install"}
	if !writeOverride {
		sync = append(sync, "--repository", repository)
	}
	if err := e.sudo(append(sync, "-S")...); err != nil {
		return err
	}
	if e.p == nil || e.p.compositor != wm.ProviderUmbriel {
		return nil
	}
	// The host owns the key check and the late XBPS include used by the ISO
	// and Hub. It must be present before resolving this optional provider.
	if err := e.sudo("xbps-install", "--repository", repository, "-y", "ryoku"); err != nil {
		return err
	}
	return e.sudo("/usr/bin/ryoku-host", "repo", "enable", "universal")
}

type fedoraCopr struct {
	project     string
	includepkgs string
}

func rpmPrimaryFingerprint(colons, wantFingerprint string) (string, error) {
	var fingerprints []string
	primaryCount := 0
	wantFingerprintNext := false
	for _, line := range strings.Split(colons, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 10 {
			continue
		}
		switch fields[0] {
		case "pub":
			primaryCount++
			wantFingerprintNext = true
		case "fpr":
			if wantFingerprintNext {
				fingerprints = append(fingerprints, strings.ToUpper(fields[9]))
				wantFingerprintNext = false
			}
		case "sub":
			wantFingerprintNext = false
		}
	}
	if primaryCount != 1 || len(fingerprints) != 1 {
		return "", fmt.Errorf(i18n.T("release key contains %d primary keys; expected exactly one"), primaryCount)
	}
	if fingerprints[0] != wantFingerprint {
		return "", fmt.Errorf(i18n.T("release key fingerprint is %s; expected %s"), fingerprints[0], wantFingerprint)
	}
	return fingerprints[0], nil
}

func verifyRPMKey(keyPath, home, exportPath, wantFingerprint string) error {
	importCmd := exec.Command("gpg", "--batch", "--homedir", home, "--import-options", "import-minimal", "--import", keyPath)
	if out, err := importCmd.CombinedOutput(); err != nil {
		return fmt.Errorf(i18n.T("import release key: %w: %s"), err, strings.TrimSpace(string(out)))
	}
	listCmd := exec.Command("gpg", "--batch", "--homedir", home, "--with-colons", "--fingerprint", "--list-keys")
	out, err := listCmd.Output()
	if err != nil {
		return fmt.Errorf(i18n.T("inspect release key: %w"), err)
	}
	fingerprint, err := rpmPrimaryFingerprint(string(out), wantFingerprint)
	if err != nil {
		return err
	}
	exportCmd := exec.Command("gpg", "--batch", "--homedir", home, "--armor", "--export", fingerprint)
	cert, err := exportCmd.Output()
	if err != nil {
		return fmt.Errorf(i18n.T("export release key: %w"), err)
	}
	if len(cert) == 0 {
		return errors.New(i18n.T("exported release key is empty"))
	}
	return os.WriteFile(exportPath, cert, 0o644)
}

func readFedoraCoprs(path string) ([]fedoraCopr, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	validPart := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	validPkg := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+_.-]*$`)
	var rows []fedoraCopr
	header := false
	seen := map[string]bool{}
	for lineNo, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !header {
			header = true
			if line != "copr\tincludepkgs\twhy" {
				return nil, fmt.Errorf(i18n.T("%s:%d: expected copr, includepkgs, why header"), path, lineNo+1)
			}
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf(i18n.T("%s:%d: expected three tab-separated columns"), path, lineNo+1)
		}
		parts := strings.Split(fields[0], "/")
		if len(parts) != 2 || !validPart.MatchString(parts[0]) || !validPart.MatchString(parts[1]) {
			return nil, fmt.Errorf(i18n.T("%s:%d: invalid COPR project %q"), path, lineNo+1, fields[0])
		}
		if seen[fields[0]] {
			return nil, fmt.Errorf(i18n.T("%s:%d: duplicate COPR project %q"), path, lineNo+1, fields[0])
		}
		seen[fields[0]] = true
		if fields[1] == "" || fields[2] == "" {
			return nil, fmt.Errorf(i18n.T("%s:%d: includepkgs and why are required"), path, lineNo+1)
		}
		for _, pkg := range strings.Fields(fields[1]) {
			if !validPkg.MatchString(pkg) {
				return nil, fmt.Errorf(i18n.T("%s:%d: invalid package name %q"), path, lineNo+1, pkg)
			}
		}
		rows = append(rows, fedoraCopr{project: fields[0], includepkgs: fields[1]})
	}
	if !header {
		return nil, fmt.Errorf(i18n.T("%s: missing header"), path)
	}
	return rows, nil
}

func fedoraCoprSlug(project string) string {
	return strings.ReplaceAll(project, "/", "-")
}

func fedoraCoprContent(row fedoraCopr) string {
	slug := fedoraCoprSlug(row.project)
	base := "https://download.copr.fedorainfracloud.org/results/" + row.project
	return "[ryoku-copr-" + slug + "]\n" +
		"name=Ryoku dependency: " + row.project + "\n" +
		"baseurl=" + base + "/fedora-$releasever-$basearch/\n" +
		"enabled=1\n" +
		"gpgcheck=1\n" +
		"repo_gpgcheck=0\n" +
		"gpgkey=" + base + "/pubkey.gpg\n" +
		"includepkgs=" + row.includepkgs + "\n" +
		"skip_if_unavailable=1\n"
}

func verifyFedoraRepoReadable(e *engine) error {
	dnf := e.d().installCmd[0]
	query := []string{dnf, "repoquery", "--repo=ryoku", "-q", "ryoku"}
	if e.dry {
		return e.sudo(query...)
	}
	sudoArgs := append([]string{"-n"}, sudoArgv(query, false)...)
	e.say("$ " + shellJoin("sudo", sudoArgs))
	cmd := exec.Command("sudo", sudoArgs...)
	out, err := cmd.CombinedOutput()
	found := false
	for _, raw := range strings.Split(string(out), "\n") {
		line := cleanTermLine(raw)
		if line == "" {
			continue
		}
		e.say("  " + line)
		fields := strings.Fields(line)
		if len(fields) > 0 && (fields[0] == "ryoku" ||
			strings.HasPrefix(fields[0], "ryoku-") ||
			strings.HasPrefix(fields[0], "ryoku.")) {
			found = true
		}
	}
	if err != nil {
		return fmt.Errorf(i18n.T("Ryoku RPM repository query failed: %w"), err)
	}
	if !found {
		return errors.New(i18n.T("Ryoku RPM repository is not trusted or does not publish the ryoku package"))
	}
	return nil
}

func stepFedoraRepo(e *engine) error {
	channel, repository := fedoraRepository(e.ref)
	if strings.ContainsAny(repository, "\r\n") ||
		!filepath.IsAbs(repository) && !strings.Contains(repository, "://") {
		return fmt.Errorf(i18n.T("invalid RYOKU_RPM_REPO %q: expected a URL or absolute path"), repository)
	}
	keyURL := envOr("RYOKU_RPM_KEY_URL", fedoraKeyURL)
	if !strings.HasPrefix(keyURL, "https://") || strings.ContainsAny(keyURL, " \t\r\n") {
		return fmt.Errorf(i18n.T("invalid RYOKU_RPM_KEY_URL %q: expected an HTTPS URL"), keyURL)
	}

	work := filepath.Join(os.TempDir(), "ryoku-rpm-key")
	if !e.dry {
		var err error
		work, err = os.MkdirTemp("", "ryoku-rpm-key-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
		if err := os.Chmod(work, 0o700); err != nil {
			return err
		}
	}
	download := filepath.Join(work, "release-key.asc")
	verified := filepath.Join(work, "RPM-GPG-KEY-ryoku")
	if err := e.cmd("", nil, "curl", "--fail", "--location", "--retry", "3",
		"--proto", "=https", "--proto-redir", "=https", "--output", download, keyURL); err != nil {
		return err
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: verify the release key has exactly fingerprint %s", fedoraKeyFingerprint))
	} else {
		gnupg := filepath.Join(work, "gnupg")
		if err := os.Mkdir(gnupg, 0o700); err != nil {
			return err
		}
		if err := verifyRPMKey(download, gnupg, verified, fedoraKeyFingerprint); err != nil {
			return err
		}
	}
	if err := e.sudo("install", "-Dm644", verified, fedoraKeyPath); err != nil {
		return err
	}
	if err := e.sudo("rpm", "--import", fedoraKeyPath); err != nil {
		return err
	}

	repoPath := fedoraRepoConfigPath()
	if err := e.sudo("mkdir", "-p", filepath.Dir(repoPath), fedoraRepoDir); err != nil {
		return err
	}
	if err := e.sudoWrite(repoPath, fedoraRepoContent(repository)); err != nil {
		return err
	}
	if err := e.sudo("chmod", "644", repoPath); err != nil {
		return err
	}

	coprTable := filepath.Join(e.payload, "fedora/packages/coprs.tsv")
	rows, err := readFedoraCoprs(coprTable)
	if err != nil {
		if !e.dry {
			return fmt.Errorf(i18n.T("read Fedora COPR table: %w"), err)
		}
		e.say(i18n.T("DRYRUN: payload not cloned; would write the restricted Fedora COPR repositories"))
		rows = nil
	}
	wanted := map[string]bool{}
	for _, row := range rows {
		path := filepath.Join(fedoraRepoDir, "ryoku-copr-"+fedoraCoprSlug(row.project)+".repo")
		wanted[path] = true
		if err := e.sudoWrite(path, fedoraCoprContent(row)); err != nil {
			return err
		}
		if err := e.sudo("chmod", "644", path); err != nil {
			return err
		}
	}
	if old, _ := filepath.Glob(filepath.Join(fedoraRepoDir, "ryoku-copr-*.repo")); len(old) > 0 {
		for _, path := range old {
			if !wanted[path] {
				if err := e.sudo("rm", "-f", path); err != nil {
					return err
				}
			}
		}
	}
	// Umbriel's compositor and portal come from the Terra repository,
	// which Ryoku does not maintain; its release package owns the repo file
	// and signing key.
	if e.p != nil && e.p.compositor == wm.ProviderUmbriel {
		if e.dry {
			e.say(i18n.T("DRYRUN: would enable the Terra repository for Umbriel"))
		} else if err := e.enableTerraRepo(); err != nil {
			return err
		}
	}
	if err := e.sudoSh(`umask 022 && mkdir -p /var/lib/ryoku && ` +
		`printf '%s\n' '` + channel + `' > /var/lib/ryoku/channel-intent.new && ` +
		`mv -f /var/lib/ryoku/channel-intent.new /var/lib/ryoku/channel-intent`); err != nil {
		return err
	}
	e.say(i18n.Tf("configured the signed Ryoku RPM repository (%s channel) in %s", channel, repoPath))
	if err := e.sudo(e.d().refreshCmd...); err != nil {
		return err
	}
	return verifyFedoraRepoReadable(e)
}

var terraKeyFingerprints = map[string]string{
	"41": "13C97683122B3B4C28E5D4133B922F8474A2DEA2",
	"42": "63FBD5230A95AACC5F9D2A19CD9A823AD6A7A542",
	"43": "47F7A5060E38FC07F674D11BE43DBFE05C4F92A3",
	"44": "AE09157A4DE88B497EA1D5D300CDAB43DE226D6F",
	"45": "C2AC02124AF114F086592E3C8DDE7D14C1C23D8C",
}

// enableTerraRepo installs terra-release when absent, or turns the
// repository back on when the package is present but disabled, mirroring
// `ryoku-host repo enable terra` so a resumed install converges the same
// way a compositor switch does.
func (e *engine) enableTerraRepo() error {
	dnf := e.d().installCmd[0]
	if e.sudo("rpm", "-q", "terra-release") == nil {
		if terraRepoEnabled(e, dnf) {
			return nil
		}
		if err := e.sudo(dnf, "config-manager", "setopt", "terra.enabled=1"); err == nil {
			return nil
		}
		if err := e.sudo(dnf, "config-manager", "--setopt=terra.enabled=1"); err != nil {
			return fmt.Errorf(i18n.T("enable Terra repository: %w"), err)
		}
		return nil
	}
	release, err := fedoraReleaseVersion("/etc/os-release")
	if err != nil {
		return err
	}
	wantFingerprint, pinned := terraKeyFingerprints[release]
	if !pinned {
		return fmt.Errorf(i18n.T("no pinned Terra signing key fingerprint is configured for Fedora %s; refusing to install terra-release without signature verification"), release)
	}
	work, err := os.MkdirTemp("", "ryoku-terra-key-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.Chmod(work, 0o700); err != nil {
		return err
	}
	keyURL := "https://repos.fyralabs.com/terra" + release + "/key.asc"
	download := filepath.Join(work, "terra-key.asc")
	if err := e.cmd("", nil, "curl", "--fail", "--location", "--retry", "3",
		"--proto", "=https", "--proto-redir", "=https", "--output", download, keyURL); err != nil {
		return err
	}
	gnupg := filepath.Join(work, "gnupg")
	if err := os.Mkdir(gnupg, 0o700); err != nil {
		return err
	}
	verified := filepath.Join(work, "RPM-GPG-KEY-terra"+release)
	if err := verifyRPMKey(download, gnupg, verified, wantFingerprint); err != nil {
		return err
	}
	if err := e.sudo("rpm", "--import", verified); err != nil {
		return err
	}
	if err := e.sudo(dnf, "install", "-y",
		"--repofrompath", "terra,https://repos.fyralabs.com/terra"+release,
		"--setopt=terra.gpgcheck=1",
		"--setopt=terra.gpgkey=file://"+verified,
		"terra-release"); err != nil {
		return fmt.Errorf(i18n.T("enable Terra repository: %w"), err)
	}
	return nil
}

func terraRepoEnabled(e *engine, dnf string) bool {
	sudoArgs := append([]string{"-n"}, sudoArgv([]string{dnf, "repolist", "enabled", "-q"}, false)...)
	e.say("$ " + shellJoin("sudo", sudoArgs))
	out, err := exec.Command("sudo", sudoArgs...).CombinedOutput()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == "terra" {
			return true
		}
	}
	return false
}

func stepRepo(e *engine) error {
	if e.d().id == "void" {
		return stepVoidRepo(e)
	}
	if e.d().id == "fedora" {
		return stepFedoraRepo(e)
	}
	// on a box that already has ryoku-keyring, the keyring files under
	// /usr/share/pacman/keyrings are package-owned: seeding and deleting them
	// again would strip files out of the installed package. the trustdb is
	// already populated, so the whole dance is unnecessary.
	if !e.dry && pacmanHas("ryoku-keyring") {
		e.say(i18n.T("ryoku-keyring already installed, key trust in place"))
	} else {
		kdir := filepath.Join(e.payload, "release/packages/ryoku-keyring")
		kd := "/usr/share/pacman/keyrings"
		for _, f := range []string{"ryoku.gpg", "ryoku-trusted", "ryoku-revoked"} {
			if err := e.sudo("install", "-Dm644", filepath.Join(kdir, f), filepath.Join(kd, f)); err != nil {
				return err
			}
		}
		if err := e.sudo("pacman-key", "--populate", "ryoku"); err != nil {
			return err
		}
		// drop the seeds so the ryoku-keyring package installs without a file
		// conflict; the trustdb keeps the key (same dance as deploy.sh).
		if err := e.sudo("rm", "-f", kd+"/ryoku.gpg", kd+"/ryoku-trusted", kd+"/ryoku-revoked"); err != nil {
			return err
		}
	}

	channel, server := channelForRef(e.ref)
	conf, err := os.ReadFile("/etc/pacman.conf")
	if err != nil {
		return err
	}
	if !ryokuStanzaRe.Match(conf) {
		// whole-file swap, not `>>`: a crash mid-append could leave a truncated
		// stanza that pacman rejects while a resume's regex check still sees
		// `[ryoku]` and skips the repair. mv on the same fs commits atomically.
		// chmod pins 0644: the new inode's mode would otherwise follow the
		// invoking user's umask (sudo propagates it), and a umask-077 box would
		// flip pacman.conf to 0600, breaking every non-root pacman reader,
		// including this installer's own resume read above.
		if err := e.sudoSh(`{ cat /etc/pacman.conf && printf '%s' '` + pacmanStanza(server) + `'; } > /etc/pacman.conf.ryoku-new && ` +
			`chmod 644 /etc/pacman.conf.ryoku-new && ` +
			`mv -f /etc/pacman.conf.ryoku-new /etc/pacman.conf`); err != nil {
			return err
		}
		e.say(i18n.Tf("added the [ryoku] repository (%s channel) to /etc/pacman.conf", channel))
	} else if next, cur := setRyokuServer(string(conf), server); cur == server {
		e.say(i18n.T("[ryoku] repository already present in /etc/pacman.conf"))
	} else if cur == stableServer || cur == testingServer {
		// a rerun from the other branch (or a box that ran the other script
		// first) moves between Ryoku's own channels; a private mirror or a
		// release pin is someone's deliberate choice and stays.
		if err := e.sudoWrite("/etc/pacman.conf.ryoku-new", next); err != nil {
			return err
		}
		if err := e.sudoSh(`chmod 644 /etc/pacman.conf.ryoku-new && mv -f /etc/pacman.conf.ryoku-new /etc/pacman.conf`); err != nil {
			return err
		}
		e.say(i18n.Tf("moved the [ryoku] repository onto the %s channel", channel))
	} else {
		e.say(i18n.Tf("[ryoku] repository points at %s; left as it is", cur))
	}
	// the channel intent is what `ryoku track` records; it keeps the doctor and
	// a failed boot-guard revert on the channel this install chose. umask 022:
	// sudo carries the caller's umask, and /var/lib/ryoku must stay 0755.
	if err := e.sudoSh(`umask 022 && mkdir -p /var/lib/ryoku && ` +
		`printf '%s\n' '` + channel + `' > /var/lib/ryoku/channel-intent.new && ` +
		`mv -f /var/lib/ryoku/channel-intent.new /var/lib/ryoku/channel-intent`); err != nil {
		return err
	}
	// refresh right after the -Syu step, so this cannot strand a partial
	// upgrade; it only pulls the fresh [ryoku] db.
	return e.sudo("pacman", "-Sy")
}

var installerKernelModulesDir = "/usr/lib/modules"

func availableKernelHeaderPackages(modulesDir string, installed, available func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var headers []string
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(modulesDir, entry.Name(), "pkgbase"))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read kernel metadata for %s: %w", entry.Name(), err)
		}
		kernel := strings.TrimSpace(string(data))
		if !strings.HasPrefix(kernel, "linux") || strings.ContainsAny(kernel, " \t\r\n/") ||
			!installed(kernel) {
			continue
		}
		header := kernel + "-headers"
		if !seen[header] && available(header) {
			seen[header] = true
			headers = append(headers, header)
		}
	}
	sort.Strings(headers)
	return headers, nil
}

// readBasePackages parses system/packages/base.packages from the payload (the
// same manifest the ISO pacstraps): one package per line, '#' comments and
// blank lines dropped, boot-chain entries skipped. This is the single source of
// truth for the machine package set, shared verbatim with the ISO.
func (e *engine) readBasePackages() ([]string, error) {
	path := filepath.Join(e.payload, "system/packages/base.packages")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var pkgs []string
	for _, ln := range strings.Split(string(data), "\n") {
		if i := strings.IndexByte(ln, '#'); i >= 0 {
			ln = ln[:i]
		}
		ln = strings.TrimSpace(ln)
		if ln == "" || bootChainSkip[ln] {
			continue
		}
		pkgs = append(pkgs, ln)
	}
	if e.p != nil {
		pkgs = filterChoicePackages(pkgs, e.p)
	}
	return pkgs, nil
}

func (e *engine) asusAura() bool {
	detector := filepath.Join(e.payload, "system/hardware/input/ryoku-hw-asus-aura")
	return exec.Command(detector).Run() == nil
}

// providerAnswers probes the installed window-manager provider. caps, not state:
// verification runs before the new session exists, and caps answers without a
// live compositor.
func (e *engine) providerAnswers() bool {
	bin := e.ryokuTool("ryoku-wm-" + e.p.compositor)
	return bin != "" && exec.Command(bin, "caps").Run() == nil
}

func hardwareLanes(f *facts) []string {
	if f != nil && f.hasNvidia {
		return []string{"amd", "intel", "nvidia"}
	}
	hasAMD, hasIntel := false, false
	if f != nil {
		for _, gpu := range f.gpus {
			switch strings.ToLower(gpu) {
			case "amdgpu", "radeon":
				hasAMD = true
			case "i915", "xe":
				hasIntel = true
			}
		}
	}
	switch {
	case hasAMD:
		return []string{"amd"}
	case hasIntel:
		return []string{"intel"}
	default:
		return []string{"vm"}
	}
}

// selectedInstallPackages names chosen packages the edition's package sets do
// not carry: the file manager, Ryoku apps, and offline gaming bundles.
// Arch's network-only CachyOS bundle has its own guarded install step.
func selectedInstallPackages(p *plan) []string {
	var packages []string
	if choice, ok := installerplan.ChoiceByID(installerplan.FileManager, p.fileManager); ok {
		packages = append(packages, choice.Packages...)
	}
	for _, availability := range p.choiceEdition().Components() {
		component := availability.Component
		if !availability.Available || !p.componentOn(component.ID) {
			continue
		}
		if component.Group == "ryoku-apps" || component.ID == "radio" ||
			component.Group == devToolchainGroup ||
			(component.Step == installerplan.StepGaming && !component.NeedsNetwork) {
			packages = append(packages, component.Packages...)
		}
	}
	return uniquePackages(packages)
}

func translatedEditionPackages(path string, packages []string) ([]string, error) {
	wanted := map[string]bool{}
	for _, pkg := range packages {
		wanted[pkg] = true
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var translated []string
	found := map[string]bool{}
	for lineNo, line := range strings.Split(string(data), "\n") {
		if lineNo == 0 || strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 || !wanted[fields[0]] {
			continue
		}
		found[fields[0]] = true
		switch fields[1] {
		case "-":
			continue
		case "@repo":
			translated = append(translated, fields[0])
		default:
			translated = append(translated, strings.Fields(fields[1])...)
		}
		if repository := voidRepositoryPackage(fields[3]); repository != "" {
			translated = append(translated, repository)
		}
	}
	for pkg := range wanted {
		if !found[pkg] {
			return nil, fmt.Errorf("translate selected package %s: no row in %s", pkg, path)
		}
	}
	return uniquePackages(translated), nil
}

func voidRepositoryPackage(note string) string {
	switch note {
	case "repo=multilib":
		return "void-repo-multilib"
	case "repo=nonfree":
		return "void-repo-nonfree"
	case "repo=multilib-nonfree":
		return "void-repo-multilib-nonfree"
	default:
		return ""
	}
}

func (e *engine) readEditionPackages(edition string) ([]string, error) {
	resolver := filepath.Join(e.payload, "system", "packages", "resolve")
	table := filepath.Join(e.payload, edition, "packages", "translations.tsv")
	if _, err := os.Stat(resolver); err != nil && e.dry {
		e.say(i18n.Tf("DRYRUN: payload not cloned; would resolve the %s package plan", edition))
		return nil, nil
	}
	args := []string{resolver, "--table", table, "--lane", "desktop"}
	p := e.p
	if p == nil {
		p = &plan{browser: "firefox", shell: "fish"}
	}
	if p.devtools {
		args = append(args, "--lane", "dev")
	}
	for _, lane := range hardwareLanes(e.f) {
		args = append(args, "--lane", "hardware:"+lane)
	}
	if p.compositor == wm.ProviderHyprland {
		args = append(args, "--lane", "hyprland")
	}
	if edition == "void" {
		args = append(args, "--session")
	}
	for _, pkg := range installerplan.DropPackagesFor(installerplan.Compositor, p.compositor) {
		args = append(args, "--drop", pkg)
	}
	for _, pkg := range choiceDropPackages(p) {
		args = append(args, "--drop", pkg)
	}
	out, err := exec.Command("sh", args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("resolve %s package plan: %w: %s", edition, err, strings.TrimSpace(string(out)))
	}
	selected, err := translatedEditionPackages(table, selectedInstallPackages(p))
	if err != nil {
		return nil, err
	}
	pkgs := uniquePackages(append(strings.Fields(string(out)), selected...))
	if edition == "fedora" {
		pkgs = withoutWeakVariantDeps(pkgs, filepath.Join(e.payload, "fedora", "packages", "rpm", "ryoku-desktop-"+p.compositor+".spec"))
	}
	return pkgs, nil
}

// withoutWeakVariantDeps leaves what the compositor variant only recommends to
// dnf: those plugins are locked to one compositor build, and naming one the
// COPR's newer compositor cannot satisfy fails the whole install.
func withoutWeakVariantDeps(pkgs []string, spec string) []string {
	data, err := os.ReadFile(spec)
	if err != nil {
		return pkgs
	}
	weak := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "Recommends:" {
			weak[f[1]] = true
		}
	}
	out := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		if !weak[pkg] {
			out = append(out, pkg)
		}
	}
	return out
}

func stepPackages(e *engine) error {
	d := e.d()
	if d.id == "void" || d.id == "fedora" {
		pkgs, err := e.readEditionPackages(d.id)
		if err != nil {
			return err
		}
		pkgs = e.dropSatisfied(pkgs)
		if d.id == "fedora" {
			if err := upgradeZstdTool(e); err != nil {
				return err
			}
		}
		return installPackagePlan(e, d, pkgs)
	}
	base, err := e.readBasePackages()
	if err != nil {
		if !e.dry {
			return err
		}
		e.say(i18n.T("DRYRUN: payload not cloned; would read system/packages/base.packages"))
	}
	headers, err := availableKernelHeaderPackages(installerKernelModulesDir, d.installedPkg, e.packageAvailable)
	if err != nil {
		return fmt.Errorf("inspect installed kernels: %w", err)
	}
	base = append(base, headers...)
	var pkgs []string
	if d.fromSource {
		// no [ryoku] repository here: the desktop is built from the payload, so
		// install its dependencies plus the toolchain that builds it.
		pkgs = sourcePackageSet(d, base)
	} else {
		pkgs = append(append([]string{}, ryokuPkgs...), base...)
		// name the chosen variant so pacman installs it directly instead of
		// prompting when more than one provides ryoku-desktop-compositor.
		pkgs = append(pkgs, "ryoku-desktop-"+e.p.compositor)
		if e.asusAura() {
			if d.installedPkg("tlp") {
				e.say(i18n.T("ASUS Aura lighting skipped because TLP is installed"))
			} else {
				pkgs = append(pkgs, "asusctl")
			}
		}
	}
	if !d.fromSource {
		for _, pkg := range selectedInstallPackages(e.p) {
			if pkg == "localsend-bin" {
				continue
			}
			pkgs = append(pkgs, d.local(pkg))
		}
	} else if choice, ok := installerplan.ChoiceByID(installerplan.FileManager, e.p.fileManager); ok {
		pkgs = append(pkgs, d.localAll(choice.Packages)...)
	}
	if e.f.ucodePkg != "" {
		if pkg := d.local(e.f.ucodePkg); pkg != "" {
			pkgs = append(pkgs, pkg)
		}
	}
	if e.p.devtools {
		pkgs = append(pkgs, d.localAll(devPkgs)...)
	}
	pkgs = filterChoicePackages(pkgs, e.p)
	pkgs = uniquePackages(pkgs)
	pkgs = e.dropSatisfied(pkgs)
	if d.id == "arch" {
		// a .part resumed against a mirror whose bytes moved on trips pacman's
		// size cap on every retry; dropping resume state just costs a re-download.
		if err := e.sudoSh(`rm -f /var/cache/pacman/pkg/*.part`); err != nil {
			e.say(i18n.T("warning: could not clear partial downloads (continuing)"))
		}
	}
	// -Syu, not -S: a resumed run holds the db its first attempt synced, and
	// a publish in between replaces or prunes the files that db points at.
	if err := installPackagePlan(e, d, pkgs); err != nil {
		return err
	}
	return alignNewerRyokuPackages(e, d)
}

func cachyosV3Supported() bool {
	output, err := exec.Command("/lib/ld-linux-x86-64.so.2", "--help").CombinedOutput()
	return err == nil && strings.Contains(string(output), "x86-64-v3 (supported")
}

func cachyosMirrorReachable(client *http.Client) bool {
	request, err := http.NewRequest(http.MethodGet, cachyosMirrorDB, nil)
	if err != nil {
		return false
	}
	request.Header.Set("Range", "bytes=0-0")
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode >= 200 && response.StatusCode < 400
}

func stepCachyosLayer(e *engine) error {
	availability, ok := e.p.choiceEdition().Component("cachyos-layer")
	if !ok || !availability.Available || !e.p.componentOn("cachyos-layer") {
		return nil
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: probe %s", cachyosMirrorDB))
	} else {
		if !cachyosV3Supported() {
			e.say(i18n.T("Gaming with CachyOS skipped: this CPU lacks x86-64-v3 support. Run the installer again with --cachyos-layer on a supported machine."))
			return nil
		}
		client := &http.Client{Timeout: 8 * time.Second}
		if !cachyosMirrorReachable(client) {
			e.say(i18n.T("Gaming with CachyOS skipped: the CachyOS mirror is unreachable. Run the installer again with --cachyos-layer when the network is available."))
			return nil
		}
	}
	for _, helper := range []string{"ryoku-pkg-cachyos", "ryoku-pkg-multilib"} {
		path := e.ryokuTool(helper)
		if path == "" {
			if e.dry {
				path = helper
			} else {
				return fmt.Errorf(i18n.T("%s is missing from the installed desktop package"), helper)
			}
		}
		if err := e.cmd("", nil, path); err != nil {
			return err
		}
	}
	args := []string{"pacman", "-Syu", "--needed", "--noconfirm"}
	args = append(args, availability.Component.Packages...)
	if err := e.sudo(args...); err != nil {
		return err
	}
	installCachyosNvidiaModule(e)
	return nil
}

func installCachyosNvidiaModule(e *engine) {
	if !e.packageInstalled("nvidia-open") {
		return
	}
	if err := e.sudo("pacman", "-S", "--needed", "--noconfirm", "linux-cachyos-nvidia-open"); err != nil {
		e.say(i18n.T("warning: the CachyOS kernel has no NVIDIA module; boot the Arch kernel until linux-cachyos-nvidia-open can be installed"))
	}
}

// The desktop's -devel packages pull the newest libzstd. The zstd tool dracut
// runs refuses a library newer than itself, so on a Fedora that is behind, the
// next kernel got no initramfs. Move the tool with it, and nothing else.
func upgradeZstdTool(e *engine) error {
	d := e.d()
	for _, cmd := range [][]string{d.installCmd, d.updateCmd} {
		if err := e.sudo(append(append([]string{}, cmd...), "zstd")...); err != nil {
			return err
		}
	}
	return nil
}

func installPackagePlan(e *engine, d *distro, pkgs []string) error {
	for _, phase := range d.installPhases(pkgs) {
		args := desktopPacmanArgs(d, phase)
		if d.id == "void" {
			_, repository, writeOverride := voidRepository(e.ref)
			if !writeOverride {
				args = append([]string{"xbps-install", "--repository", repository}, args[1:]...)
			}
		}
		if err := e.sudo(args...); err != nil {
			return err
		}
	}
	return nil
}

// desktopPacmanArgs builds the package transaction for stepPackages. On Arch it
// --overwrites the ryoku-desktop-owned paths a prior partial install, a dev
// deploy, or the ISO installer can leave unowned (ryokuOverwriteGlob), so a
// resume or conversion adopts them instead of aborting the transaction on
// "exists in filesystem". Other package managers keep their plain install
// command.
func desktopPacmanArgs(d *distro, pkgs []string) []string {
	args := append([]string{}, d.installCmd...)
	if d.id == "arch" {
		args = append(args, "--overwrite", ryokuOverwriteGlob)
	}
	return append(args, pkgs...)
}

func sourcePackageSet(d *distro, base []string) []string {
	pkgs := append(d.localAll(base), d.build...)
	pkgs = append(pkgs, d.runtime...)
	return uniquePackages(pkgs)
}

func uniquePackages(pkgs []string) []string {
	out := make([]string, 0, len(pkgs))
	seen := make(map[string]bool, len(pkgs))
	for _, pkg := range pkgs {
		if pkg == "" || seen[pkg] {
			continue
		}
		seen[pkg] = true
		out = append(out, pkg)
	}
	return out
}

var fedoraProviderAlternatives = map[string][]string{
	"ffmpeg-free": {"/usr/bin/ffmpeg"},
	"moby-engine": {"docker", "docker-ce", "docker-ce-cli"},
}

func filterFedoraSatisfied(pkgs []string, provided func(string) bool) []string {
	keep := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		if slices.ContainsFunc(fedoraProviderAlternatives[pkg], provided) {
			continue
		}
		keep = append(keep, pkg)
	}
	return keep
}

// dropSatisfied keeps package names whose requirement is not already met by
// an installed provider, avoiding package-name conflicts during installation.
func (e *engine) dropSatisfied(pkgs []string) []string {
	if e.dry || len(pkgs) == 0 {
		return pkgs
	}
	var keep []string
	switch e.d().id {
	case "arch":
		out, err := exec.Command("pacman", append([]string{"-T"}, pkgs...)...).Output()
		// exit 127 aside, pacman -T exits 1 when any target is unmet; the list
		// on stdout is the answer either way, so only a total failure falls back.
		if len(out) == 0 && err != nil {
			return pkgs
		}
		keep = filterByUnmet(pkgs, string(out))
	case "fedora":
		keep = filterFedoraSatisfied(pkgs, func(capability string) bool {
			return exec.Command("rpm", "-q", "--whatprovides", capability).Run() == nil
		})
	default:
		return pkgs
	}
	if len(keep) < len(pkgs) {
		e.say(i18n.Tf("%d of %d packages already satisfied by installed providers", len(pkgs)-len(keep), len(pkgs)))
	}
	return keep
}

// stepBuild is the source-only replacement for installing ryoku-desktop.
func stepBuild(e *engine) error {
	script := filepath.Join(e.payload, "ryoku", "shell", "deploy.sh")
	if e.dry {
		e.say(i18n.Tf("DRYRUN: would run %s", script))
		return nil
	}
	if _, err := os.Stat(script); err != nil {
		return errors.New(i18n.T("payload is missing ryoku/shell/deploy.sh"))
	}
	e.say(i18n.T("building the desktop from the payload (this takes a few minutes)"))
	return e.cmd(filepath.Join(e.payload, "ryoku", "shell"), nil, "bash", script)
}

func fixRunitSessionWrappers(e *engine) error {
	backupDir := filepath.Join(e.backupDir, "session-wrappers")
	if e.dry && e.backupDir == "" {
		backupDir = "<backup>/session-wrappers"
	} else if e.backupDir == "" {
		return errors.New(i18n.T("session wrapper repair has no install backup directory"))
	}
	host := e.ryokuTool("ryoku-host")
	if host == "" {
		host = "ryoku-host"
	}
	if err := e.cmd("", nil, host, "session", "fix-wrappers", "--backup-dir", backupDir); err != nil {
		return err
	}
	e.recordRestore(`[ ! -d "$DIR/session-wrappers" ] || cp -a "$DIR/session-wrappers/." /`)
	return nil
}

// filterByUnmet keeps only the names pacman -T reported as unmet.
func filterByUnmet(pkgs []string, unmetOut string) []string {
	unmet := map[string]bool{}
	for _, ln := range strings.Split(strings.TrimSpace(unmetOut), "\n") {
		if ln != "" {
			unmet[ln] = true
		}
	}
	var keep []string
	for _, p := range pkgs {
		if unmet[p] {
			keep = append(keep, p)
		}
	}
	return keep
}

func stepDrivers(e *engine) error {
	if e.d().id == "fedora" {
		if e.f.hasNvidia {
			e.say(i18n.T("Fedora keeps NVIDIA on nouveau in this release; no proprietary driver changes are made."))
		}
		return nil
	}
	drv := filepath.Join(e.payload, "system/hardware/drivers")
	scripts := []string{"amd.sh", "intel.sh", "vulkan.sh"}
	if e.p.nvidia {
		scripts = append(scripts, "nvidia.sh")
	} else if e.f.hasNvidia {
		if e.f.secureBoot && !e.f.sbctlSigned {
			e.say(i18n.T("skipping the NVIDIA driver setup (Secure Boot is on and would reject the unsigned modules)"))
		} else {
			e.say(i18n.T("skipping the NVIDIA driver setup (kept nouveau; re-run with the toggle on to switch)"))
		}
	}
	if e.d().id == "arch" {
		// The vendor scripts transact against pacman's current database. This
		// step can be re-entered after a publish, so discard partial downloads
		// and refresh before handing control to them.
		if err := e.sudoSh(`rm -f /var/cache/pacman/pkg/*.part`); err != nil {
			e.say(i18n.T("warning: could not clear partial downloads (continuing)"))
		}
		if err := e.sudo("pacman", "-Syu", "--noconfirm"); err != nil {
			e.say(i18n.T("warning: could not refresh the package db before the driver install; a stale mirror may still fail a download (continuing)"))
		}
	}
	// a single vendor script failing must NOT sink the whole desktop install,
	// matching installation/backend/lib/drivers.sh: the box still boots on the
	// iGPU or software renderer, and stepDoctor plus first boot heal the driver.
	for _, s := range scripts {
		if err := e.cmd("", nil, "bash", filepath.Join(drv, s)); err != nil {
			e.sayf(i18n.T("warning: %s did not finish; leaving the GPU driver for `ryoku doctor` after first boot (continuing)"), s)
		}
	}
	if e.p.nvidia && e.f.hasNvidia {
		// the scripts leave the initramfs to the caller. probe for whichever
		// generator the box uses; a missed rebuild is a warning, not an abort,
		// the next kernel update rebuilds anyway.
		var err error
		switch {
		case has("limine-mkinitcpio"):
			err = e.sudo("limine-mkinitcpio")
		case has("mkinitcpio"):
			err = e.sudo("mkinitcpio", "-P")
		case has("dracut-rebuild"):
			err = e.sudo("dracut-rebuild")
		case has("dracut"):
			err = e.sudo("dracut", "--regenerate-all", "--force")
		default:
			e.say(i18n.T("warning: no known initramfs generator found, skipping the rebuild"))
		}
		if err != nil {
			e.say(i18n.T("warning: initramfs rebuild failed; run it by hand before rebooting (see log)"))
		}
	}
	return nil
}

// releaseQylockGuards stops leftover qylock cutover units, waiter first so it
// cannot take a guard back. an absent unit is fine.
const releaseQylockGuards = `for u in ryoku-qylock-cutover-wait ryoku-qylock-generation-guard ryoku-qylock-launch-guard; do
  systemctl --user stop "$u.service" 2>/dev/null || :
done
rm -f "${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"/ryoku-qylock-*.ready`

const releaseQylockGuardsRunit = `for u in ryoku-qylock-cutover-wait ryoku-qylock-generation-guard ryoku-qylock-launch-guard; do
  [ -d "$HOME/.config/service/$u" ] && sv down "$HOME/.config/service/$u" >/dev/null 2>&1 || :
done
rm -f "${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"/ryoku-qylock-*.ready`

func enableRunitService(e *engine, service string, optional bool) error {
	source := filepath.Join("/etc/sv", service)
	if !e.dry {
		if fi, err := os.Stat(source); err != nil || !fi.IsDir() {
			if optional {
				return nil
			}
			return fmt.Errorf("runit service %s is missing", source)
		}
	}
	return e.sudo("ln", "-sfn", source, filepath.Join("/etc/runit/runsvdir/default", service))
}

func disableRunitService(e *engine, service string) {
	link := filepath.Join("/etc/runit/runsvdir/default", service)
	enabled := e.dry
	if !e.dry {
		_, err := os.Lstat(link)
		enabled = err == nil
	}
	if err := e.sudo("rm", "-f", link); err != nil {
		e.say(i18n.Tf("warning: could not disable %s", service))
		return
	}
	if enabled {
		if err := e.sudo("sv", "down", filepath.Join("/etc/sv", service)); err != nil {
			e.say(i18n.Tf("warning: could not stop %s; it is disabled for the next boot", service))
		}
	}
}

func wireRunitServices(e *engine) error {
	if err := e.sudo("mkdir", "-p", "/etc/runit/runsvdir/default"); err != nil {
		return err
	}
	// elogind stays D-Bus activated, Void's default: the sddm service activates
	// login1 itself before the greeter starts, so a supervised copy would lose
	// the bus name to it and restart every second for the whole uptime.
	services := []string{"socklog-unix", "nanoklogd", "dbus", "polkitd", "turnstiled", "bluetoothd"}
	if e.p.switchDM {
		services = append(services, "sddm")
	}
	if e.p.switchNet {
		services = append(services, "NetworkManager")
	}
	for _, service := range services {
		if err := enableRunitService(e, service, false); err != nil {
			return err
		}
	}
	return enableRunitService(e, "power-profiles-daemon", true)
}

func ensureRunitSession(e *engine) error {
	host := e.ryokuTool("ryoku-host")
	if host == "" {
		host = "ryoku-host"
	}
	if err := e.sudo(host, "session", "ensure", "--system"); err != nil {
		return err
	}
	if err := e.cmd("", nil, host, "session", "ensure", "--user"); err != nil {
		return err
	}
	return fixRunitSessionWrappers(e)
}

func ensureFedoraGroups(e *engine) error {
	candidates := []string{"wheel", "video", "input"}
	if e.dry {
		return e.sudo("usermod", "-aG", strings.Join(candidates, ","), e.f.username)
	}
	current := map[string]bool{}
	for _, group := range strings.Fields(out("id", "-nG", e.f.username)) {
		current[group] = true
	}
	var add []string
	for _, group := range candidates {
		if current[group] || exec.Command("getent", "group", group).Run() != nil {
			continue
		}
		add = append(add, group)
	}
	if len(add) == 0 {
		return nil
	}
	if err := e.sudo("usermod", "-aG", strings.Join(add, ","), e.f.username); err != nil {
		return err
	}
	for _, group := range add {
		e.recordRestore("sudo gpasswd -d " + e.f.username + " " + group + " || true")
	}
	return nil
}

func enableFedoraPowerProfiles(e *engine, unitDirs ...string) error {
	if len(unitDirs) == 0 {
		unitDirs = []string{"/usr/lib/systemd/system", "/lib/systemd/system"}
	}
	for _, dir := range unitDirs {
		if _, err := os.Stat(filepath.Join(dir, "power-profiles-daemon.service")); err == nil {
			return e.sudo("systemctl", "enable", "power-profiles-daemon.service")
		}
	}
	return nil
}

func enableFedoraBluetooth(e *engine, unitDirs ...string) error {
	if len(unitDirs) == 0 {
		unitDirs = []string{"/usr/lib/systemd/system", "/lib/systemd/system"}
	}
	for _, dir := range unitDirs {
		if _, err := os.Stat(filepath.Join(dir, "bluetooth.service")); err != nil {
			continue
		}
		if unitEnabled("system", "bluetooth.service") {
			return nil
		}
		if err := e.sudo("systemctl", "enable", "bluetooth.service"); err != nil {
			return err
		}
		e.recordRestore("sudo systemctl disable bluetooth.service")
		return nil
	}
	return nil
}

func stepSession(e *engine) error {
	if e.usesRunit() {
		if err := wireRunitServices(e); err != nil {
			return err
		}
		if err := ensureRunitSession(e); err != nil {
			return err
		}
	}
	if e.d().id == "fedora" {
		if err := ensureFedoraGroups(e); err != nil {
			return err
		}
		if err := enableFedoraPowerProfiles(e); err != nil {
			return err
		}
		if err := enableFedoraBluetooth(e); err != nil {
			return err
		}
	}
	if e.p.switchDM {
		if e.usesRunit() {
			if dm := e.f.otherDM(); dm != "" {
				disableRunitService(e, runitServiceName(dm))
				e.recordRestore("sudo ln -s /etc/sv/" + runitServiceName(dm) + " /etc/runit/runsvdir/default/" + runitServiceName(dm))
			}
		} else {
			if dm := e.f.otherDM(); dm != "" {
				// disable, never mask or uninstall: reversible, and the running
				// greeter session is untouched until reboot.
				if err := e.sudo("systemctl", "disable", dm); err != nil {
					return err
				}
				e.recordRestore("sudo systemctl disable sddm.service && sudo systemctl enable " + dm)
			} else if e.f.currentDM == "" {
				e.recordRestore("sudo systemctl disable sddm.service && sudo systemctl set-default multi-user.target")
			}
		}
		if err := e.cmd("", nil, "bash", filepath.Join(e.payload, "ryoku/lockscreen/sddm/setup")); err != nil {
			return err
		}
		if err := e.configureSDDMLastSession(); err != nil {
			return err
		}
	} else {
		e.say(i18n.T("keeping your current display manager; select the Hyprland session at login"))
	}

	// an older ryoku-desktop pacman hook also cut over the session this install
	// runs from, and a cutover that failed there leaves qylock guard units
	// holding the locks install-qylock takes: this step then waits on them
	// with no output. nothing here needs them: the installer replaces the lock
	// generation outright and the new session starts after a reboot.
	releaseGuards := releaseQylockGuards
	if e.usesRunit() {
		releaseGuards = releaseQylockGuardsRunit
	}
	if err := e.cmd("", nil, "sh", "-c", releaseGuards); err != nil {
		return err
	}

	// qylock bundle lives at the same system path the ISO uses, then its own
	// installer wires greeter theme + user lockscreen.
	if err := e.sudo("mkdir", "-p", "/usr/share/ryoku"); err != nil {
		return err
	}
	if err := e.sudoSh(`rm -rf /usr/share/ryoku/qylock`); err != nil {
		return err
	}
	if err := e.sudo("cp", "-r", filepath.Join(e.payload, "ryoku/lockscreen/qylock"), "/usr/share/ryoku/qylock"); err != nil {
		return err
	}
	if err := e.cmd("", []string{
		"RYOKU_QYLOCK_BUNDLE=/usr/share/ryoku/qylock",
		"RYOKU_QYLOCK_MODE=live",
	}, "bash", filepath.Join(e.payload, "ryoku/lockscreen/install-qylock")); err != nil {
		return err
	}

	// SDDM loads vendor drop-ins first, administrator drop-ins next, and
	// /etc/sddm.conf last. A managed main-file block is needed only when that
	// last file has an active theme assignment that would beat Ryoku's drop-in.
	if err := e.configureSDDMMainTheme(e.p.greeter); err != nil {
		return err
	}
	switch {
	case !e.p.greeter:
		if err := e.sudo("rm", "-f", "/etc/sddm.conf.d/99-ryoku.conf", "/etc/sddm.conf.d/zz-ryoku.conf", "/etc/sddm.conf.d/10-ryoku-wayland.conf"); err != nil {
			return err
		}
		e.say(i18n.T("kept your current SDDM greeter (Ryoku's theme and Wayland greeter are installed, not selected)"))
	case e.f.kdeSddmAdminConf:
		zz := "# written by ryoku-shell-install: sorts after kde_settings.conf so the\n" +
			"# ryoku greeter theme wins. delete this file to get the KDE greeter back.\n" +
			"[Theme]\nCurrent=ryoku\n"
		if err := e.sudoWrite("/etc/sddm.conf.d/zz-ryoku.conf", zz); err != nil {
			return err
		}
		e.recordRestore("sudo rm -f /etc/sddm.conf.d/zz-ryoku.conf /etc/sddm.conf.d/99-ryoku.conf /etc/sddm.conf.d/10-ryoku-wayland.conf")
		e.say(i18n.T("Ryoku greeter theme selected past KDE's kde_settings.conf drop-in"))
	default:
		e.recordRestore("sudo rm -f /etc/sddm.conf.d/99-ryoku.conf /etc/sddm.conf.d/10-ryoku-wayland.conf")
	}

	// sddm/setup strips pam_gnome_keyring on purpose: a fresh Ryoku box uses a
	// passwordless default keyring. an ex-GNOME user instead has a password
	// protected login keyring from GDM, and without these lines every login
	// prompts for it (stock Arch /etc/pam.d/sddm only carries kwallet).
	if e.p.switchDM && hasDesktop(e.f.desktops, "GNOME") {
		if err := e.sudoSh(`f=/etc/pam.d/sddm
if [ -f "$f" ] && ! grep -q pam_gnome_keyring "$f"; then
  printf '%s\n' 'auth        optional    pam_gnome_keyring.so' 'session     optional    pam_gnome_keyring.so    auto_start' >> "$f"
fi`); err != nil {
			return err
		}
		e.recordRestore(`sudo sed -i '/pam_gnome_keyring\.so/d' /etc/pam.d/sddm`)
		e.say(i18n.T("kept gnome-keyring auto-unlock working under SDDM (your GNOME login keyring)"))
	}
	if len(e.f.desktops) > 0 {
		e.sayf(i18n.T("%s stays installed; pick it from the session menu at the login screen anytime"),
			strings.Join(e.f.desktops, ", "))
	}

	return switchNetworkStack(e)
}

// netSwitchUseful: the NetworkManager switch has work to do only when another
// stack is enabled or NetworkManager is not. On a box that already runs it the
// switch stays off, so nothing changes there without the plan showing it.
func netSwitchUseful(f *facts) bool {
	return len(f.otherNet) > 0 || !f.nmEnabled
}

func switchNetworkStack(e *engine) error {
	if !e.p.switchNet {
		e.say(i18n.T("keeping your current network stack"))
		return nil
	}
	if e.usesRunit() {
		for _, service := range []string{"dhcpcd", "wpa_supplicant"} {
			disableRunitService(e, service)
		}
		for _, service := range e.f.otherNet {
			e.recordRestore("sudo ln -s /etc/sv/" + service + " /etc/runit/runsvdir/default/" + service)
		}
	} else {
		for _, n := range e.f.otherNet {
			if err := e.sudo("systemctl", "disable", n); err != nil {
				e.say(i18n.Tf("warning: could not disable %s", n))
				continue
			}
			e.recordRestore("sudo systemctl enable " + n)
		}
		if !e.f.nmEnabled {
			if err := e.sudo("systemctl", "enable", "NetworkManager.service"); err != nil {
				return err
			}
			e.recordRestore("sudo systemctl disable NetworkManager.service")
		}
	}
	// iwd is Ryoku's default backend, but a NetworkManager that already works
	// keeps the one it has: moving it to iwd behind the user's back can break
	// Wi-Fi that worked. Pin only a newly enabled NM, or one already on iwd.
	if e.f.nmEnabled && e.f.nmBackend != "iwd" {
		return nil
	}
	if err := e.sudoSh(`install -Dm644 /dev/stdin /etc/NetworkManager/conf.d/wifi-backend.conf <<'EOF'
[device]
wifi.backend=iwd
EOF`); err != nil {
		return err
	}
	if !e.usesRunit() {
		return nil
	}
	// Void's iwd has no D-Bus activation file, so it runs only while this
	// marker exists; without it NM has an iwd backend and no iwd after reboot.
	// Same marker the Void ISO and ryoku-wifi-backend write.
	if err := e.sudo("mkdir", "-p", "/var/lib/ryoku"); err != nil {
		return err
	}
	if err := e.sudo("touch", "/var/lib/ryoku/wifi-iwd.enabled"); err != nil {
		return err
	}
	e.recordRestore("sudo rm -f /var/lib/ryoku/wifi-iwd.enabled")
	host := e.ryokuTool("ryoku-host")
	if host == "" {
		host = "ryoku-host"
	}
	if err := e.sudo(host, "svc", "reconcile", "--system"); err != nil {
		e.say(i18n.T("warning: could not supervise iwd now; ryoku doctor retries it"))
	}
	return nil
}

// seededKeymap is the layout the installer carries into the store: an explicit
// AZERTY choice first, else what detection salvaged. Empty when there is
// nothing to carry (no layout, or plain us).
func seededKeymap(e *engine) (layout, variant, options, source string, explicit bool) {
	layout, variant, options, source = e.f.kbLayout, e.f.kbVariant, e.f.kbOptions, e.f.kbSource
	explicit = e.p != nil && (e.p.azertyFR || e.p.azertyBE)
	if explicit {
		layout, variant, options, source = "fr", "", "", "plan"
		if e.p.azertyBE {
			layout = "be"
		}
	}
	if layout == "" || (layout == "us" && variant == "" && options == "") {
		return "", "", "", "", false
	}
	if source == "" {
		source = "localectl"
	}
	// KDE and GNOME keep their layout switch in the shortcut store, not in the
	// xkb options, so a carried pair would otherwise have no way to switch
	if strings.Contains(layout, ",") && !strings.Contains(","+options, ",grp:") {
		if options != "" {
			options += ","
		}
		options += "grp:alt_shift_toggle"
	}
	return layout, variant, options, source, explicit
}

// seedDesktopKeymap writes the carried layout into the neutral store and
// reports whether it did; a store that already holds a deliberate pick is
// left alone unless the plan carries an explicit choice.
func seedDesktopKeymap(e *engine) (bool, error) {
	layout, variant, options, source, explicit := seededKeymap(e)
	if layout == "" {
		return false, nil
	}

	store := filepath.Join(e.f.homeDir, ".config/ryoku/desktop.json")
	root := map[string]any{}
	data, err := os.ReadFile(store)
	switch {
	case err == nil && strings.TrimSpace(string(data)) != "":
		if err := json.Unmarshal(data, &root); err != nil {
			return false, fmt.Errorf("read keyboard settings from %s: %w", store, err)
		}
	case err != nil && !os.IsNotExist(err):
		return false, fmt.Errorf("read keyboard settings from %s: %w", store, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	desktopNode, ok := root["desktop"].(map[string]any)
	if !ok {
		if _, exists := root["desktop"]; exists {
			return false, fmt.Errorf("%s: desktop must be an object", store)
		}
		desktopNode = map[string]any{}
		root["desktop"] = desktopNode
	}
	input, ok := desktopNode["input"].(map[string]any)
	if !ok {
		if _, exists := desktopNode["input"]; exists {
			return false, fmt.Errorf("%s: desktop.input must be an object", store)
		}
		input = map[string]any{}
		desktopNode["input"] = input
	}
	if current, exists := input["kbLayout"]; exists && !explicit {
		currentLayout, stringValue := current.(string)
		if !stringValue || (currentLayout != "" && currentLayout != "us") {
			return false, nil
		}
	}
	if e.dry {
		e.sayf(i18n.T("DRYRUN: seed keyboard layout %q variant %q options %q from %s into %s"),
			layout, variant, options, source, store)
		return true, nil
	}

	input["kbLayout"] = layout
	input["kbVariant"] = variant
	input["kbOptions"] = options
	data, err = json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(store, append(data, '\n'), 0o644); err != nil {
		return false, err
	}
	e.sayf(i18n.T("seeded keyboard layout %q variant %q options %q from %s into %s"),
		layout, variant, options, source, store)
	return true, nil
}

var x11KeymapFieldRe = regexp.MustCompile(`(?m)^\s*X11 (Layout|Variant|Options):\s*(\S+)`)

// applySystemKeymap puts the carried layout on the console and the login
// screen now, with the sudo the installer already holds. Left to the doctor,
// the same change goes through polkit, which prompts for a password in the
// middle of an unattended run and hangs it where no agent can answer.
func applySystemKeymap(e *engine, layout, variant, options string) error {
	if !has("localectl") {
		return nil
	}
	previous := map[string]string{}
	for _, m := range x11KeymapFieldRe.FindAllStringSubmatch(out("localectl", "status"), -1) {
		if m[2] != "(unset)" && m[2] != "n/a" {
			previous[m[1]] = m[2]
		}
	}
	if err := e.sudo("localectl", "set-x11-keymap", layout, "", variant, options); err != nil {
		return err
	}
	// Positional arguments, so the empty model slot has to be quoted or the
	// variant would be read as the model.
	restore := "us"
	if previous["Layout"] != "" {
		restore = fmt.Sprintf("%q '' %q %q", previous["Layout"], previous["Variant"], previous["Options"])
	}
	e.recordRestore("sudo localectl set-x11-keymap " + restore)
	e.say(i18n.Tf("set the console and login screen keymap to %s", layout))
	return nil
}

func stepConfigs(e *engine) error {
	ryoku := e.ryokuBin()
	if !e.dry && ryoku == "" {
		return errors.New(i18n.T("the ryoku CLI is missing; the package step did not finish"))
	}
	if ryoku == "" {
		ryoku = "ryoku"
	}
	layout, variant, options, _, _ := seededKeymap(e)
	seeded, err := seedDesktopKeymap(e)
	if err != nil {
		return err
	}
	if seeded {
		if err := applySystemKeymap(e, layout, variant, options); err != nil {
			return err
		}
	}
	// a source build has no packaged base tree for materialize to apply;
	// deploy.sh in the build step already laid and overlaid the config.
	if !e.d().fromSource {
		if err := e.cmd("", nil, ryoku, "materialize"); err != nil {
			return err
		}
	}

	// Salvaged monitor pins go in before the stub pass, so real pins beat a
	// comment stub. The provider seam names the hand-pin file, and its extension
	// selects the emitter.
	if rel := monitorPinFile(e.p.compositor); e.p.monPins && len(e.f.monOutputs) > 0 && rel != "" {
		render := renderPins
		if filepath.Ext(rel) == ".kdl" {
			render = renderKdlPins
		}
		pins, skipped := render(e.f.monOutputs, e.f.monSource == "hyprland", e.f.monSource)
		leaf := filepath.Base(rel)
		for _, name := range skipped {
			e.sayf(i18n.T("note: %s output %q is matched by description; pin it by connector in %s"), e.f.monSource, name, leaf)
		}
		if pins != "" {
			mu := filepath.Join(e.f.homeDir, ".config", rel)
			if e.dry {
				e.sayf(i18n.T("DRYRUN: write %s monitor pins to ~/.config/%s"), e.f.monSource, rel)
			} else if _, err := os.Lstat(mu); err != nil {
				if err := os.MkdirAll(filepath.Dir(mu), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(mu, []byte(pins), 0o644); err != nil {
					return err
				}
				e.sayf(i18n.T("carried the %s monitor layout into %s"), e.f.monSource, rel)
			}
		}
	}

	// the published loader still flags missing optional drop-ins in the
	// config-error overlay, so stub them until the searchpath fix ships. These
	// are that loader's own drop-ins, so they are skipped entirely for a
	// compositor whose config tree is not theirs: a niri install would
	// otherwise grow a stray hypr tree nothing ever reads.
	stubs := []struct{ rel, content string }{
		{".config/hypr/monitors_user.lua", "-- hand-pinned displays, see monitors_user.lua.example. pins here win.\n"},
		{".config/hypr/user.lua", "-- your hyprland overrides. loaded last, never touched by updates.\n"},
		{".config/hypr/theme.lua", "-- owned by ryoku settings: applying a theme replaces this file.\n"},
		{".config/hypr/settings.lua", "-- owned by ryoku settings, regenerated by the hub.\n"},
		{".config/hypr/modules/private.lua", "-- optional private module, yours to fill in.\n"},
		{".config/hypr/ghosttype.lua", "-- owned by ghosttype when installed.\n"},
	}
	own := ".config/" + wm.ConfigDir(e.p.compositor) + "/"
	for _, s := range stubs {
		if !strings.HasPrefix(s.rel, own) {
			continue
		}
		if e.dry {
			e.say(i18n.Tf("DRYRUN: stub ~/%s if absent", s.rel))
			continue
		}
		p := filepath.Join(e.f.homeDir, s.rel)
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(s.content), 0o644); err != nil {
			return err
		}
		e.say(i18n.Tf("stubbed ~/%s", s.rel))
	}

	seeds := []struct {
		src, dst string
		dir      bool
		ifAbsent bool
	}{
		{"ryoku/assets/brand", ".local/share/ryoku/assets/brand", true, false},
		{"ryoku/assets/wallpapers", "Pictures/Wallpapers", true, true},
		{"ryoku/apps/npm/npmrc", ".npmrc", false, true},
		{"ryoku/apps/nvim/ryoku-nvim.desktop", ".local/share/applications/ryoku-nvim.desktop", false, false},
		// no mimeapps.list seed: the default-app map belongs to the site layer
		// (/usr/local/share/applications/mimeapps.list, laid by ryoku-desktop or
		// by deploy.sh), never to ~/.config/mimeapps.list, which is where the
		// user's own "Set as default" picks live.
	}
	for _, s := range seeds {
		src := filepath.Join(e.payload, s.src)
		dst := filepath.Join(e.f.homeDir, s.dst)
		if e.dry {
			e.say(i18n.Tf("DRYRUN: seed %s -> ~/%s", s.src, s.dst))
			continue
		}
		if err := seedPath(src, dst, s.dir, s.ifAbsent); err != nil {
			return fmt.Errorf("seed %s: %w", s.dst, err)
		}
		e.say(i18n.Tf("seeded ~/%s", s.dst))
	}
	if e.usesRunit() {
		return nil
	}
	return e.cmd("", nil, "systemctl", "--user", "daemon-reload")
}

func selectedAURPackages(p *plan) []string {
	var pkgs []string
	for _, pkg := range aurPkgs {
		if pkg == "localsend-bin" && !p.componentOn("localsend") {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
	if p.browser == "zen" {
		pkgs = append(pkgs, browserPackage["zen"])
	}
	return pkgs
}

func stepAUR(e *engine) error {
	if e.p.browser == "zen" {
		e.p.aur = true
	}
	if !e.p.aur {
		e.say(i18n.T("AUR extras skipped by choice; the wallpaper daemon is a package depend and is unaffected"))
		return nil
	}
	helper := e.f.aurHelper
	if helper == "" {
		e.say(i18n.T("no AUR helper found, bootstrapping yay-bin"))
		if e.dry {
			e.say(i18n.T("DRYRUN: build and install yay-bin"))
			helper = "yay"
		} else {
			tmp, err := os.MkdirTemp("", "ryoku-yay-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			if err := e.cmd(tmp, nil, "git", "clone", "https://aur.archlinux.org/yay-bin.git"); err != nil {
				return err
			}
			// build and install separately: makepkg -i runs a plain interactive
			// sudo, which on a lapsed credential prompts on /dev/tty over the TUI
			// and hangs there; the engine's sudo -n fails loudly instead.
			if err := e.cmd(filepath.Join(tmp, "yay-bin"), nil, "makepkg", "--noconfirm"); err != nil {
				return err
			}
			built, _ := filepath.Glob(filepath.Join(tmp, "yay-bin", "*.pkg.tar.zst"))
			if len(built) == 0 {
				return errors.New(i18n.T("yay-bin build produced no package"))
			}
			if err := e.sudo(append([]string{"pacman", "-U", "--noconfirm"}, built...)...); err != nil {
				return err
			}
			helper = "yay"
		}
	}
	pkgs := selectedAURPackages(e.p)
	var failed []string
	for _, p := range pkgs {
		// --sudoflags=-n, same reason: the helper's own sudo must fail into
		// the log, never prompt over the TUI. yay and paru both take it.
		if err := e.cmd("", nil, helper, "-S", "--needed", "--noconfirm", "--sudoflags=-n", p); err != nil {
			failed = append(failed, p)
			e.say(i18n.Tf("warning: AUR build failed for %s (continuing)", p))
		}
	}
	if len(failed) > 0 {
		e.say(i18n.Tf("AUR packages that did not install: %s", strings.Join(failed, " ")))
		e.say(i18n.Tf("re-run later with: %s -S %s", helper, strings.Join(failed, " ")))
	}
	return nil
}

func (e *engine) packageInstalled(pkg string) bool {
	if e.installedPkg != nil {
		return e.installedPkg(pkg)
	}
	local := e.d().local(pkg)
	return local != "" && e.d().installedPkg(local)
}

func (e *engine) packageAvailable(pkg string) bool {
	if e.availablePkg != nil {
		return e.availablePkg(pkg)
	}
	if e.dry {
		return true
	}
	return exec.Command("pacman", "-Si", pkg).Run() == nil
}

func (e *engine) writeProvisionedLedger() error {
	path := filepath.Join(e.f.homeDir, ".local/state/ryoku/provisioned")
	var existingData []byte
	if !e.dry {
		existingData, _ = os.ReadFile(path)
	}
	existing := map[string]bool{}
	for _, pkg := range strings.Fields(string(existingData)) {
		existing[pkg] = true
	}
	var add []string
	for _, pkg := range choiceDropPackages(e.p) {
		if existing[pkg] || e.packageInstalled(pkg) {
			continue
		}
		existing[pkg] = true
		add = append(add, pkg)
		if e.dry {
			e.say(i18n.Tf("DRYRUN: append %s to %s", pkg, path))
		}
	}
	if e.dry || len(add) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var lines []string
	for _, pkg := range strings.Fields(string(existingData)) {
		lines = append(lines, pkg)
	}
	lines = append(lines, add...)
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func browserDesktopKeys(browser string) []string {
	switch browser {
	case "zen":
		return []string{"zen.desktop", "zen-browser.desktop", "app.zen_browser.zen.desktop"}
	case "chromium":
		return []string{"chromium.desktop", "chromium-browser.desktop"}
	default:
		return []string{"firefox.desktop", "org.mozilla.firefox.desktop"}
	}
}

// The browser role is an explicit launcher override, not an installer default.
func (e *engine) setDefaultBrowser(applicationsDir string) error {
	if e.p.browser == "none" {
		e.say(i18n.T("no browser chosen; leaving browser defaults unchanged"))
		return nil
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: set %s as the default browser for http, https and html", e.p.browser))
		return nil
	}
	desktop := ""
	for _, key := range browserDesktopKeys(e.p.browser) {
		if info, err := os.Stat(filepath.Join(applicationsDir, key)); err == nil && info.Mode().IsRegular() {
			desktop = key
			break
		}
	}
	if desktop == "" {
		e.say(i18n.Tf("chosen browser %s is not installed; leaving browser defaults unchanged", e.p.browser))
		return nil
	}
	if err := e.cmd("", nil, "xdg-mime", "default", desktop,
		"x-scheme-handler/http", "x-scheme-handler/https", "text/html"); err != nil {
		e.say(i18n.Tf("warning: could not set %s as the default browser (continuing)", e.p.browser))
	}
	return nil
}

func writeDesktopAppRole(store, role, value string) error {
	root := map[string]any{}
	if data, err := os.ReadFile(store); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if root == nil {
		root = map[string]any{}
	}
	desktopNode, ok := root["desktop"].(map[string]any)
	if !ok {
		desktopNode = map[string]any{}
		root["desktop"] = desktopNode
	}
	apps, ok := desktopNode["apps"].(map[string]any)
	if !ok {
		apps = map[string]any{}
		desktopNode["apps"] = apps
	}
	apps[role] = value
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(store), 0o755); err != nil {
		return err
	}
	return os.WriteFile(store, append(data, '\n'), 0o644)
}

func (e *engine) setDefaultFileManager() error {
	desktop := fileManagerDesktop[e.p.fileManager]
	store := filepath.Join(e.f.homeDir, ".config/ryoku/desktop.json")
	if desktop == "" {
		return fmt.Errorf(i18n.T("unknown file manager %q"), e.p.fileManager)
	}
	if e.dry {
		e.say(i18n.Tf("DRYRUN: xdg-mime default %s inode/directory", desktop))
		e.say(i18n.Tf("DRYRUN: write desktop.apps.files=%s to %s", e.p.fileManager, store))
		return nil
	}
	if _, err := os.Stat(filepath.Join("/usr/share/applications", desktop)); err != nil {
		e.say(i18n.Tf("chosen file manager %s is not installed; leaving directory defaults unchanged", e.p.fileManager))
		return nil
	}
	if err := e.cmd("", nil, "xdg-mime", "default", desktop, "inode/directory"); err != nil {
		e.say(i18n.Tf("warning: could not set %s as the default file manager (continuing)", e.p.fileManager))
	}
	if err := writeDesktopAppRole(store, "files", e.p.fileManager); err != nil {
		e.say(i18n.Tf("warning: could not update file manager role in %s: %s", store, err))
	}
	return nil
}

const ryokuHiddenDesktopEntry = "[Desktop Entry]\nHidden=true\n"

func (e *engine) reconcileHiddenDesktopEntries() error {
	hidden := map[string]bool{}
	for _, id := range e.p.choiceEdition().HiddenDesktopIDs(e.p.componentSelections()) {
		hidden[id] = true
	}
	dir := filepath.Join(e.f.homeDir, ".local/share/applications")
	for _, availability := range e.p.choiceEdition().Components() {
		if !availability.Available {
			continue
		}
		for _, id := range availability.Component.DesktopIDs {
			path := filepath.Join(dir, id)
			if e.dry {
				if hidden[id] {
					e.say(i18n.Tf("DRYRUN: write hidden desktop entry %s", path))
				} else {
					e.say(i18n.Tf("DRYRUN: remove %s only if it is Ryoku's hide file", path))
				}
				continue
			}
			data, err := os.ReadFile(path)
			if hidden[id] {
				switch {
				case os.IsNotExist(err):
					if err := os.MkdirAll(dir, 0o755); err != nil {
						return err
					}
					if err := os.WriteFile(path, []byte(ryokuHiddenDesktopEntry), 0o644); err != nil {
						return err
					}
				case err != nil:
					return err
				case string(data) != ryokuHiddenDesktopEntry:
					e.say(i18n.Tf("kept the existing user desktop override %s", path))
				}
				continue
			}
			if err == nil && string(data) == ryokuHiddenDesktopEntry {
				if err := os.Remove(path); err != nil {
					return err
				}
			} else if err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func (e *engine) writeDefaultRiceMarker() error {
	if !e.freshAccount {
		return nil
	}
	path := filepath.Join(e.f.homeDir, ".local/state/ryoku/default-rice-pending")
	if e.dry {
		e.say(i18n.Tf("DRYRUN: write default to %s", path))
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("default\n"), 0o644)
}

func stepPreferences(e *engine) error {
	if err := e.writeProvisionedLedger(); err != nil {
		return err
	}
	if err := e.reconcileHiddenDesktopEntries(); err != nil {
		return err
	}
	if err := e.setDefaultBrowser("/usr/share/applications"); err != nil {
		return err
	}
	if err := e.setDefaultFileManager(); err != nil {
		return err
	}
	return e.writeDefaultRiceMarker()
}

func stepLoginShell(e *engine) error {
	if err := stepPreferences(e); err != nil {
		return err
	}
	// bash and zsh only read Ryoku's config through a loader line in the rc
	// file (fish's config is laid directly); without it a kept or chosen bash
	// or zsh opens bare: no fastfetch, prompt or ~/.local/bin on PATH.
	hub := e.ryokuTool("ryoku-hub")
	if hub == "" {
		hub = "ryoku-hub"
	}
	if err := e.cmd("", nil, hub, "shell", "loaders", e.p.shell); err != nil {
		return err
	}
	path := loginShellPath[e.p.shell]
	if filepath.Clean(e.f.userShell) == path {
		e.say(i18n.Tf("%s is already your login shell", path))
		return nil
	}
	if err := e.sudo("usermod", "-s", path, e.f.username); err != nil {
		return err
	}
	if e.f.userShell != "" {
		e.recordRestore("sudo usermod -s " + e.f.userShell + " " + e.f.username)
	}
	return nil
}

func stepOptionalDownloads(e *engine) error {
	ids := e.p.choiceEdition().SelectedDownloads(e.p.componentSelections())
	if len(ids) == 0 {
		return nil
	}
	script := filepath.Join(e.payload, "installation/installerplan/install-downloads.sh")
	return e.cmd("", nil, "bash", append([]string{script}, ids...)...)
}

func stepDoctor(e *engine) error {
	// doctor converges snapper (btrfs only), NVIDIA modeset, greeter perms,
	// session components. findings are advice, not failure.
	ryoku := e.ryokuBin()
	if ryoku == "" {
		ryoku = "ryoku"
	}
	if err := e.cmd("", nil, ryoku, "doctor"); err != nil {
		e.say(i18n.T("note: ryoku doctor reported findings (see above); the install itself is done"))
	}
	return nil
}

func runRunitSessionCheck(host string) ([]string, error) {
	out, err := exec.Command(host, "session", "check").CombinedOutput()
	if err == nil {
		return nil, nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, detail)
	}
	var findings []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			findings = append(findings, line)
		}
	}
	if len(findings) == 0 {
		return nil, errors.New(i18n.T("session check reported a problem without details"))
	}
	return findings, nil
}

func voidRepoIsConfigured(e *engine) bool {
	_, want, _ := voidRepository(e.ref)
	for _, path := range []string{voidRepoConfig, voidSystemRepo} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok && strings.TrimSpace(key) == "repository" {
				return strings.TrimSpace(value) == want
			}
		}
		if path == voidRepoConfig {
			return false
		}
	}
	return false
}

func voidKeysAreTrusted(e *engine) bool {
	plists, err := voidKeyPlists(e)
	if err != nil || len(plists) == 0 {
		return false
	}
	for _, plist := range plists {
		if _, err := os.Stat(filepath.Join(voidTrustedKeyDir, filepath.Base(plist))); err != nil {
			return false
		}
	}
	return true
}

func fedoraRepoIsConfigured(e *engine) bool {
	_, repository := fedoraRepository(e.ref)
	data, err := os.ReadFile(fedoraRepoConfigPath())
	return err == nil && string(data) == fedoraRepoContent(repository)
}

func fedoraKeyIsPresent() bool {
	info, err := os.Stat(fedoraKeyPath)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func stepVerify(e *engine) error {
	if e.dry {
		switch e.d().id {
		case "void":
			e.say(i18n.T("DRYRUN: verify Ryoku XBPS repo, trusted key, ryoku-desktop packages, Turnstile, and the selected compositor session"))
		case "fedora":
			e.say(i18n.T("DRYRUN: verify the Ryoku RPM repo and key, RPM packages, SDDM, and compositor session"))
		default:
			e.say(i18n.T("DRYRUN: verify [ryoku] repo, packages, session files"))
		}
		return nil
	}
	var bad []string
	check := func(ok bool, what string) {
		if ok {
			e.say(gCheck + " " + what)
		} else {
			bad = append(bad, what)
			e.say(gBad + " " + what)
		}
	}
	if e.d().fromSource {
		check(e.ryokuBin() != "", i18n.T("ryoku CLI built and installed"))
		_, err := os.Stat(filepath.Join(e.f.homeDir, ".local/bin/ryoku-shell"))
		check(err == nil, i18n.T("ryoku-shell daemon built"))
	} else if e.d().id == "void" {
		check(voidRepoIsConfigured(e), i18n.T("Ryoku XBPS repository configured"))
		check(voidKeysAreTrusted(e), i18n.T("Ryoku XBPS signing key trusted"))
		check(e.d().installedPkg("ryoku-keyring"), i18n.T("ryoku-keyring installed through XBPS"))
		check(e.d().installedPkg("ryoku-desktop"), i18n.T("ryoku-desktop installed through XBPS"))
		check(e.d().installedPkg(wm.VariantPackage(e.p.compositor)), i18n.Tf("%s installed through XBPS", wm.VariantPackage(e.p.compositor)))
		check(has("ryoku"), i18n.T("ryoku CLI on PATH"))
		st, err := os.Stat("/usr/share/ryoku/config")
		check(err == nil && st.IsDir(), i18n.T("base config tree at /usr/share/ryoku/config"))
	} else if e.d().id == "fedora" {
		check(fedoraRepoIsConfigured(e), i18n.T("Ryoku RPM repository configured"))
		check(fedoraKeyIsPresent(), i18n.T("Ryoku RPM signing key installed"))
		check(e.d().installedPkg("ryoku"), i18n.T("ryoku installed through RPM"))
		check(e.d().installedPkg("ryoku-desktop"), i18n.T("ryoku-desktop installed through RPM"))
		check(e.d().installedPkg("ryoku-desktop-"+e.p.compositor), i18n.Tf("ryoku-desktop-%s installed through RPM", e.p.compositor))
		check(has("ryoku"), i18n.T("ryoku CLI on PATH"))
		st, err := os.Stat("/usr/share/ryoku/config")
		check(err == nil && st.IsDir(), i18n.T("base config tree at /usr/share/ryoku/config"))
		theme, err := os.Stat("/usr/share/sddm/themes/ryoku")
		check(err == nil && theme.IsDir(), i18n.T("Ryoku SDDM session assets installed"))
	} else {
		conf, _ := os.ReadFile("/etc/pacman.conf")
		check(strings.Contains(string(conf), "[ryoku]"), i18n.T("[ryoku] repository in /etc/pacman.conf"))
		check(pacmanHas("ryoku-keyring"), i18n.T("ryoku-keyring package installed"))
		check(pacmanHas("ryoku-desktop"), i18n.T("ryoku-desktop package installed"))
		check(has("ryoku"), i18n.T("ryoku CLI on PATH"))
		st, err := os.Stat("/usr/share/ryoku/config")
		check(err == nil && st.IsDir(), i18n.T("base config tree at /usr/share/ryoku/config"))
	}
	var err error
	cdir := wm.ConfigDir(e.p.compositor)
	_, err = os.Stat(filepath.Join(e.f.homeDir, ".config", cdir))
	check(err == nil, i18n.Tf("%s config materialized in ~/.config/%s", e.p.compositor, cdir))
	_, err = os.Stat(compositorWaylandSessionPath(e.p.compositor))
	check(err == nil, i18n.Tf("%s wayland session registered", e.p.compositor))
	// caps, not state: this runs before the new session is up, and caps answers
	// without a live compositor (state would falsely fail here).
	check(e.providerAnswers(), i18n.T("window-manager provider responds"))
	if e.p.switchDM {
		if e.usesRunit() {
			check(runitServiceEnabled("sddm"), i18n.T("sddm runit service enabled"))
		} else {
			check(unitEnabled("system", "sddm.service"), i18n.T("sddm.service enabled"))
		}
	}
	if e.usesRunit() {
		host := e.ryokuTool("ryoku-host")
		if host == "" {
			host = "ryoku-host"
		}
		findings, sessionErr := runRunitSessionCheck(host)
		switch {
		case sessionErr != nil:
			check(false, i18n.Tf("Turnstile and session bus check failed: %v", sessionErr))
		case len(findings) == 0:
			check(true, i18n.T("Turnstile and the session bus are set up"))
		default:
			for _, finding := range findings {
				check(false, finding)
			}
		}
	}
	if e.p.switchDM && e.p.greeter {
		if theme := effectiveSDDMTheme(); theme != "" && theme != "ryoku" {
			e.say(gWarn + " " + i18n.Tf("SDDM still selects greeter theme %s; check /etc/sddm.conf and its drop-ins", theme))
		}
	}
	if e.d().id != "fedora" && e.f.hasNvidia && e.f.secureBoot && !e.p.nvidia {
		e.say(gWarn + " " + i18n.T("Secure Boot is on, so the proprietary NVIDIA driver was skipped: unsigned DKMS modules are rejected at boot."))
		e.say(i18n.T("To switch later, disable Secure Boot in firmware or sign the kernel and modules (sbctl), then re-run this installer."))
	}
	// matugen is a hard ryoku-desktop depend on Arch, so a miss means the desktop
	// set install is broken. Debian does not package it: warn instead of failing.
	if e.d().local("matugen") == "" {
		if !has("matugen") {
			e.say(gWarn + " " + i18n.T("matugen is not packaged here: wallpaper palettes stay at their defaults"))
		}
	} else {
		check(has("matugen"), i18n.T("matugen palette generator (colors follow the wallpaper)"))
	}
	if e.ryokuTool("ryogami") == "" {
		e.say(gWarn + " " + i18n.T("ryogami missing: the wallpaper will not paint until it installs (ryoku doctor retries it)"))
	}
	if e.p.devtools || e.d().fromSource {
		check(has("go"), i18n.T("go toolchain on PATH (ryoku recovery rebuilds from source)"))
	} else if e.d().id == "arch" {
		e.say(gWarn + " " + i18n.T("developer toolchain skipped: ryoku recovery needs go; install with: sudo pacman -S go"))
	}
	if e.p.omarchy {
		conf2, _ := os.ReadFile("/etc/pacman.conf")
		if omarchyStanzaRe.Match(conf2) {
			e.say(gWarn + " " + i18n.T("the [omarchy] repository is still in /etc/pacman.conf"))
		}
	}
	// last, so nothing installed above can add a kernel behind it.
	if bare, err := kernelsWithoutInitramfs("/", e.d().id, has, sudoPathExists); err != nil {
		check(false, i18n.Tf("could not check that every kernel has its initramfs: %v", err))
	} else {
		made, failed := buildBareInitramfs(bare, e.sudo, sudoPathExists)
		for _, k := range made {
			e.say(gWarn + " " + i18n.Tf("kernel %s had no initramfs; built %s", k.version, k.image))
		}
		for _, k := range failed {
			check(false, i18n.Tf("kernel %s cannot boot: it has no initramfs. Do not reboot; run `sudo %s`, then this installer again", k.version, strings.Join(k.build, " ")))
		}
		if len(failed) == 0 {
			e.say(gCheck + " " + i18n.T("every installed kernel has its initramfs"))
		}
	}
	if len(bad) > 0 {
		return errors.New(i18n.Tf("%d check(s) failed: %s", len(bad), strings.Join(bad, "; ")))
	}
	e.say(i18n.T("all checks passed"))
	return nil
}

// ---- fs helpers ----

// unlinkConfig puts a real copy in the place of every link at or under path.
// Configs laid through a link would land in a person's dotfiles repo.
func unlinkConfig(path string, files bool, above []string) error {
	tmp := path + ".ryoku-tmp"
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		_ = os.Rename(tmp, path) // a run that stopped between the two steps below
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil // nothing there, or a link to nowhere
	}
	info, err := os.Stat(target)
	if err != nil || slices.Contains(above, target) || !info.IsDir() && !(files && info.Mode().IsRegular()) {
		return err
	}
	if fi, err := os.Lstat(path); err != nil {
		return err
	} else if fi.Mode()&os.ModeSymlink != 0 {
		dir, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil || strings.HasPrefix(dir+"/", strings.TrimSuffix(target, "/")+"/") {
			return err // a link to a folder it lies in: a copy would never end
		}
		if err := os.RemoveAll(tmp); err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := copyTree(target, tmp); err != nil {
			return err
		}
		if info.IsDir() {
			if err := ownCopy(target, tmp); err != nil {
				return err
			}
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	if !info.IsDir() {
		return nil
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, ent := range ents {
		if ent.IsDir() || ent.Type()&os.ModeSymlink != 0 {
			if err := unlinkConfig(filepath.Join(path, ent.Name()), files, append(slices.Clone(above), target)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownCopy makes the copy of a linked folder writable, as the store of a config
// manager is not, and keeps relative links that led out of src working.
func ownCopy(src, dst string) error {
	return filepath.WalkDir(dst, func(path string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() && err == nil {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			return os.Chmod(path, fi.Mode().Perm()|0o700)
		}
		if err != nil || d.Type()&os.ModeSymlink == 0 {
			return err
		}
		to, err := os.Readlink(path)
		if err != nil || filepath.IsAbs(to) {
			return err
		}
		rel, _ := filepath.Rel(dst, filepath.Dir(path))
		to = filepath.Join(src, rel, to)
		if strings.HasPrefix(to, src+"/") {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.Symlink(to, path)
	})
}

func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		tgt, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(tgt, dst)
	case info.IsDir():
		if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, ent := range ents {
			if err := copyTree(filepath.Join(src, ent.Name()), filepath.Join(dst, ent.Name())); err != nil {
				return err
			}
		}
		if info.Mode().Perm()&0o700 != 0o700 {
			return os.Chmod(dst, info.Mode().Perm())
		}
		return nil
	case !info.Mode().IsRegular():
		return nil // a pipe or socket holds nothing, and opening a pipe waits forever
	default:
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	}
}

// seedPath copies src to dst. dirs merge without overwriting when ifAbsent
// (user wallpapers win); files honor ifAbsent per file.
func seedPath(src, dst string, dir, ifAbsent bool) error {
	if !dir {
		if ifAbsent {
			if _, err := os.Lstat(dst); err == nil {
				return nil
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return copyTree(src, dst)
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, ent := range ents {
		s, d := filepath.Join(src, ent.Name()), filepath.Join(dst, ent.Name())
		if ifAbsent {
			if _, err := os.Lstat(d); err == nil {
				continue
			}
		} else if !ent.IsDir() {
			os.Remove(d)
		}
		if err := copyTree(s, d); err != nil {
			return err
		}
	}
	return nil
}
