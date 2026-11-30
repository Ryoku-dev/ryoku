package main

import (
	"context"
	"fmt"
)

func retiredCategory(category string) bool {
	switch category {
	case "profiles", "rices", "ryotunes-skins", "decors", "launcher-images", "bundles", "flatpak", "omarchy-plugins":
		return true
	}
	return false
}

func retiredOffering(category, id string) bool {
	return retiredCategory(category) || shellCategory(category) && (id == "nacre" || id == "obi" || id == "sumi")
}

// Retiring a catalogue must not strand a receipt-owned installation. This path
// never loads a remote registry and cannot be used to install another copy.
func removeRetiredProduct(ctx context.Context, category, id, source string) error {
	if !productIDPattern.MatchString(id) {
		return fmt.Errorf("invalid retired product id %q", id)
	}
	if userSourceFlag(source) {
		if !validUserSourceID(source) {
			return fmt.Errorf("invalid store source %q", source)
		}
		return removeUserSourceProduct(ctx, source, category, id)
	}
	switch category {
	case "barstyles":
		return newShellItemProvider(category, nil).Remove(ctx, id)
	case "decors":
		return newDecorProvider(nil).Remove(ctx, id)
	case "launcher-images":
		return newLauncherImageProvider(nil).Remove(ctx, id)
	case "flatpak", "omarchy-plugins":
		return fmt.Errorf("%s is no longer managed by RyoStore; use its package manager to remove %s", category, id)
	}
	return removeProduct(ctx, category, id)
}
