package main

import (
	"fmt"
	"sort"
	"strings"
)

// Part keys of a subshell. core comes with every part and is never installed
// alone; desktop is the full desktop, whose closure is every file, so an
// install that reaches it is recorded as the whole item.
const (
	partCore    = "core"
	partBar     = "bar"
	partDesktop = "desktop"
)

// splitPartKey reads a contribution part key, "<kind>/<rowId>".
func splitPartKey(key string) (string, string, bool) {
	kind, row, ok := strings.Cut(key, "/")
	if !ok || !componentKindIDPattern.MatchString(kind) || !productIDPattern.MatchString(row) {
		return "", "", false
	}
	return kind, row, true
}

func contributionPartKey(kind, id string) string {
	return kind + "/" + id
}

// validPartKeyShape accepts every key a manifest or registry may name.
func validPartKeyShape(key string) bool {
	if key == partCore || key == partBar || key == partDesktop {
		return true
	}
	_, _, ok := splitPartKey(key)
	return ok
}

// manifestPartKeyKnown reports whether a part key names something the shell
// block has: a bar, or one of its provides rows.
func manifestPartKeyKnown(shell ShellManifest, key string) bool {
	switch key {
	case partCore, partDesktop:
		return true
	case partBar:
		return shell.BarEntry != "" || shell.StandaloneBar
	}
	kind, row, ok := splitPartKey(key)
	if !ok {
		return false
	}
	for _, contribution := range shell.Provides[kind] {
		if contribution.ID == row {
			return true
		}
	}
	return false
}

func validateManifestParts(label, category string, manifest ProductManifest) error {
	if len(manifest.Parts) == 0 {
		return nil
	}
	if !shellCategory(category) || manifest.Shell == nil {
		return fmt.Errorf("%s: only a subshell manifest has parts", label)
	}
	if _, ok := manifest.Parts[partCore]; !ok {
		return fmt.Errorf("%s: parts have no core", label)
	}
	sources := make(map[string]bool, len(manifest.Files))
	for _, file := range manifest.Files {
		sources[file.Source] = true
	}
	for key, part := range manifest.Parts {
		if !validPartKeyShape(key) || !manifestPartKeyKnown(*manifest.Shell, key) {
			return fmt.Errorf("%s: invalid part %q", label, key)
		}
		if part.Bytes < 0 || part.Bytes > maxProductSize {
			return fmt.Errorf("%s: part %q has invalid size", label, key)
		}
		seen := make(map[string]bool, len(part.Files))
		for _, file := range part.Files {
			if !sources[file] || seen[file] {
				return fmt.Errorf("%s: part %q names unknown or repeated file %q", label, key, file)
			}
			seen[file] = true
		}
	}
	return nil
}

func validateProductPartSummaries(label, category string, entry ProductEntry) error {
	if (len(entry.Parts) > 0 || len(entry.Widgets) > 0) && !shellCategory(category) {
		return fmt.Errorf("%s: only a subshell lists parts", label)
	}
	for key, part := range entry.Parts {
		if key == partCore || !validPartKeyShape(key) || part.Bytes < 0 || part.Files < 0 {
			return fmt.Errorf("%s: invalid part summary %q", label, key)
		}
	}
	for set, widgets := range entry.Widgets {
		if !productIDPattern.MatchString(set) {
			return fmt.Errorf("%s: invalid widget set %q", label, set)
		}
		for _, widget := range widgets {
			if widget.ID == "" {
				return fmt.Errorf("%s: widget set %q has a widget without an id", label, set)
			}
		}
	}
	return nil
}

func sortedPartKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key, on := range set {
		if on {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// resolveInstallParts is the part set an install leaves on disk, nil for the
// whole item. Requested parts add to what a split install already has; an
// update keeps the installed parts the new manifest still offers and drops the
// rest. A whole install stays whole, and a manifest without parts installs
// whole whatever was asked.
func resolveInstallParts(label string, manifest ProductManifest, prior *Receipt, requested []string) ([]string, error) {
	if len(manifest.Parts) == 0 {
		return nil, nil
	}
	set := map[string]bool{}
	for _, key := range requested {
		if key == partCore {
			return nil, fmt.Errorf("%s: the core part comes with every part and is not installed alone", label)
		}
		if _, ok := manifest.Parts[key]; !ok {
			return nil, fmt.Errorf("%s has no part %q", label, key)
		}
		set[key] = true
	}
	if prior != nil && prior.Shell != nil {
		if prior.Parts == nil {
			return nil, nil
		}
		for _, key := range prior.Parts {
			if _, offered := manifest.Parts[key]; offered && key != partCore {
				set[key] = true
			}
		}
	} else if len(requested) == 0 {
		return nil, nil
	}
	if set[partDesktop] {
		return nil, nil
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("%s no longer offers any of its installed parts; install a part or the whole item", label)
	}
	return sortedPartKeys(set), nil
}

// receiptInstalledParts is every part key a split-capable install holds: its
// recorded parts, or each part of the table when the whole item is installed.
func receiptInstalledParts(receipt Receipt) []string {
	if receipt.Parts != nil {
		return append([]string(nil), receipt.Parts...)
	}
	set := map[string]bool{}
	for key := range receipt.PartFiles {
		set[key] = key != partCore
	}
	return sortedPartKeys(set)
}

// resolveRemainingParts is what stays after removing parts from an install:
// the remaining part keys, empty when nothing but core would stay (the caller
// then removes the whole item). The full desktop needs every file, so a part
// cannot be dropped from under it.
func resolveRemainingParts(label string, receipt Receipt, remove []string) ([]string, error) {
	if receipt.PartFiles == nil {
		return nil, fmt.Errorf("%s is not split into parts; remove the whole item", label)
	}
	installed := map[string]bool{}
	for _, key := range receiptInstalledParts(receipt) {
		installed[key] = true
	}
	removing := map[string]bool{}
	for _, key := range remove {
		if key == partCore {
			return nil, fmt.Errorf("%s: the core part goes only with the whole item", label)
		}
		if !installed[key] {
			return nil, fmt.Errorf("%s: part %q is not installed", label, key)
		}
		removing[key] = true
	}
	if installed[partDesktop] && !removing[partDesktop] {
		return nil, fmt.Errorf("%s: the full desktop uses every part; remove the desktop part first", label)
	}
	for key := range removing {
		delete(installed, key)
	}
	return sortedPartKeys(installed), nil
}

// partFileSet is every manifest file a part set needs: core plus each part.
func partFileSet(parts map[string]ProductPart, keys []string) map[string]bool {
	files := map[string]bool{}
	for _, key := range append([]string{partCore}, keys...) {
		for _, file := range parts[key].Files {
			files[file] = true
		}
	}
	return files
}

// manifestForParts narrows a manifest to the files of a part set; nil keys
// keep every file.
func manifestForParts(manifest ProductManifest, keys []string) ProductManifest {
	if keys == nil {
		return manifest
	}
	wanted := partFileSet(manifest.Parts, keys)
	narrowed := manifest
	narrowed.Files = make([]ProductFile, 0, len(wanted))
	for _, file := range manifest.Files {
		if wanted[file.Source] {
			narrowed.Files = append(narrowed.Files, file)
		}
	}
	return narrowed
}

// receiptManifest rebuilds the manifest an install came from out of its
// receipt, so a part is removed without the network: the packed members are
// the files, and the recorded part table splits them.
func receiptManifest(receipt Receipt) ProductManifest {
	files := []ProductFile{}
	for _, file := range receipt.Files {
		if file.ArchiveMember {
			files = append(files, ProductFile{
				Source: file.Source, Destination: file.Destination, SHA256: file.SHA256,
				Mode: file.Mode, Size: file.Size, Install: true,
			})
		}
	}
	return ProductManifest{
		Schema: 1, ID: receipt.ID, Category: receipt.Category, Version: receipt.Version,
		Destination: canonicalProductDestination(receipt.Category, receipt.ID),
		Files:       files, Shell: receipt.Shell, Parts: receipt.PartFiles,
	}
}

// partsHave reports whether a part set holds key; nil is the whole item.
func partsHave(parts []string, key string) bool {
	if parts == nil {
		return true
	}
	for _, part := range parts {
		if part == key {
			return true
		}
	}
	return false
}

// installedShellManifest is a receipt's shell block narrowed to the parts on
// disk: only installed contributions, no preset or subshell-owned surfaces
// without the full desktop, and no lifecycle or runtime script that was not
// installed. The whole item keeps its block as it is.
func installedShellManifest(receipt Receipt) ShellManifest {
	shell := cloneShellManifest(*receipt.Shell)
	if receipt.Parts == nil {
		return shell
	}
	for kind, rows := range shell.Provides {
		kept := []ShellContribution{}
		for _, row := range rows {
			if partsHave(receipt.Parts, contributionPartKey(kind, row.ID)) {
				kept = append(kept, row)
			}
		}
		if len(kept) == 0 {
			delete(shell.Provides, kind)
		} else {
			shell.Provides[kind] = kept
		}
	}
	shell.Preset, shell.SubshellOwns = nil, nil
	owned := map[string]bool{}
	for _, surface := range shell.Owns {
		owned[surface] = true
	}
	for surface := range shell.OwnsSetting {
		if !owned[surface] {
			delete(shell.OwnsSetting, surface)
		}
	}
	members := shellBundleMembers(receipt)
	for _, command := range []*string{
		&shell.Lifecycle.Activate, &shell.Lifecycle.Deactivate, &shell.Lifecycle.Palette,
		&shell.Runtime.Check, &shell.Runtime.Install, &shell.Runtime.Start,
	} {
		if _, installed := members[*command]; !installed {
			*command = ""
		}
	}
	return shell
}
