package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func shellsTestIndex(contribution bool) shellIndex {
	return shellIndex{Schema: 1, Active: "base", Fallback: "base", Items: []shellItem{
		{ID: "base", Category: "subshells", Source: "shipped", Dir: "subshells/base", InUse: true, Prepared: true},
		{ID: "extra", Category: "barstyles", Source: "store", Dir: "/unpacked/extra/1", InUse: contribution, Prepared: contribution},
	}}
}

func TestShellCommitDecisionTracksActiveAndRemovedItems(t *testing.T) {
	started := shellsTestIndex(false)
	d := &daemon{settings: &settingsStore{raw: map[string]any{"barStyle": "base"}}}
	d.applyShellIndex(&started)
	d.captureShellSnapshot()
	if d.shellCommitNeeded() {
		t.Fatal("unchanged active item and in-use set requested a restart")
	}
	d.settings.raw["barStyle"] = "other"
	if !d.shellCommitNeeded() {
		t.Fatal("active item change did not request a restart")
	}
	d.settings.raw["barStyle"] = "base"
	added := shellsTestIndex(true)
	d.applyShellIndex(&added)
	if d.shellCommitNeeded() {
		t.Fatal("an item that only became in use requested a restart; it loads live")
	}
	removed := shellsTestIndex(false)
	d.applyShellIndex(&removed)
	if !d.shellCommitNeeded() {
		t.Fatal("an item the shell loaded and no longer uses did not request a restart")
	}
}

func TestFullSubshellChangeRestartsWhenMixedPartsStayInUse(t *testing.T) {
	index := shellsTestIndex(true)
	index.Subshell = "extra"
	before := snapshotFor("base", &index)
	index.Subshell = "base"
	after := snapshotFor("base", &index)
	if !shellRestartNeeded(before, map[string]bool{}, after) {
		t.Fatal("changing full subshell kept its old extras loaded")
	}
}

func TestSubshellApplyReloadsSelectionsBeforeDecidingToRestart(t *testing.T) {
	events := []string{}
	started := shellsTestIndex(true)
	next := shellsTestIndex(true)
	next.Active = "extra"
	d := commitTestDaemon(t, started, &next, &events)
	d.settings.path = filepath.Join(t.TempDir(), "shell.json")
	oldApply := runRyostoreShellPreset
	t.Cleanup(func() { runRyostoreShellPreset = oldApply })
	runRyostoreShellPreset = func(args ...string) error {
		if !reflect.DeepEqual(args, []string{"extra"}) {
			t.Fatalf("wrong subshell %q", args)
		}
		return os.WriteFile(d.settings.path, []byte(`{"barStyle":"extra"}`), 0o600)
	}
	if reply := d.dispatch("shells apply extra"); reply != "ok" {
		t.Fatal(reply)
	}
	if !reflect.DeepEqual(events, []string{"sync", "reload", "prune"}) {
		t.Fatalf("preset was committed using stale selections: %v", events)
	}
}

func TestShellsApplyPassesANamedPresetAndCommits(t *testing.T) {
	events := []string{}
	started := shellsTestIndex(true)
	next := shellsTestIndex(true)
	next.Active = "extra"
	d := commitTestDaemon(t, started, &next, &events)
	d.settings.path = filepath.Join(t.TempDir(), "shell.json")
	oldApply := runRyostoreShellPreset
	t.Cleanup(func() { runRyostoreShellPreset = oldApply })
	var got []string
	runRyostoreShellPreset = func(args ...string) error {
		got = args
		return os.WriteFile(d.settings.path, []byte(`{"barStyle":"extra"}`), 0o600)
	}
	if reply := d.dispatch("shells apply extra extra-manga"); reply != "ok" {
		t.Fatal(reply)
	}
	if !reflect.DeepEqual(got, []string{"extra", "extra-manga"}) {
		t.Fatalf("ryostore got %q, want the item and its preset", got)
	}
	if !reflect.DeepEqual(events, []string{"sync", "reload", "prune"}) {
		t.Fatalf("named preset was not committed: %v", events)
	}
}

func TestShellsApplyRefusesBadArgumentsWithoutRunningRyostore(t *testing.T) {
	events := []string{}
	started := shellsTestIndex(true)
	next := shellsTestIndex(true)
	d := commitTestDaemon(t, started, &next, &events)
	oldApply := runRyostoreShellPreset
	t.Cleanup(func() { runRyostoreShellPreset = oldApply })
	runRyostoreShellPreset = func(args ...string) error {
		t.Fatalf("ran ryostore for %q", args)
		return nil
	}
	for _, line := range []string{"shells apply", "shells apply a b c", "shells apply Extra", "shells apply extra ../preset"} {
		if reply := d.dispatch(line); !strings.HasPrefix(reply, "err shells apply:") {
			t.Fatalf("%q = %q, want an apply error", line, reply)
		}
	}
	if len(events) != 0 {
		t.Fatalf("a refused apply committed: %v", events)
	}
}

// commitTestDaemon wires a shell started with started's in-use set, and stubs
// sync (writing next as shells.json), the hooks and the restart.
func commitTestDaemon(t *testing.T, started shellIndex, next *shellIndex, events *[]string) *daemon {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	oldRunner, oldSync, oldReload := runItemScript, runRyostoreShellsSync, commitReload
	t.Cleanup(func() { runItemScript, runRyostoreShellsSync, commitReload = oldRunner, oldSync, oldReload })
	runItemScript = func(string, []string, ...string) error { return nil }
	runRyostoreShellsSync = func(prune bool) error {
		if prune {
			*events = append(*events, "prune")
		} else {
			*events = append(*events, "sync")
		}
		body, _ := json.Marshal(*next)
		path := shellsIndexPath()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, body, 0o600)
	}
	commitReload = func(*daemon) string {
		*events = append(*events, "reload")
		return "ok"
	}
	d := &daemon{settings: &settingsStore{raw: map[string]any{"barStyle": started.Active}}}
	d.applyShellIndex(&started)
	d.captureShellSnapshot()
	return d
}

func TestCommitRestartsForAContributionLoadedThenDropped(t *testing.T) {
	events := []string{}
	next := shellsTestIndex(false)
	d := commitTestDaemon(t, shellsTestIndex(false), &next, &events)
	added := shellsTestIndex(true)
	d.applyShellIndex(&added)
	removed := shellsTestIndex(false)
	d.applyShellIndex(&removed)
	if got := d.commitShells(); got != "ok" {
		t.Fatalf("commit = %q", got)
	}
	if want := []string{"sync", "reload", "prune"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("commit steps = %v, want %v", events, want)
	}
	events = events[:0]
	if got := d.commitShells(); got != "ok" {
		t.Fatalf("second commit = %q", got)
	}
	if want := []string{"sync", "prune"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("restart did not reset the seen set: steps = %v, want %v", events, want)
	}
}

func TestCommitWithoutChangesStillPrunes(t *testing.T) {
	events := []string{}
	next := shellsTestIndex(false)
	d := commitTestDaemon(t, shellsTestIndex(false), &next, &events)
	if got := d.commitShells(); got != "ok" {
		t.Fatalf("commit = %q", got)
	}
	if want := []string{"sync", "prune"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("commit steps = %v, want %v", events, want)
	}
}

func TestLifecycleRunsDeactivateThenActivateAndSkipsUnchanged(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	events := []string{}
	runItemScript = func(path string, env []string, args ...string) error {
		events = append(events, filepath.Base(path))
		joined := strings.Join(env, "\n")
		if !strings.Contains(joined, "RYOKU_ITEM_ID=") || !strings.Contains(joined, "RYOKU_ITEM_DIR=") {
			t.Fatal("lifecycle environment is incomplete")
		}
		return nil
	}
	previous := &shellIndex{Active: "alpha", Items: []shellItem{{
		ID: "alpha", Category: "barstyles", Dir: "/items/alpha", Prepared: true,
		Lifecycle: shellLifecycle{Deactivate: "/hooks/deactivate-alpha"},
	}}}
	next := &shellIndex{Active: "beta", Items: []shellItem{{
		ID: "beta", Category: "barstyles", Dir: "/items/beta", Prepared: true,
		Lifecycle: shellLifecycle{Activate: "/hooks/activate-beta"},
	}}}
	runLifecycleTransition(previous, next)
	if want := []string{"deactivate-alpha", "activate-beta"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("lifecycle order = %v, want %v", events, want)
	}
	events = nil
	runLifecycleTransition(next, next)
	if len(events) != 0 {
		t.Fatalf("unchanged item ran lifecycle hooks: %v", events)
	}
}

func TestActiveItemUpdateReactivatesRestartsThenPrunes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	oldRunner, oldSync, oldReload := runItemScript, runRyostoreShellsSync, commitReload
	t.Cleanup(func() { runItemScript, runRyostoreShellsSync, commitReload = oldRunner, oldSync, oldReload })
	record := func(dir string) shellItem {
		return shellItem{ID: "alpha", Category: "barstyles", Source: "store", Dir: dir, InUse: true, Prepared: true,
			Lifecycle: shellLifecycle{Activate: dir + "/bin/activate", Deactivate: dir + "/bin/deactivate"}}
	}
	oldIndex := &shellIndex{Schema: 1, Active: "alpha", Fallback: "beta", Items: []shellItem{record("/unpacked/alpha/old")}}
	newIndex := shellIndex{Schema: 1, Active: "alpha", Fallback: "beta", Items: []shellItem{record("/unpacked/alpha/new")}}

	events := []string{}
	runItemScript = func(path string, env []string, args ...string) error {
		dir := ""
		for _, value := range env {
			if strings.HasPrefix(value, "RYOKU_ITEM_DIR=") {
				dir = strings.TrimPrefix(value, "RYOKU_ITEM_DIR=")
			}
		}
		events = append(events, filepath.Base(path)+" "+dir)
		return nil
	}
	runRyostoreShellsSync = func(prune bool) error {
		if prune {
			events = append(events, "prune")
		} else {
			events = append(events, "sync")
		}
		body, _ := json.Marshal(newIndex)
		path := shellsIndexPath()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, body, 0o600)
	}
	commitReload = func(*daemon) string {
		events = append(events, "reload")
		return "ok"
	}

	d := &daemon{
		settings:         &settingsStore{raw: map[string]any{"barStyle": "alpha"}},
		shellIndex:       oldIndex,
		shellSnapshot:    snapshotFor("alpha", oldIndex),
		shellSnapshotSet: true,
	}
	if got := d.commitShells(); got != "ok" {
		t.Fatalf("commit = %q", got)
	}
	want := []string{
		"sync",
		"deactivate /unpacked/alpha/old",
		"activate /unpacked/alpha/new",
		"reload",
		"prune",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("update order = %v, want %v", events, want)
	}
}

func TestPackedActiveItemRunsNoHooks(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	ran := []string{}
	runItemScript = func(path string, env []string, args ...string) error {
		ran = append(ran, path)
		return nil
	}
	packed := &shellIndex{Active: "alpha", Items: []shellItem{{ID: "alpha", Category: "barstyles",
		Lifecycle: shellLifecycle{Activate: "/hooks/activate"}}}}
	runLifecycleTransition(nil, packed)
	if len(ran) != 0 {
		t.Fatalf("packed item ran hooks: %v", ran)
	}
}

func TestPaletteHookUsesActiveIndexItem(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	called := false
	runItemScript = func(path string, env []string, args ...string) error {
		called = true
		if path != "/hooks/palette" || len(args) != 1 || args[0] != matugenColorsPath() {
			t.Fatalf("palette hook = %q %v", path, args)
		}
		return nil
	}
	d := &daemon{shellIndex: &shellIndex{Active: "alpha", Items: []shellItem{{
		ID: "alpha", Category: "barstyles", Dir: "/items/alpha",
		Lifecycle: shellLifecycle{Palette: "/hooks/palette"},
	}}}}
	d.runActivePaletteHook()
	if !called {
		t.Fatal("active palette hook did not run")
	}
}

func TestRuntimeInstallRunsOnceAndCommandCarriesManagedEnvironment(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	calls := map[string]int{}
	runItemScript = func(path string, env []string, args ...string) error {
		calls[path]++
		return nil
	}
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	item := shellItem{
		ID: "alpha", Category: "barstyles", Dir: "/items/alpha",
		Runtime: shellRuntime{Check: "/hooks/check", Install: "/hooks/install", Start: "/hooks/start"},
	}
	d := &daemon{shellIndex: &shellIndex{Active: "alpha", Items: []shellItem{item}}}
	for range 2 {
		cmd, run, err := d.desktopCommand()
		if err != nil {
			t.Fatal(err)
		}
		if !run.runtime || cmd.Path != "/hooks/start" {
			t.Fatalf("runtime command = %q, managed = %t", cmd.Path, run.runtime)
		}
		env := strings.Join(cmd.Env, "\n")
		if !strings.Contains(env, "RYOKU_RUNTIME_MANAGED=1") || !strings.Contains(env, "RYOKU_RUNTIME_READY_FILE=") {
			t.Fatal("runtime command is missing managed environment")
		}
		os.Remove(run.ready)
	}
	if calls["/hooks/check"] != 2 || calls["/hooks/install"] != 1 {
		t.Fatalf("runtime calls = %#v", calls)
	}
}

func TestRuntimeCheckCanKeepResidentShell(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	runItemScript = func(path string, env []string, args ...string) error {
		if path == "/hooks/check" {
			return errors.New("not wanted")
		}
		return nil
	}
	item := shellItem{ID: "alpha", Category: "barstyles", Runtime: shellRuntime{Check: "/hooks/check", Start: "/hooks/start"}}
	d := &daemon{shellIndex: &shellIndex{Active: "alpha", Items: []shellItem{item}}}
	cmd, run, err := d.desktopCommand()
	if err != nil {
		t.Fatal(err)
	}
	if run.runtime || filepath.Base(cmd.Path) != "qs" {
		t.Fatalf("failed runtime check selected %q, managed = %t", cmd.Path, run.runtime)
	}
}

func TestRuntimeBackoffCaps(t *testing.T) {
	if got := nextRuntimeBackoff(time.Second); got != 2*time.Second {
		t.Fatalf("first backoff = %s", got)
	}
	if got := nextRuntimeBackoff(20 * time.Second); got != 30*time.Second {
		t.Fatalf("capped backoff = %s", got)
	}
}

func TestRuntimeFailureFallsBackThroughIndex(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	path := filepath.Join(t.TempDir(), "shell.json")
	if err := os.WriteFile(path, []byte(`{"barStyle":"alpha","keep":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	failed := shellItem{ID: "alpha", Category: "barstyles"}
	fallback := shellItem{ID: "beta", Category: "subshells"}
	d := &daemon{
		settings:   newSettingsStore(path),
		shellIndex: &shellIndex{Schema: 1, Active: "alpha", Fallback: "beta", Items: []shellItem{failed, fallback}},
	}
	oldSync := runRyostoreShellsSync
	t.Cleanup(func() { runRyostoreShellsSync = oldSync })
	runRyostoreShellsSync = func(bool) error {
		index := shellIndex{Schema: 1, Active: "beta", Fallback: "beta", Items: []shellItem{failed, fallback}}
		body, _ := json.Marshal(index)
		file := shellsIndexPath()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		return os.WriteFile(file, body, 0o600)
	}
	d.fallbackRuntime(&failed, "failed")
	if got := d.activeBarStyle(); got != "beta" {
		t.Fatalf("fallback active item = %q", got)
	}
}

func TestRyostoreBesideTheDaemonWinsOverPath(t *testing.T) {
	dir := t.TempDir()
	if got := ryostoreBeside(dir); got != "ryostore" {
		t.Fatalf("no sibling: got %q, want the PATH name", got)
	}
	sibling := filepath.Join(dir, "ryostore")
	if err := os.WriteFile(sibling, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ryostoreBeside(dir); got != "ryostore" {
		t.Fatalf("a sibling that cannot run was chosen: %q", got)
	}
	if err := os.Chmod(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ryostoreBeside(dir); got != sibling {
		t.Fatalf("got %q, want the sibling %q", got, sibling)
	}
}

func TestShellSelectionSigFollowsEveryDesign(t *testing.T) {
	base := shellSelectionSig([]byte(`{"barStyle":"orpheus","designs":{"osd":"ryoku","clipboard":"glass"}}`))
	if reordered := shellSelectionSig([]byte(`{"designs":{"clipboard":"glass","osd":"ryoku"},"barStyle":"orpheus","unrelated":1}`)); reordered != base {
		t.Fatalf("key order or an unrelated key changed the sig: %q vs %q", reordered, base)
	}
	if changed := shellSelectionSig([]byte(`{"barStyle":"orpheus","designs":{"osd":"ryoku","clipboard":"paper"}}`)); changed == base {
		t.Fatal("a new clipboard selection kept the sig")
	}
	if added := shellSelectionSig([]byte(`{"barStyle":"orpheus","designs":{"osd":"ryoku","clipboard":"glass","overview":"grid"}}`)); added == base {
		t.Fatal("a newly selected kind kept the sig")
	}
}

func TestLifecycleRunsForItemsWhoseContributionRequiresRuntime(t *testing.T) {
	oldRunner := runItemScript
	t.Cleanup(func() { runItemScript = oldRunner })
	events := []string{}
	runItemScript = func(path string, env []string, args ...string) error {
		events = append(events, filepath.Base(path))
		return nil
	}
	parts := shellItem{ID: "parts", Category: "subshells", Dir: "/items/parts", InUse: true, Prepared: true,
		Lifecycle: shellLifecycle{Activate: "/hooks/activate-parts", Deactivate: "/hooks/deactivate-parts"}}
	without := &shellIndex{Active: "base", Items: []shellItem{parts}}
	parts.RuntimeInUse = true
	with := &shellIndex{Active: "base", Items: []shellItem{parts}}

	runLifecycleTransition(without, with)
	runLifecycleTransition(with, with)
	runLifecycleTransition(with, without)
	if want := []string{"activate-parts", "deactivate-parts"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("lifecycle = %v, want %v", events, want)
	}
}

// A subshell that draws in the resident shell and dies at start has no runtime
// to fall back from: the third quick death switches to Ryoku's own.
func TestDeadResidentSubshellIsLeft(t *testing.T) {
	applied := make(chan []string, 1)
	old := runRyostoreShellPreset
	t.Cleanup(func() { runRyostoreShellPreset = old })
	runRyostoreShellPreset = func(args ...string) error {
		applied <- args
		return nil
	}
	said := make(chan string, 1)
	oldNotify, oldSync := studioNotify, runRyostoreShellsSync
	t.Cleanup(func() { studioNotify, runRyostoreShellsSync = oldNotify, oldSync })
	studioNotify = func(text string) { said <- text }
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	runRyostoreShellsSync = func(bool) error {
		body, _ := json.Marshal(shellIndex{Schema: 1, Active: "orpheus", Fallback: "orpheus"})
		if err := os.MkdirAll(filepath.Dir(shellsIndexPath()), 0o755); err != nil {
			return err
		}
		return os.WriteFile(shellsIndexPath(), body, 0o600)
	}
	oldReload := commitReload
	t.Cleanup(func() { commitReload = oldReload })
	commitReload = func(*daemon) string { return "ok" }
	d := &daemon{
		settings: newSettingsStore(filepath.Join(t.TempDir(), "shell.json")),
		shellIndex: &shellIndex{Schema: 1, Active: "gokko", Fallback: "orpheus",
			Items: []shellItem{{ID: "gokko", Name: "MacShell"}, {ID: "orpheus"}}},
	}
	answers := compositorAnswers
	t.Cleanup(func() { compositorAnswers = answers })
	up := false
	compositorAnswers = func(*daemon) bool { return up }
	die := func(dead deadShell, clean bool, uptime time.Duration) deadShell {
		return d.leaveDeadSubshell(dead, clean, uptime)
	}
	if got := die(deadShell{}, false, time.Second); got.n != 0 {
		t.Fatalf("counted a death without a compositor: %d", got.n)
	}
	up = true
	dead := die(deadShell{}, false, time.Second)
	dead = die(dead, true, time.Second) // a reload
	dead = die(dead, false, time.Second)
	if dead.n != 2 {
		t.Fatalf("deaths = %d, want 2", dead.n)
	}
	// a long run ends the row even when it ends in a reload
	if got := die(dead, true, time.Hour); got.n != 0 {
		t.Fatalf("a long run kept %d deaths", got.n)
	}
	if got := die(deadShell{id: "kairos", n: 2}, false, time.Second); got.n != 1 {
		t.Fatalf("another item's deaths carried over: %d", got.n)
	}
	die(dead, false, time.Second)
	select {
	case args := <-applied:
		if len(args) != 1 || args[0] != "orpheus" {
			t.Fatalf("applied %v", args)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never switched to orpheus")
	}
	select {
	case text := <-said:
		if !strings.HasPrefix(text, "MacShell could not start") {
			t.Fatalf("said %q", text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("said nothing")
	}
}

// Ryoku's own desktop has nothing to fall back to, but a Store part chosen into
// it can still be what stops it: the parts go once, and are named.
func TestDeadFallbackDropsItsStoreParts(t *testing.T) {
	applied := make(chan []string, 4)
	oldPreset, oldNotify, oldSync, oldReload, answers := runRyostoreStorePartsOff, studioNotify, runRyostoreShellsSync, commitReload, compositorAnswers
	t.Cleanup(func() {
		runRyostoreStorePartsOff, studioNotify, runRyostoreShellsSync, commitReload, compositorAnswers = oldPreset, oldNotify, oldSync, oldReload, answers
	})
	var index shellIndex
	runRyostoreStorePartsOff = func() error {
		applied <- nil
		index.Items[1].InUse = false // Eridu's went, Netscope's could not
		return nil
	}
	said := make(chan string, 4)
	studioNotify = func(text string) { said <- text }
	compositorAnswers = func(*daemon) bool { return true }
	commitReload = func(*daemon) string { return "ok" }
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	// one stays in use: it must not be tried again and again, nor named as gone
	index = shellIndex{Schema: 1, Active: "orpheus", Fallback: "orpheus", Items: []shellItem{
		{ID: "orpheus", Source: "shipped", InUse: true},
		{ID: "eridu", Name: "Eridu", Source: "store", InUse: true},
		{ID: "stoa", Name: "Stoa", Source: "store"},
		{ID: "netscope", Name: "Netscope", Source: "store", InUse: true},
	}}
	runRyostoreShellsSync = func(bool) error {
		body, _ := json.Marshal(index)
		if err := os.MkdirAll(filepath.Dir(shellsIndexPath()), 0o755); err != nil {
			return err
		}
		return os.WriteFile(shellsIndexPath(), body, 0o600)
	}
	d := &daemon{settings: newSettingsStore(filepath.Join(t.TempDir(), "shell.json")), shellIndex: &index}
	var dead deadShell
	for range 9 {
		dead = d.leaveDeadSubshell(dead, false, time.Second)
	}
	select {
	case text := <-said:
		if !strings.Contains(text, "the parts from Eridu.") {
			t.Fatalf("said %q", text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("said nothing")
	}
	select {
	case <-applied:
	default:
		t.Fatal("never took the parts off")
	}
	time.Sleep(200 * time.Millisecond)
	if len(applied) != 0 {
		t.Fatal("tried it again")
	}
}
