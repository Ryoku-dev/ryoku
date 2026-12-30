package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	wm "ryoku-wm"
	"strings"
	"time"
)

const hdBlock = hyprdriveBegin + "\nbody\n" + hyprdriveEnd + "\n"

func TestSpliceHyprdriveAppendsAfterTheUsersLines(t *testing.T) {
	got := spliceHyprdrive("-- mine\nhl.bind(\"SUPER + X\", f)", hdBlock)
	want := "-- mine\nhl.bind(\"SUPER + X\", f)\n\n" + hdBlock
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSpliceHyprdriveReplacesOnlyTheBlock(t *testing.T) {
	text := "a\n" + hyprdriveBegin + "\nold\n" + hyprdriveEnd + "\nb\n"
	got := spliceHyprdrive(text, hdBlock)
	if got != "a\n"+hdBlock+"b\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSpliceHyprdriveRemovesTheBlockAndKeepsTheRest(t *testing.T) {
	text := "a\n\n" + hyprdriveBegin + "\nold\n" + hyprdriveEnd + "\nb\n"
	if got := spliceHyprdrive(text, ""); got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
	if got := spliceHyprdrive("a\n", ""); got != "a\n" {
		t.Fatalf("a file with no block changed: %q", got)
	}
}

func TestSpliceHyprdriveWithoutEndMarkerRunsToTheEnd(t *testing.T) {
	text := "a\n" + hyprdriveBegin + "\ntruncated"
	if got := spliceHyprdrive(text, hdBlock); got != "a\n"+hdBlock {
		t.Fatalf("got %q", got)
	}
}

func TestHyprdriveBlockIsEmptyWhileOff(t *testing.T) {
	if got := genHyprdriveBlock(defaultOverrides()); got != "" {
		t.Fatalf("an off plugin wrote %q", got)
	}
}

func TestBindOnDefaultsToOffOnlyWhenItTakesABindOver(t *testing.T) {
	b := hdBind{ID: "show-desktop", Chords: []string{"SUPER + D"}}
	if on, decided := bindOn(Hyprdrive{}, b, nil); !on || decided {
		t.Fatalf("a free chord: on=%v decided=%v", on, decided)
	}
	conflict := []hdConflict{{Chord: "SUPER + D", Label: "Maximise"}}
	if on, _ := bindOn(Hyprdrive{}, b, conflict); on {
		t.Fatal("a chord Ryoku uses was taken without asking")
	}
	if on, decided := bindOn(Hyprdrive{Binds: map[string]bool{"show-desktop": true}}, b, conflict); !on || !decided {
		t.Fatal("an accepted takeover stayed off")
	}
}

func TestConflictsFollowAMovedChord(t *testing.T) {
	b := hdBind{ID: "show-desktop", Chords: []string{"SUPER + D"}}
	taken := map[string]string{wm.NormChord("SUPER + D"): "Maximise"}
	if got := b.conflictsOf(Hyprdrive{}, taken); len(got) != 1 || got[0].Label != "Maximise" {
		t.Fatalf("got %v", got)
	}
	moved := Hyprdrive{Chords: map[string]string{"show-desktop": "SUPER + ALT + D"}}
	if got := b.conflictsOf(moved, taken); len(got) != 0 {
		t.Fatalf("a moved chord still conflicts: %v", got)
	}
}

func TestTakeoverConfigKeysFollowTheirSwitch(t *testing.T) {
	cfg := hyprdriveConfig(Hyprdrive{
		Binds:  map[string]bool{"tap-super": false},
		Config: map[string]any{"hyprdrive:tap_super": true, "hyprdrive:scale": 0.8, "other:key": 1.0},
	}, map[string]string{})
	if cfg["hyprdrive:tap_super"] != false {
		t.Fatal("a page value turned the Super tap back on behind its switch")
	}
	if cfg["hyprdrive:scale"] != 0.8 {
		t.Fatal("a page value was dropped")
	}
	if _, ok := cfg["other:key"]; ok {
		t.Fatal("a key outside the plugin's namespace was written")
	}
}

func TestRecordLayoutKeepsOneLinePerDesktop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layouts")
	for _, step := range []struct {
		id     int
		layout string
	}{{3, "scrolling"}, {1, "mosaic"}, {3, "mosaic"}} {
		if err := recordLayout(path, "dwindle", step.id, step.layout); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != "base dwindle\n1 mosaic\n3 mosaic\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRecordLayoutKeepsAFileItCannotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	path := filepath.Join(t.TempDir(), "layouts")
	if err := os.WriteFile(path, []byte("1 mosaic\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := recordLayout(path, "dwindle", 3, "scrolling"); err == nil {
		t.Fatal("an unreadable layouts file was taken as empty")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "1 mosaic\n" {
		t.Fatalf("the layouts file was rewritten: %q", b)
	}
}

func TestNextLayoutCycles(t *testing.T) {
	for from, to := range map[string]string{"dwindle": "scrolling", "scrolling": "mosaic", "mosaic": "dwindle", "master": "dwindle"} {
		if got := nextLayout(from, true); got != to {
			t.Fatalf("%s -> %s, want %s", from, got, to)
		}
	}
}

// With the Mosaic switch off on the Hyprdrive page, the cycle skips Mosaic.
func TestNextLayoutSkipsMosaicWhenItIsOff(t *testing.T) {
	for from, to := range map[string]string{"dwindle": "scrolling", "scrolling": "dwindle", "mosaic": "dwindle"} {
		if got := nextLayout(from, false); got != to {
			t.Fatalf("%s -> %s, want %s", from, got, to)
		}
	}
}

// Super+Shift+L's per-desktop layouts last until the layout on Window
// behaviour changes. A file from before the record named its page layout is
// cleared too: it is what kept the page from applying (ryoku-hyprdrive#6).
func TestPageLayoutChangeClearsCycledLayouts(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := hyprdriveLayoutsPath()
	o := defaultOverrides()
	o.Plugins.Hyprdrive.Enabled = true
	o.Appearance.Layout = "dwindle"
	if err := recordLayout(path, "dwindle", 3, "scrolling"); err != nil {
		t.Fatal(err)
	}
	if err := writeHyprdriveBlock(o); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "base dwindle\n3 scrolling\n" {
		t.Fatalf("an unrelated save touched the layouts: %q", b)
	}
	o.Appearance.Layout = "master"
	if err := writeHyprdriveBlock(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the page's layout change left the cycled layouts: %v", err)
	}
	if err := os.WriteFile(path, []byte("3 scrolling\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeHyprdriveBlock(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a layouts file with no page layout survived: %v", err)
	}
}

// Setting one desktop's layout (a display's layout on Window behaviour, the
// bar's layout control) replaces what the cycle recorded for it.
func TestWorkspaceLayoutForgetsTheCycledLayout(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := hyprdriveLayoutsPath()
	if err := recordLayout(path, "dwindle", 1, "mosaic"); err != nil {
		t.Fatal(err)
	}
	if err := recordLayout(path, "dwindle", 3, "scrolling"); err != nil {
		t.Fatal(err)
	}
	restore := stubCtl(t, func(args ...string) ([]byte, error) { return []byte("[]"), nil })
	defer restore()
	if err := runAct([]string{"workspace.layout", "3", "master"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "base dwindle\n1 mosaic\n" {
		t.Fatalf("layouts = %q, want desktop 3 forgotten", b)
	}
}

// The Mosaic switch on the Hyprdrive page decides whether Mosaic is a layout:
// off, a stored Mosaic choice is Split, as Window behaviour then shows it.
func TestMosaicSwitchOffMakesMosaicSplit(t *testing.T) {
	withHyprdriveCopy(t)
	o := defaultOverrides()
	o.Plugins.Hyprdrive.Enabled = true
	o.Plugins.Hyprdrive.Config = map[string]any{"hyprdrive:mosaic:enabled": false}
	o.Appearance.Layout = layoutMosaic
	if s := genHyprdriveBlock(o); strings.Contains(s, `layout = "mosaic"`) {
		t.Fatalf("Mosaic is off, yet the block sets it:\n%s", s)
	}
	if s := liveLua(o); strings.Contains(s, `layout = "mosaic"`) {
		t.Fatalf("Mosaic is off, yet the live preview sets it:\n%s", s)
	}
	if s := genHyprdriveBlock(o); !strings.Contains(s, `if ws and layout ~= "mosaic" then`) {
		t.Fatalf("Mosaic is off, yet a desktop cycled into it is replayed:\n%s", s)
	}
}

// "New desktops use Mosaic" was read by nothing; Window behaviour's layout is
// what new desktops use.
func TestHyprdrivePageHasNoDeadMosaicDefault(t *testing.T) {
	raw, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "hyprdrive:mosaic:default") {
		t.Fatal("schema.json still offers the dead Mosaic default switch")
	}
}

// withHyprdriveCopy lays a user-tier hyprdrive.so built for a pinned compositor,
// so genHyprdriveBlock emits a whole block without a running Hyprland.
func withHyprdriveCopy(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".local", "lib", "hyprland", "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := parseABI("aaaa_aq_0.15_hu_0.14_hg_0.5_hc_0.1_hlg_0.6")
	if err := os.WriteFile(filepath.Join(dir, "hyprdrive.so"), []byte("hyprdrive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hyprdrive.abi"), []byte(target.String()+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	liveOnce.Do(func() {})
	was := liveCached
	liveCached = compositorInfo{abi: target}
	t.Cleanup(func() { liveCached = was })
}

func TestMosaicIsSplitUntilThePluginLoads(t *testing.T) {
	o := defaultOverrides()
	o.Appearance.Layout = layoutMosaic
	o.Plugins.Hyprdrive.Enabled = true
	if s := genLua(o, false); strings.Contains(s, "mosaic") {
		t.Fatalf("settings.lua names mosaic before the plugin is loaded:\n%s", s)
	}
	if s := fullConfigLua(o, false); strings.Contains(s, `layout = "mosaic"`) || !strings.Contains(s, `layout = "dwindle"`) {
		t.Fatalf("the full preview should hold Split for Mosaic:\n%s", s)
	}
	if s := liveLua(o); !strings.Contains(s, `if p.name == "hyprdrive" then hl.config({ general = { layout = "mosaic" } })`) {
		t.Fatalf("the live preview should set Mosaic behind the loaded check:\n%s", s)
	}
	o.Plugins.Hyprdrive.Enabled = false
	if s := liveLua(o); strings.Contains(s, "mosaic") {
		t.Fatalf("Mosaic with Hyprdrive off should be Split:\n%s", s)
	}
}

func TestHyprdriveBlockSetsMosaicAfterTheLoad(t *testing.T) {
	withHyprdriveCopy(t)
	o := defaultOverrides()
	o.Plugins.Hyprdrive.Enabled = true
	if s := genHyprdriveBlock(o); strings.Contains(s, `layout = "mosaic"`) {
		t.Fatalf("Split chosen, yet the block sets Mosaic:\n%s", s)
	}
	o.Appearance.Layout = layoutMosaic
	s := genHyprdriveBlock(o)
	load, set := strings.Index(s, "hl.plugin.load"), strings.Index(s, `hl.config({ general = { layout = "mosaic" } })`)
	guard := strings.Index(s, "if ryoku_hyprdrive_loaded() then")
	if load < 0 || set < 0 || guard < 0 || !(load < guard && guard < set) {
		t.Fatalf("Mosaic must be set inside the loaded guard, after the load:\n%s", s)
	}
}

// Turning Hyprdrive on and then off gives the user's file back byte for byte,
// a trailing blank line included.
func TestSpliceHyprdriveOnThenOffKeepsTheFile(t *testing.T) {
	for _, text := range []string{"", "a\n", "a\n\n", "a\n\n\n", "-- mine\nend\n\n"} {
		on := spliceHyprdrive(text, hdBlock)
		if got := spliceHyprdrive(on, ""); got != text {
			t.Fatalf("%q: on then off gave %q", text, got)
		}
		if again := spliceHyprdrive(spliceHyprdrive(on, ""), hdBlock); again != on {
			t.Fatalf("%q: a second on differs: %q vs %q", text, again, on)
		}
	}
	// no newline at the end: it gains one, nothing else
	if got := spliceHyprdrive(spliceHyprdrive("a", hdBlock), ""); got != "a\n" {
		t.Fatalf("got %q", got)
	}
}

// Every Hyprdrive row on the Settings page has a default in the store: the Hub
// hides a row whose value is undefined, and the block would leave the key out.
func TestEveryHyprdriveRowHasADefault(t *testing.T) {
	raw, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Tab string `json:"tab"`
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	defaults := hyprdriveDefaults()
	const prefix = "wm.hyprland.plugins.hyprdrive.config."
	n := 0
	for _, r := range rows {
		if r.Tab != "Hyprdrive" || !strings.HasPrefix(r.Key, prefix) {
			continue
		}
		n++
		if _, ok := defaults[strings.TrimPrefix(r.Key, prefix)]; !ok {
			t.Errorf("%s has no default", r.Key)
		}
	}
	if n < 50 {
		t.Fatalf("only %d Hyprdrive rows found", n)
	}
}

func TestHyprdriveBlockHealsAMissingPlugin(t *testing.T) {
	withHyprdriveCopy(t)
	o := defaultOverrides()
	o.Plugins.Hyprdrive.Enabled = true
	s := genHyprdriveBlock(o)
	guard, heal, end := strings.Index(s, "if ryoku_hyprdrive_loaded() then"), strings.Index(s, "\nelse\n  hl.exec_cmd("), strings.LastIndex(s, "\nend\n")
	if guard < 0 || heal < guard || end < heal {
		t.Fatalf("the heal must be the guard's else branch:\n%s", s)
	}
	cmd := hyprdriveHealCmd("/p/hyprdrive.so")
	// it reloads only once the plugin is held, so a plugin that will not load cannot loop
	if !strings.Contains(cmd, `grep -q "^Plugin hyprdrive " && hyprctl reload`) || !strings.Contains(cmd, `hyprctl plugin load "/p/hyprdrive.so"`) {
		t.Fatalf("heal command: %s", cmd)
	}
}

// The shortcuts that ship on are the overview's Super+Tab and the layout cycle;
// the rest ship off, and a switch the user flips still wins.
func TestShippedShortcutDefaults(t *testing.T) {
	want := map[string]bool{"tap-super": false, "overview-tab": true, "show-desktop": false, "scroll-desktops": false, "layout-cycle": true, "swipe-overview": false}
	h := hyprdriveDefaultsOverride()
	for _, b := range hyprdriveBinds {
		on, decided := bindOn(h, b, nil)
		if decided || on != want[b.ID] {
			t.Errorf("%s: on=%v decided=%v, want on=%v undecided", b.ID, on, decided, want[b.ID])
		}
	}
	h.Binds = map[string]bool{"tap-super": true}
	for _, b := range hyprdriveBinds {
		if b.ID == "tap-super" {
			if on, _ := bindOn(h, b, nil); !on {
				t.Error("the user's own switch should win over the shipped default")
			}
		}
	}
	// one that is on by default still waits when it would take a Ryoku shortcut over
	for _, b := range hyprdriveBinds {
		if b.ID == "overview-tab" {
			if on, _ := bindOn(hyprdriveDefaultsOverride(), b, []hdConflict{{Chord: "SUPER + Tab", Label: "x"}}); on {
				t.Error("a conflicting shortcut must stay off until accepted")
			}
		}
	}
}

func hyprdriveDefaultsOverride() Hyprdrive {
	return Hyprdrive{Config: hyprdriveDefaults()}
}

// A chord recorded on the Hyprdrive page replaces the shipped one in the block,
// and the block frees that chord, not the old one.
func TestRecordedChordReplacesTheShippedOne(t *testing.T) {
	withHyprdriveCopy(t)
	o := defaultOverrides()
	o.Plugins.Hyprdrive.Enabled = true
	o.Plugins.Hyprdrive.Binds = map[string]bool{"layout-cycle": true}
	o.Plugins.Hyprdrive.Chords = map[string]string{"layout-cycle": "SUPER + ALT + M"}
	s := genHyprdriveBlock(o)
	if !strings.Contains(s, `hl.bind("SUPER + ALT + M"`) || !strings.Contains(s, `hl.unbind("SUPER + ALT + M")`) {
		t.Fatalf("the recorded chord is not bound:\n%s", s)
	}
	if strings.Contains(s, `"SUPER + SHIFT + L"`) {
		t.Fatalf("the shipped chord is still in the block:\n%s", s)
	}
	o.Plugins.Hyprdrive.Chords = map[string]string{"layout-cycle": ""}
	if s := genHyprdriveBlock(o); !strings.Contains(s, `hl.bind("SUPER + SHIFT + L"`) {
		t.Fatalf("a cleared chord should give the shipped one back:\n%s", s)
	}
}

// #1337: a failed `plugin load` makes Hyprland read its config again, which runs
// the heal again. One try per session and per built copy, or it never ends.
func TestHyprdriveHealTriesAStalePluginOnce(t *testing.T) {
	bin, run := t.TempDir(), t.TempDir()
	log := filepath.Join(bin, "calls")
	stub := "#!/bin/sh\necho \"$*\" >> " + log + "\nexit 0\n"
	for name, body := range map[string]string{"hyprctl": stub, "sleep": "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(run, "hypr", "sig"), 0o755); err != nil {
		t.Fatal(err)
	}
	so := filepath.Join(bin, "hyprdrive.so")
	if err := os.WriteFile(so, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(so, past, past); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "sig")

	loads := func() int {
		if out, err := exec.Command("sh", "-c", hyprdriveHealCmd(so)).CombinedOutput(); err != nil && len(out) > 0 {
			t.Fatalf("heal: %v: %s", err, out)
		}
		b, _ := os.ReadFile(log)
		return strings.Count(string(b), "plugin load")
	}
	if n := loads(); n != 1 {
		t.Fatalf("first heal loaded %d times", n)
	}
	if n := loads(); n != 1 {
		t.Fatalf("a copy that will not load was tried again: %d loads", n)
	}
	// a rebuild is a new file, which gets its own try
	next := time.Now().Add(time.Hour)
	if err := os.Chtimes(so, next, next); err != nil {
		t.Fatal(err)
	}
	if n := loads(); n != 2 {
		t.Fatalf("a rebuilt copy was not tried: %d loads", n)
	}
	// a package keeps its build time, so a new copy can be older than the try
	if err := os.WriteFile(so+".new", []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	older := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(so+".new", older, older); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(so+".new", so); err != nil {
		t.Fatal(err)
	}
	if n := loads(); n != 3 {
		t.Fatalf("an updated copy with an old build time was not tried: %d loads", n)
	}
}

// #1337: doctor runs `plugins refresh` so a block an older version wrote gets
// the one-try heal without a Save in Settings.
func TestPluginsRefreshRewritesAnOldHyprdriveBlock(t *testing.T) {
	withHyprdriveCopy(t)
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	for path, body := range map[string]string{
		desktopStorePath(): `{"wm":{"hyprland":{"plugins":{"hyprdrive":{"enabled":true}}}}}`,
		userLuaPath():      "-- mine\n" + hyprdriveBegin + "\nhl.exec_cmd(\"hyprctl plugin load old\")\n" + hyprdriveEnd + "\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := runPlugins([]string{"refresh"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(userLuaPath())
	if s := string(b); !strings.HasPrefix(s, "-- mine\n") || !strings.Contains(s, "hyprdrive.tried") || strings.Contains(s, "load old") {
		t.Fatalf("block not rewritten:\n%s", s)
	}
}

// doctor runs refresh on its own: a store it cannot read says nothing about what
// the user turned on, so their block stays
func TestPluginsRefreshLeavesTheBlockWithoutAStore(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	block := hyprdriveBegin + "\nhl.exec_cmd(\"hyprctl plugin load old\")\n" + hyprdriveEnd + "\n"
	if err := os.MkdirAll(filepath.Dir(userLuaPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, store := range []string{"", "{broken"} {
		if err := os.WriteFile(userLuaPath(), []byte(block), 0o644); err != nil {
			t.Fatal(err)
		}
		if store != "" {
			if err := os.MkdirAll(filepath.Dir(desktopStorePath()), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(desktopStorePath(), []byte(store), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := runPlugins([]string{"refresh"}); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(userLuaPath()); string(b) != block {
			t.Fatalf("store %q: block changed:\n%s", store, b)
		}
	}
}
