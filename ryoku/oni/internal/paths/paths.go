// Package paths is the one place Oni spells where its files live. Every other
// package asks here, so moving a file is a change in one function.
package paths

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"syscall"

	"ryoku/oni/client"
)

// Runtime is the runtime directory, created 0700 and checked to belong to
// the current user. The client computes it too, so both use one rule.
func Runtime() (string, error) {
	return client.RuntimeDir()
}

func inRuntime(name string) (string, error) {
	dir, err := Runtime()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// StartSocket is where the shell daemon listens for requests to start onid.
func StartSocket() (string, error) { return inRuntime("start.sock") }

// Lock is the file onid holds an exclusive flock on while it runs.
func Lock() (string, error) { return inRuntime("onid.lock") }

// AgentSocket is the agent side of onid.
func AgentSocket() (string, error) { return inRuntime("onid.sock") }

// ControlSocket is the admin side of onid.
func ControlSocket() (string, error) { return inRuntime("control.sock") }

// KuraLinkSocket is the keeper's socket for its parent control process.
func KuraLinkSocket() (string, error) { return inRuntime("kura-link.sock") }

// KuraAdminSocket is the keeper's socket for the app.
func KuraAdminSocket() (string, error) { return inRuntime("kura-admin.sock") }

// Captures is the runtime directory for screen captures.
func Captures() (string, error) { return inRuntime("captures") }

// BrowserRuntime is the private runtime directory of Oni's own browser:
// its sockets and screenshots.
func BrowserRuntime() (string, error) { return inRuntime("browser") }

// State is ${XDG_STATE_HOME:-~/.local/state}/ryoku/oni.
func State() string { return filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), "ryoku", "oni") }

// Requests is the request log.
func Requests() string { return filepath.Join(State(), "requests.jsonl") }

// History is the ask history.
func History() string { return filepath.Join(State(), "history.json") }

// ProwlProjects lists the projects Prowl indexes.
func ProwlProjects() string { return filepath.Join(State(), "prowl-projects.json") }

// GateState is the directory of the Gate's own state.
func GateState() string { return filepath.Join(State(), "gate") }

// Ledger is the Gate's usage ledger.
func Ledger() string { return filepath.Join(GateState(), "ledger.db") }

// Saved holds the originals of tool results the savers cut.
func Saved() string { return filepath.Join(State(), "saved") }

// Chats holds one folder per kept chat: its summary and its transcript.
// It lies in State(), which every shield hides, so no harness reads
// another chat.
func Chats() string { return filepath.Join(State(), "chats") }

// ChatFolders holds one folder per Ask chat. Every shield hides it; a
// chat's own shield shows that chat's work folder again, so no harness
// reads another chat's files.
func ChatFolders() string { return filepath.Join(Data(), "chats") }

// ChatWork is the scratch folder an Ask chat works in, kept with the chat
// in its own folder under ChatFolders.
func ChatWork(id string) string { return filepath.Join(ChatFolders(), id, "work") }

// KuraMemory records which sealed store this machine last opened and the
// last save it made, so a swapped or older file is noticed. It lives apart
// from the store on purpose: a copy of the store folder does not carry it.
func KuraMemory() string { return filepath.Join(State(), "kura-memory.json") }

// KuraWait keeps the count of wrong passphrases and the end of the running
// wait across restarts of the keeper.
func KuraWait() string { return filepath.Join(State(), "kura-wait.json") }

// Data is ${XDG_DATA_HOME:-~/.local/share}/ryoku/oni.
func Data() string { return filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "ryoku", "oni") }

// BrowserData is browser use's data folder: its downloads and Oni's own
// browser profile.
func BrowserData() string { return filepath.Join(Data(), "browser") }

// AgentsMD is the instructions file harnesses read for Oni asks.
func AgentsMD() string { return filepath.Join(Data(), "AGENTS.md") }

// KuraDir holds the sealed store.
func KuraDir() string { return filepath.Join(Data(), "kura") }

// KuraDB is the sealed store.
func KuraDB() string { return filepath.Join(KuraDir(), "kura.db") }

// KuraBackup is the previous generation of the sealed store.
func KuraBackup() string { return filepath.Join(KuraDir(), "kura.db.bak") }

// Config is ${XDG_CONFIG_HOME:-~/.config}/ryoku/oni.
func Config() string { return filepath.Join(configHome(), "ryoku", "oni") }

// GateConfig is the Gate's configuration.
func GateConfig() string { return filepath.Join(Config(), "gate.json") }

// Rules is the approval rules file.
func Rules() string { return filepath.Join(Config(), "rules.json") }

// ShellJSON is the desktop settings file whose oni object Oni reads.
func ShellJSON() string { return filepath.Join(configHome(), "ryoku", "shell.json") }

// EnsureState creates the state directory and its subdirectories, 0700.
func EnsureState() (string, error) {
	dir := State()
	if err := private(dir); err != nil {
		return "", err
	}
	for _, sub := range []string{GateState(), Saved()} {
		if err := private(sub); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// EnsureData creates the data directory and the Kura directory, 0700.
func EnsureData() (string, error) {
	dir := Data()
	if err := private(dir); err != nil {
		return "", err
	}
	if err := private(KuraDir()); err != nil {
		return "", err
	}
	return dir, nil
}

// EnsureConfig creates Oni's configuration directory, 0700.
func EnsureConfig() (string, error) {
	dir := Config()
	if err := private(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// private makes dir a 0700 directory of the current user. Its parents are
// shared with the rest of Ryoku, so they are created 0755 and left alone.
func private(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(dir), err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("could not check %s: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("%s is not owned by the current user", dir)
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("could not make %s private: %w", dir, err)
		}
	}
	return nil
}

func configHome() string { return xdg("XDG_CONFIG_HOME", ".config") }

// xdg reads an XDG base directory variable. The specification says a
// relative value is invalid and must be ignored.
func xdg(name, fallback string) string {
	if dir := os.Getenv(name); filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(home(), fallback)
}

func home() string {
	if dir := os.Getenv("HOME"); dir != "" {
		return dir
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return "/"
}
