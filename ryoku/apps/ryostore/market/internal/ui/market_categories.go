package ui

import (
	"slices"
	"strings"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
)

var marketCategories = []struct{ id, label, kind string }{
	{"bars", "Bars", "bar"},
	{"subshells", "Subshells", "desktop"},
	{"launchers", "App Launchers", "launcher"},
	{"colorschemes", "Colour Themes", "colorscheme"},
}

func marketCategory(section string) string {
	switch section {
	case "barstyles", "bar", "bars":
		return "bars"
	case "launcher", "launchers":
		return "launchers"
	case "colorscheme", "colorschemes", "themes":
		return "colorschemes"
	default:
		return "subshells"
	}
}

func marketCategoryLabel(category string) string {
	for _, c := range marketCategories {
		if c.id == marketCategory(category) {
			return c.label
		}
	}
	return "Subshells"
}

func marketItems(items []ryostore.Item, category string) []ryostore.Item {
	category = marketCategory(category)
	var result []ryostore.Item
	for _, item := range items {
		components, _ := item.Metadata["componentsOnly"].(bool)
		if category == "subshells" {
			core, _ := item.Metadata["core"].(bool)
			if item.Category == "subshells" && !components && !(core && len(item.Provides["launcher"]) > 0) {
				result = append(result, item)
			}
			continue
		}
		if item.Category == category || (category == "bars" && item.Category == "barstyles") {
			result = append(result, item)
			continue
		}
		if item.Category != "subshells" {
			continue
		}
		kind := "bar"
		if category == "launchers" {
			kind = "launcher"
		}
		if category == "colorschemes" {
			kind = "colorscheme"
		}
		var parts []string
		for key := range item.Parts {
			if key == kind || strings.HasPrefix(key, kind+"/") {
				parts = append(parts, key)
			}
		}
		slices.Sort(parts)
		for _, key := range parts {
			entry := item
			entry.MarketPart = key
			entry.Name = item.Parts[key].Name
			if entry.Name == "" {
				entry.Name = item.Name + " · " + marketCategoryLabel(category)
			}
			entry.Summary = "From " + item.Name
			entry.Installed = slices.Contains(item.InstalledParts, key) || (item.Installed && len(item.InstalledParts) == 0)
			entry.Active, entry.Enabled, entry.InstalledCount = false, false, 0
			entry.UpdateAvailable = entry.Installed && item.UpdateAvailable
			_, desktopOffered := item.Parts["desktop"]
			entry.MarketWholeDesktop = entry.Installed && (slices.Contains(item.InstalledParts, "desktop") || (desktopOffered && item.Installed && len(item.InstalledParts) == 0))
			entry.InstalledParts = nil
			if kind == "colorscheme" {
				entry.Screenshots, entry.Previews = nil, nil
				entry.Art, entry.ArtRaw = "", ""
			}
			for _, gate := range item.PartGates {
				if gate.Kind == kind && (key == kind || key == kind+"/"+gate.ID) && gate.Unavailable {
					entry.Unavailable, entry.UnavailableReason = true, gate.UnavailableReason
				}
			}
			for _, preview := range item.Previews {
				if preview.Kind == kind && (key == kind || key == kind+"/"+preview.ID) && len(preview.Screenshots) > 0 {
					entry.Screenshots = preview.Screenshots
					entry.Previews = []ryostore.ComponentPreview{preview}
					break
				}
			}
			result = append(result, entry)
		}
		// Built-in components and legacy receipts without a part manifest
		// must not be treated as independently installable packages.
		standalone, _ := item.Metadata["standaloneBar"].(bool)
		if len(parts) == 0 && ((kind == "bar" && standalone) || len(item.Provides[kind]) > 0) {
			entry := item
			entry.MarketPart = kind
			entry.MarketReadOnly = true
			entry.Summary = "From " + item.Name + " · Managed component"
			result = append(result, entry)
		}
	}
	return result
}
