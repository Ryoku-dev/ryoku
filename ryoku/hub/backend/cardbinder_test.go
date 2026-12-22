package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// teamListGate answers like team.ryoku.dev: the badge list, and nothing else.
type teamListGate struct {
	mu   sync.Mutex
	wire teamWireList
	hits int
}

func newTeamListGate(t *testing.T) *teamListGate {
	t.Helper()
	g := &teamListGate{wire: teamWireList{V: 1, Badges: []string{}, Revoked: []string{}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/v1/list" {
			t.Errorf("binder asked the team host for %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		g.hits++
		json.NewEncoder(w).Encode(g.wire)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RYOKU_TEAM_URL", srv.URL)
	return g
}

func listed(t *testing.T) binderView {
	t.Helper()
	view, e := listCards()
	if e != nil {
		t.Fatal(e)
	}
	return view
}

func binderByID(t *testing.T, view binderView) map[string]binderCard {
	t.Helper()
	out := map[string]binderCard{}
	for _, c := range view.Cards {
		out[c.ID] = c
	}
	return out
}

// signedFriend is a friend's card in the binder: a print signed by the friend's device, which holds
// the badge token. It also returns the friend's device seed, whose badge the tests put on the list.
func signedFriend(t *testing.T, owner []byte) (id string, seed []byte) {
	t.Helper()
	studioTestHome(t)
	d := codedDesign{kind: 2, cardID: setCardMachine(t), threads: 16, name: "friend"}
	seed, err := badgeExistingDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	if err = badgeActivate(badgeTestCode(t, 1, 4, owner, seed, "friendlogin")); err != nil {
		t.Fatal(err)
	}
	spec := testScene()
	levels, _ := encodeLevels(d)
	settings, _ := json.Marshal(spec)
	code, _ := json.Marshal(levels)
	path := filepath.Join(t.TempDir(), "friend.png")
	if err = writeSceneCard(saveScenePicture(t, testSceneImage()), path, string(settings), string(code), "-"); err != nil {
		t.Fatal(err)
	}
	// the friend's print arrives on another machine
	setCardMachine(t)
	entry, err := addCard(path)
	if err != nil {
		t.Fatal(err)
	}
	return entry.ID, seed
}

// forgetTeamList drops the cached list so the next look asks the team host again
func forgetTeamList(t *testing.T) {
	t.Helper()
	dir, e := teamCacheDir()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(filepath.Join(dir, "list.json")); e != nil && !os.IsNotExist(e) {
		t.Fatal(e)
	}
}

func TestFriendBadgeComesFromTheTeamList(t *testing.T) {
	owner, mika, _ := badgeTestKeys(t)
	id, seed := signedFriend(t, owner)
	g := newTeamListGate(t)

	// no badge on the list: the card shows none, and the list answered
	view := listed(t)
	card := binderByID(t, view)[id]
	if view.BadgeList != "ok" || card.Badge != nil || card.Verified || card.BadgeCheck != "none" {
		t.Fatal("a card without a badge showed one", view.BadgeList, card.BadgeCheck)
	}

	// an active badge for the card's device shows on the card
	g.wire.Badges = []string{badgeTestCode(t, 1, 4, owner, seed, "friendlogin")}
	forgetTeamList(t)
	card = binderByID(t, listed(t))[id]
	if card.Badge == nil || card.Badge.Login != "friendlogin" || !card.Verified || card.BadgeCheck != "ok" || card.ScenePin == nil {
		t.Fatal("an active badge did not show", card.Badge, card.BadgeCheck)
	}

	// revoked: the card keeps its place and loses the badge
	mikaCode := badgeTestCode(t, 2, 1, mika, seed, "friendlogin")
	info, _ := badgeParse(mikaCode)
	revoke, e := revokeSign(2, mika, info.ID, 320)
	if e != nil {
		t.Fatal(e)
	}
	g.wire.Badges = []string{mikaCode}
	g.wire.Revoked = []string{revoke}
	forgetTeamList(t)
	card, kept := binderByID(t, listed(t))[id]
	if !kept || card.Badge != nil || card.Verified || card.ScenePin != nil || card.BadgeCheck != "none" {
		t.Fatal("a revoked badge still showed", card.Badge, card.BadgeCheck)
	}
}

func TestBadgeNeedsTheCardsOwnSignatureNotJustItsId(t *testing.T) {
	owner, _, device := badgeTestKeys(t)
	setCardMachine(t)
	g := newTeamListGate(t)
	// anyone can draw a picture that claims a badge holder's public card id
	id := cardID(badgeDevicePublic(device))
	forged, err := addCard(savedEdition(t, codedDesign{cardID: id, name: "forged", kind: 2, threads: 4}, 0))
	if err != nil {
		t.Fatal(err)
	}
	g.wire.Badges = []string{badgeTestCode(t, 1, 4, owner, device, "friendlogin")}
	forgetTeamList(t)
	card := binderByID(t, listed(t))[forged.ID]
	if card.Badge != nil || card.Verified || card.ScenePin != nil || card.BadgeCheck != "unverified" {
		t.Fatal("an unsigned picture borrowed a badge", card.Badge, card.BadgeCheck)
	}
}

func TestBinderSaysWhenTheBadgeListIsUnreachable(t *testing.T) {
	owner, _, _ := badgeTestKeys(t)
	id, seed := signedFriend(t, owner)
	g := newTeamListGate(t)
	g.wire.Badges = []string{badgeTestCode(t, 1, 4, owner, seed, "friendlogin")}
	if c := binderByID(t, listed(t))[id]; c.Badge == nil {
		t.Fatal("no badge while the host answered")
	}
	// a copy under ten minutes old still answers, and the host is not asked again
	hits := g.hits
	listed(t)
	if g.hits != hits {
		t.Fatal("the binder asked the team host while its copy was fresh")
	}

	forgetTeamList(t)
	t.Setenv("RYOKU_TEAM_URL", "http://127.0.0.1:1")
	view, err := listCards()
	if err != nil {
		t.Fatal("an unreachable list failed the binder", err)
	}
	c := binderByID(t, view)[id]
	if view.BadgeList != "offline" || c.BadgeCheck != "offline" || c.Badge != nil || c.Verified || c.Name != "friend" {
		t.Fatal("the binder did not say the list was unreachable", view.BadgeList, c.BadgeCheck, c.Badge)
	}
}

// A binder saved while cards were synced carries record fields this build no longer has. They are
// ignored, and the card still opens.
func TestBinderOpensCardsSavedWithRecordFields(t *testing.T) {
	setCardMachine(t)
	newTeamListGate(t)
	path := savedEdition(t, codedDesign{cardID: [8]byte{5, 6, 7}, name: "old friend", kind: 2, threads: 4}, 0)
	entry, err := addCard(path)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(cardsDir(), entry.ID+".json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"record": "live", "recordUpdated": 1000, "signed": true, "style": "stand", "standName": "Hierophant", "publication": "p", "approvalState": "current", "design": map[string]any{"sha": "x"}, "linkUnavailable": true} {
		fields[k] = v
	}
	raw, _ = json.Marshal(fields)
	if err = os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if c := binderByID(t, listed(t))[entry.ID]; c.Name != "old friend" || c.Badge != nil {
		t.Fatal("a card saved with record fields did not open", c)
	}
}

// Removed commands refuse, and the account command keeps only sign-in and Ember.
func TestRemovedCardCommandsAreRefused(t *testing.T) {
	setCardMachine(t)
	for _, args := range [][]string{{"account", "link"}, {"account", "unlink", "a", "b"}, {"account", "submission", "status"}, {"account", "review"}} {
		if err := runCardAccount(args[1:]); err == nil || !strings.Contains(err.Error(), "Unknown Account command") {
			t.Fatalf("%v answered %v", args, err)
		}
	}
	for _, args := range [][]string{{"online", "on"}, {"erase"}, {"sync"}} {
		if err := badgeCommand(append([]string{args[0]}, args[1:]...)); err == nil || !strings.Contains(err.Error(), "unknown badge command") {
			t.Fatalf("badge %v answered %v", args, err)
		}
	}
	for _, args := range [][]string{{"fetch", "0"}, {"upload-pending"}, {"approve"}, {"retire"}, {"restore"}} {
		if err := designCommand(args); err == nil || !strings.Contains(err.Error(), "unknown design command") {
			t.Fatalf("design %v answered %v", args, err)
		}
	}
	if err := runCards([]string{"refresh"}); err == nil || !strings.Contains(err.Error(), "unknown cards subcommand") {
		t.Fatal("cards refresh answered", err)
	}
}

// Ryoku Centre signs owner badges; this machine signs only as Mika, from a key file.
func TestBadgeIssueAndRevokeAreMikaOnly(t *testing.T) {
	setCardMachine(t)
	for _, args := range [][]string{{"issue", "--issuer", "owner", "--role", "core", "--login", "x", "--request", "y"}, {"revoke", "--issuer", "owner", "abc"}, {"revoke", "abc"}} {
		if err := badgeCommand(args); err == nil || !strings.Contains(err.Error(), "--issuer must be mika") {
			t.Fatalf("badge %v answered %v", args, err)
		}
	}
	if _, err := loadIssuerSeed("owner", filepath.Join(t.TempDir(), "key")); err == nil {
		t.Fatal("an owner key was read")
	}
}
