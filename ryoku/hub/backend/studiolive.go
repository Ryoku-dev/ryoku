package main

// A design worn live: this machine's card draws the project itself, as it is now, instead of a
// baked pack. Nothing is baked, so no size or motion limit applies and the project may hold QML
// of the reader's own. Only the project's id is kept, and it is never published: the card's
// signed record, a shared picture's binder entry and a friend's machine never see the project.

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type studioLive struct {
	ID   string `json:"id"`
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

func studioLivePath() string { return filepath.Join(filepath.Dir(studioRoot()), "worn.json") }

// studioWornLive is the project this machine's card draws live, or nil. A project deleted or
// broken since is simply not worn
func studioWornLive() *studioLive {
	raw, err := readBoundedFile(studioLivePath(), 4<<10)
	if err != nil {
		return nil
	}
	var kept struct {
		Project string `json:"project"`
	}
	if json.Unmarshal(raw, &kept) != nil || kept.Project == "" {
		return nil
	}
	p, dir, err := studioLoad(kept.Project)
	if err != nil {
		return nil
	}
	return &studioLive{ID: kept.Project, Dir: dir, Name: p.Name}
}

func studioWearLive(id string) error {
	if _, _, err := studioLoad(id); err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]string{"project": id})
	if err != nil {
		return err
	}
	return atomicWrite(studioLivePath(), raw, 0o600)
}

func studioUnwearLive() error {
	err := os.Remove(studioLivePath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
