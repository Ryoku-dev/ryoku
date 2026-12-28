package mobile

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readOps are the ops a phone asks for again on its own, so a test counting engine
// calls does not want to hear about them.
var readOps = map[string]bool{"omp-chats": true, "omp-chat": true, "get": true, "harnesses": true, "omp-chat-trash": true}

// ryoniEngine answers the Ryoni ops with the same workspace the thread tests
// expect. Recorded ops go to calls; nil drops them.
func ryoniEngine(t *testing.T, calls chan map[string]string) {
	t.Helper()
	ryoniEngineWith(t, calls, nil)
}

// ryoniEngineWith answers the Ryoni socket and records every op that changes something.
// A test may answer any op itself with a non-empty body, and stops the engine with the
// returned function.
func ryoniEngineWith(t *testing.T, calls chan map[string]string, answer func(map[string]any) (int, string)) func() {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw map[string]any
		if json.NewDecoder(r.Body).Decode(&raw) != nil {
			w.WriteHeader(400)
			return
		}
		// The recorded view keeps only the text fields, so a test can read a whole op
		// without carrying the nested model objects around.
		op := map[string]string{}
		for k, v := range raw {
			if text, ok := v.(string); ok {
				op[k] = text
			}
		}
		if answer != nil {
			if status, body := answer(raw); body != "" {
				if status != 0 {
					w.WriteHeader(status)
				}
				io.WriteString(w, body)
				if calls != nil && !readOps[op["op"]] {
					calls <- op
				}
				return
			}
		}
		io.WriteString(w, `{"workspace":{"ompProjects":["/private/Desk"],"hiddenOmpProjects":["/private/Hidden"],"ompDrafts":{"two":"hidden draft"},
    "bots":[{"name":"Aki","id":"bot-id","permission":"full"}],"threads":[{"id":"bot-thread","botId":"bot-id"}]},`)
		switch op["op"] {
		case "omp-chats":
			io.WriteString(w, `"ompChats":[{"id":"secret-id","cwd":"/private/Desk","title":"Track one","updated":1775000000000.125},{"id":"two","cwd":"/private/Desk","title":"Track two"},{"id":"hide","cwd":"/private/Hidden","title":"no access"}]}`)
		case "omp-chat-activity":
			io.WriteString(w, `"ompChatActivity":{"secret-id":{"working":true}}}`)
		case "omp-chat":
			io.WriteString(w, `"ompChat":{"messages":[{"id":"A","role":"user","text":"hello"},{"id":"B","role":"bot","text":"hi","activity":[{"kind":"reasoning","name":"hidden activity"},{"kind":"tool","name":"Read","state":"complete","summary":"hidden content"}]}],"stream":"Writing","streamThinking":"hidden thoughts"}}`)
		case "omp-chat-new":
			if calls != nil {
				calls <- op
			}
			io.WriteString(w, `"ompNewChat":{"id":"new","cwd":"/private/Desk","title":"New"}}`)
		case "get":
			io.WriteString(w, `"active":[]}`)
		default:
			if calls != nil && !readOps[op["op"]] {
				calls <- op
			}
			io.WriteString(w, `"active":[]}`)
		}
	})}
	go server.Serve(sock)
	t.Cleanup(func() { _ = server.Close() })
	return func() { _ = server.Close() }
}

func TestRyoniThreads(t *testing.T) {
	f, other := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "bots", "on")
	f.command("allow", "ryoni", "off", id)
	f.expect(403, token, "GET", "ryoni", "")
	f.command("allow", "ryoni", "on", id)
	f.expect(403, other, "GET", "ryoni", "")
	calls := make(chan map[string]string, 12)
	ryoniEngine(t, calls)
	var home struct {
		Version  int
		Threads  []threadRow
		Projects []projectRow
	}
	raw := f.expect(200, token, "GET", "ryoni", "")
	if json.Unmarshal([]byte(raw), &home) != nil || home.Version != 2 || len(home.Threads) != 2 || home.Threads[0].Updated != 1775000000000 || home.Threads[0].State != "working" || len(home.Projects) != 2 ||
		strings.Contains(raw, "hidden") || strings.Contains(raw, "private") || strings.Contains(raw, "secret-id") {
		t.Fatal(raw)
	}
	path := "ryoni/threads/" + home.Threads[0].ID
	data := f.expect(200, token, "GET", path, "")
	if strings.Contains(data, "hidden") || !strings.Contains(data, "hello") || !strings.Contains(data, "Writing") || !strings.Contains(data, "Read") {
		t.Fatal(data)
	}
	f.expect(404, token, "GET", "ryoni/threads/"+kitID(hash(token), "thread", "hide"), "")
	f.expect(200, token, "POST", "ryoni/threads/"+home.Threads[1].ID, `{"action":"send","text":"lost draft"}`)
	f.expect(400, token, "POST", path, `{"action":"send","text":"hello","cwd":"/private"}`)
	f.expect(400, token, "POST", path, `{"action":"approval"}`)
	f.expect(200, token, "POST", path, `{"action":"send","text":"yes"}`)
	f.expect(200, token, "POST", path, `{"action":"queue","text":"tomorrow"}`)
	f.expect(200, token, "POST", path, `{"action":"stop"}`)
	f.expect(200, token, "POST", "ryoni/projects/"+home.Projects[0].ID, "{}")
	f.expect(404, token, "POST", "ryoni/projects/"+kitID(hash(other), "project", "/private/Desk"), "{}")
	var roster struct{ Bots []kitBot }
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "kit/bots", "")), &roster) != nil || len(roster.Bots) != 1 {
		t.Fatal("no bot")
	}
	bot := roster.Bots[0]
	f.expect(200, token, "POST", "kit/bots/"+bot.ID, `{"thread":"`+bot.Thread+`","text":"Hi"}`)
	if len(calls) != 6 {
		t.Fatal(len(calls))
	}
	// A desktop draft is no longer a reason to drop a phone message: the engine keeps
	// both, so the send reaches it for the drafted thread too.
	for _, want := range [][2]string{{"omp-send", "two"}, {"omp-send", "secret-id"}, {"omp-chat-queue", "secret-id"}, {"omp-cancel", "secret-id"}, {"omp-chat-new", ""}, {"send", ""}} {
		kind, chat := want[0], want[1]
		op := <-calls
		if op["op"] != kind || kind == "omp-chat-new" && op["cwd"] != "/private/Desk" || kind == "send" && op["botId"] != "bot-id" ||
			chat != "" && op["chatId"] != chat {
			t.Fatal(op)
		}
	}
	f.command("allow", "reviews", "on", id)
	f.command("allow", "ryoni", "off", id)
	f.command("allow", "ryoni", "on", id)
	f.expect(403, token, "POST", "ryoni/review/abc", "{}")
}

func TestSnoozedThreadStillRunning(t *testing.T) {
	var data ryoniSnapshot
	if err := json.Unmarshal([]byte(`{"workspace":{"ompThreadStates":{"chat":{"snoozedUntil":253402300799999}}},"ompChatActivity":{"chat":{"working":true}}}`), &data); err != nil {
		t.Fatal(err)
	}
	thread := nativeThread{ID: "chat", Cwd: "/tmp/work"}
	if state := data.row("test", thread).State; state != "snoozed" {
		t.Fatal(state)
	}
	data.OmpChatActivity["chat"] = nativeActivity{Attention: true, Working: true}
	if state := data.row("test", thread).State; state != "attention" {
		t.Fatal(state)
	}
}

// harnessReply is the model list a phone picks a model and a thinking level from.
const harnessReply = `{"workspace":{"ompProjects":["/private/Desk"],"hiddenOmpProjects":["/private/Hidden"]},
  "defaultHarness":"omp","harnesses":[{"id":"omp","enabled":true,"installed":true,"signedIn":true,
  "models":[{"provider":"pool","id":"m1","name":"One","efforts":["low","high"],"effort":"medium"},
            {"provider":"pool","id":"m2","name":"Two"}]}]}`

func TestRyoniNewThreadChoices(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "harnesses" {
			return 0, harnessReply
		}
		return 0, ""
	})
	var engines struct{ Options []engineOption }
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "ryoni/engines", "")), &engines) != nil || len(engines.Options) != 2 {
		t.Fatal("bad engine list")
	}
	f.command("allow", "reviews", "off", id)
	model := engines.Options[0]
	if model.Model != "One" || strings.Join(model.Efforts, ",") != "low,high" || model.Effort != "medium" {
		t.Fatalf("%+v", model)
	}
	if engines.Options[1].Efforts == nil || len(engines.Options[1].Efforts) != 0 {
		t.Fatalf("%+v", engines.Options[1])
	}
	body := func(tail string) string { return `{"model":"` + model.ID + `"` + tail + `}` }
	// Asking a new thread to decide for itself needs the reviews grant, and a level
	// the model does not offer is not a level at all.
	if got := f.expect(403, token, "POST", "ryoni/projects/local", body(`,"permission":"ask"`)); !strings.Contains(got, `"code":"approvals"`) ||
		!strings.Contains(got, "Turn on Ryoni approvals for this phone first.") {
		t.Fatal(got)
	}
	f.expect(400, token, "POST", "ryoni/projects/local", body(`,"permission":"yolo"`))
	f.expect(400, token, "POST", "ryoni/projects/local", body(`,"effort":"medium"`))
	// A level belongs to a model. Alone it would land on whatever the desktop opens next, so
	// the phone has to say which model it read the level from.
	if got := f.expect(400, token, "POST", "ryoni/projects/local", `{"effort":"high"}`); !strings.Contains(got,
		"Choose a model for that thinking level.") {
		t.Fatal(got)
	}
	f.command("allow", "reviews", "on", id)
	drained(calls)
	f.expect(200, token, "POST", "ryoni/projects/local", body(`,"effort":"high","permission":"full"`))
	ops := drained(calls)
	// A thread with no choices of its own is still today's request.
	f.expect(200, token, "POST", "ryoni/projects/local", "{}")
	if plain := drained(calls); len(plain) != 1 || plain[0]["permission"] != "" || plain[0]["thinkingLevel"] != "" {
		t.Fatalf("%v", plain)
	}
	if len(ops) != 1 || ops[0]["op"] != "omp-chat-new" || ops[0]["harness"] != "omp" ||
		ops[0]["permission"] != "full" || ops[0]["thinkingLevel"] != "high" {
		t.Fatalf("%v", ops)
	}
}

func TestRyoniThreadActions(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	reason := ""
	deletes := make(chan any, 4)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "omp-chat-delete" {
			deletes <- op["chatIds"]
			if reason != "" {
				return 0, `{"workspace":{},"ompDeleteResults":[{"id":"two","status":"blocked","reason":"` + reason + `"}]}`
			}
		}
		return 0, ""
	})
	f.command("allow", "reviews", "off", id)
	key := kitID(hash(token), "thread", "two")
	path := "ryoni/threads/" + key
	drained(calls)
	if got := f.expect(403, token, "POST", path, `{"action":"access","permission":"full"}`); !strings.Contains(got, `"code":"approvals"`) {
		t.Fatal(got)
	}
	f.command("allow", "reviews", "on", id)
	f.expect(400, token, "POST", path, `{"action":"access"}`)
	f.expect(200, token, "POST", path, `{"action":"access","permission":"ask"}`)
	f.expect(200, token, "POST", path, `{"action":"retry"}`)
	f.expect(200, token, "POST", path, `{"action":"compact"}`)
	now := time.Now().UnixMilli()
	f.expect(400, token, "POST", path, fmt.Sprintf(`{"action":"snooze","until":%d}`, now-60_000))
	f.expect(400, token, "POST", path, fmt.Sprintf(`{"action":"snooze","until":%d}`, now+367*24*3_600_000))
	f.expect(200, token, "POST", path, fmt.Sprintf(`{"action":"snooze","until":%d}`, now+3_600_000))
	f.expect(200, token, "POST", path, `{"action":"snooze"}`)
	ops := drained(calls)
	if len(ops) != 5 || ops[0]["op"] != "omp-chat-access" || ops[0]["permission"] != "ask" ||
		ops[1]["op"] != "omp-chat-action" || ops[1]["action"] != "retry" || ops[2]["action"] != "compact" {
		t.Fatalf("%v", ops)
	}
	for _, sleep := range ops[3:] {
		if sleep["op"] != "omp-chat-organize" || sleep["action"] != "snooze" {
			t.Fatalf("%v", ops)
		}
	}
	// A thread the engine would not move says why, unless its reason names a path.
	reason = "The folder /home/ryoku/private is read only."
	if got := f.expect(409, token, "POST", path, `{"action":"delete"}`); strings.Contains(got, "/home/") ||
		!strings.Contains(got, "still in use") {
		t.Fatal(got)
	}
	reason = "Wait for this turn before deleting it."
	if got := f.expect(409, token, "POST", path, `{"action":"delete"}`); !strings.Contains(got, "Wait for this turn") {
		t.Fatal(got)
	}
	reason = ""
	f.expect(200, token, "POST", path, `{"action":"delete"}`)
	if ops := drained(calls); len(ops) != 3 || ops[0]["op"] != "omp-chat-delete" {
		t.Fatalf("%v", ops)
	}
	for range 3 {
		ids, ok := (<-deletes).([]any)
		if !ok || len(ids) != 1 || ids[0] != "two" {
			t.Fatalf("the engine did not get the thread to delete: %v", ids)
		}
	}
}

// binReply is the engine's bin: a thread of a hidden project, a thread with no folder,
// and one the phone can bring back.
const binReply = `{"workspace":{},"ompTrash":[{"id":"two","title":"Track two","cwd":"/private/Desk","deletedAt":1775000000000},
  {"id":"none","title":"No folder","deletedAt":1774000000000},{"id":"hide","title":"no access","cwd":"/private/Hidden","deletedAt":1773000000000}]}`

func TestRyoniTrash(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	strict := false
	refreshed := make(chan bool, 4)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		switch op["op"] {
		case "omp-chat-trash":
			return 0, binReply
		case "omp-chats":
			if op["refresh"] == true {
				select {
				case refreshed <- true:
				default:
				}
			}
			// A thread in the bin is not in the live list.
			return 0, `{"workspace":{"hiddenOmpProjects":["/private/Hidden"]},"ompChats":[{"id":"secret-id","cwd":"/private/Desk","title":"Track one"}]}`
		case "omp-chat-restore":
			if strict {
				return 0, `{"workspace":{},"ompRestoreFailures":[{"id":"two","reason":"/home/ryoku/private is busy"}]}`
			}
			return 0, `{"workspace":{"ompProjects":["/private/Desk"]},"ompRestored":[{"id":"two"}]}`
		}
		return 0, ""
	})
	owner := hash(token)
	var list struct{ Threads []trashRow }
	raw := f.expect(200, token, "GET", "ryoni/trash", "")
	if json.Unmarshal([]byte(raw), &list) != nil || len(list.Threads) != 2 || strings.Contains(raw, "hidden") ||
		strings.Contains(raw, "/private") {
		t.Fatal(raw)
	}
	first := list.Threads[0]
	if first.ID != kitID(owner, "thread", "two") || first.Title != "Track two" || first.Project != "Desk" || first.Deleted != 1775000000000 {
		t.Fatalf("%+v", first)
	}
	if list.Threads[1].Project != "" {
		t.Fatalf("%+v", list.Threads[1])
	}
	// A thread of a hidden project was never offered, so it cannot come back either.
	f.expect(404, token, "POST", "ryoni/trash/"+kitID(owner, "thread", "hide"), `{"action":"restore"}`)
	f.expect(400, token, "POST", "ryoni/trash/"+kitID(owner, "thread", "two"), `{"action":"purge"}`)
	strict = true
	if got := f.expect(409, token, "POST", "ryoni/trash/"+kitID(owner, "thread", "two"), `{"action":"restore"}`); strings.Contains(got, "/home/") ||
		!strings.Contains(got, "still in the bin") {
		t.Fatal(got)
	}
	select {
	case <-refreshed:
		t.Fatal("a refused restore refreshed the chat list")
	default:
	}
	strict = false
	drained(calls)
	if back := f.expect(200, token, "POST", "ryoni/trash/"+kitID(owner, "thread", "two"), `{"action":"restore"}`); strings.TrimSpace(back) != "{}" {
		t.Fatalf("restore invented a thread row: %s", back)
	}
	ops := drained(calls)
	if len(ops) != 1 || ops[0]["op"] != "omp-chat-restore" {
		t.Fatalf("%v", ops)
	}
	select {
	case <-refreshed:
	default:
		t.Fatal("a restored thread did not refresh the chat list")
	}
}
