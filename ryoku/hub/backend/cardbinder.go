package main

import (
	"sort"
)

// binderView is the binder with how the team badge list answered: "ok", or "offline" when it
// could not be read, in which case no card shows a badge until it can.
type binderView struct {
	Cards     []binderCard `json:"cards"`
	BadgeList string       `json:"badgeList"`
}

// binderBadges is the team's badge list for the binder: a copy under ten minutes old, else the
// team host. ok is false when neither answers, which hides badges and fails nothing.
func binderBadges() (teamVerifiedList, bool) {
	list, e := teamList(false)
	return list, e == nil
}

func listCards() (binderView, error) {
	cards, e := storedCards()
	if e != nil {
		return binderView{}, e
	}
	// an empty binder has nothing to check, so it never asks the team host
	list, ok := teamVerifiedList{}, true
	sealed := sealedCards(teamVerifiedList{}, true)
	if len(cards)+len(sealed) > 0 {
		list, ok = binderBadges()
	}
	for i := range cards {
		cards[i] = binderEnrichCard(cards[i], list, ok)
	}
	cards = append(cards, sealedCards(list, ok)...)
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].Added.Equal(cards[j].Added) {
			return cards[i].ID < cards[j].ID
		}
		return cards[i].Added.After(cards[j].Added)
	})
	view := binderView{Cards: cards, BadgeList: "ok"}
	if !ok {
		view.BadgeList = "offline"
	}
	return view, nil
}

// binderEnrichCard adds a friend's badge from the team list. The list names the badge by card id,
// but a card id alone is public and unsigned, so the badge shows only when the card's own device
// key proves the print (verifiedScenePin). A revoked badge is not in the verified list, so it shows
// nothing; a list that could not be read says "offline".
func binderEnrichCard(entry binderCard, list teamVerifiedList, ok bool) binderCard {
	entry.ScenePin, entry.SceneSigned = nil, false
	entry.Badge, entry.Verified, entry.BadgeCheck = nil, false, "none"
	if !ok {
		entry.BadgeCheck = "offline"
		return entry
	}
	b, badged := teamBadgeForCardID(list, entry.ID)
	if !badged {
		return entry
	}
	entry.ScenePin = verifiedScenePin(entry, b)
	if entry.ScenePin == nil {
		entry.BadgeCheck = "unverified"
		return entry
	}
	entry.Badge = badgeViewFor(b, false)
	entry.Verified = true
	entry.BadgeCheck = "ok"
	return entry
}
