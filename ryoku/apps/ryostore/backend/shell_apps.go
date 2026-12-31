package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"
)

// An item's stand-alone apps live in data/apps.json, a plain file, so a desktop
// that does not know them still installs the item. Each becomes a launcher entry
// that runs the app without switching subshells.
type itemApp struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Icon  string   `json:"icon"`
	Entry string   `json:"entry"` // relative to the item: a program, or a .qml for qs
	Args  []string `json:"args"`
}

const (
	itemAppsFile = "data/apps.json"
	itemAppsMax  = 64
	itemAppMark  = "X-Ryostore-App="
)

var itemAppID = regexp.MustCompile(`^[a-z0-9-]+$`)

// hasItemApps says a store item ships apps, so it stays unpacked for them.
func hasItemApps(item shellInventoryItem) bool {
	if item.Receipt == nil {
		return false
	}
	_, ok := shellBundleMembers(*item.Receipt)[itemAppsFile]
	return ok
}

// itemApps reads the apps an item declares under root; a bad row is left out.
func itemApps(root string) []itemApp {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(itemAppsFile)))
	if err != nil {
		return nil
	}
	var rows []itemApp
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	var apps []itemApp
	for _, app := range rows {
		if len(apps) == itemAppsMax {
			break
		}
		if !itemAppID.MatchString(app.ID) || desktopText(app.Name) == "" || !filepath.IsLocal(app.Entry) {
			continue
		}
		// a program without the exec bit would be a launcher entry that does nothing
		info, err := os.Stat(filepath.Join(root, app.Entry))
		if err == nil && info.Mode().IsRegular() && (strings.HasSuffix(app.Entry, ".qml") || info.Mode().Perm()&0o111 != 0) {
			apps = append(apps, app)
		}
	}
	return apps
}

// desktopText is a desktop entry value: one line, backslashes doubled.
func desktopText(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	return strings.ReplaceAll(strings.TrimSpace(value), `\`, `\\`)
}

func itemAppEntry(item shellInventoryItem, root string, app itemApp) string {
	// a file of the item, else a theme name, which may hold dots
	icon := app.Icon
	if filepath.IsLocal(icon) && isRegularFile(filepath.Join(root, icon)) {
		icon = filepath.Join(root, icon)
	} else if strings.Contains(icon, "/") {
		icon = ""
	}
	return fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s (%s)\nIcon=%s\nExec=ryostore run %s %s\nTerminal=false\n%s%s/%s\n",
		desktopText(app.Name), desktopText(item.Name), desktopText(icon), item.ID, app.ID, itemAppMark, item.ID, app.ID)
}

// syncItemApps makes the launcher entries match the installed items: written for
// each declared app, removed with the item or when a version drops the app.
func syncItemApps(items []shellInventoryItem) error {
	dir := filepath.Join(dataHome(), "applications")
	wanted := map[string]string{}
	for _, item := range items {
		if !productIDPattern.MatchString(item.ID) {
			continue
		}
		if item.Source == "store" && !item.Prepared {
			continue
		}
		root := shellItemRoot(item)
		for _, app := range itemApps(root) {
			wanted[filepath.Join(dir, "ryostore-"+item.ID+"_"+app.ID+".desktop")] = itemAppEntry(item, root, app)
		}
	}
	old, err := filepath.Glob(filepath.Join(dir, "ryostore-*.desktop"))
	if err != nil {
		return err
	}
	for _, path := range old {
		if _, keep := wanted[path]; keep {
			continue
		}
		// only an entry this code wrote is its to remove
		if raw, err := os.ReadFile(path); err == nil && strings.Contains(string(raw), "\n"+itemAppMark) {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	for path, body := range wanted {
		if raw, err := os.ReadFile(path); err == nil && string(raw) == body {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := atomicWrite(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// shellItemRoot is where an item's files are: a shipped item's Dir is relative
// to the shell's tree, an installed or unpacked one is absolute.
func shellItemRoot(item shellInventoryItem) string {
	if item.Source == "shipped" {
		return shellItemFilesystemRoot(item)
	}
	return item.Dir
}

var execItemApp = syscall.Exec

// runItemApp is `ryostore run <item> <app>`: only an app the installed item
// declares runs.
func runItemApp(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: ryostore run <item> <app>")
	}
	items, _, err := shellInventory()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.ID != args[0] {
			continue
		}
		root := shellItemRoot(item)
		if item.Source == "store" {
			root = shellItemFilesystemRoot(item)
			if err := prepareShellItem(item, root); err != nil {
				return fmt.Errorf("prepare %s: %w", item.ID, err)
			}
		}
		for _, app := range itemApps(root) {
			if app.ID != args[1] {
				continue
			}
			path := filepath.Join(root, app.Entry)
			argv := append([]string{path}, app.Args...)
			if strings.HasSuffix(app.Entry, ".qml") {
				qs, err := exec.LookPath("qs")
				if err != nil {
					return err
				}
				argv = append([]string{qs, "-p", path}, app.Args...)
			}
			return execItemApp(argv[0], argv, os.Environ())
		}
	}
	return fmt.Errorf("%s has no app %q", args[0], args[1])
}
