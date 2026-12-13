package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/sys"
	"ryoku-cli/internal/updater"

	wm "ryoku-wm"
)

// swapMaterialize swaps the delivery for the test's own and restores it after.
func swapMaterialize(t *testing.T, fn func() error) {
	t.Helper()
	prev := materializeNow
	materializeNow = fn
	t.Cleanup(func() { materializeNow = prev })
}

// materializeComplete is the layout a healthy box performs: the real
// materialize, then each laid tree's generated config authored from its
// provider. The provider binaries are a packaged-box dependency, so a unit
// test must not need them on PATH; writing the files here is the same bytes
// a login's apply leaves behind.
func materializeComplete() func() error {
	return func() error {
		if err := updater.Materialize(); err != nil {
			return err
		}
		for _, name := range wm.AllProviders() {
			dir := wm.ConfigDir(name)
			if dir == "" || !sys.Exists(filepath.Join(sys.ConfigHome(), dir)) {
				continue
			}
			for _, rel := range wm.GeneratedConfig(name) {
				d, _, ok := strings.Cut(rel, "/")
				if !ok || d != dir {
					continue
				}
				if err := os.MkdirAll(filepath.Dir(filepath.Join(sys.ConfigHome(), rel)), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(sys.ConfigHome(), rel), []byte("// rendered\n"), 0o644); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

// swapSessionLive declares the session live without a live compositor.
func swapSessionLive(t *testing.T, live bool) {
	t.Helper()
	prev := sessionLive
	sessionLive = func() bool { return live }
	t.Cleanup(func() { sessionLive = prev })
}

// swapStartSession keeps a test from restarting the desktop it runs on.
func swapStartSession(t *testing.T, fn func() error) {
	t.Helper()
	prev := startSession
	startSession = fn
	t.Cleanup(func() { startSession = prev })
}

// The reconciler must notice a compositor whose Ryoku tree is not laid down -- a
// package install leaves it bare, and a switch to the other compositor used to
// prune it -- lay it with the same materialize the installer runs, and start a
// live session that already booted without it.

// configTreeFixture: a packaged base that ships the given provider trees, and an
// empty ~/.config, i.e. a box right after `pacman -S`.
func configTreeFixture(t *testing.T, providers ...string) (home, base string) {
	t.Helper()
	home, base = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("RYOKU_CONFIG_BASE", base)
	t.Setenv("RYOKU_SHARE_ROOT", t.TempDir())
	t.Setenv("XDG_PICTURES_DIR", "")
	// RYOKU_WM is the seam's own declaration and outranks a live socket in the
	// environment (a developer's session), so each test names the one it means.
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	for _, name := range providers {
		entry := wm.ConfigEntry(name)
		if entry == "" {
			t.Fatalf("no config entry point for %q", name)
		}
		full := filepath.Join(base, entry)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("-- shipped\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home, base
}

func laidDown(home, entry string) bool {
	_, err := os.Stat(filepath.Join(home, ".config", entry))
	return err == nil
}

// A checkout box has no packaged base: nothing to compare, nothing to nag about.
func TestReconcileConfigTreeOnACheckoutBoxIsOK(t *testing.T) {
	home, _ := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("RYOKU_CONFIG_BASE", filepath.Join(home, "no-such-base"))
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	called := false
	swapMaterialize(t, func() error { called = true; return nil })

	if r := reconcileConfigTree(false); r.status != recOK {
		t.Fatalf("status=%s detail=%q, want ok", r.status.label(), r.detail)
	}
	if called {
		t.Fatal("a box with no packaged base must not materialize")
	}
}

// The reported case: a package install, then a session on a bare compositor. The
// check names the live compositor first, and the fix lays the tree and brings the
// session up.
func TestReconcileConfigTreeBareLiveSessionIsFixed(t *testing.T) {
	home, _ := configTreeFixture(t, wm.ProviderNiri, wm.ProviderHyprland)
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	restarts := 0
	swapMaterialize(t, materializeComplete())
	swapStartSession(t, func() error { restarts++; return nil })
	swapSessionLive(t, true)

	r := reconcileConfigTree(true)
	if r.status != recWouldFix {
		t.Fatalf("check: status=%s detail=%q, want would-fix", r.status.label(), r.detail)
	}
	if !strings.Contains(r.detail, "niri") || !strings.Contains(r.detail, "hyprland") {
		t.Errorf("check detail should name both trees, got %q", r.detail)
	}
	if laidDown(home, "niri/config.kdl") {
		t.Fatal("check-only must not write")
	}

	if r := reconcileConfigTree(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	if !laidDown(home, "niri/config.kdl") || !laidDown(home, "hypr/hyprland.lua") {
		t.Fatal("both installed trees should be laid down")
	}
	if restarts != 1 {
		t.Fatalf("a live bare session should be brought up once, got %d", restarts)
	}
}

func TestReconcileConfigTreeReportsGuardedSessionStartFailure(t *testing.T) {
	_, _ = configTreeFixture(t, wm.ProviderNiri)
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	swapMaterialize(t, materializeComplete())
	swapStartSession(t, func() error { return errors.New("sleep guard unavailable") })
	swapSessionLive(t, true)

	r := reconcileConfigTree(false)
	if r.status != recFailed {
		t.Fatalf("status=%s detail=%q, want failed", r.status.label(), r.detail)
	}
	if !strings.Contains(r.detail, "sleep guard unavailable") {
		t.Fatalf("failure detail did not preserve startup error: %q", r.detail)
	}
}

// Only the switched-away tree is missing: heal it, and leave the live session
// alone (its shell is running).
func TestReconcileConfigTreeHealsTheSwitchedAwayTreeOnly(t *testing.T) {
	home, base := configTreeFixture(t, wm.ProviderNiri, wm.ProviderHyprland)
	t.Setenv("RYOKU_WM", wm.ProviderHyprland)
	if err := os.MkdirAll(filepath.Join(home, ".config", "hypr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "hypr", "hyprland.lua"), []byte("-- live tree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, leaf := range []string{"settings.lua", "rebinds.lua"} {
		if err := os.WriteFile(filepath.Join(home, ".config", "hypr", leaf), []byte("-- generated\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(base, "niri"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "niri", "config.kdl"), []byte("-- shipped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	restarts := 0
	swapMaterialize(t, materializeComplete())
	swapStartSession(t, func() error { restarts++; return nil })
	swapSessionLive(t, true)

	r := reconcileConfigTree(true)
	if r.status != recWouldFix || !strings.Contains(r.detail, "switching back") {
		t.Fatalf("check: status=%s detail=%q, want would-fix naming the switch-back case", r.status.label(), r.detail)
	}
	if r := reconcileConfigTree(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	if !laidDown(home, "niri/config.kdl") {
		t.Fatal("the switched-away tree should be laid down")
	}
	if restarts != 0 {
		t.Fatal("a live session with its tree in place must not be restarted")
	}
}

// A desktop whose package is not installed is not nagged about: there is no tree
// to lay and the seam knows it.
func TestReconcileConfigTreeIgnoresAnUninstalledDesktop(t *testing.T) {
	configTreeFixture(t, wm.ProviderNiri) // hyprland's variant is not installed
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	swapMaterialize(t, materializeComplete())
	swapStartSession(t, func() error { return nil })

	r := reconcileConfigTree(false)
	if r.status != recFixed {
		t.Fatalf("status=%s detail=%q, want fixed (niri only)", r.status.label(), r.detail)
	}
	if strings.Contains(r.detail, "hyprland") {
		t.Fatalf("an uninstalled desktop must not be named, got %q", r.detail)
	}
}

func TestReconcileConfigTreeSkipsEmptyInactivePackageDirectory(t *testing.T) {
	_, base := configTreeFixture(t)
	if err := os.MkdirAll(filepath.Join(base, wm.ConfigDir(wm.ProviderHyprland)), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := reconcileConfigTree(true); r.status != recOK {
		t.Fatalf("empty placeholder should need no repair: %s", r.detail)
	}
}

func TestReconcileConfigTreeIncompleteInactiveRepair(t *testing.T) {
	configTreeFixture(t, wm.ProviderHyprland)
	swapMaterialize(t, func() error { return nil })
	if r := reconcileConfigTree(false); r.status != recFailed || !strings.Contains(r.detail, wm.ProviderHyprland) {
		t.Fatalf("inactive tree still missing, got %+v", r)
	}
}

func TestReconcileConfigTreeStartsRepairedLiveSessionDespiteInactiveGap(t *testing.T) {
	home, _ := configTreeFixture(t, wm.ProviderNiri, wm.ProviderHyprland)
	swapSessionLive(t, true)
	started := false
	swapStartSession(t, func() error { started = true; return nil })
	swapMaterialize(t, func() error {
		if err := materializeComplete()(); err != nil {
			return err
		}
		return os.Remove(filepath.Join(home, ".config", wm.ConfigEntry(wm.ProviderHyprland)))
	})
	if r := reconcileConfigTree(false); !started || r.status != recFailed || !strings.Contains(r.detail, wm.ProviderHyprland) {
		t.Fatalf("started=%t, inactive tree still missing, got %+v", started, r)
	}
}

// A tree the base cannot produce is a failure with the real cause, never a silent
// "fixed": the entry point is what proves the layout.
func TestReconcileConfigTreeEntryPointMissingAfterMaterializeFails(t *testing.T) {
	_, base := configTreeFixture(t, wm.ProviderNiri)
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	// the base claims the dir but ships no entry point
	if err := os.Remove(filepath.Join(base, "niri", "config.kdl")); err != nil {
		t.Fatal(err)
	}
	swapMaterialize(t, materializeComplete())
	swapStartSession(t, func() error { t.Fatal("a session that is still bare must not be reported as started"); return nil })

	r := reconcileConfigTree(false)
	if r.status != recFailed {
		t.Fatalf("status=%s detail=%q, want failed", r.status.label(), r.detail)
	}
	if !strings.Contains(r.detail, "niri") {
		t.Fatalf("failure should name the compositor, got %q", r.detail)
	}
}

// A laid tree that never got its generated includes is the fresh-install #331:
// config.kdl is there, its hard-included settings.kdl/rebinds.kdl are not, so
// niri refuses its own config at first login. The check must name it as a gap
// and the fix must render the includes.
func TestReconcileConfigTreeHealsALaidTreeMissingGeneratedIncludes(t *testing.T) {
	home, _ := configTreeFixture(t, wm.ProviderNiri)
	t.Setenv("RYOKU_WM", wm.ProviderNiri)
	swapSessionLive(t, false)
	if err := os.MkdirAll(filepath.Join(home, ".config", "niri"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "niri", "config.kdl"), []byte("include \"settings.kdl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	materialized := 0
	swapMaterialize(t, func() error {
		materialized++
		for _, leaf := range []string{"settings.kdl", "rebinds.kdl"} {
			if err := os.WriteFile(filepath.Join(home, ".config", "niri", leaf), []byte("// rendered\n"), 0o644); err != nil {
				return err
			}
		}
		return nil
	})

	if r := reconcileConfigTree(true); r.status != recWouldFix {
		t.Fatalf("check: status=%s detail=%q, want would-fix for the missing includes", r.status.label(), r.detail)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "niri", "settings.kdl")); !os.IsNotExist(err) {
		t.Fatal("check-only must not render the includes")
	}

	if r := reconcileConfigTree(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}
	if materialized != 1 {
		t.Fatalf("the fix must run materialize once, got %d", materialized)
	}
	if !laidDown(home, "niri/settings.kdl") || !laidDown(home, "niri/rebinds.kdl") {
		t.Fatal("the generated includes must be laid by the fix")
	}
	if r := reconcileConfigTree(true); r.status != recOK {
		t.Fatalf("after the heal, status=%s detail=%q, want ok", r.status.label(), r.detail)
	}
}

// Delivery follows AllProviders, so a variant installed by hand gets its tree
// laid and its drift repaired even while the installers and the Hub switch
// leave its provider unoffered.
func TestShippedProvidersFollowsDelivery(t *testing.T) {
	t.Setenv("RYOKU_WM_EXPERIMENTAL", "")
	configTreeFixture(t, wm.AllProviders()...)

	offered := map[string]bool{}
	for _, name := range wm.Providers() {
		offered[name] = true
	}
	hidden := ""
	for _, name := range wm.AllProviders() {
		if !offered[name] && hidden == "" {
			hidden = name
		}
	}
	if hidden == "" {
		t.Skip("every provider is offered in this environment")
	}
	for _, name := range shippedProviders(wm.ProviderNiri) {
		if name == hidden {
			return
		}
	}
	t.Fatalf("%s ships a config tree but is not repaired by doctor", hidden)
}
