package main

import (
	"encoding/json"
)

// pageAppIDs are the full-page windows fitted to the work area on open, as
// Hyprland's window.open hook fits them. Their window rule maximizes them
// first, so without this verb they still open inside the work area.
var pageAppIDs = map[string]bool{"ryoku-hub": true}

// runPages fits each page window once when it maps or takes its app id, then
// exits with the compositor that autostarted it.
func runPages() error {
	conn, err := dialWatch()
	if err != nil {
		return err
	}
	defer conn.Close()

	fitted := map[int64]bool{}
	for {
		frame, err := readFrame(conn)
		if err != nil {
			return nil
		}
		var e struct {
			Event string      `json:"event"`
			View  wayfireView `json:"view"`
		}
		if json.Unmarshal(frame, &e) != nil {
			continue
		}
		switch e.Event {
		case "view-unmapped":
			delete(fitted, e.View.ID)
		case "view-mapped", "view-app-id-changed":
			if !e.View.isWindow() || fitted[e.View.ID] || !pageAppIDs[e.View.AppID] {
				continue
			}
			fitted[e.View.ID] = true
			_ = fitPage(e.View)
		}
	}
}

func fitPage(v wayfireView) error {
	out, err := readOutput(v.OutputName)
	if err != nil {
		return err
	}
	return configurePlaced(v.ID, settingsWindowRect(out, readFitInsets(), loadStore(storePath()).Wayfire.SettingsWindow))
}
