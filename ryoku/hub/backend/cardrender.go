package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// cardRenderTarget is what a render may draw and where: the two exports a friend cannot
// make are the owner's moving GIF and the card record's own still.
func cardRenderTarget(args []string) (string, string, string, error) {
	if len(args) != 3 || (args[0] != "own" && !validCardID(args[0])) || !filepath.IsAbs(args[2]) {
		return "", "", "", errors.New("cards render needs own|card-id still|moving|sync /path/to/card.png|.gif")
	}
	id, action, path := args[0], args[1], args[2]
	switch action {
	case "still":
		if filepath.Ext(path) != ".png" {
			return "", "", "", errors.New("a still card needs a .png file")
		}
	case "moving":
		if id != "own" || filepath.Ext(path) != ".gif" {
			return "", "", "", errors.New("only your own card can be shared as a moving .gif")
		}
	case "sync":
		if id != "own" || filepath.Ext(path) != ".png" {
			return "", "", "", errors.New("only your own card can be drawn as the sync .png")
		}
	default:
		return "", "", "", errors.New("choose still, moving or sync")
	}
	return id, action, path, nil
}

func renderCard(args []string) error {
	id, action, path, err := cardRenderTarget(args)
	if err != nil {
		return err
	}
	var result struct {
		File string `json:"file"`
	}
	if err := runRenderer(studioRenderJob{Card: id, Action: action, Out: path}, &result, 60*time.Second); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil || result.File != path || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxPictureBytes {
		return errors.New("the card picture was not written")
	}
	return printJSON(result)
}

// Use the same locally verified facts as the binder without polling the card service per picture.
func renderBinderEntry(id, scratch string) (string, error) {
	cards, err := storedCards()
	if err != nil {
		return "", err
	}
	for _, entry := range cards {
		if entry.ID != id {
			continue
		}
		state, err := pullLoad()
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(recordEnrichCard(entry, state, state.team()))
		if err != nil {
			return "", err
		}
		path := filepath.Join(scratch, "entry.json")
		return path, os.WriteFile(path, raw, 0600)
	}
	return "", errors.New("card is not in the binder")
}
