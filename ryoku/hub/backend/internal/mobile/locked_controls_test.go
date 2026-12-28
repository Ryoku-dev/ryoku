package mobile

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockedGrant(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	_, other := f.pair()
	set := func(value string) error { return f.Run([]string{"allow", "lockedControls", value, id}, io.Discard) }
	enabled := func(target string) bool {
		raw, _ := json.Marshal(f.command("status")["devices"])
		var rows []struct {
			ID             string
			LockedControls bool
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			if d.ID == target {
				return d.LockedControls
			}
		}
		t.Fatal("device missing")
		return false
	}
	if enabled(id) || enabled(other) {
		t.Fatal("not opt-in")
	}
	if err := set("on"); err != nil {
		t.Fatal(err)
	}
	if !enabled(id) || enabled(other) {
		t.Fatal("wrong phone")
	}
	t.Setenv("LOCK", "locked")
	if err := set("off"); err != nil || enabled(id) {
		t.Fatal("cannot revoke")
	}
	if set("on") == nil {
		t.Fatal("enabled while locked")
	}
	t.Setenv("LOCK", "")
	if set("on") == nil {
		t.Fatal("unknown lock state")
	}
	t.Setenv("LOCK", "unlocked")
	if err := set("on"); err != nil {
		t.Fatal(err)
	}
	var rotated struct{ Token string }
	if err := json.Unmarshal([]byte(f.expect(200, a, "POST", "pair", f.invite())), &rotated); err != nil || rotated.Token == "" {
		t.Fatal("credential rotation failed", err)
	}
	if enabled(id) {
		t.Fatal("credential rotation kept locked access")
	}
	t.Setenv("LOCK", "locked")
	f.expect(401, a, "POST", "control", `{"action":"mute"}`)
	f.expect(403, rotated.Token, "POST", "control", `{"action":"mute"}`)
	t.Setenv("LOCK", "unlocked")
	f.command("allow", "controls", "off")
	if set("on") == nil {
		t.Fatal("parent disabled")
	}
}

func TestLockedStatus(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	b, _ := f.pair()
	f.command("allow", "lockedControls", "on", id)
	f.command("allow", "ryoni", "off", id)
	t.Setenv("LOCK", "locked")
	// A phone with Ryoni while locked and no locked controls keeps its grants and
	// nothing else.
	if got := f.access(b); got != (permissions{Bots: true,
		phoneGrants: phoneGrants{Ryoni: true, Reviews: true, RyoniLocked: true}}) {
		t.Fatalf("ryoni phone while locked: %+v", got)
	}
	want := permissions{Controls: true, Music: true, phoneGrants: phoneGrants{LockedControls: true}}
	if f.access(a) != want {
		t.Fatal("wrong locked permissions")
	}
	var snap snapshot
	if err := json.Unmarshal([]byte(f.expect(200, a, "GET", "status", "")), &snap); err != nil ||
		!snap.Locked || snap.CanLaunchTunes || !snap.HasPlayer || snap.NowPlaying != "Title" || snap.Volume != 25 || len(snap.Networks) != 0 || snap.Capture != nil || snap.SystemStats != nil {
		t.Fatal("bad locked status", err)
	}
	f.command("allow", "music", "off")
	want.Music = false
	if f.access(a) != want {
		t.Fatal("music parent ignored")
	}
	t.Setenv("LOCK", "unknown")
	if f.access(a) != (permissions{}) || f.access(b) != (permissions{}) {
		t.Fatal("unknown state granted access")
	}
	t.Setenv("LOCK", "unlocked")
	if !f.access(a).Files {
		t.Fatal("unlocked access not restored")
	}
}

func TestLockedActions(t *testing.T) {
	f := setup(t)
	a, id := f.pair()
	b, bid := f.pair()
	f.command("allow", "lockedControls", "on", id)
	f.command("allow", "ryoni", "off", id)
	f.command("allow", "ryoni", "off", bid)
	t.Setenv("LOCK", "locked")
	for _, action := range []string{"playPause", "previous", "next", "volume", "mute", "nextWallpaper"} {
		body := `{"action":"` + action + `","value":35}`
		f.expect(200, a, "POST", "control", body)
		f.expect(403, b, "POST", "control", body)
	}
	f.expect(400, a, "POST", "control", `{"action":"volume","value":101}`)
	f.expect(403, a, "POST", "control", `{"action":"openTunes"}`)
	f.expect(403, a, "POST", "control", `{"action":"lock"}`)
	f.expect(401, "", "POST", "control", `{"action":"mute"}`)
	for _, path := range []string{"clipboard", "desk", "screen", "wallpaper", "ryoni", "kit/downloads", "mirror/status", "binder", "files/any", "update/any"} {
		f.expect(403, a, "GET", path, "")
	}
	for _, path := range []string{"clipboard", "desk/open", "desk/commands", "capture/any", "files", "ryoni/review/approve", "tune/any"} {
		f.expect(403, a, "POST", path, `{}`)
	}
	f.expect(403, a, "POST", "input", `{"action":"click"}`)
	t.Setenv("LOCK", "unknown")
	f.expect(403, a, "POST", "control", `{"action":"mute"}`)
	t.Setenv("LOCK", "locked")
	f.expect(503, a, "POST", "pair", f.invite())
	f.expect(200, a, "GET", "events", "")
	f.command("allow", "controls", "off")
	f.command("allow", "controls", "on")
	f.expect(403, a, "POST", "control", `{"action":"mute"}`)
	f.expect(200, a, "DELETE", "pair", "")
	f.expect(401, a, "POST", "control", `{"action":"mute"}`)
}

// TestLockedRyoni covers the Ryoni workspace on a phone that may work while the
// desktop is locked: it keeps Ryoni, and it opens nothing else.
func TestLockedRyoni(t *testing.T) {
	f, first := kitFixture(t)
	token, _ := f.pair()
	ryoniEngine(t, nil)
	var home struct {
		Threads  []struct{ ID string }
		Projects []struct{ ID string }
	}
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni", "")), &home); err != nil || len(home.Threads) != 2 {
		t.Fatal("threads", err)
	}
	thread, project := "ryoni/threads/"+home.Threads[0].ID, "ryoni/projects/"+home.Projects[0].ID
	var roster struct{ Bots []kitBot }
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "kit/bots", "")), &roster); err != nil || len(roster.Bots) != 1 {
		t.Fatal("bots", err)
	}
	bot := roster.Bots[0]
	working := [][3]string{
		{"GET", "ryoni", ""},
		{"GET", thread, ""},
		{"POST", thread, `{"action":"send","text":"go"}`},
		{"POST", project, "{}"},
		{"GET", "ryoni/engines", ""},
		{"GET", "kit/bots", ""},
		{"POST", "kit/bots/" + bot.ID, `{"thread":"` + bot.Thread + `","text":"Hi"}`},
	}
	// An approval for a request that is already gone answers about the request,
	// which only the handler can say: the lock did not stop it.
	review := [3]string{"POST", "ryoni/review/abc", `{"allow":true}`}
	t.Setenv("LOCK", "locked")
	for _, call := range working {
		f.expect(200, token, call[0], call[1], call[2])
	}
	f.expect(409, token, review[0], review[1], review[2])
	// Status names the Ryoni grants and keeps the locked flag, with no media data.
	seen := snapshot{}
	body := f.expect(200, token, "GET", "status", "")
	if err := json.Unmarshal([]byte(body), &seen); err != nil || !seen.Locked || !seen.Ryoni || !seen.Reviews ||
		!seen.Bots || !seen.RyoniLocked || seen.Controls || seen.Mirror || seen.Screen || seen.Files ||
		seen.HasPlayer || seen.NowPlaying != "" || seen.Volume != 0 || len(seen.Networks) != 0 || seen.Capture != nil {
		t.Fatal("bad locked status", body, err)
	}
	for _, call := range [][3]string{
		{"GET", "clipboard", ""}, {"POST", "clipboard", `{"text":"x"}`},
		{"GET", "desk", ""}, {"POST", "desk/open", `{"id":"x"}`},
		{"GET", "kit/downloads", ""}, {"POST", "kit/downloads", `{"url":"https://1.1.1.1/file"}`},
		{"GET", "files/any", ""}, {"POST", "files", `{}`},
		{"GET", project + "/files", ""}, {"GET", "screen", ""}, {"POST", "input", `{"action":"click"}`},
		{"POST", "control", `{"action":"mute"}`}, {"POST", "music/control", `{"action":"playPause"}`},
		{"POST", "mirror/start", `{}`},
	} {
		f.expect(403, token, call[0], call[1], call[2])
	}
	// An unknown lock state is refused too.
	t.Setenv("LOCK", "asleep")
	for _, call := range append(working, review) {
		f.expect(403, token, call[0], call[1], call[2])
	}
	// Taking the grant away during the lock query stops the request.
	state := filepath.Join(f.Dir, "state.json")
	stub := []byte("#!/bin/sh\nif [ -n \"$TAKE\" ] && [ ! -e \"$TAKE.done\" ]; then : > \"$TAKE.done\"\n" +
		"/usr/bin/sed -i 's/\"ryoniLocked\":true/\"ryoniLocked\":false/' \"$TAKE\"\nfi\necho \"$LOCK\"\n")
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-shell"), stub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCK", "locked")
	t.Setenv("TAKE", state)
	for _, call := range append(working, review) {
		f.expect(403, token, call[0], call[1], call[2])
	}
	t.Setenv("TAKE", "")
	if raw, err := os.ReadFile(state); err != nil || !bytes.Contains(raw, []byte(`"ryoniLocked":false`)) {
		t.Fatal("the grant was not taken away during the lock query")
	}
	// Without the grant every one of them says the desktop is locked.
	refused := func(key string, call [3]string) {
		t.Helper()
		got, wire := f.call(key, call[0], call[1], call[2])
		var problem struct{ Error, Code string }
		if got != 403 || json.Unmarshal([]byte(wire), &problem) != nil || problem.Code != "locked" ||
			problem.Error != "Unlock your desktop first" {
			t.Fatalf("%s %s -> %d %s", call[0], call[1], got, wire)
		}
	}
	for _, call := range append(working, review) {
		refused(token, call)
	}
	// A phone with only the general bots permission gets nothing either.
	for _, call := range [][3]string{{"GET", "kit/bots", ""},
		{"POST", "kit/bots/" + bot.ID, `{"thread":"` + bot.Thread + `","text":"Hi"}`}} {
		refused(first, call)
	}
	f.expect(403, first, "GET", "ryoni", "")
	t.Setenv("LOCK", "unlocked")
	f.expect(200, token, "GET", "ryoni", "")
}

func TestLockedRyoniEvents(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]any
		if json.NewDecoder(r.Body).Decode(&op) != nil {
			w.WriteHeader(400)
			return
		}
		io.WriteString(w, reviewFixture)
	})}
	go server.Serve(sock)
	defer server.Close()
	wait := func(key string) activity {
		t.Helper()
		code, wire := f.request(key, "GET", "events", nil, map[string]string{"X-Ryoku-Reviews": "1"})
		var event activity
		if code != 200 || json.Unmarshal([]byte(wire), &event) != nil || strings.Contains(wire, "Monitor") {
			t.Fatalf("events: %d %s", code, wire)
		}
		event.Revision = ""
		return event
	}
	check := func(key string, want int) {
		t.Helper()
		if got := wait(key); len(got.ReviewIDs) != want {
			t.Fatalf("review ids while locked: %d in %+v", len(got.ReviewIDs), got)
		}
	}
	if len(wait(token).ReviewIDs) != 2 {
		t.Fatal("no approvals while unlocked")
	}
	t.Setenv("LOCK", "locked")
	check(token, 2)
	check(other, 0)
	event := wait(token)
	if event.Unlocked || event.Clipboard || event.Files || event.Capture != nil || len(event.Inbox) != 0 {
		t.Fatal("locked events opened the desktop", event)
	}
	f.command("allow", "ryoniLocked", "off", id)
	if strings.Contains(f.expect(200, token, "GET", "events", ""), "reviewIds") {
		t.Fatal("approvals while locked without the grant")
	}
}
