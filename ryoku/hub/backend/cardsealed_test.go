package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardsListSealedAndRemove(t *testing.T) {
	setCardMachine(t)
	cfEnv(t)
	a := cfNewAuthor()
	sealed, qr := cfSeal(t, a, cfGood(t, a))
	f := filepath.Join(t.TempDir(), "c.ryocard")
	os.WriteFile(f, sealed, 0600)
	if _, e := cfRun(t, qr, "accept", f); e != nil {
		t.Fatal(e)
	}
	dir, _ := cardfileCardsDir()
	id := cardfileStoreID(a.id, "Ember Card")
	os.WriteFile(filepath.Join(dir, id, "poster.png"), []byte("p"), 0600)
	os.WriteFile(filepath.Join(dir, id, "loop.webp"), []byte("l"), 0600)

	// an older picture card of the same person
	raw, _ := hex.DecodeString(a.id)
	var id8 [8]byte
	copy(id8[:], raw)
	pic, err := addCard(sharedCard(t, codedDesign{kind: 2, cardID: id8, name: "friend"}, "png"))
	if err != nil || pic.ID != a.id {
		t.Fatal("picture card", pic.ID, err)
	}

	view, err := listCards()
	if err != nil || len(view.Cards) != 2 {
		t.Fatalf("both entries must be listed: %+v (%v)", view.Cards, err)
	}
	var s, p *binderCard
	for i := range view.Cards {
		if view.Cards[i].Sealed {
			s = &view.Cards[i]
		} else {
			p = &view.Cards[i]
		}
	}
	if s == nil || p == nil || s.ID != id || p.ID != a.id {
		t.Fatal("one sealed and one picture entry expected", view.Cards)
	}
	if s.Name != "Ember Card" || !strings.HasSuffix(s.Poster, "poster.png") || !strings.HasSuffix(s.Loop, "loop.webp") ||
		len(strings.Fields(s.AuthorKey)) != 8 || s.Badge != nil {
		t.Fatalf("sealed entry: %+v", s)
	}

	// removing the card file leaves the picture card, and the other way round
	if err := runCards([]string{"remove", id, "--sealed"}); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(filepath.Join(dir, id)); e == nil {
		t.Fatal("the sealed card folder stayed")
	}
	if known, _ := cardfileLoadAuthors(); len(known) != 0 {
		t.Fatal("the author pin stayed", known)
	}
	if view, _ = listCards(); len(view.Cards) != 1 || view.Cards[0].Sealed {
		t.Fatalf("picture card must stay: %+v", view.Cards)
	}
	if err := runCards([]string{"remove", "../x", "--sealed"}); err == nil {
		t.Fatal("remove took a path")
	}
}

func TestSealedCardBadgeOnlyWhenVerified(t *testing.T) {
	cfEnv(t)
	a := cfNewAuthor()
	owner, _, _ := badgeTestKeys(t)
	code := badgeTestCode(t, 1, 3, owner, a.seed, "carlos")
	sealed, qr := cfSeal(t, a, cfGood(t, a, cfFile{name: "badge.txt", body: code}))
	f := filepath.Join(t.TempDir(), "c.ryocard")
	os.WriteFile(f, sealed, 0600)
	if _, e := cfRun(t, qr, "accept", f); e != nil {
		t.Fatal(e)
	}
	list := func(l teamVerifiedList, ok bool) binderCard { return sealedCards(l, ok)[0] }
	if c := list(teamVerifiedList{V: 1}, true); c.Badge == nil || !c.Verified || c.Badge.Login != "carlos" {
		t.Fatalf("a verified badge must show: %+v", c)
	}
	if c := list(teamVerifiedList{}, false); c.Badge != nil || c.BadgeCheck != "offline" {
		t.Fatalf("an unreadable list must not show a badge: %+v", c)
	}
	info, _ := badgeParse(code)
	revoked := teamVerifiedList{V: 1, Revoked: []revokeInfo{{Target: info.ID}}}
	if c := list(revoked, true); c.Badge != nil {
		t.Fatalf("a revoked badge must not show: %+v", c)
	}
}

// A received card's files are unpacked for the locked box and for nothing else: no other code
// path in the Hub's backend puts them on disk where the shell could load them.
func TestReceivedCardIsUnpackedOnlyForTheBox(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var callers []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, _ := os.ReadFile(f)
		if strings.Contains(string(raw), "cardfileExtract(") && f != "cardfilezip.go" {
			callers = append(callers, f)
		}
	}
	if len(callers) != 1 || callers[0] != "cardboxrun.go" {
		t.Fatalf("cardfileExtract is called from %v, want only cardboxrun.go", callers)
	}
}

// Two cards from one friend are two cards. The same name again is a new version of that card, and
// the author stays known until their last card goes.
func TestTwoCardsFromOneAuthorBothStay(t *testing.T) {
	setCardMachine(t)
	cfEnv(t)
	a := cfNewAuthor()
	add := func(name string, seq int) map[string]any {
		t.Helper()
		sealed, qr := cfSeal(t, a, cfZip(t, cfFile{name: "manifest.json", body: cfManifest(a.id, seq, name)}, cfFile{name: "Card.qml", body: cfQML}))
		f := filepath.Join(t.TempDir(), "c.ryocard")
		os.WriteFile(f, sealed, 0600)
		reply, e := cfRun(t, qr, "accept", f)
		if e != nil {
			t.Fatal(e)
		}
		return reply
	}
	count := func() int {
		view, e := listCards()
		if e != nil {
			t.Fatal(e)
		}
		return len(view.Cards)
	}
	fox, moon := add("Fox", 1), add("Moon", 2)
	if fox["cardId"] == moon["cardId"] || count() != 2 {
		t.Fatal("the second card took the first one's place")
	}
	replaces := false
	for _, c := range add("Fox", 3)["checks"].([]any) {
		replaces = replaces || c.(map[string]any)["id"] == "replaces"
	}
	if !replaces || count() != 2 {
		t.Fatal("a new version must say that it replaces the card", replaces, count())
	}
	for i, id := range []any{fox["cardId"], moon["cardId"]} {
		if e := runCards([]string{"remove", id.(string), "--sealed"}); e != nil {
			t.Fatal(e)
		}
		if known, _ := cardfileLoadAuthors(); len(known) != 1-i || count() != 1-i {
			t.Fatal("the author is known while a card of theirs stays, and no longer", i, known, count())
		}
	}
}
