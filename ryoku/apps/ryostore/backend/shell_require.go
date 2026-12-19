package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// shellRequirement is one selection that names something neither shipped nor
// installed. Category and ID name the catalogue item that provides it, empty
// when no item does; Available says that item can be installed here now.
// Paused marks a part whose item is listed but paused: its selection is kept.
// Part is the part key that serves the selection, empty for an item that
// installs whole.
type shellRequirement struct {
	Selection string `json:"selection"`
	Value     string `json:"value"`
	Category  string `json:"category"`
	ID        string `json:"id"`
	Available bool   `json:"available"`
	Paused    bool   `json:"paused,omitempty"`
	Part      string `json:"part,omitempty"`
}

// shellsRequireResult is one shells-require run. Kept lists the parts whose
// owning item is listed but paused, and the bar or subshell this run could not
// install: their selection stays, Ryoku's own part draws meanwhile, and a
// later run installs the item once it can.
type shellsRequireResult struct {
	Missing   []shellRequirement `json:"missing"`
	Installed []shellRequirement `json:"installed"`
	FellBack  []shellRequirement `json:"fellBack"`
	Kept      []shellRequirement `json:"kept"`
	// Backup is the shell.json copy made before a bar or subshell fallback.
	Backup string `json:"backup,omitempty"`
}

// pausedPart reports a selection whose owning catalogue item is listed but
// paused. A paused bar or subshell keeps its selection like a paused part:
// the Store cannot install it this run, but a later run can. Only selections
// nothing offers fall back.
func pausedPart(offer shellOffer, offered bool) bool {
	return offered && offer.Entry.DownloadPaused
}

func keptRequirementMessage(requirement shellRequirement) string {
	if !requirement.Paused {
		return fmt.Sprintf("keeping %s %s until it can be installed", requirement.Selection, requirement.Value)
	}
	return fmt.Sprintf("%s is paused; keeping %s selection until it can be installed", requirement.ID, requirement.Selection)
}

// keepUnservedShell reports a bar or subshell selection this run could not
// judge: the catalogue did not load, or its item failed to install. Falling
// back would lose a v1 user's bar for good over a network error, so it stays
// and the next run retries. A retired id still falls back.
func keepUnservedShell(requirement shellRequirement, catalogueLoaded bool, failed map[string]bool) bool {
	if requirement.Selection != "barStyle" && requirement.Selection != "subshell" || retiredOffering("subshells", requirement.Value) {
		return false
	}
	return !catalogueLoaded || failed[requirement.Category+"/"+requirement.ID]
}

// backUpShellConfig copies shell.json beside itself before a bar or subshell
// fallback rewrites it, so the user's old choice can be restored by hand. It
// returns the copy's path, or "" when there was nothing to back up.
func backUpShellConfig() (string, error) {
	path := defaultShellConfigPath()
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	backup := filepath.Join(filepath.Dir(path), "shell.json.before-fallback-"+time.Now().UTC().Format("20060102T150405Z"))
	handle, err := os.OpenFile(backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if os.IsExist(err) {
		return backup, nil
	}
	if err != nil {
		return "", err
	}
	_, writeErr := handle.Write(raw)
	if err := errors.Join(writeErr, handle.Close()); err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	return backup, nil
}

// shellOffer is one catalogue item that may serve a selection.
type shellOffer struct {
	Category    string
	Entry       ProductEntry
	Installable bool
}

// shellCatalogue is what the catalogue offers, indexed by the selection value
// each item serves; parts is keyed by kind, then contribution id. Unreachable
// sources leave it empty and loaded false.
type shellCatalogue struct {
	products map[string]shellOffer
	byID     map[string]shellOffer
	parts    map[string]map[string]shellOffer
	loaded   bool
}

func loadShellCatalogue(ctx context.Context, cache *Cache) shellCatalogue {
	catalogue := shellCatalogue{
		products: map[string]shellOffer{}, byID: map[string]shellOffer{}, parts: map[string]map[string]shellOffer{},
	}
	// Only the unified catalogue may supply new or repaired installations.
	for _, category := range []string{"subshells"} {
		entries, _, err := loadProductRegistry(ctx, cache, category, false)
		if err != nil {
			continue
		}
		catalogue.loaded = true
		for _, entry := range entries {
			if retiredOffering(category, entry.ID) {
				continue
			}
			offer := shellOffer{Category: category, Entry: entry, Installable: shellEntryInstallable(entry)}
			catalogue.products[category+"/"+entry.ID] = offer
			catalogue.byID[entry.ID] = offer
			if entry.Provides == nil {
				continue
			}
			for kind, ids := range *entry.Provides {
				if catalogue.parts[kind] == nil {
					catalogue.parts[kind] = map[string]shellOffer{}
				}
				for _, id := range ids {
					catalogue.parts[kind][id] = offer
				}
			}
		}
	}
	return catalogue
}

// shellEntryInstallable applies the same gates the install transaction does:
// paused downloads, the window manager and the edition.
func shellEntryInstallable(entry ProductEntry) bool {
	if entry.DownloadPaused {
		return false
	}
	if ok, _ := productWindowManagerGate(entry.WindowManager); !ok {
		return false
	}
	ok, _ := productPackageManagerGate(entry.PackageManagers)
	return ok
}

// servedShellSelections is everything this machine can serve right now:
// the installed bars of shipped and installed items, their installed full
// desktops, and their contributions by kind. What an item has but is written
// for another window manager is in gatedBars and gatedParts instead:
// installed, yet never served here.
type servedShellSelections struct {
	items      map[string]bool
	desktops   map[string]bool
	parts      map[string]map[string]bool
	gatedBars  map[string]bool
	gatedParts map[string]map[string]ShellContribution
}

func loadServedShellSelections() (servedShellSelections, error) {
	served := servedShellSelections{
		items: map[string]bool{}, desktops: map[string]bool{}, parts: map[string]map[string]bool{},
		gatedBars: map[string]bool{}, gatedParts: map[string]map[string]ShellContribution{},
	}
	items, _, err := shellInventory()
	if err != nil {
		return served, err
	}
	for _, item := range items {
		switch {
		case !item.barInstalled() && !item.desktopInstalled():
			// a split install without its bar serves only its contributions
		case partWindowManagerGate(item.Shell.BarWindowManager):
			served.items[item.ID] = served.items[item.ID] || item.barInstalled()
			served.desktops[item.ID] = served.desktops[item.ID] || item.desktopInstalled()
		default:
			served.gatedBars[item.ID] = true
		}
		for kind, contributions := range item.Shell.Provides {
			if served.parts[kind] == nil {
				served.parts[kind] = map[string]bool{}
				served.gatedParts[kind] = map[string]ShellContribution{}
			}
			for _, contribution := range contributions {
				if partWindowManagerGate(contribution.WindowManager) {
					served.parts[kind][contribution.ID] = true
				} else {
					served.gatedParts[kind][contribution.ID] = contribution
				}
			}
		}
	}
	// a part some item serves here is served, whichever other item gates it
	for kind, gated := range served.gatedParts {
		for id := range gated {
			if served.parts[kind][id] {
				delete(gated, id)
			}
		}
	}
	for id := range served.gatedBars {
		if served.items[id] {
			delete(served.gatedBars, id)
		}
	}
	return served, nil
}

// servesPart reports whether value is the kind's builtin, an installed
// contribution, or a ship-or-install single-folder product chosen by the same
// setting (a flat store dock, launcher, OSD, notification or sidebar design).
func (served servedShellSelections) servesPart(kind componentKind, value string) bool {
	if value == "" || value == kind.Builtin || served.parts[kind.ID][value] {
		return true
	}
	product, ok := shellQMLProductSelectedLike(kind)
	return ok && (product.builtins[value] || productInstalled(product.category.ID, value))
}

// findMissingShellSelections lists every selection the machine cannot serve,
// the bar and subshell first, then each kind in components.json order. A
// desktop widget set is missing when a catalogue item provides it, nothing
// installed does, and one of its widgets is switched on in widgets.json.
func findMissingShellSelections(ctx context.Context, cache *Cache, catalogue shellCatalogue) ([]shellRequirement, error) {
	served, err := loadServedShellSelections()
	if err != nil {
		return nil, err
	}
	selections := readShellSelections()
	missing := []shellRequirement{}
	// runsHere is false for a part written for another window manager: it is
	// neither installable for this selection nor kept like a paused part, so
	// the selection falls back.
	add := func(selection, value, part string, offer shellOffer, offered, runsHere bool) {
		requirement := shellRequirement{Selection: selection, Value: value}
		if offered {
			requirement.Category, requirement.ID = offer.Category, offer.Entry.ID
			requirement.Available = offer.Installable && runsHere
			requirement.Paused = runsHere && pausedPart(offer, offered)
			requirement.Part = offeredPart(offer.Entry, part)
		}
		missing = append(missing, requirement)
	}
	barRuns := func(id string, offer shellOffer, offered bool) bool {
		if served.gatedBars[id] {
			return false
		}
		if !offered {
			return true
		}
		manifest, err := loadProductManifestFrom(ctx, cache, offer.Category, offer.Entry, false)
		return err != nil || manifest.Shell == nil || partWindowManagerGate(manifest.Shell.BarWindowManager)
	}
	if !served.items[selections.BarStyle] {
		offer, offered := catalogue.byID[selections.BarStyle]
		add("barStyle", selections.BarStyle, partBar, offer, offered, barRuns(selections.BarStyle, offer, offered))
	}
	if selections.Subshell != "" && !served.desktops[selections.Subshell] {
		offer, offered := catalogue.byID[selections.Subshell]
		add("subshell", selections.Subshell, partDesktop, offer, offered, barRuns(selections.Subshell, offer, offered))
	}
	for _, kind := range selections.Kinds {
		switch {
		case kind.Family == "widgets":
			setIDs := make([]string, 0, len(catalogue.parts[kind.ID])+len(served.gatedParts[kind.ID]))
			for setID := range catalogue.parts[kind.ID] {
				setIDs = append(setIDs, setID)
			}
			for setID := range served.gatedParts[kind.ID] {
				if _, listed := catalogue.parts[kind.ID][setID]; !listed {
					setIDs = append(setIDs, setID)
				}
			}
			sort.Strings(setIDs)
			for _, setID := range setIDs {
				if served.parts[kind.ID][setID] {
					continue
				}
				offer, offered := catalogue.parts[kind.ID][setID]
				contribution, installed := served.gatedParts[kind.ID][setID]
				if !installed {
					var err error
					if contribution, err = offeredContribution(ctx, cache, offer, kind.ID, setID); err != nil {
						continue
					}
				}
				if !widgetSetEnabled(selections.Widgets, contribution) {
					continue
				}
				add(kind.requirementName(), setID, contributionPartKey(kind.ID, setID), offer, offered, partWindowManagerGate(contribution.WindowManager))
			}
		case kind.Family != "bar":
			if value := selections.Parts[kind.ID]; !served.servesPart(kind, value) {
				offer, offered := catalogue.parts[kind.ID][value]
				runsHere := true
				if _, gated := served.gatedParts[kind.ID][value]; gated {
					runsHere = false
				} else if offered {
					if contribution, err := offeredContribution(ctx, cache, offer, kind.ID, value); err == nil {
						runsHere = partWindowManagerGate(contribution.WindowManager)
					}
				}
				add(kind.requirementName(), value, contributionPartKey(kind.ID, value), offer, offered, runsHere)
			}
		}
	}
	return missing, nil
}

// offeredPart is the part of a catalogue item that serves a selection: the
// part itself when the item lists it, the full desktop when it is split but
// has no such part (a bar that is the desktop's own entry), and "" for an
// item that installs whole.
func offeredPart(entry ProductEntry, key string) string {
	if len(entry.Parts) == 0 {
		return ""
	}
	if _, ok := entry.Parts[key]; ok {
		return key
	}
	return partDesktop
}

// productInstalled reports an install of category/id from any store.
func productInstalled(category, id string) bool {
	if !productIDPattern.MatchString(id) {
		return false
	}
	for _, owner := range productOwners(category, id) {
		if _, err := readSourceReceipt(owner, category, id); err == nil {
			return true
		}
	}
	return false
}

// offeredContribution reads one contribution, with its inline data, from the
// offering item's manifest.
func offeredContribution(ctx context.Context, cache *Cache, offer shellOffer, kind, id string) (ShellContribution, error) {
	manifest, err := loadProductManifestFrom(ctx, cache, offer.Category, offer.Entry, false)
	if err != nil {
		return ShellContribution{}, err
	}
	for _, contribution := range manifest.Shell.Provides[kind] {
		if contribution.ID == id {
			return contribution, nil
		}
	}
	return ShellContribution{}, fmt.Errorf("%s/%s does not provide %s %s", offer.Category, offer.Entry.ID, kind, id)
}

// runShellsRequire is `ryostore internal shells-require`. install adds the
// missing items the catalogue offers, as the calling user; fallback then
// resets every selection that still cannot be served.
func runShellsRequire(install, fallback bool) (shellsRequireResult, error) {
	ctx := context.Background()
	if separateStderr(os.Stdout, os.Stderr) {
		ctx = withProgress(ctx, newProgressReporter(os.Stderr))
	}
	cache := newCatalogCache()
	result := shellsRequireResult{
		Missing: []shellRequirement{}, Installed: []shellRequirement{}, FellBack: []shellRequirement{}, Kept: []shellRequirement{},
	}
	var failures []error
	failed := map[string]bool{}
	if install {
		if err := migrateLegacyShellProducts(ctx, cache); err != nil {
			failures = append(failures, err)
		}
	}
	catalogue := loadShellCatalogue(ctx, cache)
	missing, err := findMissingShellSelections(ctx, cache, catalogue)
	if err != nil {
		return result, err
	}
	result.Missing = missing
	if install {
		// One install per item covers every missing selection it serves: the
		// parts they name, or the whole item when one of them needs it.
		order := []string{}
		first := map[string]shellRequirement{}
		parts := map[string][]string{}
		whole := map[string]bool{}
		for _, requirement := range missing {
			key := requirement.Category + "/" + requirement.ID
			if !requirement.Available {
				continue
			}
			if _, seen := first[key]; !seen {
				order = append(order, key)
				first[key] = requirement
			}
			if requirement.Part == "" {
				whole[key] = true
			} else {
				parts[key] = append(parts[key], requirement.Part)
			}
		}
		for _, key := range order {
			requirement := first[key]
			offer := catalogue.products[key]
			var err error
			if whole[key] {
				err = installProduct(ctx, cache, requirement.Category, offer.Entry)
			} else {
				err = installProductParts(ctx, cache, requirement.Category, offer.Entry, parts[key])
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("install %s: %w", key, err))
				failed[key] = true
				continue
			}
			result.Installed = append(result.Installed, requirement)
		}
	}
	if fallback {
		remaining, err := findMissingShellSelections(ctx, cache, catalogue)
		if err != nil {
			return result, err
		}
		backedUp := false
		for _, requirement := range remaining {
			if requirement.Paused || keepUnservedShell(requirement, catalogue.loaded, failed) {
				result.Kept = append(result.Kept, requirement)
				continue
			}
			if !backedUp && (requirement.Selection == "barStyle" || requirement.Selection == "subshell") {
				backup, err := backUpShellConfig()
				if err != nil {
					return result, err
				}
				result.Backup = backup
				backedUp = true
			}
			if err := fallBackShellSelection(ctx, cache, catalogue, requirement); err != nil {
				return result, err
			}
			result.FellBack = append(result.FellBack, requirement)
		}
		// Everything unserved has a fallback now, or is kept for a later run,
		// so failed installs are settled.
		failures = nil
	}
	// An install pass may also have migrated legacy installs, so it always syncs.
	if install || len(result.FellBack) > 0 {
		if _, err := runShellsSync(false); err != nil {
			return result, err
		}
	}
	return result, errors.Join(failures...)
}

// separateStderr reports whether progress lines on stderr stay out of the
// JSON on stdout. A caller that reads both as one stream (the doctor's
// CombinedOutput) shares one pipe or file for them; a terminal is fine.
func separateStderr(stdout, stderr *os.File) bool {
	out, outErr := stdout.Stat()
	errInfo, errErr := stderr.Stat()
	if outErr != nil || errErr != nil {
		return false
	}
	return !os.SameFile(out, errInfo) || out.Mode()&os.ModeCharDevice != 0
}

func fallBackShellSelection(ctx context.Context, cache *Cache, catalogue shellCatalogue, requirement shellRequirement) error {
	switch requirement.Selection {
	case "barStyle":
		return writeBarStyleSelection(defaultShellConfigPath(), shellFallbackID)
	case "subshell":
		return mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			if state["subshell"] != requirement.Value {
				return false
			}
			state["subshell"] = ""
			return true
		})
	}
	kinds, err := loadComponentKinds()
	if err != nil {
		return err
	}
	for _, kind := range kinds {
		if kind.requirementName() != requirement.Selection {
			continue
		}
		if kind.Family != "widgets" {
			setting, ok := kind.selection()
			if !ok {
				break
			}
			return setting.reset(requirement.Value)
		}
		// an installed set written for another window manager is switched off
		// from its own roster, which the catalogue may no longer list
		served, err := loadServedShellSelections()
		if err != nil {
			return err
		}
		contribution, installed := served.gatedParts[kind.ID][requirement.Value]
		if !installed {
			offer, offered := catalogue.parts[kind.ID][requirement.Value]
			if !offered {
				return nil
			}
			if contribution, err = offeredContribution(ctx, cache, offer, kind.ID, requirement.Value); err != nil {
				return err
			}
		}
		return mutateConfigState(widgetsConfigPath(), func(state map[string]any) bool {
			changed := false
			for _, record := range contribution.RosterRecords {
				if prefix, ok := record["prefix"].(string); ok && prefix != "" {
					changed = disableConfigBoolAnywhere(state, prefix+"Enabled") || changed
				}
			}
			return changed
		})
	}
	return fmt.Errorf("unknown shell selection %q", requirement.Selection)
}

func disableConfigBoolAnywhere(value any, key string) bool {
	changed := false
	switch current := value.(type) {
	case map[string]any:
		if enabled, ok := current[key].(bool); ok && enabled {
			current[key] = false
			changed = true
		}
		for _, child := range current {
			changed = disableConfigBoolAnywhere(child, key) || changed
		}
	case []any:
		for _, child := range current {
			changed = disableConfigBoolAnywhere(child, key) || changed
		}
	}
	return changed
}
