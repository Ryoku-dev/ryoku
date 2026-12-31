package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// shellItemProvider lists subshells and their independent components.
// Shipped subshells are installed and never removable.
type shellItemProvider struct {
	category string
	cache    *Cache
}

func newShellItemProvider(category string, cache *Cache) shellItemProvider {
	if cache == nil {
		cache = newCatalogCache()
	}
	return shellItemProvider{category: category, cache: cache}
}

func (p shellItemProvider) Category() Category {
	if p.category == "subshells" {
		return Category{
			ID: "subshells", Name: "Subshells", Group: "wear",
			Description: "Subshells and their independent bars, docks, launchers and widgets.",
		}
	}
	return Category{
		ID: "barstyles", Name: "Bar styles", Group: "wear",
		Description: "Bar designs for the Ryoku shell.",
	}
}

func (p shellItemProvider) Load(ctx context.Context, refresh bool) ([]Item, SourceState, error) {
	official := p.cache.source == ""

	selections := readShellSelections()
	items := []Item{}
	seen := map[string]bool{}
	if p.category == "subshells" {
		shipped, _, err := discoverShippedShells()
		if err != nil {
			return nil, SourceState{}, err
		}
		for _, shell := range shipped {
			// a user store never lists a subshell under a shipped one's id
			if official {
				items = append(items, shippedShellCatalogItem(shell, selections))
			}
			seen[shell.ID] = true
		}
	}

	entries, state, registryErr := loadProductRegistry(ctx, p.cache, p.category, refresh)
	if productRegistryAbsent(registryErr) {
		entries, registryErr = nil, nil
	}
	if registryErr != nil && !productRegistryUnavailable(registryErr) {
		return nil, state, registryErr
	}
	for _, entry := range entries {
		if retiredOffering(p.category, entry.ID) {
			continue
		}
		if seen[entry.ID] {
			continue
		}
		item, err := cacheEntryItem(p.cache, p.category, entry)
		if err != nil {
			return nil, state, fmt.Errorf("%s/%s: installed state: %w", p.category, entry.ID, err)
		}
		item.Provides = entry.Provides
		item.Parts, item.Widgets = entry.Parts, entry.Widgets
		item.Active = item.Installed && p.category == "barstyles" && entry.ID == selections.BarStyle
		if item.Installed {
			if receipt, err := readSourceReceipt(p.cache.source, p.category, entry.ID); err == nil && receipt.Shell != nil {
				item.InstalledParts = receipt.Parts
				item.Active = installedShellItemActive(p.category, entry.ID, *receipt.Shell, receipt.Parts, selections)
				item.PartGates = shellPartGates(entry.ID, *receipt.Shell)
				setShellComponentMetadata(&item, *receipt.Shell)
			}
		}
		if manifest, err := loadProductManifestFrom(ctx, p.cache, p.category, entry, refresh); err == nil {
			provides := shellProvidesSummary(manifest.Shell.Provides)
			settings := manifest.Shell.Settings
			item.Previews = shellComponentPreviews(*manifest.Shell, item.ID, item.Name, func(paths []string) []string { return resolveAssets(p.cache.baseFor(entry.Path), entry.Path, paths) })
			item.Provides, item.Settings = &provides, &settings
			item.PartGates = shellPartGates(item.ID, *manifest.Shell)
			setShellComponentMetadata(&item, *manifest.Shell)
			item.Active = item.Installed && installedShellItemActive(p.category, entry.ID, *manifest.Shell, item.InstalledParts, selections)
		}
		items = append(items, item)
		seen[entry.ID] = true
	}

	// Installed items the source no longer lists stay visible and removable.
	installed, _, err := installedShellItems()
	if err != nil {
		return nil, state, err
	}
	for _, shell := range installed {
		if shell.Category != p.category || seen[shell.ID] || shell.Receipt == nil || shell.Receipt.Source != p.cache.source {
			continue
		}
		provides := shellProvidesSummary(shell.Shell.Provides)
		settings := shell.Shell.Settings
		item := Item{
			ID: shell.ID, Category: shell.Category, Name: shell.Name,
			Summary: shell.Summary, Version: shell.Version, InstalledVersion: shell.Version,
			Installed: true, Active: installedShellItemActive(shell.Category, shell.ID, shell.Shell, shell.Parts, selections), Provides: &provides, Settings: &settings,
			PartGates: shellPartGates(shell.ID, shell.Shell), InstalledParts: shell.Parts,
		}
		setShellComponentMetadata(&item, shell.Shell)
		items = append(items, item)
	}
	if p.category == "subshells" {
		items, err = includeLegacyShellItems(items, &p.cache.source)
		if err != nil {
			return nil, state, err
		}
	}
	if registryErr != nil {
		state.Offline = true
	}
	return items, state, nil
}

// shippedShellCatalogItem presents a shipped subshell from its item.toml, with
// its preview read straight from the shell config root.
func shippedShellCatalogItem(shell shellInventoryItem, selections shellSelections) Item {
	provides := shellProvidesSummary(shell.Shell.Provides)
	settings := shell.Shell.Settings
	item := Item{
		ID: shell.ID, Category: "subshells", Name: shell.Name, Summary: shell.Summary,
		Version: shell.Version, InstalledVersion: shell.Version, Installed: true,
		Active: shellItemActive(shell.Category, shell.ID, shell.Shell, selections), Provides: &provides, Settings: &settings,
		PartGates: shellPartGates(shell.ID, shell.Shell),
		// core marks an item that ships with Ryoku: always installed, never removable.
		Metadata: map[string]any{"core": true},
	}
	if meta := shell.Metadata; meta != nil {
		item.Description = meta.Description
		item.Author = strings.Join(meta.Authors, ", ")
		item.Tags = nonNilStrings(meta.Tags)
		item.Accent, item.Surface = meta.Accent, meta.Surface
		item.Upstream = meta.Upstream
		item.License = meta.License
		root := shellItemFilesystemRoot(shell)
		if preview := filepath.Join(root, filepath.FromSlash(meta.Preview)); fileExists(preview) {
			item.Art = "file://" + preview
		}
		for _, screenshot := range meta.Screenshots {
			if file := filepath.Join(root, filepath.FromSlash(screenshot)); fileExists(file) {
				item.Screenshots = append(item.Screenshots, "file://"+file)
			}
		}
	}
	return item
}

func setShellComponentMetadata(item *Item, shell ShellManifest) {
	if item.Metadata == nil {
		item.Metadata = map[string]any{}
	}
	item.Metadata["standaloneBar"] = shell.StandaloneBar
	item.Metadata["componentsOnly"] = shell.ComponentsOnly
	// what each theme preset changes beyond the shell, for the preset cards
	if parts := presetSystemPartsByID(shell); len(parts) > 0 {
		item.Metadata["presetSystem"] = parts
	}
	if retiredOffering(item.Category, item.ID) {
		item.Metadata["retired"] = true
	}
}

func shellItemActive(category, id string, shell ShellManifest, selections shellSelections) bool {
	if selections.BarStyle != id || !partWindowManagerGate(shell.BarWindowManager) {
		return false
	}
	if shell.ComponentsOnly || category == "barstyles" {
		return true
	}
	if selections.Subshell != id {
		// Older shells named only the bar; standalone bars cannot imply a full preset.
		if selections.Subshell != "" || shell.BarEntry != "" || shell.StandaloneBar {
			return false
		}
	}
	preset, err := defaultSubshellPreset(id, shell)
	if err != nil {
		return false
	}
	// applying skips a part written for another window manager, so does this
	components := map[string]string{}
	for kindID, value := range preset.Components {
		if itemPartRunsHere(shell, kindID, value) {
			components[kindID] = value
		}
	}
	return presetSelected(components, selections)
}

// installedShellItemActive is shellItemActive for what is on disk: a split
// install has no full desktop, so it is active only as a selected standalone
// bar whose bar part is installed.
func installedShellItemActive(category, id string, shell ShellManifest, parts []string, selections shellSelections) bool {
	if parts == nil {
		return shellItemActive(category, id, shell, selections)
	}
	return partsHave(parts, partBar) && (shell.ComponentsOnly || category == "barstyles") && shellItemActive(category, id, shell, selections)
}

// installShellDesktop installs the full desktop of an item installed in parts,
// from the store its receipt names, as `ryostore install` would.
func installShellDesktop(item shellInventoryItem) error {
	ctx := context.Background()
	var provider Provider = newShellItemProvider(item.Category, nil)
	if item.Receipt != nil && item.Receipt.Source != "" {
		var err error
		if provider, err = userSourceInstallProvider(ctx, item.Receipt.Source, item.Category); err != nil {
			return err
		}
	}
	installer, ok := provider.(partInstaller)
	if !ok {
		return fmt.Errorf("%s/%s cannot install its full desktop", item.Category, item.ID)
	}
	return installer.InstallParts(ctx, item.ID, []string{partDesktop})
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (p shellItemProvider) Install(ctx context.Context, id string) error {
	return p.InstallParts(ctx, id, nil)
}

// InstallParts installs the named parts of an item with core, beside any part
// already installed; no parts is a plain install. A manifest without parts
// installs whole.
func (p shellItemProvider) InstallParts(ctx context.Context, id string, parts []string) error {
	if retiredOffering(p.category, id) {
		return fmt.Errorf("%s/%s has been retired from RyoStore", p.category, id)
	}
	if p.category == "subshells" && shippedShellIDs()[id] {
		return fmt.Errorf("the %s subshell ships with Ryoku", id)
	}
	entries, _, err := loadProductRegistry(ctx, p.cache, p.category, false)
	if err != nil {
		return err
	}
	entry, err := findProductEntry(entries, id)
	if err != nil {
		return err
	}
	if p.category == "subshells" && len(productOwners("barstyles", id)) != 0 {
		if p.cache.source != "" || !receiptExists("", "barstyles", id) || len(productOwners("barstyles", id)) != 1 {
			return fmt.Errorf("%s still has a legacy installation from another source; migrate or remove it first", id)
		}
		if entry.DownloadPaused {
			return fmt.Errorf("%s downloads are paused: %s", id, entry.DownloadPauseReason)
		}
		if err := migrateRequestedLegacyShell(ctx, p.cache, entry, parts); err != nil {
			return fmt.Errorf("%s: legacy migration failed; original installation retained: %w", id, err)
		}
		if len(productOwners("barstyles", id)) != 0 {
			return fmt.Errorf("%s still has a legacy installation; migrate or remove it before installing another copy", id)
		}
		if _, err := runShellsSync(false); err != nil {
			return fmt.Errorf("%s is migrated, but the shells index was not rebuilt: %w", id, err)
		}
		return nil
	}
	if err := installProductParts(ctx, p.cache, p.category, entry, parts); err != nil {
		return err
	}
	if _, err := runShellsSync(false); err != nil {
		return fmt.Errorf("%s/%s is installed, but the shells index was not rebuilt: %w", p.category, id, err)
	}
	return nil
}

func (p shellItemProvider) Remove(ctx context.Context, id string) error {
	return p.RemoveParts(ctx, id, nil)
}

// RemoveParts drops the named parts of an installed item, keeping every file
// another installed part needs; dropping the last part, or no parts named,
// removes the whole item.
func (p shellItemProvider) RemoveParts(ctx context.Context, id string, parts []string) error {
	if p.category == "subshells" && shippedShellIDs()[id] {
		return fmt.Errorf("the %s subshell ships with Ryoku and cannot be removed", id)
	}
	if len(parts) > 0 {
		whole, err := removeShellParts(ctx, p.cache.source, p.category, id, parts)
		if err != nil || !whole {
			return err
		}
	}
	if err := removeProduct(ctx, p.category, id); err != nil {
		return err
	}
	if err := removeShellItemArtifacts(p.category, id); err != nil {
		return err
	}
	if _, err := runShellsSync(false); err != nil {
		return fmt.Errorf("%s/%s is removed, but the shells index was not rebuilt: %w", p.category, id, err)
	}
	return nil
}

// removeShellParts drops parts from one source's install and rebuilds the
// shells index. whole reports that nothing but core would stay, so the caller
// removes the item instead. Selections the dropped parts served fall back
// after the change commits, so shells-require does not install them again.
func removeShellParts(ctx context.Context, source, category, id string, parts []string) (bool, error) {
	prior, err := readSourceReceipt(source, category, id)
	if err != nil {
		return false, err
	}
	label := category + "/" + id
	remaining, err := resolveRemainingParts(label, prior, parts)
	if err != nil {
		return false, err
	}
	if len(remaining) == 0 {
		return true, nil
	}
	if err := removeProductParts(ctx, source, category, id, parts); err != nil {
		return false, err
	}
	if err := fallBackRemovedParts(category, id, prior, remaining); err != nil {
		return false, fmt.Errorf("%s: parts removed, but their selections were not reset: %w", label, err)
	}
	if _, err := runShellsSync(false); err != nil {
		return false, fmt.Errorf("%s: parts removed, but the shells index was not rebuilt: %w", label, err)
	}
	return false, nil
}

// fallBackRemovedParts resets every selection a removed part served: the bar
// style, the full subshell, each kind's chosen contribution, and the widgets
// of a removed widget set.
func fallBackRemovedParts(category, id string, prior Receipt, remaining []string) error {
	if !partsHave(remaining, partBar) {
		selection, _ := selectionFor(category)
		if err := selection.reset(id); err != nil {
			return err
		}
	}
	if prior.Parts == nil {
		if err := mutateConfigState(defaultShellConfigPath(), func(state map[string]any) bool {
			if state["subshell"] != id {
				return false
			}
			state["subshell"] = ""
			return true
		}); err != nil {
			return err
		}
	}
	kinds, err := loadComponentKinds()
	if err != nil {
		return err
	}
	for _, kind := range kinds {
		for _, contribution := range prior.Shell.Provides[kind.ID] {
			if partsHave(remaining, contributionPartKey(kind.ID, contribution.ID)) {
				continue
			}
			if kind.Family == "widgets" {
				if err := mutateConfigState(widgetsConfigPath(), func(state map[string]any) bool {
					changed := false
					for _, record := range contribution.RosterRecords {
						if prefix, ok := record["prefix"].(string); ok && prefix != "" {
							changed = disableConfigBoolAnywhere(state, prefix+"Enabled") || changed
						}
					}
					return changed
				}); err != nil {
					return err
				}
				continue
			}
			if setting, ok := kind.selection(); ok && kind.Family != "bar" {
				if err := setting.reset(contribution.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func shellProvidesSummary(provides ShellProvides) ProductProvides {
	summary := ProductProvides{}
	for kind, rows := range provides {
		if len(rows) == 0 {
			continue
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		summary[kind] = ids
	}
	return summary
}

// shellPartGates lists every part of an item written for one window manager,
// the bar first, then each kind's contributions by kind id.
func shellPartGates(id string, shell ShellManifest) []PartGate {
	var gates []PartGate
	add := func(kind, partID, required string) {
		if required = strings.TrimSpace(required); required == "" {
			return
		}
		gate := PartGate{Kind: kind, ID: partID, RequiredWindowManager: required}
		if !partWindowManagerGate(required) {
			gate.Unavailable, gate.UnavailableReason = true, partUnavailableReason(required)
		}
		gates = append(gates, gate)
	}
	add("bar", id, shell.BarWindowManager)
	kinds := make([]string, 0, len(shell.Provides))
	for kind := range shell.Provides {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		for _, row := range shell.Provides[kind] {
			add(kind, row.ID, row.WindowManager)
		}
	}
	return gates
}

// storePartsOff hands every choice a Store item holds back to Ryoku's own, its
// widgets off: what the daemon does when the plain desktop keeps dying. Nothing
// is uninstalled, so each can be chosen again.
func storePartsOff() error {
	items, _, err := shellInventory()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Source != "store" {
			continue
		}
		if err := fallBackRemovedParts(item.Category, item.ID, Receipt{Shell: &item.Shell}, []string{}); err != nil {
			return fmt.Errorf("%s/%s: %w", item.Category, item.ID, err)
		}
	}
	_, err = runShellsSync(false)
	return err
}
