package mobile

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ryoniEngine answers the Ryoni ops with the same workspace the thread tests
// expect. Recorded ops go to calls; nil drops them.
func ryoniEngine(t *testing.T, calls chan map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]string
		if json.NewDecoder(r.Body).Decode(&op) != nil {
			w.WriteHeader(400)
			return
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
			if calls != nil {
				calls <- op
			}
			io.WriteString(w, `"active":[]}`)
		}
	})}
	go server.Serve(sock)
	t.Cleanup(func() { _ = server.Close() })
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
		Threads  []threadRow
		Projects []projectRow
	}
	raw := f.expect(200, token, "GET", "ryoni", "")
	if json.Unmarshal([]byte(raw), &home) != nil || len(home.Threads) != 2 || home.Threads[0].Updated != 1775000000000 || home.Threads[0].State != "working" || len(home.Projects) != 2 ||
		strings.Contains(raw, "hidden") || strings.Contains(raw, "private") || strings.Contains(raw, "secret-id") {
		t.Fatal(raw)
	}
	path := "ryoni/threads/" + home.Threads[0].ID
	data := f.expect(200, token, "GET", path, "")
	if strings.Contains(data, "hidden") || !strings.Contains(data, "hello") || !strings.Contains(data, "Writing") || !strings.Contains(data, "Read") {
		t.Fatal(data)
	}
	f.expect(404, token, "GET", "ryoni/threads/"+kitID(hash(token), "thread", "hide"), "")
	f.expect(409, token, "POST", "ryoni/threads/"+home.Threads[1].ID, `{"action":"send","text":"lost draft"}`)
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
	if len(calls) != 5 {
		t.Fatal(len(calls))
	}
	for _, kind := range []string{"omp-send", "omp-chat-queue", "omp-cancel", "omp-chat-new", "send"} {
		op := <-calls
		if op["op"] != kind || kind == "omp-chat-new" && op["cwd"] != "/private/Desk" || kind == "send" && op["botId"] != "bot-id" ||
			kind != "omp-chat-new" && kind != "send" && op["chatId"] != "secret-id" {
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
