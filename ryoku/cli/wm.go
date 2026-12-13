package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ryoku-cli/internal/doctor"
	"ryoku-cli/internal/sys"
	"ryoku-cli/internal/updater"

	i18n "ryoku-i18n"
	wm "ryoku-wm"
)

// cmdWm is the neutral front door to the window-manager provider: what is running
// (status), whether a plugin's foreign interfaces are served (compat), where the
// config lives (config), dispatch an action from a script (act), print the
// provider's session entry (session), and switch compositors as a reversible
// package op (use).
func cmdWm(args []string) {
	if len(args) == 0 {
		wmUsage()
		os.Exit(2)
	}
	switch args[0] {
	case "status":
		cmdWmStatus()
	case "caps":
		cmdWmCaps()
	case "compat":
		cmdWmCompat(args[1:])
	case "state":
		cmdWmState()
	case "watch":
		cmdWmWatch(args[1:])
	case "outputs":
		cmdWmOutputs(args[1:])
	case "act":
		cmdWmAct(args[1:])
	case "session":
		cmdWmSession()
	case "nest":
		cmdWmNest(args[1:])
	case "handles":
		cmdWmHandles()
	case "config":
		cmdWmConfig(args[1:])
	case "reset-paths":
		cmdWmResetPaths()
	case "use":
		cmdWmUse(args[1:])
	case "locks":
		cmdWmLocks()
	default:
		die("unknown wm command: %s", args[0])
	}
}

func wmUsage() {
	fmt.Print(i18n.T("Usage: ryoku wm <command>\n\n  status            print the detected provider, its capabilities and workspace model\n  caps              print the active provider's capability manifest (JSON)\n  compat <dir>      check a plugin directory against the active provider (JSON)\n  state             print the active provider's current state (JSON)\n  config [name]     print a provider's config dir and the files it owns (JSON)\n  reset-paths       print the config files a factory reset clears (one path per line)\n  handles           print the session IPC handle variables (one per line)\n  use <name>        preview and switch to another compositor (installs its package)\n  act <id> [args]   dispatch a window-manager action through the provider\n  session           print the provider's wayland-session desktop entry\n"))
	fmt.Print(i18n.T("  use <name> --upgrade  allow a system update if needed to install the compositor\n"))
	fmt.Print(i18n.T("  outputs <file>    apply and persist a neutral output layout (JSON)\n"))
	fmt.Print(i18n.T("  nest <dir> <w>x<h> run a hidden session of the compositor, a screen for a program\n"))
	// added after the usage text was translated; a separate string keeps the existing translations matching
	fmt.Print(i18n.T("  watch <kind>...   stream state frames as JSON when outputs, workspaces, ... change\n"))
	fmt.Print(i18n.T("  locks             print each keyboard's Caps and Num Lock flags (JSON)\n"))
}

func cmdWmStatus() {
	c := wm.Open()
	d := c.Detection()
	name := d.Name
	if name == "" {
		name = i18n.T("(none)")
	}
	fmt.Printf(i18n.T("Provider: %s\n"), name)
	fmt.Printf(i18n.T("Live: %t\n"), d.Live)
	fmt.Printf(i18n.T("Source: %s\n"), d.Source)
	caps, err := c.Caps()
	if err != nil {
		fmt.Printf(i18n.T("Capabilities: unavailable (%v)\n"), err)
		return
	}
	if caps.Version != "" {
		fmt.Printf(i18n.T("Version: %s\n"), caps.Version)
	}
	fmt.Printf(i18n.T("Workspace model: %s\n"), caps.WorkspaceModel)
	supports := make([]string, 0, len(caps.Supports))
	for _, capability := range caps.Supports {
		supports = append(supports, string(capability))
	}
	sort.Strings(supports)
	fmt.Printf(i18n.T("Capabilities: %s\n"), strings.Join(supports, ", "))
	fmt.Printf(i18n.T("Setting domains: %s\n"), strings.Join(caps.SettingDomains, ", "))
}

// cmdWmCaps prints the active provider's capability manifest as indented JSON,
// so a script (ryoku-cmd-nightlight) reads nightLightProcess and the rest
// through one verb instead of probing the provider a second way.
func cmdWmCaps() {
	caps, err := wm.Open().Caps()
	if err != nil {
		die("%v", err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(caps); err != nil {
		die("%v", err)
	}
}

func cmdWmCompat(args []string) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		die("usage: ryoku wm compat <plugin-dir>")
	}
	result, err := wm.Open().Compatibility(args[0])
	if err != nil {
		die("%v", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		die("%v", err)
	}
}

// cmdWmState exposes the provider snapshot to compositor-neutral system
// helpers that need readback before changing an output.
func cmdWmState() {
	ctx, cancel := wmCallContext()
	defer cancel()
	state, err := wm.Open().StateContext(ctx)
	if err != nil {
		die("%v", err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(state); err != nil {
		die("%v", err)
	}
}

// cmdWmLocks prints the provider's keyboard lock flags. The shell reads this
// on a lock-key press. A provider with no such readout fails, and the shell
// shows nothing.
func cmdWmLocks() {
	out, err := wm.Open().Locks()
	if err != nil {
		die("%v", err)
	}
	if len(out) == 0 || out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	if _, err := os.Stdout.Write(out); err != nil {
		die("%v", err)
	}
}

// cmdWmWatch streams the provider's state frames as newline-delimited JSON for
// the kinds named (outputs, workspaces, focus, ...). It blocks until the stream
// ends, so a caller reacts to events instead of polling.
func cmdWmWatch(args []string) {
	kinds := make([]wm.FrameKind, 0, len(args))
	for _, a := range args {
		kinds = append(kinds, wm.FrameKind(a))
	}
	enc := json.NewEncoder(os.Stdout)
	err := wm.Open().WatchKinds(context.Background(), kinds, func(f wm.Frame) {
		if encErr := enc.Encode(f); encErr != nil {
			os.Exit(1)
		}
	})
	if err != nil {
		die("%v", err)
	}
}

// cmdWmOutputs applies the same neutral output document used by the display
// editor, so compatibility helpers never need to detect or invoke a provider.
func cmdWmOutputs(args []string) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		die("usage: ryoku wm outputs <layout.json>")
	}
	report, err := wm.Open().ApplyOutputs(args[0])
	if err != nil {
		die("%v", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		die("%v", err)
	}
}

func wmCallContext() (context.Context, context.CancelFunc) {
	raw := strings.TrimSpace(os.Getenv("RYOKU_WM_CALL_TIMEOUT"))
	if raw == "" {
		return context.WithCancel(context.Background())
	}
	limit, err := time.ParseDuration(raw)
	if err != nil || limit <= 0 {
		die("invalid RYOKU_WM_CALL_TIMEOUT %q", raw)
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), limit)
}

// cmdWmAct dispatches an action and maps the two seam errors to distinct exit
// codes so a caller (a keybind, lock.sh) can tell "no compositor" from "this
// compositor cannot". Quiet on success: it runs on the idle and lock paths.
func cmdWmAct(args []string) {
	if len(args) == 0 {
		die("usage: ryoku wm act <action> [args...]")
	}
	// Actions that answer with a value (input.touchpad status prints on|off)
	// reach stdout; silent actions return an empty string.
	ctx, cancel := wmCallContext()
	defer cancel()
	out, err := wm.Open().ActOutputContext(ctx, wm.Action(args[0]), args[1:]...)
	if err == nil {
		if out != "" {
			fmt.Fprintln(os.Stdout, out)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "ryoku: %v\n", err)
	switch {
	case errors.Is(err, wm.ErrNoProvider):
		os.Exit(3)
	case errors.Is(err, wm.ErrUnsupported):
		os.Exit(4)
	}
	os.Exit(1)
}

// cmdWmNest becomes the provider's nest verb: a hidden session of the running
// compositor for a program that needs a screen of its own. Exec rather than a
// child, so the caller's signals and stdin reach the provider directly.
func cmdWmNest(args []string) {
	if len(args) != 2 {
		die("usage: ryoku wm nest <dir> <width>x<height>")
	}
	w, h, ok := strings.Cut(args[1], "x")
	width, widthErr := strconv.Atoi(w)
	height, heightErr := strconv.Atoi(h)
	if !ok || widthErr != nil || heightErr != nil {
		die("usage: ryoku wm nest <dir> <width>x<height>")
	}
	ctx, cancel := wmCallContext()
	argv, err := wm.Open().NestArgv(ctx, args[0], width, height)
	cancel()
	if err != nil {
		die("%v", err)
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		die("%v", err)
	}
	die("%v", syscall.Exec(path, argv, os.Environ()))
}

// cmdWmSession writes the provider's wayland-session desktop entry verbatim, and
// nothing else, so sddm/setup can redirect it straight into a file.
func cmdWmSession() {
	out, err := wm.Open().Session()
	if err != nil {
		die("%v", err)
	}
	os.Stdout.Write(out)
}

// cmdWmHandles prints the environment variables a compositor session carries
// as its live IPC handle, one per line: the names come from the seam so the
// login cutover clears exactly the handles a session can hold, never a copy of
// the list.
func cmdWmHandles() {
	for _, name := range wm.SessionHandles() {
		fmt.Println(name)
	}
}

// cmdWmConfig prints where a provider's config lives and which files belong to
// whom, as JSON for a script to read. The mapping already exists once in the
// seam (ryoku/wm/detect.go); exposing it here is what keeps deploy.sh and any
// other tool from keeping a second copy of a per-compositor file list.
func cmdWmConfig(args []string) {
	name := wm.Detect().Name
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		name = args[0]
	}
	if name == "" {
		die(i18n.T("no window manager detected; name one: %s"), strings.Join(wm.AllProviders(), ", "))
	}
	// A query, not an offer: deploy and delivery ask for every provider the
	// seam knows, offered or not, or an experimental tree is never laid and
	// its session starts on the compositor's built-in defaults. Offering a
	// switch stays gated in cmdWmUse.
	if !knownAllProvider(name) {
		die("unknown compositor %q; known: %s", name, strings.Join(wm.AllProviders(), ", "))
	}
	// Generated files come from the provider, which is the only thing that knows
	// what its apply authors; empty when that provider is not installed.
	generated := []string{}
	if caps, err := wm.OpenNamed(name).Caps(); err == nil {
		generated = caps.GeneratedFiles
	}
	payload := struct {
		Name      string   `json:"name"`
		Dir       string   `json:"dir"`
		Seeds     []string `json:"seeds"`
		UserOwned []string `json:"userOwned"`
		Generated []string `json:"generated"`
	}{
		Name:      name,
		Dir:       wm.ConfigDir(name),
		Seeds:     wm.ConfigSeeds(name),
		UserOwned: wm.ConfigUserOwned(name),
		Generated: generated,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		die("%v", err)
	}
}

// cmdWmResetPaths prints, one path per line relative to ~/.config, the config
// files a factory reset clears for every provider the tree carries: each one's
// generated config and hand-edit files, never the per-machine seeds a reset
// keeps. Recovery reads this instead of hardcoding a compositor's file names, so
// the list stays in the seam. Pure Go on purpose: it answers with no compositor
// running and no provider binary built, which is what lets the rescue clear a
// box whose desktop is down.
func cmdWmResetPaths() {
	seen := map[string]bool{}
	var paths []string
	// Every provider the tree carries, offered or not, or a reset leaves an
	// experimental tree's generated files behind.
	for _, name := range wm.AllProviders() {
		for _, rel := range wm.ResetPaths(name) {
			if rel == "" || seen[rel] {
				continue
			}
			seen[rel] = true
			paths = append(paths, rel)
		}
	}
	sort.Strings(paths)
	for _, rel := range paths {
		fmt.Println(rel)
	}
}

func cmdWmUse(args []string) {
	keepPrevious, allowUpgrade := true, false
	var rest []string
	for _, a := range args {
		switch a {
		case "--upgrade":
			allowUpgrade = true
		case "--remove-previous":
			keepPrevious = false
		case "--keep-previous":
			keepPrevious = true
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 1 {
		die("usage: ryoku wm use <name> [--keep-previous|--remove-previous] [--upgrade]")
	}
	name := rest[0]
	if !knownProvider(name) {
		die("unknown compositor %q; known: %s", name, strings.Join(wm.Providers(), ", "))
	}
	detection := wm.Detect()
	active := ""
	if detection.Live {
		active = detection.Name
	}
	if name == active {
		fmt.Printf(i18n.T("%s is already the compositor.\n"), name)
		return
	}
	pkg := wm.VariantPackage(name)
	deployed := deployedProvider(name)
	plan, err := wmSwitchPlan(name, deployed, allowUpgrade)
	if err != nil {
		die("%v", err)
	}
	store := filepath.Join(sys.ConfigHome(), "ryoku", "desktop.json")

	// A dry run, not an apply: asking the target what it cannot honour must not
	// author its config as a side effect. Best-effort, since the provider may
	// not be installed yet.
	report, applyErr := wm.OpenNamed(name).DryRun(store)
	printWmSwitchPreview(name, active, store, report, applyErr)

	// The keep-or-remove tradeoff in the terms that are actually true: what
	// leaving the active compositor reclaims, or that there is nothing to remove.
	printWmPreviousChoice(active, name, keepPrevious)

	// A checkout box runs deployed trees, so switching to one installs nothing;
	// picking the session at the greeter is the whole move. A package box installs
	// the target first through the host package seam so the native package manager
	// and its snapshot hooks handle the switch.
	if deployed {
		// A checkout box runs deployed trees, so the switch installs no package,
		// but the leaf scripts (ryoku-monitor and friends) the target's config
		// and autostart call by bare name live in ~/.local/bin, and deploy.sh
		// lays only the LIVE provider's. Switching to a compositor whose scripts
		// an earlier deploy deleted would leave the next session's bare-name
		// calls falling through PATH to whatever stale copy sits there (or to
		// nothing). Lay the target's current scripts before declaring it ready.
		if err := syncLeafScripts(name); err != nil {
			die(i18n.T("switched to %s but could not lay its desktop scripts (%v); run `ryoku deploy` before logging out"), name, err)
		}
		fmt.Printf(i18n.T("%s is ready. Log out and pick %s at the greeter.\n"), name, name)
	} else {
		// A compositor packaged in a third-party repository (Terra nightlies
		// on Fedora, UniversalRepository on Void) needs that repository
		// enabled before the transaction can resolve it. Arch/extra and the
		// distro repos need nothing.
		if source := wm.CompositorPackageSource(name); source.Repo != "" {
			if err := sys.Sudo("ryoku-host", "repo", "enable", source.Repo); err != nil {
				die(i18n.T("could not enable the %s repository for %s: %v"), source.Description, name, err)
			}
		}
		// A failed package transaction must never remove the active desktop.
		if err := sys.Sudo(wmSwitchInstallArgs(pkg, plan)...); err != nil {
			die(i18n.T("could not install %s: %v"), pkg, err)
		}
		if !packageInstalled(pkg) {
			die(i18n.T("The package manager did not install %s."), pkg)
		}
	}

	// The switch is not complete until the target's config is laid down. A package
	// install writes nothing into ~/.config, so a switch that stopped at the
	// package left the next login on a bare compositor (no keybinds, no shell, a
	// grey desktop) until an update happened to materialize it. Runs after the
	// install, so the base carries the target's tree, and before any removal, so a
	// refusal there still leaves a working desktop. A checkout box deploys its own
	// trees and has no packaged base to lay.
	if sys.Exists(sys.BaseConfigDir()) {
		if err := laySwitchConfig(); err != nil {
			die(i18n.T("installed %s but could not lay its config down (%v); run `ryoku materialize` before logging out"), pkg, err)
		}
	}
	if !deployed && !deployedProvider(name) {
		die(i18n.T("Installed %s, but the session is not ready. Run `ryoku doctor` before logging out."), pkg)
	}
	if !deployed {
		fmt.Printf(i18n.T("%s is ready. Log out and pick %s at the greeter.\n"), name, name)
	}

	// Removing the outgoing compositor's packages is a second transaction on
	// purpose: the switch is complete once the target is ready, so a refusal or
	// failure here leaves a working desktop rather than a half-switched one. It
	// runs whether the target came from a package or a checkout.
	if !keepPrevious && active != "" && active != name {
		removePreviousCompositor(active, name)
	}
}

// laySwitchConfig brings the target desktop up as a desktop: materialize lays
// the shipped tree, the doctor reconciles the rest (session target, portal
// routing, wallpaper). Running `ryoku doctor` by hand was the switch's own gap.
func laySwitchConfig() error {
	if err := updater.Materialize(); err != nil {
		return err
	}
	if err := doctor.Run(nil); err != nil {
		// The tree is down, so the desktop comes up; a reconciler that could not
		// finish (a privileged fix with no terminal) is worth saying, not failing.
		fmt.Printf(i18n.T("  Some post-switch checks did not finish (%v); run `ryoku doctor` after logging in.\n"), err)
	}
	return nil
}

// deployedProvider reports whether a provider is usable without its package:
// its binary answers caps, its config tree exists, and its session is real:
// the compositor is installed and a greeter directory lists its session
// entry. All must hold: a checkout deploys the provider and lays the tree,
// but that alone cannot boot a session the greeter offers, and promising
// "log out and pick it" without them strands the user on the old desktop.
func deployedProvider(name string) bool {
	if _, err := wm.OpenNamed(name).Caps(); err != nil {
		return false
	}
	dir := wm.ConfigDir(name)
	if dir == "" {
		return false
	}
	if info, err := os.Stat(filepath.Join(sys.ConfigHome(), dir)); err != nil || !info.IsDir() {
		return false
	}
	return wm.SessionReady(name)
}

// syncLeafScripts lays a checkout box's target-compositor leaf scripts into
// ~/.local/bin so the next session's bare-name calls (ryoku-monitor from the
// display seam, ryoku-workspace from a keybind) resolve to the current copy
// instead of falling through PATH to a stale one. It is additive on purpose: the
// running session is still the outgoing compositor, so deleting its scripts here
// would break its keybinds before logout; deploy.sh and the package own pruning.
// It runs only on a genuine checkout (ResolveRepo): a packaged box ships these in
// /usr/bin, and dropping a copy in ~/.local/bin would shadow it, which is exactly
// the drift the dev-residue doctor heals. A provider with no scripts dir (niri)
// ships none and is a no-op.
func syncLeafScripts(name string) error {
	repo := sys.ResolveRepo()
	if repo == "" {
		return nil
	}
	src := filepath.Join(repo, wm.LeafScriptsDir(name))
	if !sys.Exists(src) {
		return nil
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	bindir := filepath.Join(sys.Home(), ".local", "bin")
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "ryoku-") {
			continue
		}
		if err := sys.CopyFile(filepath.Join(src, e.Name()), filepath.Join(bindir, e.Name())); err != nil {
			return fmt.Errorf("lay %s: %w", e.Name(), err)
		}
	}
	return nil
}

// printWmPreviousChoice states the tradeoff in the terms that are actually true:
// how many packages leaving the active compositor reclaims and how much space,
// or that nothing of it is installed to remove. The settings surviving either
// way is what makes a removal safe, and is stated by the preview above.
func printWmPreviousChoice(active, incoming string, keep bool) {
	if active == "" || active == incoming {
		return
	}
	rs, err := wm.Reclaim(active, incoming)
	if err != nil || !rs.Removable {
		fmt.Printf(i18n.T("  Nothing to remove: no installed %s packages can be reclaimed, so switching back costs nothing.\n"), active)
		return
	}
	if keep {
		fmt.Printf(i18n.T("  Keeping %s: switch back with no download, at the cost of %d packages (%s) staying on disk.\n"), active, rs.Count, humanSize(rs.Size))
		return
	}
	fmt.Printf(i18n.T("  Removing %s: frees %d packages (%s) and drops its session entry; switching back later reinstalls them.\n"), active, rs.Count, humanSize(rs.Size))
}

// removePreviousCompositor removes the outgoing compositor's packages after a
// switch to incoming, in one host package transaction over exactly the reviewed
// set, leaving its config tree and its wm.<name>.* settings alone so a switch
// back restores the desktop rather than a default one.
func removePreviousCompositor(active, incoming string) {
	rs, err := wm.Reclaim(active, incoming)
	if err != nil {
		fmt.Printf(i18n.T("Switched, but %s could not be measured for removal: %v\n"), active, err)
		return
	}
	if !rs.Removable {
		return // nothing installed to reclaim
	}
	if err := wm.VerifyRemoval(rs); err != nil {
		fmt.Printf(i18n.T("Switched, but %s was kept: %v\n"), active, err)
		return
	}
	rmArgs := append([]string{"ryoku-host", "pkg", "remove"}, rs.Targets...)
	if err := sys.Sudo(rmArgs...); err != nil {
		fmt.Printf(i18n.T("Switched, but %s could not be removed: %v\n"), active, err)
		return
	}
	fmt.Printf(i18n.T("Removed %s: reclaimed %d packages (%s).\n"), active, rs.Count, humanSize(rs.Size))
}

// humanSize names a byte count the way a package manager's removal summary does.
func humanSize(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%.2f MiB", float64(n)/(1<<20))
}

func knownProvider(name string) bool {
	for _, p := range wm.Providers() {
		if p == name {
			return true
		}
	}
	return false
}

// knownAllProvider reports whether the seam knows the name at all, offered
// or held back behind the experimental flag. Query verbs use it; the switch
// keeps knownProvider so an unoffered compositor is never proposed.
func knownAllProvider(name string) bool {
	for _, p := range wm.AllProviders() {
		if p == name {
			return true
		}
	}
	return false
}

func printWmSwitchPreview(name, active, store string, report wm.ApplyReport, applyErr error) {
	fmt.Printf(i18n.T("Preview: switch to %s\n"), name)
	if kb := storeKeybindCount(store); kb > 0 {
		fmt.Printf(i18n.T("  Keybinds: %d carry over unchanged (compositor-neutral).\n"), kb)
	}
	fmt.Print(i18n.T("  Settings: every desktop.* setting carries over; the target honours what it can.\n"))
	if source := wm.CompositorPackageSource(name); source.Description != "" {
		fmt.Printf(i18n.T("  The %s compositor itself comes from %s, not from Ryoku.\n"), name, source.Description)
	}
	switch {
	case applyErr != nil:
		fmt.Printf(i18n.T("  Unavailable features: install %s to preview the exact list.\n"), wm.VariantPackage(name))
	case len(report.Unhonored) == 0:
		fmt.Printf(i18n.T("  Unavailable features: none; %s honours every current setting.\n"), name)
	default:
		fmt.Printf(i18n.T("  Unavailable on %s:\n"), name)
		for _, u := range report.Unhonored {
			fmt.Printf("    - %s: %s\n", u.Key, u.Reason)
		}
	}
	if active != "" && active != name {
		fmt.Printf(i18n.T("  Your wm.%s.* settings stay in the store and return if you switch back.\n"), active)
	}
}

// storeKeybindCount counts the neutral keybinds in the store for the honest
// carry-over line; zero when the store or the field is absent.
func storeKeybindCount(store string) int {
	raw, err := os.ReadFile(store)
	if err != nil {
		return 0
	}
	var doc struct {
		Desktop struct {
			Keybinds       json.RawMessage `json:"keybinds"`
			KeybindRebinds json.RawMessage `json:"keybindRebinds"`
		} `json:"desktop"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return 0
	}
	return rawLen(doc.Desktop.Keybinds) + rawLen(doc.Desktop.KeybindRebinds)
}

// rawLen counts entries in a JSON array or object, or 0 for anything else.
func rawLen(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var arr []json.RawMessage
	if json.Unmarshal(raw, &arr) == nil {
		return len(arr)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		return len(obj)
	}
	return 0
}

// wmSwitchInstallArgs keeps the switch on the host package seam while preserving
// the switch-safe overwrite used by Arch's non-interactive transaction.
func wmSwitchInstallArgs(pkg string, plan wm.VariantInstall) []string {
	args := []string{"ryoku-host", "pkg", "install"}
	switch plan {
	case wm.VariantUpgrade:
		args = append(args, "--upgrade")
	case wm.VariantRefresh:
		args = append(args, "--refresh")
	}
	return append(args, "--overwrite", updater.RyokuOverwriteGlob, pkg)
}

// Recheck availability after the Hub preview. A newly stale index must not
// turn a confirmed single-package install into an unconfirmed system update.
func wmSwitchPlan(name string, deployed, allowUpgrade bool) (wm.VariantInstall, error) {
	if deployed {
		return wm.VariantUnavailable, nil
	}
	plan := wm.VariantInstallFor(name, false)
	if plan == wm.VariantUpgrade && !allowUpgrade {
		return plan, errors.New(i18n.Tf("Installing %s requires a system update. Review the switch again or run `ryoku wm use %s --upgrade`.", name, name))
	}
	if plan != wm.VariantUnavailable {
		return plan, nil
	}
	pkg := wm.VariantPackage(name)
	if reason := packageUnavailableReason(pkg); reason != "" {
		return plan, errors.New(i18n.Tf("cannot switch to %s: %s", name, reason))
	}
	return plan, errors.New(i18n.Tf("cannot switch to %s yet: %s is unavailable on this host", name, pkg))
}

func packageUnavailableReason(pkg string) string {
	out, err := sys.RunOut("ryoku-host", "pkg", "why", pkg)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// packageInstalled checks the result of the host transaction.
func packageInstalled(pkg string) bool {
	_, err := sys.RunOut("ryoku-host", "pkg", "installed", pkg)
	return err == nil
}
