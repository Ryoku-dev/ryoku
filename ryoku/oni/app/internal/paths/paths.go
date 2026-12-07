// Package paths names every file and directory Ryoni reads or writes. Nothing
// else in Ryoni spells a path; tests and sandboxes move all of them with the
// XDG variables.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Home is the user's home directory.
func Home() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

// Short writes a path under the home directory with a leading tilde.
func Short(path string) string {
	if home := Home(); home != "" && strings.HasPrefix(path, home+"/") {
		return "~" + path[len(home):]
	}
	return path
}

// Expand reads a leading tilde as the home directory: "~" and "~/x".
func Expand(path string) string {
	if path == "~" {
		return Home()
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(Home(), rest)
	}
	return path
}

func xdg(env, fallback string) string {
	if v := os.Getenv(env); v != "" && filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(Home(), fallback)
}

// StateHome is $XDG_STATE_HOME.
func StateHome() string { return xdg("XDG_STATE_HOME", ".local/state") }

// DataHome is $XDG_DATA_HOME.
func DataHome() string { return xdg("XDG_DATA_HOME", ".local/share") }

// RuntimeDir holds the socket and what lasts only for the login session:
// $XDG_RUNTIME_DIR/ryoni.
func RuntimeDir() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" || !filepath.IsAbs(base) {
		return filepath.Join(os.TempDir(), fmt.Sprintf("ryoni-%d", os.Getuid()))
	}
	return filepath.Join(base, "ryoni")
}

// Socket is where a client finds the daemon when it names no other socket.
func Socket() string { return filepath.Join(RuntimeDir(), "ryoni.sock") }

// AppState holds the app's window size and view state.
func AppState() string { return filepath.Join(StateHome(), "ryoku", "ryoni.json") }

// LegacyAppState is where the app kept AppState while it was called Rashin;
// it is read once, when AppState does not exist yet.
func LegacyAppState() string { return filepath.Join(StateHome(), "ryoku", "rashin.json") }

// PastedDir holds images pasted into a composer until the session ends.
func PastedDir() string { return filepath.Join(RuntimeDir(), "pasted") }

// DataDir holds what Ryoni keeps that is neither state nor cache: the
// skills, the models, the prompt library and the writing words.
func DataDir() string { return filepath.Join(DataHome(), "ryoku", "ryoni") }

// ManagedSkillsDir holds the skills Ryoni writes itself, one folder per
// name with its SKILL.md. They lose to any built-in or authored skill of the
// same name.
func ManagedSkillsDir() string { return filepath.Join(DataDir(), "skills", "managed") }

// LlamaRuntimeDir holds Ryoni's own llama.cpp builds (llama-b<build>/) and
// runtime.json, which names the active one.
func LlamaRuntimeDir() string { return filepath.Join(DataDir(), "llama.cpp") }

// RulesDir holds the user's global rule files, <name>.md each.
func RulesDir() string { return filepath.Join(DataDir(), "rules") }

// ProjectRulesDir holds a project's own rule files.
func ProjectRulesDir(project string) string { return filepath.Join(project, ".ryoni", "rules") }

// TeamsHome is where a new team's folder goes unless the user picks another.
func TeamsHome() string { return filepath.Join(Home(), "Teams") }

// DreamsHome is where a new dream's folder goes unless the user picks
// another; like TeamsHome, every team agent sees it empty.
func DreamsHome() string { return filepath.Join(Home(), "Dreams") }

// EnsureDir creates dir and its parents with mode 0700.
func EnsureDir(dir string) error { return os.MkdirAll(dir, 0o700) }

// Within reports whether path is root or below it.
func Within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
