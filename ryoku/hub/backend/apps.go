package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Default Apps: the swappable roles the Default Apps page offers, each with a
// short list of common candidates. `ryoku-hub apps` reports which candidates are
// installed (a binary on PATH) so the page can show them as chips; the field
// still accepts any command. The chosen command is stored in desktop.json under
// desktop.apps and launched by the ryoku-app resolver.

type appAlias struct {
	Cmd       string `json:"cmd"`
	Installed bool   `json:"installed"`
}

type appCandidate struct {
	Label     string     `json:"label"`
	Cmd       string     `json:"cmd"`
	Installed bool       `json:"installed"`
	Aliases   []appAlias `json:"aliases"`
}

type appRole struct {
	Role       string         `json:"role"`
	Label      string         `json:"label"`
	Fallback   string         `json:"fallback"`        // the shipped default when unset
	Combo      string         `json:"combo,omitempty"` // shipped combo bound to `ryoku-app <role>`
	Candidates []appCandidate `json:"candidates"`
}

// role -> {label, fallback, candidates}. Candidates are {label, cmd}; the cmd's
// meaningful binary (the app after `-e`, else the first word) is probed on PATH.
var appRoleDefs = []struct {
	Role, Label, Fallback string
	Cands                 [][2]string
}{
	{"browser", "Browser", "", [][2]string{
		{"Firefox", "firefox"}, {"Chromium", "chromium"}, {"Chrome", "google-chrome-stable"},
		{"Brave", "brave"}, {"Vivaldi", "vivaldi-stable"}, {"Zen", "zen|zen-browser"},
		{"LibreWolf", "librewolf"}, {"Qutebrowser", "qutebrowser"},
	}},
	{"terminal", "Terminal", "kitty", [][2]string{
		{"Kitty", "kitty"}, {"Alacritty", "alacritty"}, {"Foot", "foot"},
		{"WezTerm", "wezterm"}, {"Ghostty", "ghostty"}, {"Konsole", "konsole"},
	}},
	{"editor", "Editor", "kitty -e nvim", [][2]string{
		{"Neovim", "kitty -e nvim"}, {"Helix", "kitty -e hx"}, {"Vim", "kitty -e vim"},
		{"VS Code", "code"}, {"VSCodium", "codium"}, {"Zed", "zed"}, {"Sublime Text", "subl"},
	}},
	{"files", "File manager", "nautilus", [][2]string{
		{"Files (Nautilus)", "nautilus"}, {"Thunar", "thunar"}, {"Dolphin", "dolphin"},
		{"Nemo", "nemo"}, {"PCManFM", "pcmanfm-qt"}, {"Yazi", "kitty -e yazi"},
	}},
	{"notes", "Notes", "", [][2]string{
		{"Obsidian", "obsidian"}, {"Logseq", "logseq"}, {"Joplin", "joplin-desktop"},
		{"Standard Notes", "standard-notes"}, {"Zettlr", "zettlr"},
	}},
}

// binOf returns the binary a launch command actually depends on: the token after
// `-e` for a terminal-wrapped app (kitty -e nvim -> nvim), else the first word.
func binOf(cmd string) string {
	f := strings.Fields(cmd)
	for i, t := range f {
		if t == "-e" && i+1 < len(f) {
			return f[i+1]
		}
	}
	if len(f) > 0 {
		return f[0]
	}
	return ""
}

func candidateAliases(spec string) []appAlias {
	alts := strings.Split(spec, "|")
	out := make([]appAlias, 0, len(alts))
	for _, alt := range alts {
		_, err := exec.LookPath(binOf(alt))
		out = append(out, appAlias{Cmd: alt, Installed: err == nil})
	}
	return out
}

func resolveAliases(aliases []appAlias) (cmd string, installed bool) {
	for _, alias := range aliases {
		if alias.Installed {
			return alias.Cmd, true
		}
	}
	if len(aliases) == 0 {
		return "", false
	}
	return aliases[0].Cmd, false
}

func appRoles() []appRole {
	out := make([]appRole, 0, len(appRoleDefs))
	combos := roleCombos()
	for _, d := range appRoleDefs {
		r := appRole{Role: d.Role, Label: d.Label, Fallback: d.Fallback, Combo: combos[d.Role]}
		for _, c := range d.Cands {
			aliases := candidateAliases(c[1])
			cmd, installed := resolveAliases(aliases)
			r.Candidates = append(r.Candidates, appCandidate{
				Label: c[0], Cmd: cmd, Installed: installed, Aliases: aliases,
			})
		}
		out = append(out, r)
	}
	return out
}

// roleCombos maps each app role to the shipped combo its `ryoku-app <role>`
// launch is bound to in binds.lua, so the Keybinds page can show and rebind the
// key beside the app. A role with no shipped bind is absent.
func roleCombos() map[string]string {
	out := map[string]string{}
	src, err := os.ReadFile(bindsPath())
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(src), "\n") {
		if !strings.Contains(line, "hl.bind(") {
			continue
		}
		m := reBind.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		em := reExec.FindStringSubmatch(m[2])
		if em == nil || !strings.HasPrefix(strings.TrimSpace(em[1]), "ryoku-app ") {
			continue
		}
		role := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(em[1]), "ryoku-app "))
		if _, combo := resolveKeys(m[1], ""); combo != "" {
			out[role] = combo
		}
	}
	return out
}

func printApps() error {
	b, err := json.Marshal(appRoles())
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(b)
	return err
}

// browserRole is the command the Default Apps page stored for the browser, "" for the system browser.
func browserRole(store map[string]any) string {
	d, _ := store["desktop"].(map[string]any)
	a, _ := d["apps"].(map[string]any)
	s, _ := a["browser"].(string)
	return strings.TrimSpace(s)
}

// browserDesktopID finds the desktop entry that starts cmd and opens web links.
func browserDesktopID(cmd string, dirs []string) string {
	want := filepath.Base(binOf(cmd))
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "applications", "*.desktop"))
		for _, f := range files {
			keys := desktopEntryKeys(readFileString(f))
			if !strings.Contains(keys["MimeType"], "x-scheme-handler/https") {
				continue
			}
			argv := strings.Fields(keys["Exec"])
			for len(argv) > 0 && (argv[0] == "env" || strings.Contains(argv[0], "=")) {
				argv = argv[1:]
			}
			if len(argv) > 0 && filepath.Base(argv[0]) == want {
				return filepath.Base(f)
			}
		}
	}
	return ""
}

// followBrowserRole makes a browser picked in Settings the one links open in,
// not only the one its shortcut starts.
func followBrowserRole(cmd string) {
	dirs := []string{dataHome()}
	for _, d := range strings.Split(os.Getenv("XDG_DATA_DIRS"), ":") {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 1 {
		dirs = append(dirs, "/usr/local/share", "/usr/share")
	}
	if id := browserDesktopID(cmd, dirs); id != "" {
		_ = exec.Command("xdg-mime", "default", id, "x-scheme-handler/http", "x-scheme-handler/https", "text/html").Run()
	}
}
