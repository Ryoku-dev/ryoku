package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	errProductTransactionInterrupted = errors.New("product transaction interrupted")
	productTransactionCheckpoint     = func(string) error { return nil }
	removeProductArtifact            = os.RemoveAll
	writeProductRevision             = writeStoreRevision
)

type productTransactionJournal struct {
	Schema           int      `json:"schema"`
	Source           string   `json:"source,omitempty"`
	Category         string   `json:"category"`
	ID               string   `json:"id"`
	Version          string   `json:"version"`
	Operation        string   `json:"operation"`
	Phase            string   `json:"phase"`
	HadDestination   bool     `json:"hadDestination,omitempty"`
	Adopted          bool     `json:"adopted,omitempty"`
	BaseRevision     uint64   `json:"baseRevision"`
	PriorReceipt     *Receipt `json:"priorReceipt,omitempty"`
	VesktopThemeFile string   `json:"vesktopThemeFile,omitempty"`
	// The new theme file's sha256, so a rollback recognises the copy it made
	// for the Flathub build of Vesktop. Empty in journals from before copies.
	VesktopThemeSHA256      string          `json:"vesktopThemeSHA256,omitempty"`
	SelectionToken          string          `json:"selectionToken,omitempty"`
	PluginPlacement         json.RawMessage `json:"pluginPlacement,omitempty"`
	PluginPlacementPresent  bool            `json:"pluginPlacementPresent,omitempty"`
	PluginConfigPresent     bool            `json:"pluginConfigPresent,omitempty"`
	PluginPlacementCaptured bool            `json:"pluginPlacementCaptured,omitempty"`
}

// productPartRequest names the parts of a subshell an install changes: add
// installs parts beside what is already there, remove drops parts and keeps
// every file another installed part still needs. Both empty is a plain install.
type productPartRequest struct {
	add    []string
	remove []string
}

// installProduct runs the install transaction fetching the manifest and file
// bytes from the cache.
func installProduct(ctx context.Context, cache *Cache, category string, entry ProductEntry) error {
	return installProductTransaction(ctx, cache, category, entry, nil, false, productPartRequest{})
}

// installProductParts installs parts of a subshell, adding them to an install
// that already holds other parts.
func installProductParts(ctx context.Context, cache *Cache, category string, entry ProductEntry, parts []string) error {
	return installProductTransaction(ctx, cache, category, entry, nil, false, productPartRequest{add: parts})
}

// removeProductParts drops parts from one source's install of a subshell. The
// bundle is rebuilt from the installed one, so it needs no network and works
// for a store the user removed or turned off.
func removeProductParts(ctx context.Context, source, category, id string, parts []string) error {
	return installProductTransaction(ctx, &Cache{source: source}, category, ProductEntry{ID: id}, nil, true, productPartRequest{remove: parts})
}

// migrateProduct is installProduct for a migration that replaces something the
// user already has: a paused download does not stop it.
func migrateProduct(ctx context.Context, cache *Cache, category string, entry ProductEntry) error {
	return installProductTransaction(ctx, cache, category, entry, nil, true, productPartRequest{})
}

func installProductFrom(ctx context.Context, cache *Cache, category string, entry ProductEntry, local *localProductSource) error {
	return installProductTransaction(ctx, cache, category, entry, local, false, productPartRequest{})
}

// installProductTransaction is the install transaction. With local nil it fetches the
// manifest and every file from the cache; with local set it takes the manifest
// and reads the file bytes from a local directory instead. Every other check is
// identical either way: destination allowlist, symlink rejection, per-file hash
// verification, receipt, journal, setPluginPlacementEnabled, and syncProductDerivedState.
// The cache's source decides where the product lands: a store the user added
// installs under its own namespaced folder and receipt. Removing parts takes
// the manifest from the installed receipt instead, so it reads no registry.
func installProductTransaction(ctx context.Context, cache *Cache, category string, entry ProductEntry, local *localProductSource, allowPaused bool, parts productPartRequest) error {
	removingParts := len(parts.remove) > 0
	if (removingParts || len(parts.add) > 0) && !shellCategory(category) {
		return fmt.Errorf("%s/%s has no parts", category, entry.ID)
	}
	if shellCategory(category) && retiredOffering(category, entry.ID) && !removingParts {
		return fmt.Errorf("%s/%s has been retired from RyoStore", category, entry.ID)
	}
	source := ""
	if local == nil && cache != nil {
		source = cache.source
	}
	dst, expectedDestination, err := sourceProductDestination(source, category, entry.ID)
	if err != nil {
		return err
	}
	if err := rejectSymlinkPath(productDestinationRoot(category), filepath.FromSlash(expectedDestination)); err != nil {
		return err
	}
	// A source can pause downloads of a still-listed product, or list one that is
	// written for another window manager, without delisting it. Re-read the
	// authoritative registry (never the provider's cached listing, never a
	// client-supplied field) and refuse before any manifest or payload byte is
	// fetched. A local install carries no registry and skips it, and removing
	// parts downloads nothing.
	if local == nil && !removingParts {
		if err := assertProductInstallable(ctx, cache, category, entry.ID, allowPaused); err != nil {
			return err
		}
	}
	var manifest ProductManifest
	switch {
	case removingParts:
		// read from the receipt once the item is locked
	case local != nil:
		manifest = local.manifest
		if err := validateProductManifest(category, entry, manifest); err != nil {
			return err
		}
	default:
		manifest, err = loadProductManifest(ctx, cache, category, entry)
		if err != nil {
			return err
		}
	}
	if !removingParts && manifest.Destination != canonicalProductDestination(category, entry.ID) {
		return fmt.Errorf("%s/%s: destination %q is outside the category allowlist", category, entry.ID, manifest.Destination)
	}
	vesktopThemeFile, vesktopThemeSHA256 := "", ""
	if category == vesktopThemesCategory {
		theme, err := vesktopThemeManifestFile(manifest.Files)
		if err != nil {
			return err
		}
		vesktopThemeFile, vesktopThemeSHA256 = theme.Destination, theme.SHA256
	}

	globalUnlock, err := lockTree(storeTransactionLockPath())
	if err != nil {
		return err
	}
	defer globalUnlock()
	if err := recoverStoreTransactions(); err != nil {
		return err
	}
	// One copy of a category/id runs at a time: the shell, its indexes and the
	// user's selections know a product by id alone. Another store's install is
	// never replaced or adopted; the user removes it first.
	if owner, taken := otherProductOwner(source, category, entry.ID); taken {
		return fmt.Errorf("%s/%s is already installed from %s; remove it first", category, entry.ID, sourceDisplayName(owner))
	}
	if err := rejectSymlinkPath(productDestinationRoot(category), filepath.FromSlash(expectedDestination)); err != nil {
		return err
	}
	unlock, err := lockTree(dst)
	if err != nil {
		return err
	}
	defer unlock()
	if err := cleanupProductStages(filepath.Dir(dst), entry.ID); err != nil {
		return err
	}

	prior, receiptErr := readSourceReceipt(source, category, entry.ID)
	hadReceipt := receiptErr == nil
	if receiptErr != nil && !os.IsNotExist(receiptErr) {
		return receiptErr
	}
	info, destinationErr := os.Lstat(dst)
	hadDestination := destinationErr == nil
	if destinationErr != nil && !os.IsNotExist(destinationErr) {
		return destinationErr
	}
	adopting := false
	if hadDestination {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink", dst)
		}
		if !info.IsDir() {
			return fmt.Errorf("tracked destination %s is not a directory", dst)
		}
		if !hadReceipt {
			// Adopt a pre-receipt install: a receipt-less directory that still
			// carries a product manifest.json predates the receipt system (or a
			// failed migration), not foreign user data, so replace it (the
			// transaction backs up the old tree) and write a receipt below rather
			// than refuse. A directory with no manifest is genuinely untracked.
			if mInfo, mErr := os.Stat(filepath.Join(dst, "manifest.json")); mErr != nil || mInfo.IsDir() {
				return fmt.Errorf("refusing untracked destination %s", dst)
			}
			adopting = true
		}
	}
	if hadReceipt && prior.Destination != expectedDestination {
		return fmt.Errorf("receipt destination %q is outside the category allowlist", prior.Destination)
	}
	backup := productInstallBackupPath(dst)
	if _, err := os.Lstat(backup); err == nil {
		return fmt.Errorf("reserved transaction backup exists: %s", backup)
	} else if !os.IsNotExist(err) {
		return err
	}

	// A subshell split into parts installs core plus the resolved part set.
	// Its files already in the installed bundle are taken from there, so adding
	// a part fetches only what is new and removing one fetches nothing.
	label := category + "/" + entry.ID
	var partKeys []string
	if removingParts {
		if !hadReceipt || prior.Shell == nil {
			return fmt.Errorf("%s is not installed", label)
		}
		manifest = receiptManifest(prior)
		entry.Version, entry.Name, entry.Summary = prior.Version, prior.Name, prior.Summary
		if partKeys, err = resolveRemainingParts(label, prior, parts.remove); err != nil {
			return err
		}
		if len(partKeys) == 0 {
			return fmt.Errorf("%s: removing every part removes the item; remove it whole", label)
		}
	} else if shellCategory(category) {
		var installed *Receipt
		if hadReceipt {
			installed = &prior
		}
		if partKeys, err = resolveInstallParts(label, manifest, installed, parts.add); err != nil {
			return err
		}
	}
	installManifest := manifestForParts(manifest, partKeys)
	var reuse map[string]string
	if shellCategory(category) && len(manifest.Parts) > 0 && hadReceipt && hadDestination && prior.Shell != nil {
		priorDir, err := os.MkdirTemp(filepath.Dir(dst), ".ryostore-stage-"+entry.ID+"-prior-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(priorDir)
		reuse, err = installedShellFiles(dst, prior, priorDir)
		if err != nil && removingParts {
			return fmt.Errorf("%s: installed files: %w", label, err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dst), ".ryostore-stage-"+entry.ID+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	installFileCount := 0
	downloadTotal := int64(0)
	for _, file := range installManifest.Files {
		if !file.Install {
			continue
		}
		installFileCount++
		if _, reused := reuse[shellReuseKey(file)]; !reused {
			downloadTotal += file.Size
		}
	}
	if installFileCount == 0 {
		return fmt.Errorf("%s/%s: manifest has no installable files", category, entry.ID)
	}
	if local == nil {
		reportProgressNow(ctx, "download", 0, downloadTotal)
	}

	var receiptFiles []ReceiptFile
	if shellCategory(category) {
		receiptFiles, err = stageShellBundle(ctx, stage, cache, entry, installManifest, local, downloadTotal, reuse, removingParts)
	} else {
		receiptFiles, err = stageProductFiles(ctx, stage, cache, category, entry, manifest, local, installFileCount, downloadTotal)
	}
	if err != nil {
		return err
	}

	receipt := Receipt{
		Source:      source,
		Category:    category,
		ID:          entry.ID,
		Version:     entry.Version,
		Destination: expectedDestination,
		Files:       receiptFiles,
	}
	if shellCategory(category) {
		receipt.Name = entry.Name
		receipt.Summary = entry.Summary
		receipt.Shell = manifest.Shell
		if len(manifest.Parts) > 0 {
			receipt.PartFiles, receipt.Parts = manifest.Parts, partKeys
		}
		// fonts the user's themes installed stay installed across an update
		// and take the new version's files once it has committed
		if hadReceipt {
			receipt.Fonts = prior.Fonts
		}
	}
	if err := verifyProductStage(ctx, stage, receipt); err != nil {
		return err
	}
	operation := "install"
	if hadReceipt {
		operation = "update"
	}
	baseRevision, err := currentStoreRevisionNumber()
	if err != nil {
		return err
	}
	journal := productTransactionJournal{
		Schema:             1,
		Source:             source,
		Category:           category,
		ID:                 entry.ID,
		Version:            entry.Version,
		Operation:          operation,
		Phase:              "install-prepared",
		BaseRevision:       baseRevision,
		HadDestination:     hadDestination,
		Adopted:            adopting,
		VesktopThemeFile:   vesktopThemeFile,
		VesktopThemeSHA256: vesktopThemeSHA256,
	}
	if hadReceipt {
		priorCopy := prior
		journal.PriorReceipt = &priorCopy
	}
	if category == "plugins" && operation == "install" {
		placement, present, configPresent, err := snapshotPluginPlacement(entry.ID)
		if err != nil {
			return err
		}
		journal.PluginPlacement = placement
		journal.PluginPlacementPresent = present
		journal.PluginConfigPresent = configPresent
		journal.PluginPlacementCaptured = true
	}
	if err := writeProductJournal(journal); err != nil {
		return err
	}

	rollback := func(cause error) error {
		if errors.Is(cause, errProductTransactionInterrupted) {
			return cause
		}
		if rollbackErr := rollbackProductJournal(journal); rollbackErr != nil {
			return fmt.Errorf("%w; rollback: %v", cause, rollbackErr)
		}
		return cause
	}
	reportProgressNow(ctx, "apply", 0, 1)
	if hadDestination {
		if err := os.Rename(dst, backup); err != nil {
			return rollback(err)
		}
	}
	if err := os.Rename(stage, dst); err != nil {
		return rollback(err)
	}
	journal.Phase = "install-published"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		return rollback(err)
	}
	if err := recordUserSource(source); err != nil {
		return rollback(err)
	}
	if err := writeReceipt(receipt); err != nil {
		return rollback(err)
	}
	journal.Phase = "install-receipt"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		return rollback(err)
	}
	if err := verifyInstalledReceipt(dst, receipt); err != nil {
		return rollback(err)
	}
	if category == "plugins" && operation == "install" {
		if err := setPluginPlacementEnabled(entry.ID, pluginAutoEnable(dst)); err != nil {
			return rollback(err)
		}
		journal.Phase = "install-placement"
		if err := writeProductJournal(journal); err != nil {
			return rollback(err)
		}
		if err := productTransactionCheckpoint(journal.Phase); err != nil {
			return rollback(err)
		}
	}
	if err := syncProductDerivedState(journal, true); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint("derived-state"); err != nil {
		return rollback(err)
	}
	journal.Phase = "ready"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		if errors.Is(err, errProductTransactionInterrupted) {
			return err
		}
		return beginProductRollback(journal, err)
	}
	if err := writeProductRevision(journalRevision(journal)); err != nil {
		return beginProductRollback(journal, err)
	}
	_ = cleanupCommittedProductJournal(journal)
	if fresh, ok := ctx.Value(installCountKey{category, entry.ID}).(*bool); ok && !hadReceipt && !hadDestination &&
		!allowPaused && local == nil && source == "" && cache != nil && officialCountSource(category, cache.base) &&
		(len(parts.add) == 0 || (len(parts.add) == 1 && parts.add[0] == partDesktop)) &&
		(category != "subshells" || !receiptExists("", "barstyles", entry.ID)) {
		*fresh = true
	}
	if err := refreshInstalledFonts(receipt); err != nil {
		fmt.Fprintf(os.Stderr, "ryostore: %s: its fonts were not updated: %v\n", label, err)
	}
	return nil
}

// stageProductFiles writes every installable manifest file into stage at its
// destination and returns the receipt rows for them.
func stageProductFiles(ctx context.Context, stage string, cache *Cache, category string, entry ProductEntry, manifest ProductManifest, local *localProductSource, installFileCount int, downloadTotal int64) ([]ReceiptFile, error) {
	type stagedProductFile struct {
		temporary string
		target    string
	}
	payloadDir, err := os.MkdirTemp(stage, ".payload-*")
	if err != nil {
		return nil, err
	}
	receiptFiles := make([]ReceiptFile, 0, installFileCount)
	stagedFiles := make([]stagedProductFile, 0, installFileCount)
	downloadDone := int64(0)
	install := []int{}
	for index, file := range manifest.Files {
		if file.Install {
			install = append(install, index)
		}
	}
	err = fetchInOrder(len(install), func(n int) ([]byte, error) {
		file := manifest.Files[install[n]]
		if local != nil {
			return readLocalProductFile(local.root, file.Source, file.Size, file.SHA256)
		}
		rel := path.Join(entry.Path, file.Source)
		return fetchProductFileProgress(ctx, cache, rel, file.Size, file.SHA256, downloadDone, downloadTotal)
	}, func(n int, data []byte, err error) error {
		index := install[n]
		file := manifest.Files[index]
		if err != nil {
			return fmt.Errorf("%s/%s: files[%d] %s: %w", category, entry.ID, index, file.Source, err)
		}
		if local == nil {
			downloadDone += int64(len(data))
			reportProgress(ctx, "download", downloadDone, downloadTotal)
		}
		mode := os.FileMode(0o644)
		if file.Mode == "0755" {
			mode = 0o755
		}
		temporary := filepath.Join(payloadDir, fmt.Sprintf("%d", index))
		if err := os.WriteFile(temporary, data, mode); err != nil {
			return err
		}
		if err := os.Chmod(temporary, mode); err != nil {
			return err
		}
		stagedFiles = append(stagedFiles, stagedProductFile{
			temporary: temporary,
			target:    filepath.Join(stage, filepath.FromSlash(file.Destination)),
		})
		receiptFiles = append(receiptFiles, ReceiptFile{
			Source:      file.Source,
			Destination: file.Destination,
			SHA256:      file.SHA256,
			Mode:        file.Mode,
			Size:        file.Size,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if local == nil {
		reportProgressNow(ctx, "download", downloadDone, downloadTotal)
	}
	reportProgress(ctx, "extract", 0, int64(installFileCount))
	for index, file := range stagedFiles {
		if err := os.MkdirAll(filepath.Dir(file.target), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(file.temporary, file.target); err != nil {
			return nil, err
		}
		reportProgress(ctx, "extract", int64(index+1), int64(installFileCount))
	}
	if err := os.Remove(payloadDir); err != nil {
		return nil, err
	}
	reportProgressNow(ctx, "extract", int64(installFileCount), int64(installFileCount))
	return receiptFiles, nil
}

func removeProduct(ctx context.Context, category, id string) error {
	return removeSourceProduct(ctx, "", category, id)
}

// removeSourceProduct removes one source's install of category/id. It needs
// only the receipt, so a store the user removed or turned off still lets its
// installs go.
func removeSourceProduct(_ context.Context, source, category, id string) error {
	dst, expectedDestination, err := sourceProductDestination(source, category, id)
	if err != nil {
		return err
	}
	if err := rejectSymlinkPath(productDestinationRoot(category), filepath.FromSlash(expectedDestination)); err != nil {
		return err
	}
	globalUnlock, err := lockTree(storeTransactionLockPath())
	if err != nil {
		return err
	}
	defer globalUnlock()
	if err := recoverStoreTransactions(); err != nil {
		return err
	}
	if err := rejectSymlinkPath(productDestinationRoot(category), filepath.FromSlash(expectedDestination)); err != nil {
		return err
	}
	unlock, err := lockTree(dst)
	if err != nil {
		return err
	}
	defer unlock()

	receipt, err := readSourceReceipt(source, category, id)
	if err != nil {
		return err
	}
	if receipt.Destination != expectedDestination {
		return fmt.Errorf("receipt destination %q is outside the category allowlist", receipt.Destination)
	}
	for _, file := range receiptPhysicalFiles(receipt) {
		source := filepath.Join(dst, filepath.FromSlash(file.Destination))
		if err := rejectSymlinkPath(dst, filepath.FromSlash(file.Destination)); err != nil {
			return err
		}
		info, err := os.Lstat(source)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink", source)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("owned path %s is not a regular file", source)
		}
	}

	hold := productRemovalHoldPath(dst)
	if _, err := os.Lstat(hold); err == nil {
		return fmt.Errorf("reserved removal hold exists: %s", hold)
	} else if !os.IsNotExist(err) {
		return err
	}
	baseRevision, err := currentStoreRevisionNumber()
	if err != nil {
		return err
	}
	selectionToken := ""
	if _, selects := selectionFor(category); selects {
		selectionToken = fmt.Sprintf("%s-%d", id, time.Now().UnixNano())
	}
	journal := productTransactionJournal{
		Schema:         1,
		Source:         source,
		Category:       category,
		ID:             id,
		Version:        receipt.Version,
		Operation:      "remove",
		Phase:          "remove-prepared",
		BaseRevision:   baseRevision,
		PriorReceipt:   &receipt,
		SelectionToken: selectionToken,
	}
	if err := writeProductJournal(journal); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if errors.Is(cause, errProductTransactionInterrupted) {
			return cause
		}
		return rollbackProductJournalWithCause(journal, cause)
	}
	if err := os.MkdirAll(hold, 0o700); err != nil {
		return rollback(err)
	}
	for _, file := range receiptPhysicalFiles(receipt) {
		source := filepath.Join(dst, filepath.FromSlash(file.Destination))
		if _, err := os.Lstat(source); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return rollback(err)
		}
		target := filepath.Join(hold, filepath.FromSlash(file.Destination))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return rollback(err)
		}
		if err := os.Rename(source, target); err != nil {
			return rollback(err)
		}
	}
	pruneEmptyProductDirs(dst, receiptPhysicalFiles(receipt))
	journal.Phase = "remove-files-moved"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		return rollback(err)
	}
	if err := os.Remove(sourceReceiptPath(source, category, id)); err != nil {
		return rollback(err)
	}
	journal.Phase = "remove-receipt"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		return rollback(err)
	}
	if err := syncProductDerivedState(journal, true); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint("derived-state"); err != nil {
		return rollback(err)
	}
	journal.Phase = "ready"
	if err := writeProductJournal(journal); err != nil {
		return rollback(err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		if errors.Is(err, errProductTransactionInterrupted) {
			return err
		}
		return beginProductRollback(journal, err)
	}
	if err := writeProductRevision(journalRevision(journal)); err != nil {
		return beginProductRollback(journal, err)
	}
	_ = cleanupCommittedProductJournal(journal)
	if _, err := os.Lstat(itemFontsDir(id)); len(receipt.Fonts) > 0 || err == nil {
		if err := removeItemFonts(id); errors.Is(err, errFontCacheMissing) {
			fmt.Fprintf(os.Stderr, "ryostore: %s/%s: fonts removed; fc-cache is not installed, so fontconfig's cache was not refreshed\n", category, id)
		} else if err != nil {
			fmt.Fprintf(os.Stderr, "ryostore: %s/%s: its fonts were not removed: %v\n", category, id, err)
		}
	}
	return nil
}

func recoverStoreTransactions() error {
	root := storeTransactionsDir()
	for _, category := range []string{"rices", "lockscreens", "subshells", "barstyles", "launchers", "docks", "osds", "notifications", "sidebars", "fastfetch", "plugins", "bundles", "profiles", vesktopThemesCategory} {
		if err := recoverJournalDirectory("", category, filepath.Join(root, category)); err != nil {
			return err
		}
	}
	// Journals of stores the user added sit under transactions/sources/<id>/.
	sources, err := os.ReadDir(filepath.Join(root, "sources"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, source := range sources {
		if !source.IsDir() || !validUserSourceID(source.Name()) {
			return fmt.Errorf("invalid Store transaction source %s", source.Name())
		}
		for _, category := range userSourceCategories {
			if err := recoverJournalDirectory(source.Name(), category, filepath.Join(root, "sources", source.Name(), category)); err != nil {
				return err
			}
		}
	}
	return nil
}

func recoverJournalDirectory(source, category, directory string) error {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		journalPath := filepath.Join(directory, entry.Name())
		info, err := os.Lstat(journalPath)
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".tmp-") && info.Mode().IsRegular() {
			if err := os.Remove(journalPath); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			return fmt.Errorf("invalid Store transaction journal %s", journalPath)
		}
		raw, err := os.ReadFile(journalPath)
		if err != nil {
			return err
		}
		var journal productTransactionJournal
		if err := decodeOneJSON(raw, &journal); err != nil {
			return fmt.Errorf("Store transaction journal: %w", err)
		}
		if err := validateProductJournal(journal); err != nil {
			return err
		}
		if entry.Name() != journal.ID+".json" || journal.Category != category || journal.Source != source {
			return fmt.Errorf("Store transaction journal path does not match %s/%s", journal.Category, journal.ID)
		}
		if err := recoverProductJournal(journal); err != nil {
			return err
		}
	}
	return nil
}

func recoverProductJournal(journal productTransactionJournal) error {
	dst, expected, err := sourceProductDestination(journal.Source, journal.Category, journal.ID)
	if err != nil {
		return err
	}
	if err := rejectSymlinkPath(productDestinationRoot(journal.Category), filepath.FromSlash(expected)); err != nil {
		return err
	}
	unlock, err := lockTree(dst)
	if err != nil {
		return err
	}
	defer unlock()
	if journal.Phase == "ready" {
		if err := syncProductDerivedState(journal, true); err != nil {
			return err
		}
		current, err := readStoreRevision()
		if os.IsNotExist(err) {
			current = StoreRevision{}
		} else if err != nil {
			return err
		}
		switch {
		case current.Revision == journal.BaseRevision:
			if err := writeProductRevision(journalRevision(journal)); err != nil {
				return err
			}
		case journal.BaseRevision < math.MaxUint64 &&
			current.Revision == journal.BaseRevision+1 &&
			storeRevisionChangeMatches(current, journalRevision(journal)):
		default:
			return fmt.Errorf("Store revision no longer matches transaction baseline %d", journal.BaseRevision)
		}
		return cleanupCommittedProductJournal(journal)
	}
	return rollbackProductJournal(journal)
}

func beginProductRollback(journal productTransactionJournal, cause error) error {
	switch journal.Operation {
	case "install", "update":
		journal.Phase = "install-rollback"
	case "remove":
		journal.Phase = "remove-rollback"
	default:
		return fmt.Errorf("%w; rollback: invalid transaction operation %q", cause, journal.Operation)
	}
	if err := writeProductJournal(journal); err != nil {
		return fmt.Errorf("%w; record rollback intent: %v", cause, err)
	}
	if err := productTransactionCheckpoint(journal.Phase); err != nil {
		if errors.Is(err, errProductTransactionInterrupted) {
			return err
		}
		cause = fmt.Errorf("%w; rollback checkpoint: %v", cause, err)
	}
	return rollbackProductJournalWithCause(journal, cause)
}

func rollbackProductJournalWithCause(journal productTransactionJournal, cause error) error {
	if err := rollbackProductJournal(journal); err != nil {
		return fmt.Errorf("%w; rollback: %v", cause, err)
	}
	return cause
}

func rollbackProductJournal(journal productTransactionJournal) error {
	dst, _, err := sourceProductDestination(journal.Source, journal.Category, journal.ID)
	if err != nil {
		return err
	}
	switch journal.Operation {
	case "install", "update":
		backup := productInstallBackupPath(dst)
		_, backupErr := os.Lstat(backup)
		if backupErr == nil {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			if err := os.Rename(backup, dst); err != nil {
				return err
			}
		} else if !os.IsNotExist(backupErr) {
			return backupErr
		} else if !journal.HadDestination {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
		}
		if journal.PriorReceipt != nil {
			if err := writeReceipt(*journal.PriorReceipt); err != nil {
				return err
			}
		} else if err := os.Remove(sourceReceiptPath(journal.Source, journal.Category, journal.ID)); err != nil && !os.IsNotExist(err) {
			return err
		}
	case "remove":
		if journal.PriorReceipt == nil {
			return fmt.Errorf("removal journal has no prior receipt")
		}
		hold := productRemovalHoldPath(dst)
		holdInfo, err := os.Lstat(hold)
		holdExists := err == nil
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if holdExists && (!holdInfo.IsDir() || holdInfo.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("removal hold %s is not a directory", hold)
		}
		for _, file := range receiptPhysicalFiles(*journal.PriorReceipt) {
			relative := filepath.FromSlash(file.Destination)
			if err := rejectSymlinkPath(hold, relative); err != nil {
				return err
			}
			if err := rejectSymlinkPath(dst, relative); err != nil {
				return err
			}
			source := filepath.Join(hold, relative)
			if _, err := os.Lstat(source); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return err
			}
			target := filepath.Join(dst, relative)
			if _, err := os.Lstat(target); err == nil {
				return fmt.Errorf("cannot restore owned path over %s", target)
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		for _, file := range receiptPhysicalFiles(*journal.PriorReceipt) {
			relative := filepath.FromSlash(file.Destination)
			source := filepath.Join(hold, relative)
			if _, err := os.Lstat(source); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return err
			}
			target := filepath.Join(dst, relative)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Rename(source, target); err != nil {
				return err
			}
		}
		if err := writeReceipt(*journal.PriorReceipt); err != nil {
			return err
		}
		if err := os.RemoveAll(hold); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid transaction operation %q", journal.Operation)
	}
	if journal.Category == "plugins" && journal.Operation == "install" && journal.PluginPlacementCaptured {
		if err := restorePluginPlacement(
			journal.ID, journal.PluginPlacement, journal.PluginPlacementPresent, journal.PluginConfigPresent,
		); err != nil {
			return err
		}
	}
	if err := syncProductDerivedState(journal, false); err != nil {
		return err
	}
	if err := cleanupProductStages(filepath.Dir(dst), journal.ID); err != nil {
		return err
	}
	if err := os.Remove(productJournalPath(journal.Source, journal.Category, journal.ID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func cleanupCommittedProductJournal(journal productTransactionJournal) error {
	if journal.Operation == "remove" {
		for _, selection := range transactionSelections(journal) {
			if err := selection.setting.finishFallback(selection.id, journal.SelectionToken, true); err != nil {
				return err
			}
		}
	}
	dst, _, err := sourceProductDestination(journal.Source, journal.Category, journal.ID)
	if err != nil {
		return err
	}
	artifact := productInstallBackupPath(dst)
	if journal.Operation == "remove" {
		artifact = productRemovalHoldPath(dst)
	}
	if err := removeProductArtifact(artifact); err != nil {
		return err
	}
	if err := cleanupProductStages(filepath.Dir(dst), journal.ID); err != nil {
		return err
	}
	return os.Remove(productJournalPath(journal.Source, journal.Category, journal.ID))
}

func writeProductJournal(journal productTransactionJournal) error {
	if err := validateProductJournal(journal); err != nil {
		return err
	}
	raw, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	return atomicWrite(productJournalPath(journal.Source, journal.Category, journal.ID), append(raw, '\n'), 0o600)
}

func validateProductJournal(journal productTransactionJournal) error {
	if journal.Schema != 1 || validateProductIdentity(journal.Source, journal.Category, journal.ID) != nil || journal.Version == "" {
		return fmt.Errorf("invalid product transaction journal identity")
	}
	if journal.PriorReceipt != nil {
		if journal.PriorReceipt.Source != journal.Source {
			return fmt.Errorf("invalid prior receipt: source %q, not %q", journal.PriorReceipt.Source, journal.Source)
		}
		if err := validateReceipt(journal.Category, journal.ID, *journal.PriorReceipt); err != nil {
			return fmt.Errorf("invalid prior receipt: %w", err)
		}
	}
	if journal.Category == vesktopThemesCategory {
		if journal.Operation != "remove" && !validVesktopThemeName(journal.VesktopThemeFile) {
			return fmt.Errorf("invalid Vesktop theme transaction filename")
		}
		if journal.Operation == "remove" && (journal.VesktopThemeFile != "" || journal.VesktopThemeSHA256 != "") {
			return fmt.Errorf("Vesktop theme removal has a new filename")
		}
		if journal.VesktopThemeSHA256 != "" && !productHashPattern.MatchString(journal.VesktopThemeSHA256) {
			return fmt.Errorf("invalid Vesktop theme transaction checksum")
		}
	} else if journal.VesktopThemeFile != "" || journal.VesktopThemeSHA256 != "" {
		return fmt.Errorf("non-Vesktop transaction has a theme filename")
	}
	_, selects := selectionFor(journal.Category)
	if journal.SelectionToken != "" && (!selects || journal.Operation != "remove") {
		return fmt.Errorf("invalid product selection transaction")
	}
	if selects && journal.Operation == "remove" && journal.SelectionToken == "" {
		return fmt.Errorf("%s removal has no selection transaction", journal.Category)
	}
	if journal.Category == "plugins" && journal.Operation == "install" {
		if !journal.PluginPlacementCaptured {
			return fmt.Errorf("plugin install journal has no placement snapshot")
		}
	} else if journal.PluginPlacementCaptured || journal.PluginPlacementPresent || journal.PluginConfigPresent || len(journal.PluginPlacement) > 0 {
		return fmt.Errorf("non-plugin transaction has plugin placement state")
	}
	switch journal.Operation {
	case "install":
		if journal.PriorReceipt != nil || (journal.HadDestination && !journal.Adopted) {
			return fmt.Errorf("install journal unexpectedly owns prior state")
		}
		if journal.Phase != "install-prepared" && journal.Phase != "install-published" && journal.Phase != "install-receipt" && journal.Phase != "install-placement" && journal.Phase != "install-rollback" && journal.Phase != "ready" {
			return fmt.Errorf("invalid install transaction phase %q", journal.Phase)
		}
	case "update":
		if journal.PriorReceipt == nil {
			return fmt.Errorf("update journal has no prior receipt")
		}
		if journal.Phase != "install-prepared" && journal.Phase != "install-published" && journal.Phase != "install-receipt" && journal.Phase != "install-rollback" && journal.Phase != "ready" {
			return fmt.Errorf("invalid install transaction phase %q", journal.Phase)
		}
	case "remove":
		if journal.PriorReceipt == nil || journal.PriorReceipt.Version != journal.Version {
			return fmt.Errorf("removal journal has no matching prior receipt")
		}
		if journal.Phase != "remove-prepared" && journal.Phase != "remove-files-moved" && journal.Phase != "remove-receipt" && journal.Phase != "remove-rollback" && journal.Phase != "ready" {
			return fmt.Errorf("invalid removal transaction phase %q", journal.Phase)
		}
	default:
		return fmt.Errorf("invalid transaction operation %q", journal.Operation)
	}
	return nil
}

func syncProductDerivedState(journal productTransactionJournal, committed bool) error {
	switch journal.Category {
	case vesktopThemesCategory:
		return syncVesktopTheme(journal, committed)
	case "plugins":
		return writePluginIndexLocked()
	case "subshells", "barstyles":
		// The shells index is rebuilt once the transaction has committed; the
		// item's colour schemes and selection fallbacks belong to it.
		if err := syncShellColorschemes(journal); err != nil {
			return err
		}
	default:
		product, ok := shellQMLProductFor(journal.Category)
		if !ok {
			return nil
		}
		if err := product.writeIndexLocked(); err != nil {
			return err
		}
	}
	if journal.Operation != "remove" {
		return nil
	}
	for _, selection := range transactionSelections(journal) {
		var err error
		if committed {
			err = selection.setting.applyFallback(selection.id, journal.SelectionToken)
		} else {
			err = selection.setting.finishFallback(selection.id, journal.SelectionToken, false)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func journalRevision(journal productTransactionJournal) StoreRevision {
	return StoreRevision{Source: journal.Source, Category: journal.Category, ID: journal.ID, Version: journal.Version, Operation: journal.Operation}
}

func currentStoreRevisionNumber() (uint64, error) {
	current, err := readStoreRevision()
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return current.Revision, nil
}

func storeRevisionChangeMatches(current, change StoreRevision) bool {
	return current.Source == change.Source &&
		current.Category == change.Category &&
		current.ID == change.ID &&
		current.Version == change.Version &&
		current.Operation == change.Operation
}

func storeTransactionsDir() string {
	return filepath.Join(storeStateDir(), "transactions")
}

func storeTransactionLockPath() string {
	return filepath.Join(storeStateDir(), "transactions.lock")
}

func productJournalPath(source, category, id string) string {
	if source == "" {
		return filepath.Join(storeTransactionsDir(), category, id+".json")
	}
	return filepath.Join(storeTransactionsDir(), "sources", source, category, id+".json")
}

func productInstallBackupPath(dst string) string {
	return filepath.Join(filepath.Dir(dst), ".ryostore-product-backup-"+filepath.Base(dst))
}

func productRemovalHoldPath(dst string) string {
	return filepath.Join(filepath.Dir(dst), ".ryostore-product-remove-"+filepath.Base(dst))
}

func productDestination(category, id string) (string, string, error) {
	return sourceProductDestination("", category, id)
}

// canonicalProductDestination is the destination a product manifest declares,
// whichever store serves it.
func canonicalProductDestination(category, id string) string {
	switch category {
	case "rices":
		return path.Join("ryoku", "rices", id)
	case "lockscreens":
		return path.Join("qylock", "themes", id)
	default:
		return path.Join("ryoku", category, id)
	}
}

// sourceProductDestination is where one source installs category/id: the
// canonical destination for the official stores, and ryoku/sources/<source>/
// <category>/<id> for a store the user added, so two stores never write the
// same folder.
func sourceProductDestination(source, category, id string) (string, string, error) {
	if err := validateProductIdentity(source, category, id); err != nil {
		return "", "", err
	}
	relative := canonicalProductDestination(category, id)
	if source != "" {
		relative = path.Join("ryoku", "sources", source, category, id)
	}
	root := productDestinationRoot(category)
	return filepath.Join(root, filepath.FromSlash(relative)), relative, nil
}

func productDestinationRoot(category string) string {
	if category == "rices" {
		return configHome()
	}
	return dataHome()
}

// productFetchWorkers is how many files an install downloads at once. An
// item can hold thousands of small files, and one at a time each waits out a
// full round trip. A test sets it to 1 to build one by one.
var productFetchWorkers = 8

// fetchInOrder fetches n files productFetchWorkers at a time and hands each
// result to use in index order, so what use writes is the same as a one by
// one download. fetch runs concurrently; use never does. The first error use
// returns stops the run.
func fetchInOrder(n int, fetch func(int) ([]byte, error), use func(int, []byte, error) error) error {
	for start := 0; start < n; start += productFetchWorkers {
		end := min(start+productFetchWorkers, n)
		data := make([][]byte, end-start)
		errs := make([]error, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Go(func() { data[i-start], errs[i-start] = fetch(i) })
		}
		wg.Wait()
		for i := start; i < end; i++ {
			if err := use(i, data[i-start], errs[i-start]); err != nil {
				return err
			}
		}
	}
	return nil
}

func fetchProductFile(ctx context.Context, cache *Cache, rel string, size int64, expectedHash string) ([]byte, error) {
	return fetchProductFileProgress(ctx, cache, rel, size, expectedHash, 0, 0)
}

func fetchProductFileProgress(ctx context.Context, cache *Cache, rel string, size int64, expectedHash string, base, total int64) ([]byte, error) {
	if cache == nil || !cache.hasDownload() || !validProductPath(rel) || size < 0 || size > maxProductFileSize || !productHashPattern.MatchString(expectedHash) {
		return nil, fmt.Errorf("invalid product fetch %q", rel)
	}
	cache = cache.route(rel)
	// The manifest pins the hash, so a matching disk copy is the file itself.
	// Reading it first lets an interrupted install resume where it stopped
	// instead of downloading thousands of files again.
	cached, cacheErr := readCachedProductFile(cache, rel, size, expectedHash)
	if cached != nil {
		reportProgress(ctx, "download", base+int64(len(cached)), total)
		return cached, nil
	}
	data, fetchErr := fetchProductFileLiveProgress(ctx, cache, rel, size, base, total)
	if fetchErr == nil {
		if err := validateProductPayload(data, size, expectedHash); err != nil {
			return nil, err
		}
		cache.writeDisk(rel, data)
		return data, nil
	}
	if cacheErr != nil {
		return nil, fmt.Errorf("%w; cached payload: %v", fetchErr, cacheErr)
	}
	return nil, fetchErr
}

// readCachedProductFile returns the disk copy of rel when it is a regular file
// of the expected size and hash. No copy is (nil, nil); a copy that fails the
// check is (nil, err).
func readCachedProductFile(cache *Cache, rel string, size int64, expectedHash string) ([]byte, error) {
	if cache.dir == "" {
		return nil, nil
	}
	cached := filepath.Join(cache.dir, filepath.FromSlash(rel))
	info, err := os.Lstat(cached)
	if err != nil || !info.Mode().IsRegular() || info.Size() > size {
		return nil, nil
	}
	data, err := os.ReadFile(cached)
	if err != nil {
		return nil, nil
	}
	if err := validateProductPayload(data, size, expectedHash); err != nil {
		return nil, err
	}
	return data, nil
}

func fetchProductFileLive(ctx context.Context, cache *Cache, rel string, limit int64) ([]byte, error) {
	return fetchProductFileLiveProgress(ctx, cache, rel, limit, 0, 0)
}

func fetchProductFileLiveProgress(ctx context.Context, cache *Cache, rel string, limit, base, total int64) ([]byte, error) {
	data, err := fetchProductFileFrom(ctx, cache, cache.base, rel, limit, base, total)
	// the registry may have come from the fallback too; the manifest's hash decides either way
	if err != nil && cache.fallback != "" {
		return fetchProductFileFrom(ctx, cache, cache.fallback, rel, limit, base, total)
	}
	return data, err
}

func fetchProductFileFrom(ctx context.Context, cache *Cache, origin, rel string, limit, base, total int64) ([]byte, error) {
	if root, ok := localBase(origin); ok {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, fmt.Errorf("%s: exceeds %d bytes", rel, limit)
		}
		reportProgress(ctx, "download", base+int64(len(data)), total)
		return data, nil
	}
	url := origin + "/" + rel
	separator := "?"
	if strings.Contains(url, "?") {
		separator = "&"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s_=%d", url, separator, time.Now().UnixNano()), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Cache-Control", "no-cache")
	response, err := cache.downloadClient().Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{URL: url, Status: response.StatusCode}
	}
	progressTotal := total
	if progressTotal <= 0 && response.ContentLength >= 0 {
		progressTotal = base + response.ContentLength
	}
	body := readerWithProgress(ctx, io.LimitReader(response.Body, limit+1), "download", base, progressTotal)
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: response exceeds %d bytes", url, limit)
	}
	return data, nil
}

func validateProductPayload(data []byte, size int64, expectedHash string) error {
	if int64(len(data)) != size {
		return fmt.Errorf("payload size mismatch")
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != expectedHash {
		return fmt.Errorf("payload hash mismatch")
	}
	return nil
}

func verifyProductStage(ctx context.Context, root string, receipt Receipt) error {
	if shellCategory(receipt.Category) {
		reportProgress(ctx, "verify", 0, int64(len(receipt.Files)))
		err := verifyShellBundle(filepath.Join(root, shellBundleName), receipt, "")
		if err == nil {
			reportProgressNow(ctx, "verify", int64(len(receipt.Files)), int64(len(receipt.Files)))
		}
		return err
	}
	total := int64(len(receipt.Files))
	reportProgress(ctx, "verify", 0, total)
	for index, file := range receipt.Files {
		target := filepath.Join(root, filepath.FromSlash(file.Destination))
		if err := verifyReceiptFile(target, file); err != nil {
			return err
		}
		reportProgress(ctx, "verify", int64(index+1), total)
	}
	reportProgressNow(ctx, "verify", total, total)
	return nil
}

func verifyInstalledReceipt(dst string, receipt Receipt) error {
	stored, err := readSourceReceipt(receipt.Source, receipt.Category, receipt.ID)
	if err != nil {
		return err
	}
	if stored.Version != receipt.Version || stored.Destination != receipt.Destination || len(stored.Files) != len(receipt.Files) {
		return fmt.Errorf("installed receipt did not persist")
	}
	if shellCategory(receipt.Category) {
		return verifyShellBundle(filepath.Join(dst, shellBundleName), receipt, "")
	}
	for _, file := range receipt.Files {
		if err := verifyReceiptFile(filepath.Join(dst, filepath.FromSlash(file.Destination)), file); err != nil {
			return err
		}
	}
	return nil
}

func cleanupProductStages(parent, id string) error {
	entries, err := os.ReadDir(parent)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	prefix := ".ryostore-stage-" + id + "-"
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		candidate := filepath.Join(parent, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			if err := os.Remove(candidate); err != nil {
				return err
			}
		} else if err := os.RemoveAll(candidate); err != nil {
			return err
		}
	}
	return nil
}

func pruneEmptyProductDirs(dst string, files []ReceiptFile) {
	directories := make(map[string]struct{})
	for _, file := range files {
		directory := filepath.Dir(filepath.Join(dst, filepath.FromSlash(file.Destination)))
		for directory != dst && strings.HasPrefix(directory, dst+string(filepath.Separator)) {
			directories[directory] = struct{}{}
			directory = filepath.Dir(directory)
		}
	}
	ordered := make([]string, 0, len(directories))
	for directory := range directories {
		ordered = append(ordered, directory)
	}
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
	for _, directory := range ordered {
		_ = os.Remove(directory)
	}
	_ = os.Remove(dst)
}

func (riceProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, "rices", id)
}

func (fastfetchProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, "fastfetch", id)
}

func (ryotunesSkinsProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, "ryotunes-skins", id)
}

func (pluginProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, "plugins", id)
}

func (bundleProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, "bundles", id)
}

func (profilesProvider) Remove(ctx context.Context, id string) error {
	return removeProduct(ctx, profilesCategory, id)
}
