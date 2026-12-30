package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	wm "ryoku-wm"
)

const audioFeedID = "audio-feed"

// rosterEntry is one line on the Window manager page. The fields match the
// plugin roster the page already reads; settingKey names the settings row that
// the entry's settings button opens.
type rosterEntry struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Desc          string `json:"desc"`
	Docs          string `json:"docs,omitempty"`
	Sounds        string `json:"sounds,omitempty"`
	UserSounds    string `json:"userSounds,omitempty"`
	ShippedSounds string `json:"shippedSounds,omitempty"`
	Repo          string `json:"repo,omitempty"`
	Bundled       bool   `json:"bundled"`
	Source        string `json:"source"`
	Path          string `json:"path,omitempty"`
	Installed     bool   `json:"installed"`
	Version       string `json:"version,omitempty"`
	BuiltAt       string `json:"builtAt,omitempty"`
	Enabled       bool   `json:"enabled"`
	Loaded        bool   `json:"loaded"`
	Status        string `json:"status"`
	Detail        string `json:"detail,omitempty"`
	Current       bool   `json:"current"`
	Rebuildable   bool   `json:"rebuildable"`
	Removable     bool   `json:"removable"`
	// Repair is set when ryoku doctor may fetch this copy again. A newer
	// commit in someone else's repository waits until Update is pressed.
	Repair     bool   `json:"repair"`
	SettingKey string `json:"settingKey,omitempty"`
}

type rosterCompositor struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Replaced is set once an update has swapped the program that is running.
	Replaced bool `json:"replaced"`
}

type rosterToolchain struct {
	OK      bool     `json:"ok"`
	Missing []string `json:"missing"`
}

type effectRoster struct {
	// Kind tells the page these are effect files, not compiled plugins.
	Kind       string           `json:"kind"`
	Compositor rosterCompositor `json:"compositor"`
	Channel    *rosterChannel   `json:"channel,omitempty"`
	Toolchain  rosterToolchain  `json:"toolchain"`
	Plugins    []rosterEntry    `json:"plugins"`
	// Collection is a repository of effects worth offering by name.
	Collection string `json:"collection"`
}

// rosterFacts is everything the roster is built from, read once.
type rosterFacts struct {
	store   map[string]any
	effects []effect
	keys    map[string]bool
	states  map[string]string // preset name to live state; nil when nothing answered
	heads   map[string]string
	userDir string
}

func gatherRoster() rosterFacts {
	store, err := readStore(audioFeedStorePath())
	if err != nil {
		store = map[string]any{}
	}
	dir := userEffectsDir()
	return rosterFacts{
		store: store, effects: installedEffects(bundledEffectsDir(), dir), keys: effectConfigKeys(),
		states: liveEffectStates(), heads: upstreamHeads(dir), userDir: dir,
	}
}

func liveEffectStates() map[string]string {
	if !alive(socketPath()) {
		return nil
	}
	out, err := exec.Command("umbriel", "effects", "--json").Output()
	if err != nil {
		return nil
	}
	var live struct {
		Presets []struct{ Name, State string }
	}
	if json.Unmarshal(out, &live) != nil {
		return nil
	}
	states := map[string]string{}
	for _, p := range live.Presets {
		states[p.Name] = p.State
	}
	return states
}

// effectUses lists the settings that select an effect, in reading order.
func effectUses(store map[string]any, kind, name string) []string {
	var out []string
	for _, key := range effectSlotOrder {
		if v, _ := storeGet(store, effectKeyPrefix+key); effectSlots[key].kind == kind && v == name {
			out = append(out, key)
		}
	}
	if kind == "backdrop" && len(out) == 0 && slices.Contains(ruleBackdrops(store), name) {
		out = append(out, "backdrop")
	}
	return out
}

// effectPlace says in words what a kind of effect draws on.
func effectPlace(e effect) string {
	if e.swaps {
		return "Workspace switching"
	}
	return map[string]string{
		"backdrop": "Glass behind see-through windows and the bar", "border": "Focused window's border",
		"cursor": "Pointer", "window": "Window contents", "screen": "Whole screen",
		"animation": "Windows opening, closing and moving",
	}[e.kind]
}

var effectDescs = map[string]string{
	"glass":           "Frosted glass behind see-through windows and the bar",
	"liquid-glass":    "Glass that bends what is behind it at the edges",
	"pulse":           "A glow that travels around the focused window",
	"audio":           "The focused window's border follows what is playing",
	"glow":            "A soft light around the pointer",
	"trail":           "A short tail behind the pointer",
	"trail-path":      "A long tail that keeps the pointer's path",
	"scanlines":       "Fine lines over window contents, like an old monitor",
	"vignette":        "Darker corners on the whole screen",
	"reveal":          "Windows wipe in and out from the left",
	"squash":          "Windows give a little as they move",
	"shattered-glass": "Windows assemble from shards and break apart",
	"old-tv":          "Windows switch on and off like a television",
	"vhs":             "Windows arrive and leave with tape noise",
	"workspace_wipe":  "The next workspace wipes in place",
	"workspace-iris":  "The next workspace opens from a circle",
	"workspace-burn":  "The current workspace burns away",
}

func (f rosterFacts) entry(kind, name string, e *effect) rosterEntry {
	uses := effectUses(f.store, kind, name)
	slotKey := ""
	if len(uses) > 0 {
		slotKey = uses[0]
	}
	out := rosterEntry{Name: effectLabel(name), Desc: effectDescs[name], Enabled: len(uses) > 0, Bundled: true}
	known := knownEffect(kind, name)
	if e == nil {
		out.ID = kind + "/" + name
		// The folder id belongs to the effect installed there, even when that
		// effect has another preset name. Remove and rebuild use this id.
		if folderHoldsAnother(f.userDir, kind, name) {
			out.ID += "/held"
		}
	} else {
		out.ID, out.Path, out.Installed = e.id, filepath.Dir(e.path), true
	}
	for _, key := range effectSlotOrder {
		slot := effectSlots[key]
		if slotKey == "" && slot.kind == kind && (slices.Contains(slot.presets, name) || !known && (kind != "animation" || slot.swaps() == e.swaps)) {
			slotKey = key
		}
	}
	out.SettingKey = effectKeyPrefix + slotKey
	supported := supportsPreset(f.keys, effectSlots[slotKey], name)
	source, pinned := pinnedEffect(out.ID)

	switch {
	case e != nil && e.bundled:
		out.Source, out.Current = "package", true
		out.Docs = umbrielRepo + "/tree/main/examples/effects/" + e.id
	case e != nil:
		out.Source, out.Rebuildable, out.Removable = "built", true, true
		want := source.commit
		pinnedCopy := isPinnedEffectCopy(*e)
		if !known {
			out.Bundled = false
			out.Desc = effectPlace(*e)
		}
		if r := e.receipt; r != nil {
			out.Repo, out.BuiltAt, out.Version = r.Repo, r.At, shortCommit(r.Commit)
			out.Docs = r.Repo
			// A known preset installed from another repository is compared
			// with that repository, not with Ryoku's pinned commit.
			if !pinnedCopy {
				want = f.heads[r.Repo]
			}
			out.Current = want == "" || r.Commit == want
		} else {
			// Without a receipt only a known effect can be fetched again.
			out.Current, out.Rebuildable = !pinnedCopy, pinnedCopy
		}
		out.Repair = pinnedCopy && !out.Current
	default:
		out.Source, out.Rebuildable = "none", pinned && supported
		if pinned {
			out.Docs = source.repo
		}
	}
	// A known effect is fetched into kind/name. Another preset already in that
	// folder stays, so this row cannot install over it.
	if e == nil && folderHoldsAnother(f.userDir, kind, name) {
		out.Rebuildable = false
	}

	switch {
	case e == nil:
		out.Status = "missing"
		if !supported {
			out.Detail = "Needs a newer build of the window manager"
		} else if folderHoldsAnother(f.userDir, kind, name) {
			out.Detail = "That folder holds another effect"
		} else if out.Enabled {
			out.Detail = "Selected, but its files are gone"
		}
	case f.states[name] == "failed":
		out.Status, out.Detail = "failed", "The window manager could not compile it"
	case !out.Current:
		out.Status, out.Detail = "stale", staleDetail(e.receipt)
	case !out.Enabled:
		out.Status = "ready"
	case f.states == nil:
		out.Status = "unreachable"
	case f.states[name] == "":
		out.Status, out.Detail = "failed", "The window manager did not load it"
	default:
		out.Status = "running"
	}
	out.Loaded = out.Enabled && f.states[name] != "" && f.states[name] != "failed"
	if name == "audio" && out.Enabled && !regularFile(audioFeedPath(f.userDir)) {
		out.Detail = "The Audio border needs the audio spectrum feed"
	}
	return out
}

func staleDetail(r *effectReceipt) string {
	if r == nil {
		return "Downloaded before versions were tracked"
	}
	return "A newer copy is available"
}

func shortCommit(commit string) string {
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}

func (f rosterFacts) plugins() []rosterEntry {
	out := []rosterEntry{}
	done := map[string]bool{}
	add := func(kind, name string, e *effect) {
		if !done[kind+"/"+name] {
			done[kind+"/"+name] = true
			out = append(out, f.entry(kind, name, e))
		}
	}
	for _, key := range effectSlotOrder {
		slot := effectSlots[key]
		// A build without the setting has nothing to offer here, except glass,
		// where the page says a newer build brings it.
		if slot.kind != "backdrop" && !supportsPreset(f.keys, slot, "") {
			continue
		}
		for _, name := range slot.presets {
			add(slot.kind, name, findEffect(f.effects, slot.kind, name))
		}
	}
	if f.keys["effects.border"] {
		out = append(out, f.audioFeed())
	}
	out = append(out, f.keysounds())
	for i := range f.effects {
		if e := &f.effects[i]; !e.bundled {
			add(e.kind, e.name, e)
		}
	}
	// A chosen effect whose files are gone is not in the folder any more.
	// Keep its row, so the list can say that.
	for _, key := range effectSlotOrder {
		slot := effectSlots[key]
		name, _ := storeGet(f.store, effectKeyPrefix+key)
		chosen, _ := name.(string)
		if chosen == "" || chosen == "off" || knownEffect(slot.kind, chosen) {
			continue
		}
		if findEffect(f.effects, slot.kind, chosen) == nil {
			add(slot.kind, chosen, nil)
		}
	}
	return out
}

func (f rosterFacts) audioFeed() rosterEntry {
	dir := filepath.Join(f.userDir, audioFeedID)
	out := rosterEntry{
		ID: audioFeedID, Name: "Audio spectrum feed", Desc: "Listens to what is playing for the Audio border, never the microphone",
		Docs: communityRepo + "/blob/main/tools/README.md", Repo: communityRepo, Bundled: true, Source: "none",
		Rebuildable: true, Status: "missing", SettingKey: effectKeyPrefix + "border",
	}
	if !regularFile(audioFeedPath(f.userDir)) {
		return out
	}
	out.Installed, out.Source, out.Path, out.Removable = true, "built", dir, true
	r := readEffectReceipt(dir)
	if r != nil {
		out.Version, out.BuiltAt, out.Current = shortCommit(r.Commit), r.At, r.Commit == communityPin
	}
	out.Enabled = audioFeedWanted(f.store, true)
	out.Loaded = out.Enabled && audioFeedRunning()
	switch {
	case !out.Current:
		out.Status, out.Detail = "stale", staleDetail(r)
	case out.Loaded:
		out.Status = "running"
	case out.Enabled:
		out.Status, out.Detail = "failed", "The feed is not running"
	default:
		out.Status = "ready"
	}
	out.Repair = out.Installed && out.Rebuildable && !out.Current
	return out
}

// keysounds is here because the Sounds page reads its folders from the roster.
func (f rosterFacts) keysounds() rosterEntry {
	v, _ := storeGet(f.store, "wm.umbriel.keysounds.enabled")
	on := v == true
	out := rosterEntry{
		ID: "keysounds", Name: "Key sounds", Desc: "Plays a sound on every key press",
		Docs:   "https://github.com/ryoku-dev/ryoku/blob/unstable-dev/ryoku/hyprland/plugins/keysounds/README.md",
		Sounds: "https://github.com/hainguyents13/mechvibes/tree/main/src/audio", UserSounds: wm.KeysoundsUserDir(), ShippedSounds: wm.KeysoundsShippedDir,
		Bundled: true, Source: "package", Installed: true, Current: true, Enabled: on, Loaded: on, Status: "ready",
		SettingKey: "wm.umbriel.keysounds.enabled",
	}
	if on {
		out.Status = "running"
	}
	return out
}

func (f rosterFacts) roster() effectRoster {
	r := effectRoster{
		Kind:       "effects",
		Compositor: rosterCompositor{Name: "umbriel", Version: strings.TrimPrefix(probeVersion(), "umbriel "), Replaced: compositorReplaced("/proc")},
		Toolchain:  rosterToolchain{OK: true, Missing: []string{}},
		Plugins:    f.plugins(),
		Collection: communityRepo,
	}
	if _, err := exec.LookPath("git"); err != nil {
		r.Toolchain = rosterToolchain{Missing: []string{"git"}}
	}
	return r
}

// compositorReplaced reports whether this user's running Umbriel was started
// from a program an update has since removed.
func compositorReplaced(proc string) bool {
	dirs, _ := os.ReadDir(proc)
	for _, d := range dirs {
		comm, err := os.ReadFile(filepath.Join(proc, d.Name(), "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "umbriel" {
			continue
		}
		if exe, err := os.Readlink(filepath.Join(proc, d.Name(), "exe")); err == nil && strings.HasSuffix(exe, " (deleted)") {
			return true
		}
	}
	return false
}

// rosterPending is what Home and the shell's timer ask: is something the user
// selected not working until it is fetched again?
type rosterPending struct {
	Pending    bool     `json:"pending"`
	Compositor string   `json:"compositor"`
	Plugins    []string `json:"plugins"`
	CanBuild   bool     `json:"canBuild"`
	Title      string   `json:"title,omitempty"`
	Detail     string   `json:"detail,omitempty"`
	Args       []string `json:"args"`
}

func pendingEffects(r effectRoster) rosterPending {
	names := []string{}
	for _, p := range r.Plugins {
		if p.Enabled && p.Rebuildable && p.Status == "missing" {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		return rosterPending{Compositor: r.Compositor.Version, Plugins: names, CanBuild: r.Toolchain.OK, Args: []string{}}
	}
	return rosterPending{
		Pending: true, Compositor: r.Compositor.Version, Plugins: names, CanBuild: r.Toolchain.OK,
		Title: "Install %1 again", Detail: "Selected, but the files for %1 are gone, so it draws nothing.",
		Args: []string{strings.Join(names, ", ")},
	}
}

// buildReport is what an install or update did, per effect.
type buildReport struct {
	Built   []string          `json:"built"`
	Skipped []string          `json:"skipped"`
	Failed  map[string]string `json:"failed"`
}

func newBuildReport() buildReport {
	return buildReport{Built: []string{}, Skipped: []string{}, Failed: map[string]string{}}
}

func (r *buildReport) note(id string, err error) {
	if err != nil {
		r.Failed[id] = err.Error()
	} else {
		r.Built = append(r.Built, id)
	}
}

// refreshEffects downloads effects again: the named ones, every stale one with
// --stale, or every downloaded one with --all.
func refreshEffects(f rosterFacts, args []string, fetch func(string) ([]byte, error)) (buildReport, error) {
	report := newBuildReport()
	var ids []string
	stale, all, pinnedOnly := false, false, false
	for _, a := range args {
		switch {
		case a == "--stale":
			stale = true
		case a == "--all":
			all = true
		case a == "--pinned":
			pinnedOnly = true
		case strings.HasPrefix(a, "-"):
			return report, fmt.Errorf("plugins rebuild: unknown option %s", a)
		default:
			ids = append(ids, a)
		}
	}
	entries := f.plugins()
	for _, id := range ids {
		if !slices.ContainsFunc(entries, func(p rosterEntry) bool { return p.ID == id }) {
			return report, fmt.Errorf("there is no effect called %s", id)
		}
	}
	if len(ids) == 0 && !stale && !all {
		return report, fmt.Errorf("plugins rebuild: name an effect, or use --stale or --all")
	}
	seen := map[string]bool{}
	for _, p := range entries {
		if len(ids) > 0 && !slices.Contains(ids, p.ID) || len(ids) == 0 && !p.Installed {
			continue
		}
		if !p.Rebuildable {
			if len(ids) > 0 && !slices.ContainsFunc(entries, func(other rosterEntry) bool { return other.ID == p.ID && other.Rebuildable }) {
				report.Failed[p.ID] = "it comes with the window manager's own package"
			}
			continue
		}
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		if (pinnedOnly && !p.Repair) || (stale && p.Current) {
			report.Skipped = append(report.Skipped, p.ID)
			continue
		}
		report.note(p.ID, refreshOne(f, p, pinnedOnly, fetch))
	}
	return report, nil
}

// refreshOne fetches the copy that is installed, not whichever known effect
// shares its folder name. A folder that holds another preset is left alone.
func refreshOne(f rosterFacts, p rosterEntry, pinnedOnly bool, fetch func(string) ([]byte, error)) error {
	if p.ID == audioFeedID {
		fmt.Fprintln(os.Stderr, "Downloading "+p.Name)
		return installPinned(p.ID, f.userDir, fetch)
	}
	kind, folder, _ := strings.Cut(p.ID, "/")
	current, err := readEffect(f.userDir, kind, folder)
	if err == nil && isPinnedEffectCopy(current) {
		fmt.Fprintln(os.Stderr, "Downloading "+p.Name)
		return installPinned(p.ID, f.userDir, fetch)
	}
	if pinnedOnly {
		return fmt.Errorf("the installed copy is not a Ryoku-pinned effect")
	}
	if err == nil {
		if current.receipt != nil {
			one, addErr := addEffects(current.receipt.Repo, []string{p.ID})
			if addErr == nil && one.Failed[p.ID] != "" {
				addErr = fmt.Errorf("%s", one.Failed[p.ID])
			}
			return addErr
		}
		return fmt.Errorf("%s holds another effect", p.ID)
	}
	if _, pinned := pinnedEffect(p.ID); pinned {
		fmt.Fprintln(os.Stderr, "Downloading "+p.Name)
		return installPinned(p.ID, f.userDir, fetch)
	}
	one, err := addEffects(p.Repo, []string{p.ID})
	if err == nil && one.Failed[p.ID] != "" {
		err = fmt.Errorf("%s", one.Failed[p.ID])
	}
	return err
}

// folderHoldsAnother reports a user folder named for a known effect whose
// preset is a different one.
func folderHoldsAnother(userDir, kind, name string) bool {
	if userDir == "" || !knownEffect(kind, name) {
		return false
	}
	e, err := readEffect(userDir, kind, name)
	return err == nil && e.name != name
}

// removeEffect deletes a downloaded effect nothing uses.
func removeEffect(f rosterFacts, id string) error {
	var found *rosterEntry
	for _, p := range f.plugins() {
		if p.ID != id {
			continue
		}
		// A known effect can share this folder id with the effect installed
		// there. Remove the installed copy.
		if found == nil || p.Installed && p.Removable {
			entry := p
			found = &entry
		}
	}
	if found != nil {
		p := *found
		if !p.Removable {
			return fmt.Errorf("%s comes with the window manager and cannot be removed here", p.Name)
		}
		if p.Enabled {
			return fmt.Errorf("%s is in use; choose something else first", p.Name)
		}
		for _, e := range f.effects {
			if slices.Contains(e.include, filepath.Join(p.Path, "effect.toml")) {
				return fmt.Errorf("%s needs it; remove that first", effectLabel(e.name))
			}
		}
		return os.RemoveAll(p.Path)
	}
	return fmt.Errorf("there is no effect called %s", id)
}

type checkResult struct {
	Message string `json:"message"`
	// Update is set when the compositor itself has newer source to build.
	Update bool `json:"update"`
	Stale  int  `json:"stale"`
}

func checkEffects(f rosterFacts) (checkResult, error) {
	var out checkResult
	if err := checkEffectRepositories(f.userDir, f.effects); err != nil {
		return out, err
	}
	f.heads = upstreamHeads(f.userDir)
	for _, p := range f.plugins() {
		if p.Status == "stale" {
			out.Stale++
		}
	}
	if developmentChannel().Check {
		changed, err := checkDevelopmentRevisions()
		if err != nil {
			return out, err
		}
		out.Update = changed
	}
	switch {
	case out.Update:
		out.Message = "A newer development build is available."
	case out.Stale > 0:
		out.Message = "Newer copies of some effects are available."
	default:
		out.Message = "Everything is up to date."
	}
	return out, nil
}

// reapplyEffects writes the settings again after effect files changed, so a
// setting that named a missing effect starts working without a visit to it.
func reapplyEffects() error {
	store, err := readStore(audioFeedStorePath())
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	body, _, _ := renderSettings(store)
	if err := writeSettingsFile(body); err != nil {
		return err
	}
	return syncAudioFeed(store)
}

func runPlugins(args []string) error {
	verb := ""
	if len(args) > 0 {
		verb, args = args[0], args[1:]
	}
	reply := func(v any, err error) error {
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(v)
	}
	switch verb {
	case "list", "inspect":
		r := gatherRoster().roster()
		if verb == "list" {
			ch := developmentChannel()
			r.Channel = &ch
		} else {
			// Older Doctor clients must not take the interactive rebuild path.
			for i := range r.Plugins {
				p := &r.Plugins[i]
				p.Rebuildable = false
				if p.Status == "stale" {
					p.Status = ""
				}
			}
		}
		return reply(r, nil)
	case "pending":
		return reply(pendingEffects(gatherRoster().roster()), nil)
	case "check":
		return reply(checkEffects(gatherRoster()))
	case "sync":
		// apply already wrote everything an effect needs. The login autostart
		// calls this once the compositor runs, which starts a saved Audio border's feed.
		store, err := readStore(audioFeedStorePath())
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := syncAudioFeed(store); err != nil {
			return err
		}
		return reply(map[string]bool{"synced": true}, nil)
	case "rebuild":
		report, err := refreshEffects(gatherRoster(), args, downloadEffect)
		if err == nil && len(report.Built) > 0 {
			err = reapplyEffects()
		}
		return reply(report, err)
	case "add":
		if len(args) == 2 && args[0] == "--inspect" {
			return reply(inspectEffects(args[1]))
		}
		if len(args) < 2 || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("plugins add: expected [--inspect] <repository> [<effect>...]")
		}
		report, err := addEffects(args[0], args[1:])
		if err == nil && len(report.Built) > 0 {
			err = reapplyEffects()
		}
		return reply(report, err)
	case "remove":
		if len(args) != 1 {
			return fmt.Errorf("plugins remove: expected one effect")
		}
		if err := removeEffect(gatherRoster(), args[0]); err != nil {
			return err
		}
		return reply(map[string]string{"removed": args[0]}, nil)
	}
	return fmt.Errorf("plugins needs list|inspect|pending|check|rebuild|sync|add|remove")
}
