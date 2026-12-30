package mobile

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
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

// A screen that locks while the phone works is not the phone losing its rights. One
// answer says which, because a phone told it lost them deletes the chats it still has.
// A screen that locks while the phone works is not the phone losing its rights. One
// answer says which, because a phone that hears denied deletes the chats it still has.
func TestLateRefusal(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoniLocked", "off", id)
	calls := make(chan map[string]string, 12)
	ryoniEngine(t, calls)
	var home struct {
		Threads []struct{ ID string }
	}
	if err := json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni", "")), &home); err != nil || len(home.Threads) != 2 {
		t.Fatal("threads", err)
	}
	thread := "ryoni/threads/" + home.Threads[0].ID
	send := [3]string{"POST", thread, `{"action":"send","text":"go"}`}
	// The stub answers unlocked for the first KEEP lock queries and locked after them.
	count := filepath.Join(t.TempDir(), "count")
	stub := []byte("#!/bin/sh\nif [ -n \"$CFILE\" ]; then n=$(/usr/bin/cat \"$CFILE\" 2>/dev/null || echo 0)" +
		"; n=$((n + 1)); echo \"$n\" > \"$CFILE\"; [ \"$n\" -le \"$KEEP\" ] || { echo locked; exit 0; }; fi\necho \"$LOCK\"\n")
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-shell"), stub, 0700); err != nil {
		t.Fatal(err)
	}
	ask := func(keep string, call [3]string) (int, string) {
		t.Helper()
		if err := os.Remove(count); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		t.Setenv("CFILE", count)
		t.Setenv("KEEP", keep)
		return f.call(token, call[0], call[1], call[2])
	}
	reason := func(t *testing.T, got int, body, want, code string) {
		t.Helper()
		var wire struct{ Error, Code string }
		if got != 403 || json.Unmarshal([]byte(body), &wire) != nil || wire.Error != want || wire.Code != code {
			t.Fatalf("%d %s, want %s (%s)", got, body, want, code)
		}
	}
	// The screen locks before the engine is asked, so nothing ran.
	got, body := ask("1", send)
	reason(t, got, body, "Unlock your desktop first", "locked")
	for _, op := range drained(calls) {
		if op["op"] == "omp-send" {
			t.Fatal("the engine was asked to send after the screen locked")
		}
	}
	// It locks while the engine worked: the news is still the lock, not a lost right.
	got, body = ask("2", send)
	reason(t, got, body, "Unlock your desktop first", "locked")
	if op := drained(calls); len(op) != 1 || op[0]["op"] != "omp-send" {
		t.Fatalf("engine calls: %v", op)
	}
	// A read answers the same way, and so does a bot with its own sentence.
	got, body = ask("1", [3]string{"GET", thread, ""})
	reason(t, got, body, "Unlock your desktop first", "locked")
	got, body = ask("1", [3]string{"GET", "kit/bots", ""})
	reason(t, got, body, "Unlock your desktop first", "locked")
	// Work the engine did is not undone by a closed screen: the same id after the screen
	// is back gives that answer, so the thread gets the message once.
	first := "0123456789abcdef0123456789abcdef"
	once := [3]string{"POST", thread, `{"action":"send","text":"twice","request":"` + first + `"}`}
	got, body = ask("2", once)
	reason(t, got, body, "Unlock your desktop first", "locked")
	if op := drained(calls); len(op) != 1 || op[0]["op"] != "omp-send" {
		t.Fatalf("engine calls: %v", op)
	}
	t.Setenv("CFILE", "")
	got, body = f.call(token, once[0], once[1], once[2])
	if got != 200 {
		t.Fatalf("retry after the screen came back: %d %s", got, body)
	}
	if op := drained(calls); len(op) != 0 {
		t.Fatalf("the retry sent again: %v", op)
	}
	// A thread the engine made in that moment is not made twice either.
	second := "fedcba9876543210fedcba9876543210"
	fresh := [3]string{"POST", "ryoni/projects/local", `{"request":"` + second + `"}`}
	t.Setenv("CFILE", filepath.Join(t.TempDir(), "count2"))
	got, body = ask("2", fresh)
	reason(t, got, body, "Unlock your desktop first", "locked")
	if op := drained(calls); len(op) != 1 || op[0]["op"] != "omp-chat-new" {
		t.Fatalf("engine calls: %v", op)
	}
	t.Setenv("CFILE", "")
	got, body = f.call(token, fresh[0], fresh[1], fresh[2])
	if got != 200 || !strings.Contains(body, `"thread"`) {
		t.Fatalf("thread retry: %d %s", got, body)
	}
	if op := drained(calls); len(op) != 0 {
		t.Fatalf("the retry made a thread again: %v", op)
	}

	// An unknown lock state is a closed screen here too.
	t.Setenv("CFILE", "")
	t.Setenv("LOCK", "asleep")
	got, body = f.call(token, send[0], send[1], send[2])
	reason(t, got, body, "Unlock your desktop first", "locked")
	// The same moment with the Ryoni right taken away is the phone's own news.
	t.Setenv("LOCK", "unlocked")
	state := filepath.Join(f.Dir, "state.json")
	take := []byte("#!/bin/sh\nif [ -n \"$TAKE\" ]; then n=$(/usr/bin/cat \"$TAKE\".n 2>/dev/null || echo 0)" +
		"; n=$((n + 1)); echo \"$n\" > \"$TAKE\".n; [ \"$n\" -eq 2 ] && /usr/bin/sed -i 's/\"ryoni\":true/\"ryoni\":false/' \"$STATE\"; fi\necho \"$LOCK\"\n")
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-shell"), take, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TAKE", state)
	t.Setenv("STATE", state)
	got, body = f.call(token, send[0], send[1], send[2])
	reason(t, got, body, "Ryoni paused", "denied")
	if raw, err := os.ReadFile(state); err != nil || !bytes.Contains(raw, []byte(`"ryoni":false`)) {
		t.Fatal("the right was not taken away during the request")
	}
}

func seen(list *[]string) []string {
	if list == nil {
		return nil
	}
	return *list
}

func TestLockedRyoniEvents(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	calls := make(chan map[string]string, 48)
	stop := ryoniEngineWith(t, calls, func(op map[string]any) (int, string) { return 0, reviewFixture })
	wait := func(key string) activity {
		t.Helper()
		code, wire := f.request(key, "GET", "events", nil, map[string]string{"X-Ryoku-Reviews": "1", "X-Ryoku-Ryoni": "1"})
		var event activity
		if code != 200 || json.Unmarshal([]byte(wire), &event) != nil || strings.Contains(wire, "Monitor") {
			t.Fatalf("events: %d %s", code, wire)
		}
		event.Revision = ""
		return event
	}
	// One engine call answers both lists, and a thread of a hidden project is not in either.
	asked := func() int {
		t.Helper()
		n := 0
		for _, op := range drained(calls) {
			if op["op"] == "omp-chat-activity" {
				n++
			}
		}
		return n
	}
	if len(wait(token).ReviewIDs) != 2 {
		t.Fatal("no approvals while unlocked")
	}
	drained(calls)
	if got := wait(token); len(seen(got.Working)) != 1 || seen(got.Working)[0] != kitID(hash(token), "thread", "chat-a") || asked() != 1 {
		t.Fatalf("working threads: %+v", got)
	}
	t.Setenv("LOCK", "locked")
	event := wait(token)
	if len(event.ReviewIDs) != 2 || len(seen(event.Working)) != 1 {
		t.Fatalf("review ids while locked: %+v", event)
	}
	if wait(other).Working != nil {
		t.Fatal("a phone without Ryoni was told the thread list")
	}
	if event.Unlocked || event.Clipboard || event.Files || event.Capture != nil || len(event.Inbox) != 0 {
		t.Fatal("locked events opened the desktop", event)
	}
	if raw := f.expect(200, token, "GET", "events", ""); strings.Contains(raw, "reviewIds") || strings.Contains(raw, "working") {
		t.Fatal("approvals while locked without the grant")
	}
	f.command("allow", "ryoniLocked", "off", id)
	if raw := f.expect(200, token, "GET", "events", ""); strings.Contains(raw, "reviewIds") || strings.Contains(raw, "working") {
		t.Fatal("approvals while locked without the grant")
	}
	// A sleeping engine is not woken for a poll, and its absence is not an error.
	drained(calls)
	stop()
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-ryoni-engine"), []byte("#!/bin/sh\n: > \"$HOME/wake\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := wait(token); got.Working != nil || len(got.ReviewIDs) != 0 {
		t.Fatalf("a poll reported a dead engine: %+v", got)
	}
	// Nothing working is an answer of its own: the phone clears what it showed, it does not
	// keep the last list it saw.
	t.Setenv("LOCK", "unlocked")
	quiet := strings.ReplaceAll(reviewFixture, `"working":true`, `"working":false`)
	stop()
	stop = ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "omp-chat-activity" {
			return 0, quiet
		}
		return 0, reviewFixture
	})
	if got := wait(token); got.Working == nil || len(*got.Working) != 0 || len(got.ReviewIDs) == 0 {
		t.Fatalf("none working is not no answer: %+v", got)
	}
	// A thread the activity read calls busy, which the chat read cannot name, is a list the
	// bridge does not know. It says nothing rather than a short list.
	stop()
	stop = ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		switch op["op"] {
		case "omp-chat-activity":
			return 0, `{"conversationApprovals":[],"ompChats":[],"ompChatActivity":{"gone":{"working":true}}}`
		case "omp-chats":
			return 500, `{"error":"gone"}`
		}
		return 0, reviewFixture
	})
	if got := wait(token); got.Working != nil {
		t.Fatalf("a thread with no row was reported as a list: %+v", got)
	}
	// A thread that waits for the person's answer is still going. It stays in the list until
	// it is answered; a thread that is neither busy nor waiting is not in it.
	asking := strings.Replace(reviewFixture, `{"id":"hidden-a","cwd":"/hidden","title":"Hidden"}]`,
		`{"id":"ask-a","cwd":"/workspace","title":"Waiting"},{"id":"quiet-a","cwd":"/workspace","title":"Quiet"},`+
			`{"id":"hidden-a","cwd":"/hidden","title":"Hidden"}]`, 1)
	asking = strings.Replace(asking, `"ompChatActivity":{"chat-a"`, `"ompChatActivity":{"ask-a":{"attention":true},"quiet-a":{},"chat-a"`, 1)
	stop()
	stop = ryoniEngineWith(t, calls, func(op map[string]any) (int, string) { return 0, asking })
	want := []string{kitID(hash(token), "thread", "ask-a"), kitID(hash(token), "thread", "chat-a")}
	slices.Sort(want)
	if got := wait(token); !slices.Equal(seen(got.Working), want) {
		t.Fatalf("a thread waiting for an answer left the list: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "wake")); err == nil {
		t.Fatal("a poll started the engine")
	}
}

// Losing the state file in the middle of a request is not the phone losing a right: the answer
// says Ryoni is not there, so the phone keeps the chats it already has.
func TestLateStateUnreadable(t *testing.T) {
	f, _ := kitFixture(t)
	token, _ := f.pair()
	calls := make(chan map[string]string, 12)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "omp-send" {
			if err := os.WriteFile(filepath.Join(f.Dir, "state.json"), []byte("{"), 0600); err != nil {
				t.Error(err)
			}
		}
		return 0, ""
	})
	got, text := f.call(token, "POST", "ryoni/threads/"+kitID(hash(token), "thread", "two"), `{"action":"send","text":"go"}`)
	if got != 503 || !strings.Contains(text, "Sharing unavailable") || !strings.Contains(text, `"code":"offline"`) {
		t.Fatalf("%d %s", got, text)
	}
	if op := drained(calls); len(op) != 1 || op[0]["op"] != "omp-send" {
		t.Fatalf("engine calls: %v", op)
	}
}

// A phone unpaired while Ryoni works is gone by the time the answer is ready, and hears that.
func TestLatePhoneGone(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	calls := make(chan map[string]string, 12)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "omp-send" {
			if err := f.Run([]string{"revoke", id}, io.Discard); err != nil {
				t.Error(err)
			}
		}
		return 0, ""
	})
	got, text := f.call(token, "POST", "ryoni/threads/"+kitID(hash(token), "thread", "two"), `{"action":"send","text":"go"}`)
	if got != 401 || !strings.Contains(text, "Pair this phone again") || strings.Contains(text, `"code"`) {
		t.Fatalf("%d %s", got, text)
	}
}
