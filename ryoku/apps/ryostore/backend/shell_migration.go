package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// migrateLegacyShellProducts moves verified legacy barstyles receipts into
// the subshells catalogue, preserving selections. Both packed and loose
// installs migrate only after the replacement is verified. Modified payloads
// stay in place; an unreachable catalogue is retried on the next load.
func migrateLegacyShellProducts(ctx context.Context, cache *Cache) error {
	if cache == nil {
		return fmt.Errorf("shell migration cache is nil")
	}
	unlock, err := lockTree(filepath.Join(storeStateDir(), "legacy-shells"))
	if err != nil {
		return err
	}
	defer unlock()

	legacy, err := legacyShellReceipts()
	if err != nil {
		return err
	}
	var problems []error
	if len(legacy) > 0 {
		registries, err := loadShellRegistries(ctx, cache)
		if err != nil {
			return err
		}
		for _, receipt := range legacy {
			if err := migrateLegacyShellReceipt(ctx, cache, registries, receipt); err != nil {
				problems = append(problems, fmt.Errorf("barstyles/%s: %w", receipt.ID, err))
			}
		}
	}
	if err := removeLegacyBarStyleState(); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

// migrateRequestedLegacyShell handles only the item the user chose to update.
func migrateRequestedLegacyShell(ctx context.Context, cache *Cache, entry ProductEntry, parts []string) error {
	unlock, err := lockTree(filepath.Join(storeStateDir(), "legacy-shells"))
	if err != nil {
		return err
	}
	defer unlock()
	receipt, err := readReceipt("barstyles", entry.ID)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	oldDestination, _, err := productDestination("barstyles", receipt.ID)
	if err != nil {
		return err
	}
	matches, err := shellMigrationMatchesReceipt(oldDestination, receipt)
	if err != nil {
		return err
	}
	if !matches {
		return fmt.Errorf("installed files differ from their receipt; left in place")
	}
	// Preserve the old bar when a specific component is requested. Use the
	// normal gated transaction rather than the startup migration's pause bypass.
	if len(parts) > 0 {
		if _, offered := entry.Parts[partBar]; offered {
			parts = append(append([]string(nil), parts...), partBar)
		}
	}
	if err := installProductParts(ctx, cache, "subshells", entry, parts); err != nil {
		return err
	}
	return removeLegacyShellInstall(receipt, oldDestination)
}

// legacyShellReceipts includes loose and packed installs in the retired folder.
func legacyShellReceipts() ([]Receipt, error) {
	entries, err := os.ReadDir(filepath.Join(storeStateDir(), "barstyles"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	receipts := []Receipt{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !productIDPattern.MatchString(id) {
			continue
		}
		receipt, err := readReceipt("barstyles", id)
		if err != nil {
			continue
		}
		receipts = append(receipts, receipt)
	}
	return receipts, nil
}

// loadShellRegistries reads the unified subshells registry live. A
// cached or missing registry is an error: deciding that an id is gone needs
// the current catalogue.
func loadShellRegistries(ctx context.Context, cache *Cache) (map[string][]ProductEntry, error) {
	registries := map[string][]ProductEntry{}
	for _, category := range []string{"subshells"} {
		entries, state, err := loadProductRegistry(ctx, cache, category, true)
		if err != nil {
			return nil, err
		}
		if state.Offline {
			return nil, fmt.Errorf("%s registry is unreachable", category)
		}
		registries[category] = entries
	}
	return registries, nil
}

// shellCatalogueEntry finds an offered id in the unified catalogue.
func shellCatalogueEntry(registries map[string][]ProductEntry, id string) (string, ProductEntry, bool) {
	for _, category := range []string{"subshells"} {
		for _, entry := range registries[category] {
			if entry.ID == id && !retiredOffering(category, entry.ID) {
				return category, entry, true
			}
		}
	}
	return "", ProductEntry{}, false
}

func migrateLegacyShellReceipt(ctx context.Context, cache *Cache, registries map[string][]ProductEntry, legacy Receipt) error {
	category, entry, offered := shellCatalogueEntry(registries, legacy.ID)
	if legacy.Shell != nil && (!offered || category == legacy.Category) {
		return nil
	}
	if !offered {
		return removeProduct(ctx, "barstyles", legacy.ID)
	}
	oldDestination, _, err := productDestination("barstyles", legacy.ID)
	if err != nil {
		return err
	}
	matches, err := shellMigrationMatchesReceipt(oldDestination, legacy)
	if err != nil {
		return err
	}
	if !matches {
		return fmt.Errorf("installed files differ from their receipt; left in place")
	}
	if err := migrateProduct(ctx, cache, category, entry); err != nil {
		return err
	}
	return removeLegacyShellInstall(legacy, oldDestination)
}

// removeLegacyShellInstall deletes a verified install and its receipt
// without the removal transaction, which would also reset barStyle.
func removeLegacyShellInstall(legacy Receipt, destination string) error {
	unlock, err := lockTree(storeTransactionLockPath())
	if err != nil {
		return err
	}
	defer unlock()
	current, err := readReceipt("barstyles", legacy.ID)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, legacy) {
		return nil
	}
	if err := rejectSymlinkPath(productDestinationRoot("barstyles"), filepath.FromSlash(current.Destination)); err != nil {
		return err
	}
	matches, err := shellMigrationMatchesReceipt(destination, current)
	if err != nil {
		return err
	}
	if !matches {
		return fmt.Errorf("installed files changed during migration; left in place")
	}
	files := receiptPhysicalFiles(current)
	for _, file := range files {
		if err := rejectSymlinkPath(destination, filepath.FromSlash(file.Destination)); err != nil {
			return err
		}
		path := filepath.Join(destination, filepath.FromSlash(file.Destination))
		if err := verifyReceiptFile(path, file); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	// Only remove empty owned directories; new unreceipted content must survive.
	pruneEmptyProductDirs(destination, files)
	return os.Remove(receiptPath("barstyles", legacy.ID))
}

func shellMigrationMatchesReceipt(destination string, receipt Receipt) (bool, error) {
	if receipt.Shell != nil {
		info, err := os.Lstat(destination)
		if err != nil {
			return false, err
		}
		if !info.IsDir() {
			return false, nil
		}
		entries, err := os.ReadDir(destination)
		if err != nil {
			return false, err
		}
		if len(entries) != 1 || entries[0].Name() != shellBundleName {
			return false, nil
		}
		if err := verifyInstalledReceipt(destination, receipt); err != nil {
			return false, err
		}
		return true, nil
	}
	return destinationMatchesReceipt(destination, receipt)
}

// removeLegacyBarStyleState deletes what the old shell loaded bar styles from.
func removeLegacyBarStyleState() error {
	if err := os.RemoveAll(filepath.Join(storeStateDir(), "barstyle-views")); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(storeStateDir(), "barstyles.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
