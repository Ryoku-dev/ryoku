package agentdesktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"ryoku-cli/internal/profile"

	wm "ryoku-wm"
)

type desktopApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func desktopApps() ([]desktopApp, error) {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(user, ".local", "share")
	}
	dirs := []string{filepath.Join(home, "applications"), filepath.Join(home, "flatpak", "exports", "share", "applications")}
	if roots := os.Getenv("XDG_DATA_DIRS"); roots != "" {
		for _, root := range filepath.SplitList(roots) {
			if filepath.IsAbs(root) {
				dirs = append(dirs, filepath.Join(root, "applications"))
			}
		}
	} else {
		dirs = append(dirs, profile.SystemApplicationDirs()...)
	}
	entries, err := profile.ScanDesktopEntries(dirs)
	if err != nil {
		return nil, err
	}
	apps := []desktopApp{}
	for _, entry := range entries {
		if entry.Name != "" && !entry.Hidden && !entry.NoDisplay && desktopID.MatchString(entry.ID) {
			apps = append(apps, desktopApp{ID: entry.ID, Name: cleanLabel(entry.Name)})
		}
	}
	return apps, nil
}

func writeState(ctx context.Context, encoder *json.Encoder, client *wm.Client, section string) error {
	if !slices.Contains([]string{"all", "windows", "workspaces", "outputs", "keyboard"}, section) {
		return fmt.Errorf("unknown agent state section %q", section)
	}
	state, err := client.StateContext(ctx)
	if err != nil {
		return err
	}
	switch section {
	case "windows":
		return encoder.Encode(append([]wm.Window{}, state.Windows...))
	case "workspaces":
		return encoder.Encode(append([]wm.Workspace{}, state.Workspaces...))
	case "outputs":
		return encoder.Encode(append([]wm.Output{}, state.Outputs...))
	case "keyboard":
		return encoder.Encode(map[string]any{"layout": state.KeyboardLayout, "layouts": state.KeyboardLayouts})
	default:
		return encoder.Encode(state)
	}
}
