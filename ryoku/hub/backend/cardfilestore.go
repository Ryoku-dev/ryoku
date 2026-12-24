package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// cardMeta is what accept writes beside a sealed card so the binder can list it without opening
// the file. Every string in it already went through the checks and cleanCardText.
type cardMeta struct {
	Name     string `json:"name"`
	CardID   string `json:"cardId"`
	Seq      int64  `json:"seq"`
	Author   string `json:"author"`
	Badge    string `json:"badge,omitempty"`
	By       string `json:"by,omitempty"`
	From     string `json:"from,omitempty"`
	Program  bool   `json:"program,omitempty"`
	Accepted string `json:"accepted"`
}

// cardfileStoreID names the folder of an accepted card. The card id belongs to the author's key, so
// the card's name is mixed in: two cards from one person stay two cards, and the same name again is
// a new version of the one already there.
func cardfileStoreID(cardID, name string) string {
	sum := sha256.Sum256([]byte("ryoku-card-store-v1\x00" + cardID + "\x00" + name))
	return hex.EncodeToString(sum[:8])
}

// cardfileStoredMeta reads the accepted card in a folder, or reports false when there is none that
// belongs to its own folder name and author key.
func cardfileStoredMeta(dir, id string) (cardMeta, []byte, bool) {
	var m cardMeta
	raw, e := readBoundedFile(filepath.Join(dir, id, "card.json"), 8<<10)
	if e != nil || json.Unmarshal(raw, &m) != nil || cardfileStoreID(m.CardID, m.Name) != id {
		return m, nil, false
	}
	author, e := base64.RawURLEncoding.DecodeString(m.Author)
	return m, author, e == nil && len(author) == 32 && cardIDText(author) == m.CardID
}

func cardfileWriteMeta(dir string, r cardfileReport) error {
	m := cardMeta{Name: r.Manifest.Name, CardID: r.Manifest.CardID, Seq: r.Manifest.Seq,
		Author: base64.RawURLEncoding.EncodeToString(r.author), Accepted: time.Now().UTC().Format(time.RFC3339),
		By: r.By, From: r.From, Program: r.Program}
	if raw := cardfileZipFile(r.zip, "badge.txt", 600); raw != nil {
		m.Badge = string(raw)
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return e
	}
	return atomicWrite(filepath.Join(dir, "card.json"), raw, 0600)
}

// cardfileAuthorGroups shows 128 bits of the key as 8 groups of 4 hex characters.
func cardfileAuthorGroups(pub []byte) string {
	g := hex.EncodeToString(pub[:16])
	return g[0:4] + " " + g[4:8] + " " + g[8:12] + " " + g[12:16] + " " + g[16:20] + " " + g[20:24] + " " + g[24:28] + " " + g[28:32]
}

// sealedCards lists the accepted card files. The badge shows only when its code verifies for the
// author's own key and the team list, when it could be read, does not revoke it.
func sealedCards(list teamVerifiedList, listOK bool) []binderCard {
	cards := []binderCard{}
	dir, e := cardfileCardsDir()
	if e != nil {
		return cards
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return cards
	}
	for _, d := range entries {
		if !d.IsDir() || !cardfileCardIDPattern.MatchString(d.Name()) {
			continue
		}
		card := filepath.Join(dir, d.Name())
		m, author, ok := cardfileStoredMeta(dir, d.Name())
		if !ok {
			continue
		}
		added, _ := time.Parse(time.RFC3339, m.Accepted)
		c := binderCard{ID: d.Name(), Sealed: true, Name: cardfileCap(m.Name, 64), Added: added, BadgeCheck: "none",
			AuthorKey: cardfileAuthorGroups(author), Levels: [][]int{}, By: cardfileCap(m.By, 24), From: cardfileCap(m.From, 24), Program: m.Program,
			Design: studioRegular(filepath.Join(card, cardDesignDir, "project.json"))}
		for name, field := range map[string]*string{"poster.png": &c.Poster, "loop.webp": &c.Loop} {
			if st, e := os.Lstat(filepath.Join(card, name)); e == nil && st.Mode().IsRegular() {
				*field = filepath.Join(card, name)
			}
		}
		if raw, e := readBoundedFile(filepath.Join(card, "render.json"), 8<<10); e == nil {
			var note struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if json.Unmarshal(raw, &note) == nil && !note.OK {
				c.RenderError = cardfileCap(cardfileOneLine(note.Error), 200)
			}
		}
		if m.Badge != "" {
			c.BadgeCheck = "unverified"
			if !listOK {
				c.BadgeCheck = "offline"
			} else if info, e := badgeParse(m.Badge); e == nil && string(info.device) == string(author) && !teamRevoked(list, info.ID) {
				c.Badge, c.Verified, c.BadgeCheck = badgeViewFor(info, false), true, "ok"
			}
		}
		cards = append(cards, c)
	}
	return cards
}

func teamRevoked(list teamVerifiedList, id string) bool {
	for _, rv := range list.Revoked {
		if rv.Target == id {
			return true
		}
	}
	return false
}

// removeSealedCard removes an accepted card file whole: the file, its QR, the pictures the box
// drew and, with the author's last card, the pin on the author. Their other cards stay.
func removeSealedCard(id string) error {
	if !cardfileCardIDPattern.MatchString(id) {
		return errors.New("not a card id")
	}
	dir, e := cardfileCardsDir()
	if e != nil {
		return e
	}
	meta, _, ok := cardfileStoredMeta(dir, id)
	if e = os.RemoveAll(filepath.Join(dir, id)); e != nil || !ok {
		return e
	}
	entries, _ := os.ReadDir(dir)
	for _, d := range entries {
		if other, _, ok := cardfileStoredMeta(dir, d.Name()); ok && other.CardID == meta.CardID {
			return nil
		}
	}
	known, e := cardfileLoadAuthors()
	if e != nil {
		return nil
	}
	delete(known, meta.CardID)
	raw, e := json.MarshalIndent(known, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(cardfileAuthorsPath(), raw, 0600)
}
