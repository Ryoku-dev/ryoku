package main

// Workspace homes: the subshell in use names the workspace and screen its own
// apps open on. They become window rules in a file the Hyprland config reads, loaded
// before the person's rules so theirs win, and gone once that subshell is.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	wm "ryoku-wm"
)

const (
	homesLimit      = 64
	homesWorkspaces = 10
)

var homeAppID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

type workspaceHome struct {
	AppID     string `json:"appid"`
	Workspace int    `json:"workspace"`
	Output    string `json:"output"`
}

func subshellHomesPath() string {
	return filepath.Join(stateDir(), "ryoku", "subshell-homes.lua")
}

var reloadCompositor = func(d *daemon) {
	if d.wmc == nil {
		return
	}
	if err := d.wmc.Act(wm.ActionConfigReload); err != nil {
		log.Printf("ryoku-shell: workspace homes: %v", err)
	}
}

// homesRules renders the rules, the owning subshell on the first line.
func homesRules(subshell string, homes []workspaceHome, outputs []string) (string, error) {
	if len(homes) == 0 || len(homes) > homesLimit {
		return "", fmt.Errorf("expected 1 to %d entries", homesLimit)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "-- %s\n", subshell)
	for _, home := range homes {
		switch {
		case !homeAppID.MatchString(home.AppID):
			return "", fmt.Errorf("invalid appid %q", home.AppID)
		case home.Workspace < 1 || home.Workspace > homesWorkspaces:
			return "", fmt.Errorf("%s: workspace must be 1 to %d", home.AppID, homesWorkspaces)
		case home.Output != "" && !slices.Contains(outputs, home.Output):
			return "", fmt.Errorf("%s: no screen called %q", home.AppID, home.Output)
		}
		// Go quotes these ASCII strings the way Lua reads them
		fmt.Fprintf(&out, "hl.window_rule({ name = %q, match = { class = %q }, workspace = \"%d silent\"",
			"subshell-home-"+home.AppID, "^"+regexp.QuoteMeta(home.AppID)+"$", home.Workspace)
		if home.Output != "" {
			// without "silent" the screen takes the focus along
			fmt.Fprintf(&out, ", monitor = %q", home.Output+" silent")
		}
		out.WriteString(" })\n")
	}
	return out.String(), nil
}

// subshellCommand is `ryoku-shell subshell homes set <json> | clear`.
// <json> is [{"appid":"org.example.App","workspace":3,"output":"DP-1"}], output
// optional. A person's own rule for the app wins the workspace but not the screen:
// a workspace that does not exist yet can still come up on the home's screen.
func (d *daemon) subshellCommand(args []string) string {
	const usage = "err subshell: expected homes set <json> or homes clear"
	if len(args) < 2 || args[0] != "homes" {
		return usage
	}
	if args[1] == "clear" && len(args) == 2 {
		d.dropHomes("")
		return "ok"
	}
	if args[1] != "set" || len(args) < 3 {
		return usage
	}
	index := d.currentShellIndex()
	if index == nil || index.Subshell == "" || !validShellItemID(index.Subshell) {
		return "err subshell homes: no subshell is in use"
	}
	var homes []workspaceHome
	if err := json.Unmarshal([]byte(strings.Join(args[2:], " ")), &homes); err != nil {
		return "err subshell homes: " + err.Error()
	}
	outputs, err := homeOutputs(d)
	if err != nil {
		return "err subshell homes: " + err.Error()
	}
	rules, err := homesRules(index.Subshell, homes, outputs)
	if err != nil {
		return "err subshell homes: " + err.Error()
	}
	path := subshellHomesPath()
	if old, err := os.ReadFile(path); err == nil && string(old) == rules {
		return "ok"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "err subshell homes: " + err.Error()
	}
	if err := os.WriteFile(path, []byte(rules), 0o644); err != nil {
		return "err subshell homes: " + err.Error()
	}
	reloadCompositor(d)
	return "ok"
}

// homeOutputs names the screens, where homes can be kept at all.
var homeOutputs = func(d *daemon) ([]string, error) {
	if d.wmc == nil {
		return nil, wm.ErrNoProvider
	}
	caps, err := d.wmc.Caps()
	if err != nil {
		return nil, err
	}
	// a home is a workspace number, which means something only where they are
	// fixed slots; there the config reads the file
	if caps.WorkspaceModel != wm.WorkspaceModelFixed {
		return nil, fmt.Errorf("this compositor has no numbered workspaces to home apps on")
	}
	state, err := d.wmc.State()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(state.Outputs))
	for _, output := range state.Outputs {
		names = append(names, output.Name)
	}
	return names, nil
}

// dropHomes removes the rules, unless keep names the subshell that set them.
func (d *daemon) dropHomes(keep string) {
	path := subshellHomesPath()
	body, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if keep != "" && strings.HasPrefix(string(body), "-- "+keep+"\n") {
		return
	}
	if err := os.Remove(path); err != nil {
		log.Printf("ryoku-shell: workspace homes: %v", err)
		return
	}
	reloadCompositor(d)
}
