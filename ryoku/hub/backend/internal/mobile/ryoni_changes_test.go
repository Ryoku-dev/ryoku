package mobile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// changeAnswer answers the two reads of the changes screen. The patch text is a marker so
// a test can see it never reaches the list. Every 200 answer carries the workspace object,
// as every real engine reply does.
func changeAnswer(extra func(string) (int, string)) func(map[string]any) (int, string) {
	return func(raw map[string]any) (int, string) {
		op, _ := raw["op"].(string)
		status, body := 0, ""
		switch op {
		case "workspace-diff":
			body = `{"workspaceDiff":{"repository":true,"branch":"main","added":12,"removed":3,"unpushed":2,"files":[` +
				`{"path":"a/go","previousPath":"old/go","status":"renamed","added":5,"removed":1,"patch":"MARKER-PATCH"},` +
				`{"path":"b.png","status":"modified","binary":true,"truncated":true}]}}`
		case "workspace-turn-changes":
			body = `{"turnChanges":{"files":[{"path":"a/go","status":"modified"},{"path":"b.png","status":"modified"}],"more":2,"redo":true,"kept":3}}`
		default:
			if extra != nil {
				status, body = extra(op)
			}
		}
		if body == "" || status != 0 {
			return status, body
		}
		return 0, `{"workspace":{},` + body[1:]
	}
}

// changesPhone pairs a phone allowed to read and act on its threads' changes.
func changesPhone(t *testing.T, f *fixture) string {
	t.Helper()
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	f.command("allow", "files", "on")
	f.command("allow", "reviews", "on", id)
	return token
}

func TestRyoniChangesList(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	other, otherID := f.pair()
	f.command("allow", "ryoni", "on", otherID)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(nil))
	key := kitID(hash(token), "thread", "two")
	got := f.expect(200, token, "GET", "ryoni/threads/"+key+"/changes", "")
	if strings.Contains(got, "MARKER") || strings.Contains(got, "/private/Desk") {
		t.Fatalf("the list carried a patch or a folder: %s", got)
	}
	var list changeList
	if json.Unmarshal([]byte(got), &list) != nil {
		t.Fatalf("unreadable list: %s", got)
	}
	if !list.Repository || list.Branch != "main" || list.Added != 12 || list.Removed != 3 ||
		list.Unpushed != 2 || list.Turn != 4 || !list.Redo {
		t.Fatalf("wrong counts: %s", got)
	}
	// What undo or redo would touch, by name, and how much of the turn stays.
	if !strings.Contains(got, `"turnFiles":["a/go","b.png"]`) || list.TurnKept != 3 {
		t.Fatalf("the undo does not say what it touches: %s", got)
	}
	want := changeID(hash(token), key, "a/go")
	if len(list.Files) != 2 || list.Files[0].ID != want || list.Files[0].Path != "a/go" ||
		list.Files[0].From != "old/go" || list.Files[0].Status != "renamed" {
		t.Fatalf("wrong first row: %+v", list.Files)
	}
	// One phone's ids mean nothing to the next, even for the same thread and file.
	otherKey := kitID(hash(other), "thread", "two")
	otherGot := f.expect(200, other, "GET", "ryoni/threads/"+otherKey+"/changes", "")
	if !strings.Contains(otherGot, changeID(hash(other), otherKey, "a/go")) || strings.Contains(otherGot, want) {
		t.Fatalf("ids crossed phones: %s", otherGot)
	}
	f.expect(404, other, "GET", "ryoni/threads/"+otherKey+"/changes/"+want, "")
	// The patch itself arrives only on its own route.
	patch := f.expect(200, token, "GET", "ryoni/threads/"+key+"/changes/"+want, "")
	if !strings.Contains(patch, "MARKER-PATCH") || !strings.Contains(patch, `"path":"a/go"`) {
		t.Fatalf("no patch: %s", patch)
	}
	binary := f.expect(200, token, "GET", "ryoni/threads/"+key+"/changes/"+changeID(hash(token), key, "b.png"), "")
	if !strings.Contains(binary, `"binary":true`) || !strings.Contains(binary, `"truncated":true`) {
		t.Fatalf("binary file lost its marks: %s", binary)
	}
	f.expect(404, token, "GET", "ryoni/threads/"+key+"/changes/"+strings.Repeat("e", 32), "")
	f.expect(404, token, "GET", "ryoni/threads/"+kitID(hash(token), "thread", "gone")+"/changes", "")
}

func TestRyoniChangesNoRepository(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	ryoniEngineWith(t, nil, func(raw map[string]any) (int, string) {
		if raw["op"] == "workspace-diff" {
			return 0, `{"workspace":{},"workspaceDiff":{"repository":false,"scope":"working","added":0,"removed":0,"files":[]}}`
		}
		return 0, ""
	})
	got := f.expect(200, token, "GET", "ryoni/threads/"+kitID(hash(token), "thread", "two")+"/changes", "")
	if strings.TrimSpace(got) != `{"repository":false}` {
		t.Fatalf("a thread without Git says so and stops: %s", got)
	}
}

func TestRyoniChangeCommitRunsOnce(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		if op == "workspace-commit" {
			return 0, `{"workspaceCommitted":"abc1234 Fix the phone view"}`
		}
		return 0, ""
	}))
	key := kitID(hash(token), "thread", "two")
	body := `{"action":"commit","files":["` + changeID(hash(token), key, "a/go") +
		`"],"message":"Fix the phone view","request":"` + strings.Repeat("c", 32) + `"}`
	route := "ryoni/threads/" + key + "/changes"
	if got := strings.TrimSpace(f.expect(200, token, "POST", route, body)); got != `{"commit":"abc1234 Fix the phone view"}` {
		t.Fatalf("wrong answer: %s", got)
	}
	if got := counted(calls, "workspace-commit"); got != 1 {
		t.Fatalf("commit reached the engine %d times", got)
	}
	again := strings.TrimSpace(f.expect(200, token, "POST", route, body))
	if again != `{"commit":"abc1234"}` {
		t.Fatalf("the retry answered %s", again)
	}
	if got := counted(calls, "workspace-commit"); got != 0 {
		t.Fatalf("a repeated commit reached the engine again: %d", got)
	}
	list := f.ledger()
	if len(list) != 1 || list[0].State != "done" || list[0].Status != 200 ||
		strings.TrimSpace(list[0].Body) != `{"commit":"abc1234"}` || strings.Contains(list[0].Body, "Fix the phone view") {
		t.Fatalf("the ledger kept the commit's words: %+v", list)
	}
}

func TestRyoniChangeMessageRunsAgain(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		if op == "workspace-commit-message" {
			return 0, `{"workspaceMessage":"Track the phone view"}`
		}
		return 0, ""
	}))
	key := kitID(hash(token), "thread", "two")
	body := `{"action":"message","files":["` + changeID(hash(token), key, "a/go") +
		`"],"request":"` + strings.Repeat("d", 32) + `"}`
	route := "ryoni/threads/" + key + "/changes"
	if got := f.expect(200, token, "POST", route, body); !strings.Contains(got, "Track the phone view") {
		t.Fatalf("no drafted message: %s", got)
	}
	if len(f.ledger()) != 0 {
		t.Fatalf("a drafted message was stored: %+v", f.ledger())
	}
	// Asking again is allowed: the draft may have gone to the phone and back.
	f.expect(200, token, "POST", route, body)
	if got := counted(calls, "workspace-commit-message"); got != 2 {
		t.Fatalf("the draft ran %d times", got)
	}
}

func TestRyoniChangeRefusedBeforeTheEngine(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(nil))
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key + "/changes"
	if got := f.expect(400, token, "POST", route, `{"action":"zap","files":["x"]}`); !strings.Contains(got, "Choose a change action") {
		t.Fatal(got)
	}
	if got := f.expect(400, token, "POST", route, `{"action":"message","files":[]}`); !strings.Contains(got, "Choose at least one file") {
		t.Fatal(got)
	}
	noText := `{"action":"commit","files":["` + changeID(hash(token), key, "a/go") + `"]}`
	if got := f.expect(400, token, "POST", route, noText); !strings.Contains(got, "commit message") {
		t.Fatal(got)
	}
	// An id from a list the phone no longer has is refused, not committed blind.
	gone := `{"action":"message","files":["` + strings.Repeat("e", 32) + `"]}`
	if got := f.expect(409, token, "POST", route, gone); !strings.Contains(got, "These files changed. Refresh and choose again.") {
		t.Fatal(got)
	}
	for _, op := range []string{"workspace-commit", "workspace-commit-message", "workspace-push"} {
		if got := counted(calls, op); got != 0 {
			t.Fatalf("%s reached the engine anyway: %d", op, got)
		}
	}
}

func TestRyoniChangeWaitsForTheThread(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		if op == "workspace-turn-undo" {
			return 400, `{"error":"This thread is writing. Stop it first."}`
		}
		return 0, ""
	}))
	// The fake engine says this thread is working.
	key := kitID(hash(token), "thread", "secret-id")
	route := "ryoni/threads/" + key + "/changes"
	commit := `{"action":"commit","files":["` + changeID(hash(token), key, "a/go") + `"],"message":"Now"}`
	if got := f.expect(409, token, "POST", route, commit); !strings.Contains(got, stillWorking) {
		t.Fatal(got)
	}
	if got := f.expect(409, token, "POST", route, `{"action":"push"}`); !strings.Contains(got, stillWorking) {
		t.Fatal(got)
	}
	// Undo goes straight to the engine, which knows better than the bridge.
	if got := f.expect(409, token, "POST", route, `{"action":"undo"}`); !strings.Contains(got, "This thread is writing") {
		t.Fatal(got)
	}
	if got := counted(calls, "workspace-turn-undo"); got != 1 {
		t.Fatalf("undo reached the engine %d times", got)
	}
	for _, op := range []string{"workspace-commit", "workspace-push"} {
		if got := counted(calls, op); got != 0 {
			t.Fatalf("%s ran while the thread worked", op)
		}
	}
	// A free thread may push.
	free := "ryoni/threads/" + kitID(hash(token), "thread", "two") + "/changes"
	f.expect(200, token, "POST", free, `{"action":"push"}`)
	if got := counted(calls, "workspace-push"); got != 1 {
		t.Fatalf("push ran %d times", got)
	}
}

func TestRyoniChangeRefusalStaysHome(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	home := os.Getenv("HOME")
	refusal := home + "/secret.txt was staged\\n/private/Desk/keep changed\\n" +
		strings.Repeat("f", 300) + "\\n" + strings.Repeat("g", 300) + "\\nno changes added to commit"
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		if op == "workspace-commit" {
			return 0, `{"workspaceRefused":"` + refusal + `"}`
		}
		return 0, ""
	}))
	key := kitID(hash(token), "thread", "two")
	body := `{"action":"commit","files":["` + changeID(hash(token), key, "a/go") +
		`"],"message":"Now","request":"` + strings.Repeat("f", 32) + `"}`
	got := f.expect(409, token, "POST", "ryoni/threads/"+key+"/changes", body)
	var refused struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(got), &refused) != nil {
		t.Fatal(got)
	}
	if !strings.Contains(refused.Error, "no changes added to commit") || !strings.Contains(refused.Error, strings.Repeat("g", 10)) {
		t.Fatalf("the last lines were dropped: %s", refused.Error)
	}
	if strings.Contains(refused.Error, "/private/Desk") || strings.Contains(refused.Error, home) {
		t.Fatalf("a folder leaked into the message: %s", refused.Error)
	}
	if len([]rune(refused.Error)) > 400 || !strings.HasPrefix(refused.Error, "…") {
		t.Fatalf("not cut to 400 characters from the tail: %d", len([]rune(refused.Error)))
	}
	if len(f.ledger()) != 0 {
		t.Fatalf("a refused commit stayed in the ledger: %+v", f.ledger())
	}
}

func TestRyoniChangesRights(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	ryoniEngineWith(t, nil, changeAnswer(nil))
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key + "/changes"
	f.command("allow", "ryoni", "off", id)
	f.expect(403, token, "GET", route, "")
	f.command("allow", "ryoni", "on", id)
	f.command("allow", "files", "off")
	// Losing the files right is not a reason for the phone to forget its chats.
	if got := f.expect(403, token, "GET", route, ""); strings.Contains(got, `"code"`) {
		t.Fatalf("files off read as denied: %s", got)
	}
	f.command("allow", "files", "on")
	// Acting needs approvals, and its refusal must not read as denied either.
	if got := f.expect(403, token, "POST", route, `{"action":"push"}`); !strings.Contains(got, approvalsOff) ||
		strings.Contains(got, "denied") {
		t.Fatalf("no approvals: %s", got)
	}
	f.command("allow", "reviews", "on", id)
	f.command("allow", "ryoniLocked", "on", id)
	t.Setenv("LOCK", "locked")
	f.expect(200, token, "GET", route, "")
	f.expect(200, token, "GET", route+"/"+changeID(hash(token), key, "a/go"), "")
	f.command("allow", "ryoniLocked", "off", id)
	if got := f.expect(403, token, "GET", route, ""); !strings.Contains(got, "Unlock") {
		t.Fatal(got)
	}
	if got := f.expect(403, token, "POST", route, `{"action":"push"}`); !strings.Contains(got, "Unlock") {
		t.Fatal(got)
	}
}

// TestRyoniChangeRenameSendsBothNames covers a rename: Git only commits the new name
// unless the old one goes with it, which is what the desktop sends.
func TestRyoniChangeRenameSendsBothNames(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	sent := make(chan any, 4)
	inner := changeAnswer(func(op string) (int, string) {
		switch op {
		case "workspace-commit":
			return 0, `{"workspaceCommitted":"abc1234 Track the phone view"}`
		case "workspace-commit-message":
			return 0, `{"workspaceMessage":"Track the phone view"}`
		}
		return 0, ""
	})
	ryoniEngineWith(t, nil, func(raw map[string]any) (int, string) {
		if raw["op"] == "workspace-commit" || raw["op"] == "workspace-commit-message" {
			select {
			case sent <- raw["paths"]:
			default:
			}
		}
		return inner(raw)
	})
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key + "/changes"
	id := changeID(hash(token), key, "a/go")
	commit := `{"action":"commit","files":["` + id + `"],"message":"Track the phone view"}`
	f.expect(200, token, "POST", route, commit)
	f.expect(200, token, "POST", route, `{"action":"message","files":["`+id+`"]}`)
	for range 2 {
		paths, ok := (<-sent).([]any)
		if !ok || len(paths) != 2 || paths[0] != "a/go" || paths[1] != "old/go" {
			t.Fatalf("the engine got %v, want the new and the old name", paths)
		}
	}
	// An unchanged file keeps its single name.
	other := changeID(hash(token), key, "b.png")
	f.expect(200, token, "POST", route, `{"action":"message","files":["`+other+`"]}`)
	if paths, _ := (<-sent).([]any); len(paths) != 1 || paths[0] != "b.png" {
		t.Fatalf("a plain file sent %v", paths)
	}
}

// TestRyoniChangeSecretNames pins the name list shared by ryoniFiles and the changes
// routes, and the look-alikes that are not secrets.
func TestRyoniChangeSecretNames(t *testing.T) {
	for _, path := range []string{".env", ".env.production", ".npmrc", ".netrc", ".pypirc", ".git-credentials",
		".ssh/id_ed25519", ".gnupg/secring.gpg", ".aws/credentials", "keystore.properties", "google-services.json",
		"secrets.json", "app/secrets.dev.yaml", "id_rsa", "deploy/id_ecdsa", "config/credentials.db",
		"credentials", "credentials.txt", "secrets/vale.txt", "keys/server.key", "certs/site.PEM", "bundle.p12", "old.pfx",
		"app.jks", "release.keystore", "mail.crt", "token.der", "signer.asc", "vault.kdbx",
		"android/local.properties", "gradle.properties", ".dev.vars", "infra/prod.tfvars", "terraform.tfstate", "id_dsa",
		".config/gh/hosts.yml", ".kube/config", ".docker/config.json"} {
		if !secretName(path) {
			t.Errorf("%q is a secret name", path)
		}
	}
	for _, path := range []string{".gitignore", ".github/workflows/ci.yaml", ".config/niri/config.kdl", "docker/config.json", "hosts.yml", "high/hosts.yml", "build/app.js", "a/go", "notes.txt"} {
		if secretName(path) {
			t.Errorf("%q is not a secret", path)
		}
	}
}

// TestRyoniChangeSecretsStayHome keeps a tracked key out of the phone's hands: the row
// stays, the patch does not.
func TestRyoniChangeSecretsStayHome(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	ryoniEngineWith(t, nil, func(raw map[string]any) (int, string) {
		if raw["op"] == "workspace-diff" {
			return 0, `{"workspace":{},"workspaceDiff":{"repository":true,"branch":"main","files":[` +
				`{"path":".env","status":"modified","patch":"MARKER-SECRET"},` +
				`{"path":"config/app.json","previousPath":".env.local","status":"renamed","patch":"MARKER-OLD"},` +
				`{"path":"build/app.js","status":"modified","patch":"MARKER-BUILD"},` +
				`{"path":"README.md","status":"modified","patch":"MARKER-README"}]}}`
		}
		return 0, ""
	})
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key + "/changes"
	list := f.expect(200, token, "GET", route, "")
	if strings.Contains(list, "MARKER") {
		t.Fatalf("a patch reached the list: %s", list)
	}
	var view changeList
	if err := json.Unmarshal([]byte(list), &view); err != nil || len(view.Files) != 4 {
		t.Fatalf("rows: %s (%v)", list, err)
	}
	secrets := map[string]bool{".env": true, "config/app.json": true, "build/app.js": false, "README.md": false}
	for _, row := range view.Files {
		if want, ok := secrets[row.Path]; !ok || row.Secret != want {
			t.Fatalf("wrong secret mark: %+v", view.Files)
		}
	}
	file := strings.TrimSpace(f.expect(200, token, "GET", route+"/"+changeID(hash(token), key, ".env"), ""))
	if file != `{"path":".env","secret":true,"truncated":false,"binary":false}` {
		t.Fatalf("the key's patch went out: %s", file)
	}
	renamed := f.expect(200, token, "GET", route+"/"+changeID(hash(token), key, "config/app.json"), "")
	if strings.Contains(renamed, "MARKER") || !strings.Contains(renamed, `"secret":true`) {
		t.Fatalf("a rename out of a key sent its patch: %s", renamed)
	}
	for _, path := range []string{"build/app.js", "README.md"} {
		open := f.expect(200, token, "GET", route+"/"+changeID(hash(token), key, path), "")
		if !strings.Contains(open, "MARKER") {
			t.Fatalf("%s lost its patch: %s", path, open)
		}
	}
}

// TestRyoniChangesLateRefusal covers the screen closing while the bridge works: a read
// must not answer with the patch, and work the engine already did may not leave its
// words in the ledger.
func TestRyoniChangesLateRefusal(t *testing.T) {
	f, _ := kitFixture(t)
	token, dev := f.pair()
	f.command("allow", "ryoni", "on", dev)
	f.command("allow", "files", "on")
	f.command("allow", "reviews", "on", dev)
	f.command("allow", "ryoniLocked", "off", dev) // a closed screen must stop these routes
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		switch op {
		case "workspace-commit":
			return 0, `{"workspaceCommitted":"abc1234 Track the phone view"}`
		case "workspace-commit-message":
			return 0, `{"workspaceMessage":"Track the phone view"}`
		}
		return 0, ""
	}))
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key + "/changes"
	id := changeID(hash(token), key, "a/go")
	// The stub answers unlocked for the first KEEP lock queries and locked after them.
	count := filepath.Join(t.TempDir(), "count")
	stub := []byte("#!/bin/sh\nif [ -n \"$CFILE\" ]; then n=$(/usr/bin/cat \"$CFILE\" 2>/dev/null || echo 0)" +
		"; n=$((n + 1)); echo \"$n\" > \"$CFILE\"; [ \"$n\" -le \"$KEEP\" ] || { echo locked; exit 0; }; fi\necho \"$LOCK\"\n")
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "ryoku-shell"), stub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CFILE", count)
	ask := func(keep string, method, path, data string) (int, string) {
		t.Helper()
		if err := os.Remove(count); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		t.Setenv("CFILE", count)
		t.Setenv("KEEP", keep)
		return f.call(token, method, path, data)
	}
	// A list and a patch that finish behind a closed screen say the lock, not the diff.
	for _, path := range []string{route, route + "/" + id} {
		if got, body := ask("1", "GET", path, ""); got != 403 || !strings.Contains(body, "Unlock") ||
			!strings.Contains(body, `"locked"`) || strings.Contains(body, "MARKER") || strings.Contains(body, "branch") {
			t.Fatalf("late lock on %s: %d %s", path, got, body)
		}
	}
	// The commit passes its checks, the engine runs, and the screen closes: the phone
	// hears the lock, and the ledger keeps the hash without its subject.
	commit := `{"action":"commit","files":["` + id + `"],"message":"Track the phone view","request":"` + strings.Repeat("a", 32) + `"}`
	if got, body := ask("2", "POST", route, commit); got != 403 || !strings.Contains(body, "Unlock") {
		t.Fatalf("late lock on a commit: %d %s", got, body)
	}
	if got := counted(calls, "workspace-commit"); got != 1 {
		t.Fatalf("the commit ran %d times", got)
	}
	list := f.ledger()
	if len(list) != 1 || !strings.Contains(list[0].Body, "abc1234") || strings.Contains(list[0].Body, "Track the phone view") {
		t.Fatalf("the ledger kept the commit's words: %+v", list)
	}
	t.Setenv("CFILE", "")
	if got := f.expect(200, token, "POST", route, commit); strings.TrimSpace(got) != `{"commit":"abc1234"}` {
		t.Fatalf("the retry answered wrong: %s", got)
	}
	if got := counted(calls, "workspace-commit"); got != 0 {
		t.Fatalf("the retry committed again: %d", got)
	}
	// A draft refused after the work leaves nothing behind, and asking again is allowed.
	draft := `{"action":"message","files":["` + id + `"],"request":"` + strings.Repeat("b", 32) + `"}`
	if got, body := ask("2", "POST", route, draft); got != 403 || !strings.Contains(body, "Unlock") {
		raw, _ := os.ReadFile(count)
		t.Fatalf("late lock on a draft: %d %s (queries %q)", got, body, raw)
	}
	if len(f.ledger()) != 1 { // only the commit row is there
		t.Fatalf("a drafted message was stored: %+v", f.ledger())
	}
	if got := counted(calls, "workspace-commit-message"); got != 1 {
		t.Fatalf("the refused draft ran %d times", got)
	}
	t.Setenv("CFILE", "")
	if got := f.expect(200, token, "POST", route, draft); !strings.Contains(got, "Track the phone view") {
		t.Fatalf("the draft retry: %s", got)
	}
	if got := counted(calls, "workspace-commit-message"); got != 1 {
		t.Fatalf("the draft ran %d times after the retry", got)
	}
}

// TestRyoniChangeUnknownActivity: when the engine cannot say whether the thread runs, a
// commit or a push must not go ahead on a guess; the phone may simply ask again.
func TestRyoniChangeUnknownActivity(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, changeAnswer(func(op string) (int, string) {
		switch op {
		case "omp-chat-activity":
			return 500, `{"error":"activity unavailable"}`
		case "workspace-commit":
			return 0, `{"workspaceCommitted":"abc1234 Track the phone view"}`
		}
		return 0, ""
	}))
	key := kitID(hash(token), "thread", "two")
	id := changeID(hash(token), key, "a/go")
	route := "ryoni/threads/" + key + "/changes"
	commit := `{"action":"commit","files":["` + id + `"],"message":"Track the phone view","request":"` + strings.Repeat("c", 32) + `"}`
	if got, body := f.call(token, "POST", route, commit); got != 503 || !strings.Contains(body, `"offline"`) {
		t.Fatalf("a commit while the engine cannot say: %d %s", got, body)
	}
	push := `{"action":"push","request":"` + strings.Repeat("d", 32) + `"}`
	if got, body := f.call(token, "POST", route, push); got != 503 || !strings.Contains(body, `"offline"`) {
		t.Fatalf("a push while the engine cannot say: %d %s", got, body)
	}
	if got := counted(calls, "workspace-commit"); got != 0 {
		t.Fatalf("the commit ran %d times", got)
	}
	if got := counted(calls, "workspace-push"); got != 0 {
		t.Fatalf("the push ran %d times", got)
	}
}

func TestRyoniChangesNamesAreBounded(t *testing.T) {
	f, _ := kitFixture(t)
	token := changesPhone(t, f)
	rows := make([]string, 70)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"path":"src/%02d","status":"modified"}`, i)
	}
	ryoniEngineWith(t, nil, func(raw map[string]any) (int, string) {
		if raw["op"] == "workspace-turn-changes" {
			return 0, `{"workspace":{},"turnChanges":{"files":[` + strings.Join(rows, ",") + `],"more":5}}`
		}
		return changeAnswer(nil)(raw)
	})
	var list changeList
	got := f.expect(200, token, "GET", "ryoni/threads/"+kitID(hash(token), "thread", "two")+"/changes", "")
	if json.Unmarshal([]byte(got), &list) != nil || list.Turn != 75 || len(list.TurnFiles) != 60 || list.TurnFiles[59] != "src/59" {
		t.Fatalf("wrong names: %s", got)
	}
}
