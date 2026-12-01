package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"unicode"
)

// An item may ship the font families its themes name, as [[fonts]] tables
// (the manifest's shell.fonts). Nothing is installed with the item: when a
// preset's system block names a family fontconfig does not resolve and the
// item ships it, applying the preset copies the family's files into
// ~/.local/share/fonts/ryostore/<item>/<family>/, refreshes fontconfig's cache
// for that folder (no root needed), records the family in the item's receipt
// and asks fontconfig again before the font is set. Updating the item replaces
// the files that changed, removing it removes the folder, and restoring the
// previous look leaves the fonts installed.

// ShellFont is one font family an item ships: its item files (.ttf or .otf)
// and its licence, with the licence text the files carry along when set.
type ShellFont struct {
	Family      string   `json:"family" toml:"family"`
	Files       []string `json:"files" toml:"files"`
	License     string   `json:"license" toml:"license"`
	LicenseFile string   `json:"licenseFile,omitempty" toml:"licenseFile"`
}

// ReceiptFont is one family installed for the user: each file's item path
// (Source) and its name in the family folder (Destination).
type ReceiptFont struct {
	Family string        `json:"family"`
	Files  []ReceiptFile `json:"files"`
}

const maxShellFontFiles = 64

var errFontCacheMissing = errors.New("fc-cache is not installed")

// lookFontInstall is a font the plan sets once the item's family is installed.
type lookFontInstall struct {
	key    string // the shell.json key
	family string // as the preset names it
	font   ShellFont
}

func validateShellFonts(label string, fonts []ShellFont) error {
	families := map[string]bool{}
	folders := map[string]bool{}
	for index, font := range fonts {
		fontLabel := fmt.Sprintf("%s: fonts[%d]", label, index)
		if !validFontText(font.Family) {
			return fmt.Errorf("%s: invalid family %q", fontLabel, font.Family)
		}
		if !validFontText(font.License) {
			return fmt.Errorf("%s: %s names no licence", fontLabel, font.Family)
		}
		key, folder := strings.ToLower(font.Family), fontFamilySlug(font.Family)
		if families[key] || folders[folder] {
			return fmt.Errorf("%s: family %q is listed twice", fontLabel, font.Family)
		}
		families[key], folders[folder] = true, true
		if len(font.Files) == 0 || len(font.Files) > maxShellFontFiles {
			return fmt.Errorf("%s: %s has %d files", fontLabel, font.Family, len(font.Files))
		}
		names := map[string]bool{}
		for _, file := range font.Files {
			if !validProductPath(file) || !fontFileExtension(file) {
				return fmt.Errorf("%s: %q is not a .ttf or .otf file of the item", fontLabel, file)
			}
			if names[path.Base(file)] {
				return fmt.Errorf("%s: two files are called %q", fontLabel, path.Base(file))
			}
			names[path.Base(file)] = true
		}
		if font.LicenseFile != "" {
			if !validProductPath(font.LicenseFile) {
				return fmt.Errorf("%s: invalid licence file %q", fontLabel, font.LicenseFile)
			}
			if names[path.Base(font.LicenseFile)] {
				return fmt.Errorf("%s: two files are called %q", fontLabel, path.Base(font.LicenseFile))
			}
		}
	}
	return nil
}

func validateReceiptFonts(label string, fonts []ReceiptFont) error {
	families := map[string]bool{}
	for _, font := range fonts {
		key := strings.ToLower(font.Family)
		if !validFontText(font.Family) || families[key] || len(font.Files) == 0 || len(font.Files) > maxShellFontFiles+1 {
			return fmt.Errorf("receipt %s has an invalid font %q", label, font.Family)
		}
		families[key] = true
		names := map[string]bool{}
		for _, file := range font.Files {
			if !validProductPath(file.Source) || !validComponent(file.Destination) || names[file.Destination] ||
				!productHashPattern.MatchString(file.SHA256) || file.Mode != "0644" || file.Size < 0 ||
				file.Size > maxProductFileSize || file.ArchiveMember {
				return fmt.Errorf("receipt %s font %q has an invalid file", label, font.Family)
			}
			names[file.Destination] = true
		}
	}
	return nil
}

func validFontText(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || len(value) > 256 {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func fontFileExtension(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".ttf", ".otf":
		return true
	}
	return false
}

// fontFamilySlug is a family's folder name: lower-case letters and digits
// joined by dashes, or a hash of the name when it has none.
func fontFamilySlug(family string) string {
	var slug strings.Builder
	dash := false
	for _, r := range strings.ToLower(family) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slug.WriteRune(r)
			dash = false
		} else if slug.Len() > 0 && !dash {
			slug.WriteByte('-')
			dash = true
		}
	}
	if name := strings.TrimSuffix(slug.String(), "-"); name != "" {
		return name
	}
	return fmt.Sprintf("font-%x", sha256.Sum256([]byte(family)))[:17]
}

func findShellFont(fonts []ShellFont, family string) (ShellFont, bool) {
	for _, font := range fonts {
		if strings.EqualFold(font.Family, family) {
			return font, true
		}
	}
	return ShellFont{}, false
}

func userFontsBase() string {
	return filepath.Join(dataHome(), "fonts")
}

func userFontsRoot() string {
	return filepath.Join(userFontsBase(), "ryostore")
}

func itemFontsDir(id string) string {
	return filepath.Join(userFontsRoot(), id)
}

// refreshFontCache tells fontconfig about dir, as the user; errFontCacheMissing
// when fontconfig's tools are not installed.
func refreshFontCache(dir string) error {
	tool, err := exec.LookPath("fc-cache")
	if err != nil {
		return errFontCacheMissing
	}
	if out, err := exec.Command(tool, "-f", dir).CombinedOutput(); err != nil {
		if message := strings.TrimSpace(string(out)); message != "" {
			return fmt.Errorf("fc-cache: %w: %s", err, message)
		}
		return fmt.Errorf("fc-cache: %w", err)
	}
	return nil
}

// lookItemFileRoot is the folder holding the item's files; a store item is
// unpacked from its bundle first when it is not yet.
func lookItemFileRoot(item shellInventoryItem) (string, error) {
	root := shellItemFilesystemRoot(item)
	if item.Source != "store" {
		return root, nil
	}
	if item.Receipt == nil {
		return "", fmt.Errorf("%s/%s has no receipt", item.Category, item.ID)
	}
	return root, prepareShellItem(item, root)
}

// fontItemFiles is every item file a family installs: its faces, then its
// licence text.
func fontItemFiles(font ShellFont) []string {
	files := append([]string{}, font.Files...)
	if font.LicenseFile != "" {
		files = append(files, font.LicenseFile)
	}
	return files
}

// itemCarriesFont reports whether every file of the family is part of the item
// as installed; an install of some parts may not carry them.
func itemCarriesFont(item shellInventoryItem, font ShellFont) bool {
	if item.Source == "store" {
		if item.Receipt == nil {
			return false
		}
		members := shellBundleMembers(*item.Receipt)
		for _, rel := range fontItemFiles(font) {
			if _, ok := members[rel]; !ok {
				return false
			}
		}
		return true
	}
	root := shellItemFilesystemRoot(item)
	for _, rel := range fontItemFiles(font) {
		if !validProductPath(rel) || !isRegularFile(filepath.Join(root, filepath.FromSlash(rel))) {
			return false
		}
	}
	return true
}

// syncItemFontFamily makes the family's folder hold exactly the family's item
// files, rewriting only what differs, and returns its receipt rows.
func syncItemFontFamily(root, id string, font ShellFont) ([]ReceiptFile, bool, error) {
	slug := fontFamilySlug(font.Family)
	if err := rejectSymlinkPath(userFontsBase(), filepath.Join("ryostore", id, slug)); err != nil {
		return nil, false, err
	}
	dir := filepath.Join(itemFontsDir(id), slug)
	wanted := fontItemFiles(font)
	files := make([]ReceiptFile, 0, len(wanted))
	keep := map[string]bool{}
	changed := false
	for index, rel := range wanted {
		if !validProductPath(rel) || (index < len(font.Files) && !fontFileExtension(rel)) {
			return nil, false, fmt.Errorf("refusing font file %q", rel)
		}
		local := filepath.FromSlash(rel)
		if err := rejectSymlinkPath(root, local); err != nil {
			return nil, false, err
		}
		src := filepath.Join(root, local)
		info, err := os.Lstat(src)
		if err != nil || !info.Mode().IsRegular() {
			return nil, false, fmt.Errorf("%s is not a file of the item", rel)
		}
		if info.Size() > maxProductFileSize {
			return nil, false, fmt.Errorf("%s is too large", rel)
		}
		raw, err := os.ReadFile(src)
		if err != nil {
			return nil, false, err
		}
		name := path.Base(rel)
		dst := filepath.Join(dir, name)
		if current, err := os.ReadFile(dst); err != nil || !bytes.Equal(current, raw) {
			if err := atomicWrite(dst, raw, 0o644); err != nil {
				return nil, false, err
			}
			changed = true
		}
		keep[name] = true
		files = append(files, ReceiptFile{
			Source: rel, Destination: name, SHA256: fmt.Sprintf("%x", sha256.Sum256(raw)),
			Mode: "0644", Size: int64(len(raw)),
		})
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false, err
	}
	for _, entry := range entries {
		if !keep[entry.Name()] {
			if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
				return nil, false, err
			}
			changed = true
		}
	}
	return files, changed, nil
}

func removeItemFontFamily(id, family string) error {
	slug := fontFamilySlug(family)
	if err := rejectSymlinkPath(userFontsBase(), filepath.Join("ryostore", id, slug)); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(itemFontsDir(id), slug))
}

// mergeReceiptFonts puts installed into fonts, replacing the same families.
func mergeReceiptFonts(fonts, installed []ReceiptFont) []ReceiptFont {
	merged := []ReceiptFont{}
	for _, font := range fonts {
		replaced := false
		for _, next := range installed {
			replaced = replaced || strings.EqualFold(font.Family, next.Family)
		}
		if !replaced {
			merged = append(merged, font)
		}
	}
	return append(merged, installed...)
}

// installLookFonts installs the item's families the plan is waiting on, then
// asks fontconfig again; a family it still does not resolve keeps the user's
// font, with a note.
func installLookFonts(item shellInventoryItem, plan *lookPlan, out io.Writer) {
	if len(plan.fonts) == 0 {
		return
	}
	fonts := []ShellFont{}
	for _, pending := range plan.fonts {
		if _, listed := findShellFont(fonts, pending.font.Family); !listed {
			fonts = append(fonts, pending.font)
		}
	}
	err := installItemFonts(item, fonts, out)
	for _, pending := range plan.fonts {
		switch {
		case err != nil:
			delete(plan.shell, pending.key)
			fmt.Fprintf(out, "Kept your font: %s could not be installed: %v\n", pending.family, err)
		case !lookFontInstalled(pending.family):
			delete(plan.shell, pending.key)
			fmt.Fprintf(out, "Kept your font: %s was installed but fontconfig does not find it.\n", pending.family)
		}
	}
}

// installItemFonts copies the families into the item's font folder and, for a
// store item, records them in its receipt under the store's locks.
func installItemFonts(item shellInventoryItem, fonts []ShellFont, out io.Writer) error {
	var changed bool
	var err error
	if item.Source == "store" {
		changed, err = installStoreItemFonts(item, fonts)
	} else {
		var root string
		if root, err = lookItemFileRoot(item); err != nil {
			return err
		}
		for _, font := range fonts {
			var familyChanged bool
			if _, familyChanged, err = syncItemFontFamily(root, item.ID, font); err != nil {
				return err
			}
			changed = changed || familyChanged
		}
	}
	if err != nil || !changed {
		return err
	}
	if err := refreshFontCache(itemFontsDir(item.ID)); errors.Is(err, errFontCacheMissing) {
		fmt.Fprintln(out, "fc-cache is not installed, so fontconfig's cache was not refreshed.")
	} else if err != nil {
		return err
	}
	return nil
}

func installStoreItemFonts(item shellInventoryItem, fonts []ShellFont) (bool, error) {
	if item.Receipt == nil {
		return false, fmt.Errorf("%s/%s has no receipt", item.Category, item.ID)
	}
	source := item.Receipt.Source
	globalUnlock, err := lockTree(storeTransactionLockPath())
	if err != nil {
		return false, err
	}
	defer globalUnlock()
	if err := recoverStoreTransactions(); err != nil {
		return false, err
	}
	dst, _, err := sourceProductDestination(source, item.Category, item.ID)
	if err != nil {
		return false, err
	}
	unlock, err := lockTree(dst)
	if err != nil {
		return false, err
	}
	defer unlock()
	// the receipt as it is now: the item may have been updated since the
	// inventory was read
	receipt, err := readSourceReceipt(source, item.Category, item.ID)
	if err != nil {
		return false, err
	}
	if receipt.Shell == nil {
		return false, fmt.Errorf("%s/%s is not a packed item", item.Category, item.ID)
	}
	item.Receipt, item.Digest, item.Shell = &receipt, shellReceiptDigest(receipt), installedShellManifest(receipt)
	root, err := lookItemFileRoot(item)
	if err != nil {
		return false, err
	}
	installed := []ReceiptFont{}
	changed := false
	for _, wanted := range fonts {
		font, ok := findShellFont(item.Shell.Fonts, wanted.Family)
		if !ok || !itemCarriesFont(item, font) {
			return false, fmt.Errorf("%s/%s no longer carries %s", item.Category, item.ID, wanted.Family)
		}
		files, familyChanged, err := syncItemFontFamily(root, item.ID, font)
		if err != nil {
			return false, err
		}
		changed = changed || familyChanged
		installed = append(installed, ReceiptFont{Family: font.Family, Files: files})
	}
	if next := mergeReceiptFonts(receipt.Fonts, installed); !reflect.DeepEqual(next, receipt.Fonts) {
		receipt.Fonts = next
		if err := writeReceipt(receipt); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// refreshInstalledFonts is run, under the store's locks, once an install,
// update or part change of the item committed: each installed family the item
// still carries takes the new version's files, and whatever the item's font
// folder holds beyond those (a family it dropped, or one whose files the
// remaining parts do not carry) is removed.
func refreshInstalledFonts(receipt Receipt) error {
	if receipt.Shell == nil || !shellCategory(receipt.Category) {
		return nil
	}
	dir := itemFontsDir(receipt.ID)
	if err := rejectSymlinkPath(userFontsBase(), filepath.Join("ryostore", receipt.ID)); err != nil {
		return err
	}
	_, statErr := os.Lstat(dir)
	if len(receipt.Fonts) == 0 && os.IsNotExist(statErr) {
		return nil
	}
	item := shellInventoryItem{
		ID: receipt.ID, Category: receipt.Category, Source: "store", Receipt: &receipt,
		Digest: shellReceiptDigest(receipt), Shell: installedShellManifest(receipt),
	}
	kept := []ReceiptFont{}
	folders := map[string]bool{}
	changed := false
	root := ""
	for _, installed := range receipt.Fonts {
		font, ok := findShellFont(item.Shell.Fonts, installed.Family)
		if !ok || !itemCarriesFont(item, font) {
			continue
		}
		if root == "" {
			var err error
			if root, err = lookItemFileRoot(item); err != nil {
				return err
			}
		}
		files, familyChanged, err := syncItemFontFamily(root, receipt.ID, font)
		if err != nil {
			return err
		}
		changed = changed || familyChanged
		kept = append(kept, ReceiptFont{Family: font.Family, Files: files})
		folders[fontFamilySlug(font.Family)] = true
	}
	if len(kept) == 0 {
		kept = nil
		if statErr == nil {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
			changed = true
		}
	} else {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !folders[entry.Name()] {
				if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
					return err
				}
				changed = true
			}
		}
	}
	if !reflect.DeepEqual(kept, receipt.Fonts) {
		receipt.Fonts = kept
		if err := writeReceipt(receipt); err != nil {
			return err
		}
	}
	if !changed {
		return nil
	}
	if kept == nil {
		dir = userFontsRoot()
	}
	if err := refreshFontCache(dir); err != nil && !errors.Is(err, errFontCacheMissing) {
		return err
	}
	return nil
}

// removeItemFonts removes the item's font folder and refreshes fontconfig's
// cache for the folder above it.
func removeItemFonts(id string) error {
	if err := rejectSymlinkPath(userFontsBase(), filepath.Join("ryostore", id)); err != nil {
		return err
	}
	if err := os.RemoveAll(itemFontsDir(id)); err != nil {
		return err
	}
	return refreshFontCache(userFontsRoot())
}
