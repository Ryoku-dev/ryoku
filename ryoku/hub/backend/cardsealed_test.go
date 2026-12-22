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
	os.WriteFile(filepath.Join(dir, a.id, "poster.png"), []byte("p"), 0600)
	os.WriteFile(filepath.Join(dir, a.id, "loop.webp"), []byte("l"), 0600)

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
	if s == nil || p == nil || s.ID != a.id || p.ID != a.id {
		t.Fatal("one sealed and one picture entry expected", view.Cards)
	}
	if s.Name != "Ember Card" || !strings.HasSuffix(s.Poster, "poster.png") || !strings.HasSuffix(s.Loop, "loop.webp") ||
		len(strings.Fields(s.AuthorKey)) != 8 || s.Badge != nil {
		t.Fatalf("sealed entry: %+v", s)
	}

	// removing the card file leaves the picture card, and the other way round
	if err := runCards([]string{"remove", a.id, "--sealed"}); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(filepath.Join(dir, a.id)); e == nil {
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
