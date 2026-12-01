package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const shellBundleName = "bundle.tar.gz"

type shellItemRequires struct {
	PackageManagers []string `toml:"packageManagers"`
	WindowManager   string   `toml:"windowManager"`
	Reason          string   `toml:"reason"`
	QMLModules      []string `toml:"qmlModules"`
}

type shellItemFile struct {
	ID          string            `toml:"id"`
	Name        string            `toml:"name"`
	Version     string            `toml:"version"`
	Summary     string            `toml:"summary"`
	Description string            `toml:"description"`
	License     string            `toml:"license"`
	Authors     []string          `toml:"authors"`
	Tags        []string          `toml:"tags"`
	Upstream    string            `toml:"upstream"`
	Accent      string            `toml:"accent"`
	Surface     string            `toml:"surface"`
	Preview     string            `toml:"preview"`
	Screenshots []string          `toml:"screenshots"`
	Official    bool              `toml:"official"`
	Listed      *bool             `toml:"listed"`
	Requires    shellItemRequires `toml:"requires"`
	Shell       struct {
		BarScreenshots   []string          `toml:"barScreenshots"`
		BarEntry         string            `toml:"barEntry"`
		SubshellOwns     []string          `toml:"subshellOwns"`
		ComponentsOnly   bool              `toml:"componentsOnly"`
		StandaloneBar    bool              `toml:"standaloneBar"`
		Preset           map[string]string `toml:"preset"`
		Entry            string            `toml:"entry"`
		SettingsWindow   string            `toml:"settingsWindow"`
		BarWindowManager string            `toml:"barWindowManager"`
		BarPaths         []string          `toml:"barPaths"`
		FrameHost        string            `toml:"frameHost"`
		Owns             []string          `toml:"owns"`
		OwnsSetting      map[string]string `toml:"ownsSetting"`
		Modules          []string          `toml:"modules"`
		Settings         ShellSettings     `toml:"settings"`
		Env              map[string]string `toml:"env"`
	} `toml:"shell"`
	// Provides is keyed by kind; validateShellManifest rejects a kind
	// components.json does not list, and decoding rejects unknown row fields.
	Provides  ShellProvides  `toml:"provides"`
	Lifecycle ShellLifecycle `toml:"lifecycle"`
	Fonts     []ShellFont    `toml:"fonts"`
	Runtime   ShellRuntime   `toml:"runtime"`
}

// shellInventoryItem is one subshell on this machine: shipped
// with Ryoku (Metadata from its item.toml) or installed from the store
// (Receipt). Dir is shell-root relative for shipped items and the absolute
// unpacked folder for store items once they are prepared. RuntimeInUse marks
// an item in use through a selected contribution that sets requiresRuntime.
type shellInventoryItem struct {
	ID           string
	Category     string
	Source       string
	Name         string
	Version      string
	Summary      string
	Dir          string
	Shell        ShellManifest
	Metadata     *shellItemFile
	Receipt      *Receipt
	InUse        bool
	RuntimeInUse bool
	Prepared     bool
	Digest       string
	// Parts is a store item's installed part keys, nil when the whole item is
	// installed (always for a shipped one); Shell already holds only their
	// contributions.
	Parts []string
}

// barInstalled reports whether the item's bar is on disk: the whole item, or
// its bar part.
func (item shellInventoryItem) barInstalled() bool {
	return partsHave(item.Parts, partBar)
}

// desktopInstalled reports whether the full desktop is on disk; installing it
// installs the whole item, so a split install never has it.
func (item shellInventoryItem) desktopInstalled() bool {
	return item.Parts == nil
}

func shellConfigRoot() string {
	if root := strings.TrimSpace(os.Getenv("RYOSTORE_SHIPPED_ROOT")); root != "" {
		return filepath.Clean(root)
	}
	return filepath.Join(configHome(), "quickshell", "shell")
}

func shellItemFromTOML(path, category, expectedID string) (shellItemFile, error) {
	var item shellItemFile
	metadata, err := toml.DecodeFile(path, &item)
	if err != nil {
		return item, err
	}
	if undecoded := metadata.Undecoded(); len(undecoded) != 0 {
		return item, fmt.Errorf("unknown item.toml field %s", undecoded[0].String())
	}
	if item.ID != expectedID || !productIDPattern.MatchString(item.ID) || item.Name == "" || item.Version == "" || item.Summary == "" {
		return item, fmt.Errorf("invalid %s/%s item.toml identity", category, expectedID)
	}
	if item.Preview == "" {
		item.Preview = "preview.webp"
	}
	shell := item.shellManifest()
	if err := loadShellInlineData(filepath.Dir(path), &shell); err != nil {
		return item, err
	}
	item.Provides = shell.Provides
	if err := validateShellManifest(category+"/"+expectedID, shell); err != nil {
		return item, err
	}
	return item, nil
}

func (item shellItemFile) shellManifest() ShellManifest {
	return ShellManifest{
		BarScreenshots: item.Shell.BarScreenshots,
		BarEntry:       item.Shell.BarEntry, SubshellOwns: item.Shell.SubshellOwns,
		ComponentsOnly: item.Shell.ComponentsOnly, StandaloneBar: item.Shell.StandaloneBar, Preset: item.Shell.Preset,
		Entry: item.Shell.Entry, SettingsWindow: item.Shell.SettingsWindow, FrameHost: item.Shell.FrameHost,
		BarWindowManager: item.Shell.BarWindowManager, BarPaths: item.Shell.BarPaths,
		Owns: nonNilStrings(item.Shell.Owns), OwnsSetting: nonNilSettings(item.Shell.OwnsSetting),
		Modules:   nonNilStrings(item.Shell.Modules),
		Settings:  item.Shell.Settings,
		Provides:  nonNilProvides(item.Provides),
		Lifecycle: item.Lifecycle, Runtime: item.Runtime, Env: nonNilSettings(item.Shell.Env), Fonts: item.Fonts,
	}
}

// loadShellInlineData reads each widget set's roster and each data
// contribution's file from a shipped item's folder into the manifest, the form
// a store manifest carries them in.
func loadShellInlineData(root string, shell *ShellManifest) error {
	for _, rows := range shell.Provides {
		for index := range rows {
			row := &rows[index]
			if row.Roster != "" {
				var records []map[string]any
				if err := readShellItemJSON(root, row.Roster, &records); err != nil {
					return err
				}
				if records == nil {
					return fmt.Errorf("%s: roster must be an array", row.Roster)
				}
				row.RosterRecords = records
			}
			if row.File != "" {
				if err := readShellItemJSON(root, row.File, &row.Data); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func readShellItemJSON(root, relative string, value any) error {
	if !validProductPath(relative) {
		return fmt.Errorf("invalid item file %q", relative)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return err
	}
	if err := decodeOneJSON(raw, value); err != nil {
		return fmt.Errorf("%s: %w", relative, err)
	}
	return nil
}

// discoverShippedShells lists the subshells Ryoku ships under the shell config
// root. A folder whose item.toml is unreadable is reported in problems and left
// out, so one damaged item never hides the others.
func discoverShippedShells() ([]shellInventoryItem, []string, error) {
	root := filepath.Join(shellConfigRoot(), "subshells")
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return []shellInventoryItem{}, []string{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	items := make([]shellInventoryItem, 0, len(entries))
	problems := []string{}
	for _, entry := range entries {
		if !productIDPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		manifest := filepath.Join(dir, "item.toml")
		if _, err := os.Stat(manifest); os.IsNotExist(err) {
			continue
		}
		item, err := shellItemFromTOML(manifest, "subshells", entry.Name())
		if err != nil {
			problems = append(problems, fmt.Sprintf("shipped subshell %s: %v", entry.Name(), err))
			continue
		}
		items = append(items, shellInventoryItem{
			ID: item.ID, Category: "subshells", Source: "shipped", Name: item.Name,
			Version: item.Version, Summary: item.Summary, Dir: path.Join("subshells", item.ID),
			Shell: item.shellManifest(), Metadata: &item, Prepared: true,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, problems, nil
}

func shippedShellIDs() map[string]bool {
	shipped, _, _ := discoverShippedShells()
	ids := make(map[string]bool, len(shipped))
	for _, item := range shipped {
		ids[item.ID] = true
	}
	return ids
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilProvides(values ShellProvides) ShellProvides {
	if values == nil {
		return ShellProvides{}
	}
	return values
}

func cloneShellManifest(shell ShellManifest) ShellManifest {
	raw, _ := json.Marshal(shell)
	var cloned ShellManifest
	_ = json.Unmarshal(raw, &cloned)
	return cloned
}

func nonNilSettings(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	return values
}
