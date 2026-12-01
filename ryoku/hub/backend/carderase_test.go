package main

import (
	"bytes"
	"encoding/hex"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Erasing takes the card off the gate under its own signing domain, dated in the gate's time when
// this computer's clock is off, turns it offline, and leaves the card free to go online again.
func TestEraseSignsUnderItsOwnDomain(t *testing.T) {
	own := setCardMachine(t)
	id := hex.EncodeToString(own[:])
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	g := newFakeGate(t)
	if e := recordSetOnline(true); e != nil {
		t.Fatal(e)
	}
	if ok, e := recordSync([]string{"--threads", "16"}); e != nil || !ok || g.puts != 1 {
		t.Fatal("the card did not publish", ok, e)
	}
	// an hour off: the first try is refused and the erase is dated in the gate's time
	g.now += 3600
	erase := func(args ...string) string {
		t.Helper()
		return strings.TrimSpace(captureStdout(t, func() {
			if e := badgeCommand(append([]string{"erase"}, args...)); e != nil {
				t.Fatal(e)
			}
		}))
	}
	if out := erase(); out != `{"erased":true}` || g.erases != 1 || !g.erased[id] || len(g.records) != 0 || g.deletes != 0 {
		t.Fatal("the card was not erased", out, g.erases)
	}
	if online, _ := recordOnline(); online {
		t.Fatal("an erased card stayed online")
	}
	// the uninstaller's erase skips the network once the card is erased
	if out := erase("--if-any"); out != `{"erased":false}` || g.erases != 1 {
		t.Fatal("an erased card was erased again", out, g.erases)
	}
	if e := recordSetOnline(true); e != nil {
		t.Fatal(e)
	}
	// the gate takes the card again only stamped after the erase
	if ok, e := recordSync([]string{"--threads", "16"}); e != nil || !ok || g.puts != 2 || g.records[id].Updated <= g.now {
		t.Fatal("the card did not go online again after its erase", ok, e, g.records[id].Updated, g.now)
	}
	if out := erase("--if-any"); out != `{"erased":true}` || g.erases != 2 {
		t.Fatal("a card online again was not erased", out)
	}
}

// A card its owner deleted leaves the binder with every file kept of it, and can't be added
// back; a card that only went offline stays as the binder's copy until three months after it was
// last shared, then goes the same way; this machine's own card is never deleted, whatever the
// gate says.
func TestPullDeletesErasedFriendCards(t *testing.T) {
	own := setCardMachine(t)
	g := newFakeGate(t)
	friend := func(n byte, words string, at int64) (string, string) {
		t.Helper()
		seed := bytes.Repeat([]byte{n}, 32)
		raw := cardID(badgeDevicePublic(seed))
		id := hex.EncodeToString(raw[:])
		d := codedDesign{cardID: raw, name: words, kind: 2}
		picture := jpegOf(t, image.NewRGBA(image.Rect(0, 0, 56, 39)), 80)
		r, e := recordSign(d, picture, seed, at, recordLook{})
		if e != nil {
			t.Fatal(e)
		}
		g.records[id], g.pictures[r.Picture] = r, picture
		path := sharedCard(t, d, "png")
		if _, e = addCard(path); e != nil {
			t.Fatal(e)
		}
		return id, path
	}
	day := int64(86400)
	erasedID, erasedPicture := friend(21, "erased words", g.now-day)
	keptID, _ := friend(22, "kept words", g.now-10*day)
	expiredID, _ := friend(23, "expired words", g.now-91*day)
	cache, e := teamCacheDir()
	if e != nil {
		t.Fatal(e)
	}
	// what an approved animation leaves: its cached package and its hero beside the cards
	for _, path := range []string{filepath.Join(cache, "animation-"+erasedID+"-ab.zip"), filepath.Join(cardsDir(), erasedID+"-approved-ab.png")} {
		if e = os.WriteFile(path, []byte("x"), 0400); e != nil {
			t.Fatal(e)
		}
	}
	delete(g.records, erasedID)
	delete(g.records, keptID)
	delete(g.records, expiredID)
	g.erased[erasedID] = true
	makeDue(t)
	cards := binderByID(t, listed(t))
	if _, held := cards[erasedID]; held || len(cards) != 1 || cards[expiredID].ID != "" || cards[keptID].Record != "kept" || cards[keptID].Name != "kept words" {
		t.Fatal("the binder kept a deleted or expired card, or lost a card shared ten days ago", cards)
	}
	for _, dir := range []string{cardsDir(), cache} {
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if strings.Contains(f.Name(), erasedID) || strings.Contains(f.Name(), expiredID) {
				t.Fatal("a deleted or expired card left a file behind", f.Name())
			}
		}
	}
	if _, e = addCard(erasedPicture); e == nil {
		t.Fatal("a card its owner deleted was added back")
	}
	if cards = binderByID(t, listed(t)); len(cards) != 1 {
		t.Fatal("a refused card entered the binder", cards)
	}

	ownID := hex.EncodeToString(own[:])
	// the gate erases this machine's card and its last share is long past
	g.erased[ownID] = true
	kept := []string{filepath.Join(cardsDir(), ownID+"-record.png"), filepath.Join(cache, "record-"+ownID+".json")}
	for i, path := range kept {
		body := []byte("x")
		if i == 1 {
			body = []byte(`{"v":2,"id":"` + ownID + `","updated":1000}`)
		}
		if e = os.WriteFile(path, body, 0600); e != nil {
			t.Fatal(e)
		}
	}
	makeDue(t)
	s, e := binderPull([]string{ownID}, false)
	if e != nil || len(s.Erased) != 0 {
		t.Fatal("the pull erased this machine's own card", s.Erased, e)
	}
	for _, path := range kept {
		if _, e = os.Stat(path); e != nil {
			t.Fatal("this machine's own card lost a file", path)
		}
	}
}
