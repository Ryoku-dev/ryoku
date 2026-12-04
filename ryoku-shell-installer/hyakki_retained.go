package main

import (
	"os"
	"path/filepath"
)

// Older doctor versions use this marker to decide whether to retire Hyakki.
// Preserve any existing marker and user data when the user selects Hyakki.
func markHyakkiRetained(home string) error {
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		stateHome = filepath.Join(home, ".local/state")
	}
	dir := filepath.Join(stateHome, "ryoku")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, name := range []string{"hyakki-retired", "hyakki-standalone"} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		_, writeErr := f.WriteString("Standalone Hyakki selected; existing user data retained.\n")
		closeErr := f.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
