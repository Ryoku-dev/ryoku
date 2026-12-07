package main

import (
	"os"
	"path/filepath"

	"ryoku-i18n"
	installerplan "ryoku-installerplan"
)

// writeFirstLoginMarkers leaves an empty marker for each chosen component that
// ships with the desktop and is switched on at the first login (Ryoni). The
// installer runs as the invoking user, so the markers belong to that user.
func (e *engine) writeFirstLoginMarkers() error {
	ids := e.p.choiceEdition().SelectedFirstLogin(e.p.componentSelections())
	if len(ids) == 0 {
		return nil
	}
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" {
		stateHome = filepath.Join(e.f.homeDir, ".local/state")
	}
	for _, id := range ids {
		path := filepath.Join(stateHome, installerplan.FirstLoginMarker(id))
		if e.dry {
			e.say(i18n.Tf("DRYRUN: write %s", path))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			return err
		}
	}
	return nil
}
