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
	"time"
)

func kitFixture(t *testing.T) (*fixture, string) {
	t.Helper()
	f := setup(t)
	dir, err := os.MkdirTemp("/tmp", "kit-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("RYONI_ENGINE_HOME", "")
	token, id := f.pair()
	f.command("allow", "ryoni", "off", id)
	return f, token
}

func TestKitPermissions(t *testing.T) {
	f, token := kitFixture(t)
	f.command("allow", "downloads", "off")
	f.command("allow", "bots", "off")
	for _, path := range []string{"kit/downloads", "kit/bots", "kit/bots/unknown"} {
		f.expect(401, "", "GET", path, "")
		f.expect(403, token, "GET", path, "")
		// Losing the bots right closes a list, it does not take Ryoni away, so the phone
		// must not clean up its saved chats over it.
		if path == "kit/bots" && strings.Contains(f.expect(403, token, "GET", path, ""), `"code"`) {
			t.Fatal(path)
		}
		if path != "kit/bots" {
			f.expect(403, token, "POST", path, "{}")
		}
	}
	f.command("allow", "downloads", "on")
	f.expect(403, token, "GET", "kit/bots", "")
	f.command("allow", "bots", "on")
	t.Setenv("LOCK", "locked")
	for _, path := range []string{"kit/downloads", "kit/bots"} {
		f.expect(403, token, "GET", path, "")
	}
}

func TestKitDownloads(t *testing.T) {
	f, token := kitFixture(t)
	f.command("allow", "downloads", "on")
	sock, err := net.Listen("unix", filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "ryoget.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	type call struct {
		Method string
		Params map[string]string
	}
	calls := make(chan call, 8)
	go func() {
		for {
			c, err := sock.Accept()
			if err != nil {
				return
			}
			var msg struct {
				Method string
				Params json.RawMessage
			}
			if err := json.NewDecoder(c).Decode(&msg); err != nil {
				c.Close()
				return
			}
			if msg.Method == "hello" {
				io.WriteString(c, `{"id":1,"result":{"tasks":[{"id":"local-task","title":"https://hidden","name":"archive","state":"active","dir":"/hidden","url":"https://hidden","done":10,"size":20,"speed":5}]}}`+"\n")
			} else {
				req := call{Method: msg.Method}
				_ = json.Unmarshal(msg.Params, &req.Params)
				calls <- req
				io.WriteString(c, `{"id":1,"result":{}}`+"\n")
			}
			c.Close()
		}
	}()
	for _, link := range []string{"https://127.0.0.1", "https://[::1]", "http://1.1.1.1", "https://1.1.1.1:3389", "https://10.0.0.1", "https://100.77.0.1", "https://host.ts.net", "https://home.local", "https://u:p@1.1.1.1", "file:///hidden"} {
		f.expect(400, token, "POST", "kit/downloads", `{"url":"`+link+`"}`)
	}
	f.expect(400, token, "POST", "kit/downloads", `{"url":"https://1.1.1.1","dir":"/hidden"}`)
	f.expect(200, token, "POST", "kit/downloads", `{"url":"https://1.1.1.1/file"}`)
	if len(calls) != 1 {
		t.Fatal("unexpected writes to ryoget")
	}
	if req := <-calls; req.Method != "add" || len(req.Params) != 1 || req.Params["url"] != "https://1.1.1.1/file" {
		t.Fatal(req)
	}
	var result struct{ Downloads []kitDownload }
	body := f.expect(200, token, "GET", "kit/downloads", "")
	if json.Unmarshal([]byte(body), &result) != nil || len(result.Downloads) != 1 || strings.Contains(body, "hidden") || strings.Contains(body, "local-task") {
		t.Fatal("unexpected download metadata", body)
	}
	job := result.Downloads[0]
	if !validID(job.ID) || job.Name != "archive" || job.Done != 10 || job.Size != 20 || job.Speed != 5 {
		t.Fatal(job)
	}
	path := "kit/downloads/" + job.ID
	other, _ := f.pair()
	f.expect(404, other, "POST", path, `{"action":"pause"}`)
	f.expect(400, token, "POST", path, `{"action":"remove"}`)
	for _, action := range []string{"pause", "resume"} {
		f.expect(200, token, "POST", path, `{"action":"`+action+`"}`)
		if len(calls) != 1 {
			t.Fatal("unexpected writes to ryoget")
		}
		if req := <-calls; req.Method != action || len(req.Params) != 1 || req.Params["id"] != "local-task" {
			t.Fatal(req)
		}
	}
}

func TestKitBots(t *testing.T) {
	f, token := kitFixture(t)
	f.command("allow", "bots", "on")
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan map[string]string, 8)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]string
		if r.Method != "POST" || r.URL.Path != "/rpc" || json.NewDecoder(r.Body).Decode(&op) != nil {
			w.WriteHeader(400)
			return
		}
		if op["op"] != "get" {
			calls <- op
		}
		io.WriteString(w, `{"workspace":{
			"bots":[{"id":"controller","name":"Ryo","permission":"ask"},{"id":"admin","permission":"full"},{"id":"busy","permission":"ask"}],
			"threads":[{"id":"first","botId":"controller","messages":[{"role":"bot","text":"hidden"}]},
				{"id":"conversation","botId":"controller","messages":[{"role":"user","text":"Hi","files":["hidden"]},{"role":"bot","text":"Hello","activity":["hidden"]},{"role":"event","text":"hidden"},{"role":"user","source":"connector","text":"hidden"},{"role":"bot","run":"connector","text":"hidden"},{"role":"bot","preview":true,"text":"hidden"}]},
				{"id":"pending","botId":"busy","draft":"hidden"}],
			"selectedThreads":{"controller":"conversation"}}}`)
	})}
	go server.Serve(sock)
	defer server.Close()
	var roster struct{ Bots []kitBot }
	body := f.expect(200, token, "GET", "kit/bots", "")
	if json.Unmarshal([]byte(body), &roster) != nil || len(roster.Bots) != 3 || strings.Contains(body, "hidden") || strings.Contains(body, "controller") {
		t.Fatal(body)
	}
	bot := roster.Bots[0]
	if !validID(bot.ID) || !validID(bot.Thread) || bot.Blocked != "" || bot.Portrait != "crown" || bot.Name != "Ryo" {
		t.Fatal(bot)
	}
	path := "kit/bots/" + bot.ID
	var chat struct{ Messages []kitLine }
	body = f.expect(200, token, "GET", path, "")
	if json.Unmarshal([]byte(body), &chat) != nil || len(chat.Messages) != 2 || !chat.Messages[0].Mine || chat.Messages[1].Text != "Hello" || strings.Contains(body, "hidden") {
		t.Fatal(body)
	}
	for _, b := range roster.Bots[1:] {
		if b.Blocked == "" {
			t.Fatal("unrestricted conversation", b)
		}
		f.expect(409, token, "POST", "kit/bots/"+b.ID, `{"thread":"`+b.Thread+`","text":"Hi"}`)
	}
	f.expect(409, token, "POST", path, `{"thread":"`+roster.Bots[1].Thread+`","text":"Hi"}`)
	f.expect(400, token, "POST", path, `{"thread":"`+bot.Thread+`","text":"Hi","op":"approve"}`)
	f.expect(200, token, "POST", path, `{"thread":"`+bot.Thread+`","text":" Hi "}`)
	if len(calls) != 1 {
		t.Fatal("unexpected Ryoni operations", len(calls))
	}
	if msg := <-calls; len(msg) != 4 || msg["op"] != "send" || msg["text"] != "Hi" || msg["botId"] != "controller" || msg["threadId"] != "conversation" {
		t.Fatal(msg)
	}
}

func TestKitBotGates(t *testing.T) {
	var snapshot ryoniSnapshot
	body := `{"workspace":{"bots":[{"id":"controller","permission":"ask"}],"threads":[{"id":"home","botId":"controller"}]},
	"active":["home"], "conversationApprovals":[{"origin":{"kind":"bot","id":"home"}}]}`
	if err := json.Unmarshal([]byte(body), &snapshot); err != nil {
		t.Fatal(err)
	}
	bot := snapshot.Workspace.Bots[0]
	check := func(want string, blocked bool) {
		t.Helper()
		row, _ := snapshot.profile("owner", bot, phoneGrants{})
		if row.State != want || (row.Blocked != "") != blocked {
			t.Fatal("unexpected chat availability", row)
		}
	}
	check("approval", true)
	snapshot.ConversationApprovals = nil
	check("working", true)
	snapshot.Active = nil
	check("ready", false)
	thread := &snapshot.Workspace.Threads[0]
	initial, _ := snapshot.profile("owner", bot, phoneGrants{})
	thread.Permission = "full"
	check("ready", true)
	full, _ := snapshot.profile("owner", bot, phoneGrants{Ryoni: true})
	if full.Blocked != "" || full.Permission != "full" {
		t.Fatal("explicitly trusted phone cannot use full access", full)
	}
	thread.Permission = "read-only"
	changed, _ := snapshot.profile("owner", bot, phoneGrants{})
	if changed.Thread == initial.Thread {
		t.Fatal("approval survives a permission change")
	}
	check("ready", false)
	thread.Files = []json.RawMessage{{}}
	check("ready", true)
	thread.Files = nil
	thread.Queued = []json.RawMessage{{}}
	check("ready", true)
}

func TestRyoniTimeout(t *testing.T) {
	for _, call := range []struct {
		op   map[string]any
		want time.Duration
	}{
		{map[string]any{"op": "omp-send"}, 30 * time.Second},
		{map[string]any{"op": "omp-chat-action", "action": "compact"}, 55 * time.Second},
		{map[string]any{"op": "omp-chat-action", "action": "retry"}, 12 * time.Second},
		{map[string]any{"op": "omp-chat-new"}, 55 * time.Second},
		{map[string]any{"op": "forge-run"}, 35 * time.Second},
		{map[string]any{"op": "omp-chat", "chatId": "one"}, 12 * time.Second},
	} {
		if got := ryoniTimeout(call.op); got != call.want {
			t.Fatalf("%v: %v, want %v", call.op, got, call.want)
		}
	}
}

// A phone that lost a Ryoni right is told which one, before any handler runs: only the bots
// right keeps today's words, because that answer must not clear the phone's saved chats.
func TestRyoniGateReasons(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "reviews", "off", id)
	got := f.expect(403, token, "POST", "ryoni/review/abc", `{"decision":"once"}`)
	if !strings.Contains(got, `"code":"approvals"`) || !strings.Contains(got, "Turn on Ryoni approvals for this phone first.") {
		t.Fatal("gate refusal: " + got)
	}
	// With Ryoni itself off, a route that also needs approvals says Ryoni is off.
	f.command("allow", "reviews", "on", id)
	f.command("allow", "ryoni", "off", id)
	got = f.expect(403, token, "POST", "ryoni/review/abc", `{"decision":"once"}`)
	if !strings.Contains(got, `"code":"denied"`) || !strings.Contains(got, "Ryoni paused") {
		t.Fatal("gate refusal: " + got)
	}
	// A list of bots is not a Ryoni refusal, and neither is a downloads route.
	f.command("allow", "bots", "off")
	got = f.expect(403, token, "GET", "kit/bots", "")
	if strings.Contains(got, `"code"`) {
		t.Fatal("gate refusal: " + got)
	}
	f.command("allow", "downloads", "off")
	got = f.expect(403, token, "GET", "kit/downloads", "")
	if strings.Contains(got, `"code"`) || !strings.Contains(got, "Sharing is off for this feature") {
		t.Fatal("gate refusal: " + got)
	}
}
