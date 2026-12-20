package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Printed editions share one binder identity. Only the active print has a
// sidecar. Other editions are the normalized PNGs, never additional signed
// records or project files. Each file is already limited to maxPictureBytes.
const maxCardEditions = 12

type editionChoice struct {
	id, rev, discard string
}

func editionPath(id, rev string) string {
	return filepath.Join(cardsDir(), id+"-edition-"+rev+".png")
}

// Rebuild this index from regular files, never a card's claimed list of prints.
func editionIndex(files []os.DirEntry) map[string][]string {
	index := map[string][]string{}
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".png") {
			continue
		}
		id, rev, ok := strings.Cut(strings.TrimSuffix(file.Name(), ".png"), "-edition-")
		if !ok || !validCardID(id) || !validPictureRev(rev) || len(index[id]) >= maxCardEditions {
			continue
		}
		index[id] = append(index[id], rev)
	}
	return index
}

func printRevisions(archived []string, active string) []string {
	if active == "" || len(archived) == 0 {
		return nil
	}
	revs := slices.Clone(archived)
	if !slices.Contains(revs, active) {
		revs = append(revs, active)
	}
	slices.Sort(revs)
	return revs
}

// Switching is local, so it neither contacts the gate nor spends a refresh.
// Re-reading the saved PNG goes through the same sandbox, code and ownership
// checks as the first import, with an extra check of identity and revision.
func chooseEdition(id, rev, discard string) (binderCard, error) {
	if !validCardID(id) || !validPictureRev(rev) || discard != "" && (!validPictureRev(discard) || discard == rev) {
		return binderCard{}, errors.New("invalid edition")
	}
	return collectCard(editionPath(id, rev), false, editionChoice{id, rev, discard})
}

// Save the displaced print before switching the active files. The caller
// removes the newly created backup if its transaction subsequently fails.
func retainPrint(next *binderCard, previous binderCard, choice editionChoice) (string, error) {
	if next.PrintRev == "" {
		return "", nil
	}
	files, err := os.ReadDir(cardsDir())
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	archived := editionIndex(files)[next.ID]
	rev := previous.PrintRev
	keep := choice.discard == "" && previous.ID == next.ID && validPictureRev(rev) && rev != next.PrintRev && !slices.Contains(archived, rev)
	if keep {
		archived = append(archived, rev)
	}
	archived = slices.DeleteFunc(archived, func(v string) bool { return v == next.PrintRev || v == choice.discard })
	next.Editions = printRevisions(archived, next.PrintRev)
	if len(next.Editions) > maxCardEditions {
		return "", fmt.Errorf("edition limit reached. Remove one of this friend’s %d prints before adding another", maxCardEditions)
	}
	if !keep {
		return "", nil
	}
	picture, err := readPictureFile(filepath.Join(cardsDir(), next.ID+".png"))
	if err != nil {
		return "", err
	}
	if pictureRev(picture) != rev {
		return "", errors.New("previous print changed on disk")
	}
	path := editionPath(next.ID, rev)
	if err := atomicWrite(path, picture, 0600); err != nil {
		return "", err
	}
	return path, nil
}
