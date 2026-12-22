package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// designWearGate is a stand-in gate on both hostnames: the team's list and approved packs, the
// card service's record writes, and every request body a machine sent either
type designWearGate struct {
	mu     sync.Mutex
	wire   teamWireList
	packs  map[string][]byte
	paths  []string
	bodies [][]byte
}

func (g *designWearGate) set(f func(*teamWireList)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	f(&g.wire)
}

// designWearMachine is an isolated machine holding a badge of role for login "member", with its
// gate; the badge is on the gate's list
func designWearMachine(t *testing.T, role byte) (*designWearGate, badgeInfo, []byte) {
	t.Helper()
	owner, _, _ := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	code := badgeTestCode(t, 1, role, owner, seed, "member")
	b, e := badgeParse(code)
	if e != nil {
		t.Fatal(e)
	}
	gate := &designWearGate{wire: teamWireList{V: 1, Badges: []string{code}, Revoked: []string{}}, packs: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.paths = append(gate.paths, r.Method+" "+r.URL.Path)
		gate.bodies = append(gate.bodies, body)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/list":
			json.NewEncoder(w).Encode(gate.wire)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/packs/"):
			raw, ok := gate.packs[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/packs/"), ".zip")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RYOKU_TEAM_URL", srv.URL)
	if e = badgeActivate(code); e != nil {
		t.Fatal(e)
	}
	return gate, b, owner
}

// designWearFolder writes the sample design, named name, as a design folder
func designWearFolder(t *testing.T, name string) string {
	t.Helper()
	p := designTestPack(t)
	spec := designTestSpec()
	spec.Name = name
	raw, e := json.Marshal(spec)
	if e != nil {
		t.Fatal(e)
	}
	p.files["design.json"] = raw
	dir := t.TempDir()
	for _, file := range p.names {
		if e = os.WriteFile(filepath.Join(dir, file), p.files[file], 0o600); e != nil {
			t.Fatal(e)
		}
	}
	return dir
}

func designWearStatus(t *testing.T) badgeStatusResult {
	t.Helper()
	status, e := badgeStatus(true)
	if e != nil {
		t.Fatal(e)
	}
	return status
}

// Offline local wear is independent of badge authority, but never weakens the
// complete schema, archive or canonical media checks.
func TestDesignWearWithoutBadgeAndValidPack(t *testing.T) {
	owner, _, _ := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	folder := designWearFolder(t, "Worn")
	if e := designWear(folder); e != nil {
		t.Fatal("offline local wear failed", e)
	}
	status := designWearStatus(t)
	if status.Badge != nil || status.Worn == nil {
		t.Fatal("local design gained badge authority", status)
	}
	// a badge made for another machine does not activate here, so it cannot be worn under either
	other := badgeTestCode(t, 1, 1, owner, bytes.Repeat([]byte{7}, 32), "member")
	if e := badgeActivate(other); e == nil {
		t.Fatal("activated another machine's badge")
	}
	if e := designWear(folder); e != nil {
		t.Fatal("an unrelated badge must not prevent local wear", e)
	}
	if e := designUnwear(); e != nil {
		t.Fatal(e)
	}

	gate, b, owner := designWearMachine(t, 1)
	bad := designWearFolder(t, "Bad")
	os.WriteFile(filepath.Join(bad, "design.json"), []byte(`{"version":2}`), 0o600)
	scripted := designWearFolder(t, "Scripted")
	os.WriteFile(filepath.Join(scripted, "card.qml"), []byte("Item {}"), 0o600)
	linked := designWearFolder(t, "Linked")
	os.Remove(filepath.Join(linked, "art.webp"))
	os.Symlink(filepath.Join(folder, "art.webp"), filepath.Join(linked, "art.webp"))
	for _, refused := range []string{bad, scripted, linked} {
		if e := designWear(refused); e == nil {
			t.Fatal("wore a pack that fails the checks", refused)
		}
		if _, e := os.Lstat(designWornDir()); !os.IsNotExist(e) {
			t.Fatal("kept a pack that fails the checks", refused)
		}
	}

	if e := designWear(folder); e != nil {
		t.Fatal(e)
	}
	status = designWearStatus(t)
	if status.Worn == nil || !status.Worn.Worn || status.Worn.Name != "Worn" ||
		status.Worn.Dir == "" || status.Worn.Spec.Badge.Emblem == filepath.Join(folder, "emblem.webp") {
		t.Fatal(status.Worn)
	}
	// a zip wears the same and replaces the folder worn before
	p, _ := designReadPack(designWearFolder(t, "Zipped"))
	raw, _ := designZip(p)
	zipPath := filepath.Join(t.TempDir(), "design.zip")
	os.WriteFile(zipPath, raw, 0o600)
	if e := designWear(zipPath); e != nil {
		t.Fatal(e)
	}
	if status = designWearStatus(t); status.Worn == nil || status.Worn.Name != "Zipped" {
		t.Fatal(status.Worn)
	}
	leftovers, _ := filepath.Glob(filepath.Join(profileHeroDir(), ".design-*"))
	if len(leftovers) != 0 {
		t.Fatal("left temporary folders", leftovers)
	}

	// the copy is checked again on every read: anything added to it stops it being drawn
	os.WriteFile(filepath.Join(designWornDir(), "card.qml"), []byte("Item {}"), 0o600)
	if status = designWearStatus(t); status.Worn != nil || status.WornError == "" {
		t.Fatal("a tampered design was drawn", status.Worn)
	}
	os.Remove(filepath.Join(designWornDir(), "card.qml"))
	// and a link in its place is refused, then removed without touching what it points at
	os.RemoveAll(designWornDir())
	os.Symlink(folder, designWornDir())
	if status = designWearStatus(t); status.Worn != nil || status.WornError == "" {
		t.Fatal("followed a linked design", status.Worn)
	}
	if e := designUnwear(); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Lstat(designWornDir()); !os.IsNotExist(e) {
		t.Fatal("unwear kept the link", e)
	}
	if _, e := os.Stat(filepath.Join(folder, "design.json")); e != nil {
		t.Fatal("unwear followed the link", e)
	}

	// Stop wearing removes it
	if e := designWear(folder); e != nil {
		t.Fatal(e)
	}
	if e := designUnwear(); e != nil {
		t.Fatal(e)
	}
	if status = designWearStatus(t); status.Worn != nil {
		t.Fatal("still worn after unwear", status.Worn)
	}

	// Revoking a badge withdraws online authority, not local creative work.
	if e := designWear(folder); e != nil {
		t.Fatal(e)
	}
	rev, _ := revokeSign(1, owner, b.ID, 320)
	gate.set(func(w *teamWireList) { w.Revoked = append(w.Revoked, rev) })
	if status = designWearStatus(t); status.Badge != nil || status.Worn == nil {
		t.Fatal("revocation removed local wear or retained authority", status)
	}
	if _, e := teamList(true); e != nil {
		t.Fatal(e)
	}
	if e := designWear(folder); e != nil {
		t.Fatal("revoked badge blocked offline local design", e)
	}
}
