package main

import "fmt"

// Legacy receipt identities stay valid for reads and removal. They are not
// categories a newly added store may advertise.
func userSourceReceiptCategory(category string) bool {
	return userSourceCategory(category) || category == "barstyles"
}

// includeLegacyShellItems keeps retained installs in the one visible catalogue
// when offline or modified files prevent migration. A canonical install wins
// until it is removed; the legacy receipt is never silently discarded.
func includeLegacyShellItems(items []Item, source *string) ([]Item, error) {
	receipts, _, err := installedReceipts("barstyles")
	if err != nil {
		return nil, err
	}
	selections := readShellSelections()
	for _, receipt := range receipts {
		if source != nil && receipt.Source != *source || retiredOffering(receipt.Category, receipt.ID) {
			continue
		}
		found := -1
		for i, item := range items {
			if item.ID == receipt.ID && item.Source == receipt.Source {
				found = i
				break
			}
		}
		if found >= 0 && items[found].Installed {
			continue
		}
		item := Item{ID: receipt.ID, Category: "subshells", Source: receipt.Source,
			Name: receipt.Name, Summary: receipt.Summary, Version: receipt.Version, InstalledVersion: receipt.Version,
			Installed: true, DownloadPaused: true, DownloadPauseReason: "Legacy installation retained; migrate or remove it before updating.",
			Metadata: map[string]any{"standaloneBar": true, "componentsOnly": true, "legacyLayout": true},
		}
		if item.Name == "" {
			item.Name = receipt.ID
		}
		if receipt.Source != "" {
			item.SourceName = sourceDisplayName(receipt.Source)
			item.UserSource = true
		}
		if receipt.Shell != nil {
			provides := shellProvidesSummary(receipt.Shell.Provides)
			settings := receipt.Shell.Settings
			item.Provides, item.Settings = &provides, &settings
			item.Active = selections.BarStyle == receipt.ID
		} else {
			item.Unavailable = true
			item.UnavailableReason = "This legacy installation must migrate before it can load. It can still be removed."
		}
		if found >= 0 {
			// Keep the upstream offering and its release metadata. The local
			// receipt only describes what is installed, not what is available.
			offered := &items[found]
			offered.Installed = true
			offered.InstalledVersion = receipt.Version
			offered.UpdateAvailable = productUpdateAvailable(receipt.Version, offered.Version)
			if offered.Metadata == nil {
				offered.Metadata = map[string]any{}
			}
			offered.Metadata["legacyLayout"] = true
			// The explicit update action verifies the old payload before
			// migrating it. Do not mark a live offering as globally paused.
			offered.Active = false
			if receipt.Source != "" {
				offered.Unavailable = true
				if offered.UnavailableReason != "" {
					offered.UnavailableReason += " "
				}
				offered.UnavailableReason += "Legacy installations from added stores must be removed before reinstalling."
			}
		} else {
			items = append(items, item)
		}
	}
	return items, nil
}

// removalCategory resolves an old receipt behind a canonical UI card. Explicit
// legacy CLI requests also work without resurrecting a browse provider.
func removalCategory(source, category, id string) (string, string, error) {
	if category != "subshells" || !productIDPattern.MatchString(id) {
		return source, category, nil
	}
	if source != "" {
		owner := source
		if !userSourceFlag(owner) {
			owner = ""
		}
		if receiptExists(owner, category, id) {
			return source, category, nil
		}
		if receiptExists(owner, "barstyles", id) {
			return source, "barstyles", nil
		}
		return source, category, nil
	}
	if len(productOwners(category, id)) != 0 {
		return source, category, nil
	}
	owners := productOwners("barstyles", id)
	if len(owners) > 1 {
		return "", "", fmt.Errorf("multiple legacy installations of %s; choose --source", id)
	}
	if len(owners) == 1 {
		return owners[0], "barstyles", nil
	}
	return source, category, nil
}
