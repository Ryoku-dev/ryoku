package main

import (
	"fmt"
	"strings"
)

// ComponentPreview contains media only; viewing a design never prepares its code.
type ComponentPreview struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Screenshots []string `json:"screenshots"`
}

func validateShellScreenshots(label string, paths []string) error {
	seen := map[string]bool{}
	for _, path := range paths {
		if !validProductPath(path) || !strings.HasPrefix(path, "screenshots/") || seen[path] {
			return fmt.Errorf("%s: invalid component screenshot %q", label, path)
		}
		seen[path] = true
	}
	return nil
}

// shellComponentPreviews lists the bar's screenshots, then each contribution's
// in components.json kind order.
func shellComponentPreviews(shell ShellManifest, id, name string, resolve func([]string) []string) []ComponentPreview {
	var previews []ComponentPreview
	add := func(kind, id, name string, paths []string) {
		if len(paths) > 0 {
			previews = append(previews, ComponentPreview{Kind: kind, ID: id, Name: name, Screenshots: resolve(paths)})
		}
	}
	add("bar", id, name, shell.BarScreenshots)
	if len(shell.Provides) == 0 {
		return previews
	}
	// An unreadable kinds table shows the bar's screenshots only.
	kinds, _ := loadComponentKinds()
	for _, kind := range kinds {
		for _, contribution := range shell.Provides[kind.ID] {
			add(kind.ID, contribution.ID, contribution.Name, contribution.Screenshots)
		}
	}
	return previews
}
