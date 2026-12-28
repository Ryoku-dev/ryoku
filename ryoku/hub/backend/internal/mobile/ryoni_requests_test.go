package mobile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// drained returns the ops the engine was asked for since the last call, oldest first.
func drained(calls chan map[string]string) []map[string]string {
	out := []map[string]string{}
	for {
		select {
		case op := <-calls:
			out = append(out, op)
		default:
			return out
		}
	}
}

// restart answers the same folder with a fresh Service, as an update does.
func (f *fixture) restart() *httptest.Server {
	f.t.Helper()
	s := Service{
		CardTool: "ryoku-hub",
		Dir:      f.Dir,
		Write:    replaceFile,
		Look:     func() Look { return Look{Style: "fluent", Dark: true, Accent: "#abcdef"} },
		Output:   func(cmd *exec.Cmd, n int64) ([]byte, error) { return cmd.Output() },
	}
	server := httptest.NewTLSServer(s.handler())
	f.t.Cleanup(server.Close)
	return server
}

func ask(t *testing.T, server *httptest.Server, token, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, server.URL+"/v1/"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(data)
}

func (f *fixture) ledger() []requestEntry {
	f.t.Helper()
	data, err := os.ReadFile(f.requestPath())
	if err != nil {
		return nil
	}
	var list []requestEntry
	if json.Unmarshal(data, &list) != nil {
		f.t.Fatal("unreadable request ledger")
	}
	return list
}

func TestRyoniRequestIDSentOnce(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	other, otherID := f.pair()
	f.command("allow", "ryoni", "on", otherID)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, nil)
	rid := strings.Repeat("a", 32)
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key
	body := `{"action":"send","text":"once","request":"` + rid + `"}`

	first := f.expect(200, token, "POST", route, body)
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("the engine did not get the message: %v", got)
	}
	if again := f.expect(200, token, "POST", route, body); again != first {
		t.Fatalf("a retry answered differently: %q then %q", first, again)
	}
	if got := drained(calls); len(got) != 0 {
		t.Fatalf("a repeated request reached the engine again: %v", got)
	}
	list := f.ledger()
	if len(list) != 1 || list[0].Phone != id || list[0].State != "done" || list[0].Status != 200 || list[0].Body != first {
		t.Fatalf("ledger holds the wrong answer: %+v", list)
	}

	// The same id from another phone is another request.
	f.expect(200, other, "POST", "ryoni/threads/"+kitID(hash(other), "thread", "two"), body)
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("another phone's send was swallowed: %v", got)
	}

	// A new thread is guarded the same way.
	newRID := strings.Repeat("b", 32)
	thread := f.expect(200, token, "POST", "ryoni/projects/local", `{"request":"`+newRID+`"}`)
	if !strings.Contains(thread, "New") {
		t.Fatal(thread)
	}
	f.expect(200, token, "POST", "ryoni/projects/local", `{"request":"`+newRID+`"}`)
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-chat-new" {
		t.Fatalf("the thread was created twice: %v", got)
	}

	// A request without an id, or with a malformed one, is today's request.
	f.expect(200, token, "POST", route, `{"action":"send","text":"plain"}`)
	f.expect(400, token, "POST", route, `{"action":"send","text":"bad","request":"A3"}`)
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("%v", got)
	}

	f.command("revoke", id)
	for _, entry := range f.ledger() {
		if entry.Phone == id {
			t.Fatal("revoke left the ledger behind")
		}
	}
}

func TestRyoniRequestUncertain(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	mode := "ok"
	answer := func(op map[string]any) (int, string) {
		if op["op"] == "omp-send" || op["op"] == "omp-chat-new" {
			switch mode {
			case "broken":
				return 0, `{"workspace":`
			case "path":
				return 400, `{"error":"cannot read /home/ryoku/.secrets/token for this thread"}`
			case "plain":
				return 400, `{"error":"That thread is read only."}`
			}
		}
		return 0, ""
	}
	calls := make(chan map[string]string, 24)
	stop := ryoniEngineWith(t, calls, answer)
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key
	call := func(rid string) (int, string) {
		return f.call(token, "POST", route, `{"action":"send","text":"twice","request":"`+rid+`"}`)
	}

	// An answer that broke says the action may have run, and the entry stays so the
	// phone cannot send it again, even after the hub restarts.
	mode = "broken"
	rid := strings.Repeat("c", 32)
	code, got := call(rid)
	if code != 409 || !strings.Contains(got, `"code":"uncertain"`) || len(calls) != 1 {
		t.Fatalf("%d %s", code, got)
	}
	if again, _ := call(rid); again != 409 || len(calls) != 1 {
		t.Fatal("an uncertain action was sent again")
	}
	if list := f.ledger(); len(list) != 1 || list[0].State != "started" {
		t.Fatalf("ledger lost the running request: %+v", list)
	}
	after := f.restart()
	if status, _ := ask(t, after, token, "POST", route, `{"action":"send","text":"twice","request":"`+rid+`"}`); status != 409 {
		t.Fatalf("a restarted hub sent it again: %d", status)
	}
	if len(calls) != 1 {
		t.Fatal("the restarted hub asked the engine again")
	}

	// A request the engine never got is offline, and is forgotten so the phone may send
	// it again. Once the engine is back the same id runs once.
	stop()
	mode = "ok"
	down := strings.Repeat("d", 32)
	code, got = call(down)
	if code != 503 || !strings.Contains(got, `"code":"offline"`) {
		t.Fatalf("%d %s", code, got)
	}
	if len(f.ledger()) != 1 {
		t.Fatal("a request that never arrived stayed in the ledger")
	}
	calls2 := make(chan map[string]string, 24)
	up := ryoniEngineWith(t, calls2, answer)
	defer up()
	f.expect(200, token, "POST", route, `{"action":"send","text":"twice","request":"`+down+`"}`)
	if n := len(calls2); n != 1 {
		t.Fatalf("engine calls after the outage: %d", n)
	}

	// The engine's own refusal reaches the phone, unless it names a path. It says no for good,
	// so the phone must not ask again the way it does for a service that is only busy.
	plain := strings.Repeat("e", 32)
	mode = "plain"
	code, got = call(plain)
	if code != 409 || !strings.Contains(got, "That thread is read only.") || strings.Contains(got, `"code"`) {
		t.Fatalf("%d %s", code, got)
	}
	secrets := strings.Repeat("f", 32)
	mode = "path"
	code, got = call(secrets)
	if code != 409 || strings.Contains(got, "/home/") || strings.Contains(got, "ryoku") {
		t.Fatalf("an engine path reached the phone: %d %q", code, got)
	}
	if !strings.Contains(got, "Ryoni didn’t accept that") || len(f.ledger()) != 2 {
		t.Fatalf("refused requests must not be kept: %+v", f.ledger())
	}
}

// A retry sent while the first attempt is still at the engine is not a clash. The phone gets
// that answer when it comes, and the action runs once.
func TestRyoniRequestWaits(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	calls := make(chan map[string]string, 24)
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	answer := func(op map[string]any) (int, string) {
		if op["op"] == "omp-send" {
			<-hold
		}
		return 0, ""
	}
	ryoniEngineWith(t, calls, answer)
	route := "ryoni/threads/" + kitID(hash(token), "thread", "two")
	body := `{"action":"send","text":"hold","request":"` + strings.Repeat("d", 32) + `"}`
	type reply struct {
		code int
		text string
	}
	done := make(chan reply, 2)
	go func() {
		code, text := f.call(token, "POST", route, body)
		done <- reply{code, text}
	}()
	go func() {
		code, text := f.call(token, "POST", route, body)
		done <- reply{code, text}
	}()
	// Both are waiting on one engine call, so neither has answered yet.
	for f.ledger() == nil {
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case got := <-done:
		t.Fatalf("a request answered while the engine still worked: %d %s", got.code, got.text)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	first, second := <-done, <-done
	if first.code != 200 || second.code != 200 || first.text != second.text {
		t.Fatalf("%d %s then %d %s", first.code, first.text, second.code, second.text)
	}
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("the engine got the message more than once: %v", got)
	}

	// A request left started by a bridge that died is the one that stays unknown.
	dead := strings.Repeat("e", 32)
	if err := os.WriteFile(f.requestPath(), []byte(`[{"phone":"`+id+`","request":"`+dead+
		`","at":1,"state":"started"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if code, text := f.call(token, "POST", route, `{"action":"send","text":"dead","request":"`+dead+`"}`); code != 409 ||
		!strings.Contains(text, `"code":"uncertain"`) {
		t.Fatalf("%d %s", code, text)
	}
	if got := drained(calls); len(got) != 0 {
		t.Fatalf("a request nobody runs was sent again: %v", got)
	}
}

// disconnect sends a request and hangs up while the engine still works, as a phone does when
// the tunnel drops on a train. It fails the test if the request finished before the hang-up.
func (f *fixture) disconnect(token, method, path, body string) {
	f.t.Helper()
	req, err := http.NewRequest(method, f.server.URL+"/v1/"+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	res, err := f.server.Client().Do(req)
	if err == nil {
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		f.t.Fatal("the request answered before the connection dropped")
	}
}

// waiting returns the ledger row for a request once it reaches the wanted state.
func (f *fixture) waiting(request, state string) requestEntry {
	f.t.Helper()
	for {
		for _, entry := range f.ledger() {
			if entry.ID == request && entry.State == state {
				return entry
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A phone that loses its connection while Ryoni works must not lose the action: the engine
// finishes it, the ledger keeps the answer, and the retry after the tunnel sends it once.
func TestRyoniRequestDropped(t *testing.T) {
	f, _ := kitFixture(t)
	token, _ := f.pair()
	gates := map[string]chan struct{}{"omp-send": make(chan struct{}), "omp-chat-new": make(chan struct{})}
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if gate, open := gates[op["op"].(string)]; open {
			<-gate
		}
		return 0, ""
	})
	send := "ryoni/threads/" + kitID(hash(token), "thread", "two")
	rid := strings.Repeat("a", 32)
	body := `{"action":"send","text":"train","request":"` + rid + `"}`
	f.disconnect(token, "POST", send, body)
	f.waiting(rid, "started")
	close(gates["omp-send"])
	done := f.waiting(rid, "done")
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("the dropped send reached the engine: %v", got)
	}
	got, text := f.call(token, "POST", send, body)
	if got != done.Status || text != done.Body {
		t.Fatalf("the retry: %d %s, ledger holds %d %s", got, text, done.Status, done.Body)
	}
	if len(drained(calls)) != 0 {
		t.Fatal("the retry sent the message again")
	}

	// A thread the dropped request created is not created twice either: the retry reads the
	// same thread back.
	newRID := strings.Repeat("b", 32)
	fresh := `{"request":"` + newRID + `"}`
	f.disconnect(token, "POST", "ryoni/projects/local", fresh)
	f.waiting(newRID, "started")
	close(gates["omp-chat-new"])
	kept := f.waiting(newRID, "done")
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-chat-new" {
		t.Fatalf("the dropped new thread reached the engine: %v", got)
	}
	got, text = f.call(token, "POST", "ryoni/projects/local", fresh)
	if got != 200 || text != kept.Body || !strings.Contains(text, kitID(hash(token), "thread", "new")) {
		t.Fatalf("the retry: %d %s, ledger holds %s", got, text, kept.Body)
	}
	if len(drained(calls)) != 0 {
		t.Fatal("the retry made a second thread")
	}
}

// A repeat that waited for a first try which came to nothing must not be told an action is
// unclear: nothing happened, so it hears that Ryoni is not there and may ask again.
func TestRyoniRequestComesToNothing(t *testing.T) {
	f, _ := kitFixture(t)
	token, _ := f.pair()
	calls := make(chan map[string]string, 12)
	// The engine holds the first send, then refuses it. The ledger forgets a refusal, because
	// the thread never got the message.
	flip := make(chan struct{})
	ryoniEngineWith(t, calls, func(op map[string]any) (int, string) {
		if op["op"] == "omp-send" {
			<-flip
			return 400, `{"error":"That thread is read only."}`
		}
		return 0, ""
	})
	route := "ryoni/threads/" + kitID(hash(token), "thread", "two")
	rid := strings.Repeat("c", 32)
	body := `{"action":"send","text":"gone","request":"` + rid + `"}`
	type reply struct {
		code int
		text string
	}
	done := make(chan reply, 2)
	go func() {
		code, text := f.call(token, "POST", route, body)
		done <- reply{code, text}
	}()
	f.waiting(rid, "started")
	go func() {
		code, text := f.call(token, "POST", route, body)
		done <- reply{code, text}
	}()
	// The repeat only has to reach its wait, and the first try stays at the engine until it does.
	time.Sleep(200 * time.Millisecond)
	close(flip)
	// Which of the two answers first is up to the scheduler: the repeat wakes the moment the
	// first attempt lets go, so read both and check them by what they say.
	var refusal, again *reply
	for i := 0; i < 2; i++ {
		got := <-done
		switch got.code {
		case 409:
			refusal = &got
		case 503:
			again = &got
		}
	}
	if refusal == nil || !strings.Contains(refusal.text, "That thread is read only.") {
		t.Fatal("the refused send did not answer with the engine's own sentence")
	}
	if again == nil || !strings.Contains(again.text, ryoniUnavailable) || !strings.Contains(again.text, `"code":"offline"`) {
		t.Fatal("the repeat was not told Ryoni is unavailable")
	}
	if list := f.ledger(); len(list) != 0 {
		t.Fatalf("the refused request stayed in the ledger: %+v", list)
	}
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("engine calls: %v", got)
	}
}

// A ledger that cannot be read is not an empty one. The first request after the damage may be
// the one that already ran, so it is refused as uncertain and the ledger is rewritten with
// just that row; a phone sends one thing at a time, so that is the repeat worth catching.
func TestRyoniRequestLedgerDamaged(t *testing.T) {
	for _, damage := range []struct{ name, data string }{
		{"half a file", `{"phone":[`},
		{"no bytes", ""},
	} {
		t.Run(damage.name, func(t *testing.T) {
			f, _ := kitFixture(t)
			token, id := f.pair()
			calls := make(chan map[string]string, 24)
			ryoniEngineWith(t, calls, nil)
			if err := os.WriteFile(f.requestPath(), []byte(damage.data), 0600); err != nil {
				t.Fatal(err)
			}
			route := "ryoni/threads/" + kitID(hash(token), "thread", "two")
			rid := strings.Repeat("a", 32)
			body := `{"action":"send","text":"twice","request":"` + rid + `"}`
			for i := 1; i <= 2; i++ {
				code, text := f.call(token, "POST", route, body)
				if code != 409 || !strings.Contains(text, `"code":"uncertain"`) {
					t.Fatalf("ask %d after the damage: %d %s", i, code, text)
				}
			}
			if got := drained(calls); len(got) != 0 {
				t.Fatalf("a request nobody can place reached the engine: %v", got)
			}
			if list := f.ledger(); len(list) != 1 || list[0].Phone != id || list[0].ID != rid || list[0].State != "started" {
				t.Fatalf("the damage left the ledger as it was: %+v", list)
			}
			// The ledger holds this request now, so the next one runs as usual.
			f.expect(200, token, "POST", route, `{"action":"send","text":"next","request":"`+strings.Repeat("b", 32)+`"}`)
			if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
				t.Fatalf("the request after the damage: %v", got)
			}
		})
	}
}

// A ledger that is there but cannot be read at all is not a place to write either: the phone
// hears that the hub is offline, the engine never moves, and nothing is saved over the file.
func TestRyoniRequestLedgerUnreadable(t *testing.T) {
	f, _ := kitFixture(t)
	token, _ := f.pair()
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, nil)
	// A folder where the file belongs. Making it unreadable with chmod would not stop root.
	if err := os.Mkdir(f.requestPath(), 0700); err != nil {
		t.Fatal(err)
	}
	route := "ryoni/threads/" + kitID(hash(token), "thread", "two")
	code, text := f.call(token, "POST", route, `{"action":"send","text":"held","request":"`+strings.Repeat("a", 32)+`"}`)
	if code != 503 || !strings.Contains(text, `"code":"offline"`) {
		t.Fatalf("%d %s", code, text)
	}
	if got := drained(calls); len(got) != 0 {
		t.Fatalf("the engine ran while the ledger could not be read: %v", got)
	}
	if info, err := os.Stat(f.requestPath()); err != nil || !info.IsDir() {
		t.Fatalf("something was written over the ledger: %v", err)
	}
}

// Revoking a phone forgets its rows, but not a ledger it could not read: emptying it would
// make a request that ran look like one that never did.
func TestRyoniRequestLedgerStaysAfterRevoke(t *testing.T) {
	f, _ := kitFixture(t)
	_, id := f.pair()
	const damage = `{"phone":[`
	if err := os.WriteFile(f.requestPath(), []byte(damage), 0600); err != nil {
		t.Fatal(err)
	}
	f.command("revoke", id)
	if data, err := os.ReadFile(f.requestPath()); err != nil || string(data) != damage {
		t.Fatalf("revoke rewrote a ledger it could not read: %q %v", data, err)
	}
}

// An answer closes the row that asked for it, but a closing does not write over a ledger it
// could not read: the rows it cannot see are rows it must not erase.
func TestRyoniRequestLedgerStaysAfterEnd(t *testing.T) {
	f, _ := kitFixture(t)
	_, id := f.pair()
	const damage = `{"phone":[`
	if err := os.WriteFile(f.requestPath(), []byte(damage), 0600); err != nil {
		t.Fatal(err)
	}
	f.endRequest(id, strings.Repeat("a", 32), 200, "{}")
	if data, err := os.ReadFile(f.requestPath()); err != nil || string(data) != damage {
		t.Fatalf("an answer was written over a ledger it could not read: %q %v", data, err)
	}
}

// With no ledger there is nothing that could have run before, so the request goes through.
func TestRyoniRequestLedgerMissing(t *testing.T) {
	f, _ := kitFixture(t)
	token, _ := f.pair()
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, nil)
	route := "ryoni/threads/" + kitID(hash(token), "thread", "two")
	f.expect(200, token, "POST", route, `{"action":"send","text":"first","request":"`+strings.Repeat("a", 32)+`"}`)
	if got := drained(calls); len(got) != 1 || got[0]["op"] != "omp-send" {
		t.Fatalf("%v", got)
	}
}
