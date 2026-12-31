package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Switching subshells works like a switch. What a subshell's presets set
// outside its own settings (theme, fonts, window look, light or dark, the dock
// switch) goes back to the person's own when they leave it, and returns when
// they come back. A value changed by hand since is theirs and stays.
type switchLook struct {
	Of      string                                `json:"of"`      // the subshell in use
	Own     map[string]json.RawMessage            `json:"own"`     // the person's values from before it
	Applied map[string]json.RawMessage            `json:"applied"` // what it set
	Kept    map[string]map[string]json.RawMessage `json:"kept"`    // what each subshell had when left
	Stamp   string                                `json:"stamp"`   // the look Of's preset had when it was applied
	KeptFor map[string]string                     `json:"keptFor"` // and the one each Kept belongs to
	// what the last apply wrote over, for Settings' Undo
	Before        map[string]json.RawMessage `json:"before,omitempty"`
	BeforeApplied map[string]json.RawMessage `json:"beforeApplied,omitempty"`
	// and what stood right after it: anything else now was done by hand since
	After map[string]json.RawMessage `json:"after,omitempty"`
}

// lookStamp is what an item's own desktop sets now. An update that changes it
// drops what was kept from the old one; empty when the item cannot say.
func lookStamp(itemID string) string {
	item, err := installedPresetItem(itemID)
	if err != nil {
		return ""
	}
	preset, err := itemPreset(item, itemID+"-default")
	if err != nil {
		return ""
	}
	var plan lookPlan
	if preset.System != nil {
		if plan, err = planLookSystem(item, *preset.System); err != nil {
			return ""
		}
	}
	raw, _ := json.Marshal(plannedLook(preset, plan))
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func switchLookPath() string { return filepath.Join(storeStateDir(), "switch-look.json") }

func readSwitchLook() (switchLook, error) {
	state := switchLook{}
	raw, err := os.ReadFile(switchLookPath())
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	} else if err == nil && decodeOneJSON(raw, &state) != nil {
		// keep the bad file for a look, and start over: a value this loses
		// stays as it is on screen
		state = switchLook{}
		err = os.Rename(switchLookPath(), switchLookPath()+".bad")
	}
	if state.Own == nil {
		state.Own = map[string]json.RawMessage{}
	}
	if state.Applied == nil {
		state.Applied = map[string]json.RawMessage{}
	}
	if state.Kept == nil {
		state.Kept = map[string]map[string]json.RawMessage{}
	}
	if state.KeptFor == nil {
		state.KeptFor = map[string]string{}
	}
	return state, err
}

func writeSwitchLook(state switchLook) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(switchLookPath(), append(raw, '\n'), 0o644)
}

// plannedLook is what a preset apply is about to write to shared values, in
// look-restore.json's keys.
func plannedLook(preset subshellPreset, plan lookPlan) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	put := func(key string, value any) {
		if raw, err := json.Marshal(value); err == nil {
			out[key] = compactJSON(raw)
		}
	}
	if value, ok := preset.Settings["dock.enabled"]; ok {
		put("shell.dock.enabled", value)
	}
	for leaf, value := range plan.desktop {
		put("desktop.appearance."+leaf, value)
	}
	for key, value := range plan.shell {
		put("shell."+key, value)
	}
	if plan.mode != "" {
		put("mode", plan.mode)
	}
	if plan.wallpaper != "" {
		// setting a wallpaper turns the colours back to following it
		if _, ok := out["shell.theme.theme"]; !ok {
			put("shell.theme.theme", nil)
		}
		put("wallpaper", map[string]string{"*": plan.wallpaper})
	}
	return out
}

// readLookValues is the current value of each key; null is a key not set.
func readLookValues(keys []string) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if len(keys) == 0 {
		return values, nil
	}
	shell, err := readConfigState(defaultShellConfigPath())
	if err != nil {
		return nil, err
	}
	desktop, err := readConfigState(desktopConfigPath())
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if key == "wallpaper" {
			raw, err := json.Marshal(currentWallpapers())
			if err != nil {
				return nil, err
			}
			values[key] = raw
			continue
		}
		if key == "mode" {
			out, err := lookRun("ryogami", "settings", "get", "theme.mode")
			if err != nil {
				return nil, err
			}
			values[key] = compactJSON(out)
			continue
		}
		var value any
		if rest, ok := strings.CutPrefix(key, "shell."); ok {
			value = getDottedConfig(shell, rest)
		} else {
			value = getDottedConfig(desktop, key)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		values[key] = compactJSON(raw)
	}
	return values, nil
}

func compactJSON(raw []byte) json.RawMessage {
	var out bytes.Buffer
	if json.Compact(&out, raw) != nil {
		return bytes.TrimSpace(raw)
	}
	return out.Bytes()
}

// leaveSwitchLook puts the person's own values back before arriving's preset
// writes, and remembers what the subshell being left had.
func leaveSwitchLook(arriving string) error {
	state, err := readSwitchLook()
	if err != nil {
		return err
	}
	if !isRegularFile(switchLookPath()) {
		if err := adoptSwitchLook(&state); err != nil {
			return err
		}
		if err := writeSwitchLook(state); err != nil {
			return err
		}
	}
	if state.Of == "" {
		// values held for a switch Settings never finished
		if len(state.Own) > 0 {
			state.Own = map[string]json.RawMessage{}
			return writeSwitchLook(state)
		}
		return nil
	}
	if state.Of == arriving {
		return nil
	}
	keys := make([]string, 0, len(state.Applied))
	for key := range state.Applied {
		keys = append(keys, key)
	}
	now, err := readLookValues(keys)
	if err != nil {
		return err
	}
	back := map[string]json.RawMessage{}
	kept := map[string]json.RawMessage{}
	for key, applied := range state.Applied {
		own := compactJSON(state.Own[key])
		if !bytes.Equal(now[key], compactJSON(applied)) || bytes.Equal(now[key], own) {
			continue
		}
		back[key], kept[key] = own, now[key]
	}
	if err := writeLookValues(back); err != nil {
		return err
	}
	// the snapshot's look is back, so there is nothing left for it to offer
	if snapshot, exists, err := readLookSnapshot(); err == nil && exists && snapshot.Current != nil &&
		snapshot.Current.Item == state.Of && snapshot.Values["wallpaper"] == nil && lookIsBack(snapshot) {
		if err := os.Remove(lookRestorePath()); err != nil {
			return err
		}
	}
	state.Kept[state.Of], state.KeptFor[state.Of] = kept, state.Stamp
	state.Of, state.Own, state.Applied = "", map[string]json.RawMessage{}, map[string]json.RawMessage{}
	return writeSwitchLook(state)
}

func lookIsBack(snapshot lookSnapshot) bool {
	keys := make([]string, 0, len(snapshot.Values))
	for key := range snapshot.Values {
		keys = append(keys, key)
	}
	now, err := readLookValues(keys)
	if err != nil {
		return false
	}
	for key, value := range snapshot.Values {
		if !bytes.Equal(now[key], compactJSON(value)) {
			return false
		}
	}
	return true
}

// currentSubshell is shell.json's choice.
func currentSubshell() string {
	shell, err := readConfigState(defaultShellConfigPath())
	if err != nil {
		return ""
	}
	id, _ := shell["subshell"].(string)
	return id
}

// leaveSwitchedAway runs on every commit of the selection. It leaves a subshell
// shell.json no longer names (another one, none, or removed). The first run
// also records one that was in use before there was a ledger; the file is
// written even when empty, so that happens once.
func leaveSwitchedAway() error {
	state, err := readSwitchLook()
	if err != nil {
		return err
	}
	if !isRegularFile(switchLookPath()) {
		if err := adoptSwitchLook(&state); err != nil {
			return err
		}
		return writeSwitchLook(state)
	}
	in := currentSubshell()
	// values held with no subshell are a switch Settings has not finished
	if state.Of == in || state.Of == "" && len(state.Own) > 0 {
		return nil
	}
	// Undo of a switch writes the arriving subshell's values before this commit,
	// so they are read before the last one takes its own back
	held := switchLook{Own: map[string]json.RawMessage{}, Applied: map[string]json.RawMessage{}}
	if err := adoptSwitchLook(&held); err != nil {
		return err
	}
	left := state
	now, err := readLookValues(slices.Collect(maps.Keys(state.After)))
	if err != nil {
		return err
	}
	byHand := func(key string) bool {
		return left.After[key] != nil && !bytes.Equal(now[key], compactJSON(left.After[key]))
	}
	if state.Of != "" {
		if err := leaveSwitchLook(in); err != nil {
			return err
		}
	}
	// one switched back to (Undo) returns as it was left; an apply that follows
	// this commit writes the same again, so Kept stays for it
	if kept := state.Kept[in]; len(kept) > 0 && state.KeptFor[in] == lookStamp(in) {
		for key, value := range kept {
			if !byHand(key) {
				held.Of, held.Applied[key] = in, value
			}
		}
	}
	if held.Of == "" {
		return nil
	}
	keys := make([]string, 0, len(held.Applied))
	for key := range held.Applied {
		keys = append(keys, key)
	}
	own, err := readLookValues(keys)
	if err != nil {
		return err
	}
	again := map[string]json.RawMessage{}
	for key, value := range held.Applied {
		if !bytes.Equal(own[key], compactJSON(value)) {
			again[key] = value
		}
	}
	if err := writeLookValues(again); err != nil {
		return err
	}
	if state, err = readSwitchLook(); err != nil {
		return err
	}
	// the person's own is what the subshell just left was holding, where it held one
	for key := range held.Applied {
		if value, ok := left.Own[key]; ok {
			own[key] = value
		}
	}
	state.Of, state.Own, state.Applied, state.Stamp = held.Of, own, held.Applied, lookStamp(held.Of)
	return writeSwitchLook(state)
}

// adoptSwitchLook covers a subshell applied before there was a ledger. Only a
// value still exactly as its preset sets it is the subshell's: it goes back to
// the person's own from the look snapshot, else to Ryoku's default.
func adoptSwitchLook(state *switchLook) error {
	in := currentSubshell()
	if in == "" || in == shellFallbackID {
		return nil
	}
	presetID := in + "-default"
	own := map[string]json.RawMessage{"mode": json.RawMessage(`"smart"`)} // ryogami's default
	if snapshot, exists, err := readLookSnapshot(); err == nil && exists && snapshot.Current != nil && snapshot.Current.Item == in {
		presetID = snapshot.Current.Preset
		for key, value := range snapshot.Values {
			own[key] = value
		}
	}
	// an item that is gone or cannot be read leaves every value where it is
	item, err := installedPresetItem(in)
	if err != nil {
		return nil
	}
	preset, err := itemPreset(item, presetID)
	if err != nil {
		return nil
	}
	var plan lookPlan
	if preset.System != nil {
		if plan, err = planLookSystem(item, *preset.System); err != nil {
			return nil
		}
	}
	planned := plannedLook(preset, plan)
	// there is no default wallpaper, only the person's own in the snapshot
	delete(planned, "wallpaper")
	if walls := currentWallpapers(); own["wallpaper"] != nil && plan.wallpaper != "" && allShow(walls, plan.wallpaper) {
		if raw, err := json.Marshal(walls); err == nil {
			state.Own["wallpaper"], state.Applied["wallpaper"], state.Of = own["wallpaper"], raw, in
		}
	}
	keys := make([]string, 0, len(planned))
	for key := range planned {
		keys = append(keys, key)
	}
	now, err := readLookValues(keys)
	if err != nil {
		return err
	}
	for key, value := range planned {
		if !bytes.Equal(now[key], value) {
			continue
		}
		if state.Own[key] = own[key]; own[key] == nil {
			state.Own[key] = json.RawMessage("null")
		}
		state.Applied[key], state.Of = value, in
	}
	if state.Of == in {
		state.Stamp = lookStamp(in)
	}
	return nil
}

func allShow(walls map[string]string, path string) bool {
	for _, shown := range walls {
		if shown != path {
			return false
		}
	}
	return len(walls) > 0
}

// intendSwitchLook is written before the apply, so a switch cut off halfway
// still knows the person's own values.
func intendSwitchLook(item string, prior, planned map[string]json.RawMessage) error {
	state, err := readSwitchLook()
	if err != nil {
		return err
	}
	if !isRegularFile(switchLookPath()) {
		if err := adoptSwitchLook(&state); err != nil {
			return err
		}
	}
	state.Of, state.Stamp = item, lookStamp(item)
	for key, value := range planned {
		if _, known := state.Own[key]; !known && prior[key] != nil {
			state.Own[key] = prior[key]
		}
		state.Applied[key] = value
	}
	return writeSwitchLook(state)
}

// recordSwitchLook notes what an apply of the subshell in use just set, and on a
// whole switch puts back what it had the last time. prior holds the values from
// before the apply.
func recordSwitchLook(item string, whole bool, prior map[string]json.RawMessage) error {
	state, err := readSwitchLook()
	if err != nil {
		return err
	}
	if currentSubshell() != item {
		if len(state.Before) == 0 {
			return nil
		}
		if err := noteAfter(&state); err != nil {
			return err
		}
		return writeSwitchLook(state)
	}
	state.Of = item
	note := func(values map[string]json.RawMessage) error {
		keys := make([]string, 0, len(values))
		for key, before := range values {
			keys = append(keys, key)
			if _, known := state.Own[key]; !known {
				state.Own[key] = before
			}
		}
		now, err := readLookValues(keys)
		for key, value := range now {
			state.Applied[key] = value
		}
		return err
	}
	if err := note(prior); err != nil {
		return err
	}
	state.Stamp = lookStamp(item)
	if whole && state.KeptFor[item] != state.Stamp {
		delete(state.Kept, item)
	}
	if kept := state.Kept[item]; whole && len(kept) > 0 {
		keys := make([]string, 0, len(kept))
		for key := range kept {
			keys = append(keys, key)
		}
		before, err := readLookValues(keys)
		if err != nil {
			return err
		}
		if err := writeLookValues(kept); err != nil {
			return err
		}
		if err := note(before); err != nil {
			return err
		}
		delete(state.Kept, item)
	}
	if err := noteAfter(&state); err != nil {
		return err
	}
	return writeSwitchLook(state)
}

// leaveForSettings is for Settings, which writes a switch itself so it can undo
// it: the last subshell is left first, and the person's values for what the new
// preset sets are held until look-apply records it.
func leaveForSettings(itemID, presetID string) error {
	item, err := installedPresetItem(itemID)
	if err != nil {
		return err
	}
	preset, err := itemPreset(item, presetID)
	if err != nil {
		return err
	}
	var plan lookPlan
	if preset.System != nil {
		if plan, err = planLookSystem(item, *preset.System); err != nil {
			return err
		}
	}
	if err := leaveSwitchLook(itemID); err != nil {
		return err
	}
	state, err := readSwitchLook()
	if err != nil || state.Of != "" {
		return err
	}
	planned := plannedLook(preset, plan)
	keys := make([]string, 0, len(planned))
	for key := range planned {
		keys = append(keys, key)
	}
	if state.Own, err = readLookValues(keys); err != nil {
		return err
	}
	return writeSwitchLook(state)
}

// beginSwitchLook reads the values an apply of item is about to write, and for
// the subshell in use records them first. Its errors only cost the switch back,
// so they are reported by the calls after the apply.
func beginSwitchLook(item string, whole bool, preset subshellPreset, plan lookPlan) map[string]json.RawMessage {
	planned := plannedLook(preset, plan)
	keys := make([]string, 0, len(planned))
	for key := range planned {
		keys = append(keys, key)
	}
	prior, err := readLookValues(keys)
	if err == nil && len(planned) > 0 {
		err = holdForUndo(prior)
	}
	if err == nil && len(planned) > 0 && (whole || currentSubshell() == item) {
		err = intendSwitchLook(item, prior, planned)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "switch look:", err)
	}
	return prior
}

// holdForUndo keeps what an apply is about to write over.
// ponytail: one level, as a second Undo finds nothing held; a stack if asked.
func holdForUndo(prior map[string]json.RawMessage) error {
	state, err := readSwitchLook()
	if err != nil || !isRegularFile(switchLookPath()) {
		return err
	}
	state.Before, state.BeforeApplied, state.After = prior, maps.Clone(state.Applied), nil
	return writeSwitchLook(state)
}

// noteAfter reads what stands now an apply has written, of everything an Undo
// of it could touch: what it set and what a subshell left earlier would bring.
func noteAfter(state *switchLook) error {
	if len(state.Before) == 0 {
		return nil
	}
	keys := slices.Collect(maps.Keys(state.Before))
	for _, kept := range state.Kept {
		keys = slices.AppendSeq(keys, maps.Keys(kept))
	}
	after, err := readLookValues(keys)
	state.After = after
	return err
}

// undoSwitchLook puts back what the last apply wrote over: Settings' Undo of an
// apply that did not change subshells, where no switch brings the look back.
// A value changed by hand since the apply stays.
func undoSwitchLook() error {
	state, err := readSwitchLook()
	if err != nil || len(state.Before) == 0 {
		return err
	}
	now, err := readLookValues(slices.Collect(maps.Keys(state.Before)))
	if err != nil {
		return err
	}
	back := map[string]json.RawMessage{}
	for key, before := range state.Before {
		if state.After[key] != nil && bytes.Equal(now[key], compactJSON(state.After[key])) && !bytes.Equal(now[key], compactJSON(before)) {
			back[key] = before
			if applied, ok := state.BeforeApplied[key]; ok {
				state.Applied[key] = applied
			} else {
				delete(state.Applied, key)
			}
		} else if applied, ok := state.BeforeApplied[key]; ok && bytes.Equal(now[key], compactJSON(applied)) {
			state.Applied[key] = applied
		}
	}
	if err := writeLookValues(back); err != nil {
		return err
	}
	state.Before, state.BeforeApplied = nil, nil
	return writeSwitchLook(state)
}
