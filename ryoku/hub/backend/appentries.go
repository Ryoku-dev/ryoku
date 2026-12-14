package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Launcher entries a person adds in Settings: ordinary .desktop files in their
// own applications folder, so every launcher lists them. The marker key says
// which files are ours; a file without it is never read, changed or removed.

const entryMarker = "X-Ryoku-Entry"

var (
	entryIDPattern = regexp.MustCompile(`^ryoku-entry-[a-z0-9-]{1,80}$`)
	// a percent sign that starts no field code ("%20" in an address) is a literal one,
	// written twice. Quickshell keeps both inside quotes, so quoted text is left alone.
	loosePercent = regexp.MustCompile(`"[^"]*"|'[^']*'|%(?:[^fFuUick%]|$)`)
	entryEscape  = strings.NewReplacer(`\`, `\\`)
	entryPlain   = strings.NewReplacer(`\\`, `\`, `\s`, " ")
)

type appEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Command  string `json:"command"`
	Icon     string `json:"icon"`
	Terminal bool   `json:"terminal"`
}

func appEntriesDir() string { return filepath.Join(dataHome(), "applications") }

func readAppEntries(dir string) ([]appEntry, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "ryoku-entry-*.desktop"))
	if err != nil {
		return nil, err
	}
	entries := []appEntry{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		keys := desktopEntryKeys(string(data))
		id := strings.TrimSuffix(filepath.Base(path), ".desktop")
		if keys[entryMarker] != "true" || !entryIDPattern.MatchString(id) {
			continue
		}
		entries = append(entries, appEntry{
			ID:       id,
			Name:     entryPlain.Replace(keys["Name"]),
			Command:  strings.ReplaceAll(entryPlain.Replace(keys["Exec"]), "%%", "%"),
			Icon:     entryPlain.Replace(keys["Icon"]),
			Terminal: keys["Terminal"] == "true",
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

func desktopEntryKeys(text string) map[string]string {
	keys, inEntry := map[string]string{}, false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if key, value, ok := strings.Cut(line, "="); inEntry && ok && !strings.HasPrefix(line, "#") {
			keys[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return keys
}

func (e appEntry) check() error {
	if !entryIDPattern.MatchString(e.ID) {
		return fmt.Errorf("%q is not a launcher entry id", e.ID)
	}
	if strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.Command) == "" {
		return errors.New("a launcher entry needs a name and a command")
	}
	for _, value := range []string{e.Name, e.Command, e.Icon} {
		if len(value) > 4096 || strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return errors.New("a launcher entry holds one line of text in each field")
		}
	}
	return nil
}

func (e appEntry) desktopFile() string {
	command := strings.TrimSpace(e.Command)
	// nothing expands ~ in a desktop file
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(command, "~/") {
		command = home + command[1:]
	}
	command = loosePercent.ReplaceAllStringFunc(command, func(m string) string {
		if m[0] == '%' {
			return "%" + m
		}
		return m
	})
	var b strings.Builder
	fmt.Fprintf(&b, "[Desktop Entry]\nType=Application\nName=%s\nExec=%s\n",
		entryEscape.Replace(strings.TrimSpace(e.Name)), entryEscape.Replace(command))
	if icon := strings.TrimSpace(e.Icon); icon != "" {
		fmt.Fprintf(&b, "Icon=%s\n", entryEscape.Replace(icon))
	}
	fmt.Fprintf(&b, "Terminal=%t\n%s=true\n", e.Terminal, entryMarker)
	return b.String()
}

// setAppEntries makes the entries on disk the ones given: a new or changed one
// is written, one left out is removed, and an unchanged file is not touched.
func setAppEntries(dir string, wanted []appEntry) error {
	keep := map[string]bool{}
	for _, entry := range wanted {
		if err := entry.check(); err != nil {
			return err
		}
		if keep[entry.ID] {
			return fmt.Errorf("the launcher entry %q is listed twice", entry.ID)
		}
		keep[entry.ID] = true
	}
	current, err := readAppEntries(dir)
	if err != nil {
		return err
	}
	have := map[string]appEntry{}
	for _, entry := range current {
		have[entry.ID] = entry
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, entry := range wanted {
		path := filepath.Join(dir, entry.ID+".desktop")
		known, ours := have[entry.ID]
		if ours && known == entry {
			continue
		}
		if _, err := os.Lstat(path); err == nil && !ours {
			return fmt.Errorf("%s was not made by Ryoku Settings, so it stays as it is", path)
		}
		if err := atomicWrite(path, []byte(entry.desktopFile()), 0o644); err != nil {
			return err
		}
	}
	for _, entry := range current {
		if !keep[entry.ID] {
			if err := os.Remove(filepath.Join(dir, entry.ID+".desktop")); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func runAppEntries(args []string) error {
	if len(args) == 2 && args[0] == "set" {
		var wanted []appEntry
		if err := json.Unmarshal([]byte(args[1]), &wanted); err != nil {
			return fmt.Errorf("read the launcher entries: %w", err)
		}
		if err := setAppEntries(appEntriesDir(), wanted); err != nil {
			return err
		}
		args = nil
	}
	if len(args) != 0 {
		return errors.New("usage: ryoku-hub apps entries [set <json>]")
	}
	entries, err := readAppEntries(appEntriesDir())
	if err != nil {
		return err
	}
	return printJSON(entries)
}
