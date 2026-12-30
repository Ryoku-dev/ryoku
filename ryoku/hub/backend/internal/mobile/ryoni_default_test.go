package mobile

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRyoniDefaultThread(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	if err := os.MkdirAll(filepath.Dir(ryoniSocket()), 0700); err != nil {
		t.Fatal(err)
	}
	sock, err := net.Listen("unix", ryoniSocket())
	if err != nil {
		t.Fatal(err)
	}
	var fallback atomic.Int32
	var uncertain atomic.Bool
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var op map[string]any
		if json.NewDecoder(r.Body).Decode(&op) != nil {
			t.Error("bad command")
			return
		}
		switch op["op"] {
		case "omp-chats":
			io.WriteString(w, `{"workspace":{}}`)
		case "harnesses":
			io.WriteString(w, `{"workspace":{},"defaultHarness":"omp","harnesses":[
        {"id":"omp","installed":true,"enabled":true},
        {"id":"claude","installed":true,"enabled":true,"signedIn":false,"models":[{"id":"ignore","provider":"test"}]},
        {"id":"opencode","installed":true,"enabled":true,"signedIn":true,"models":[{"id":"flint","provider":"open"}]}]}`)
		case "omp-chat-new":
			if op["cwd"] != nil || op["text"] != nil {
				t.Error("unrequested project or prompt", op)
			}
			if uncertain.Load() {
				w.WriteHeader(500)
				return
			}
			if op["harness"] == nil || op["harness"] == "omp" {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":"Connect a provider in Settings › OMP accounts."}`)
				return
			}
			fallback.Add(1)
			if op["harness"] != "opencode" || op["model"].(map[string]any)["id"] != "flint" {
				t.Error("wrong fallback", op)
			}
			io.WriteString(w, `{"workspace":{},"ompNewChat":{"id":"new","local":true,"model":{"name":"Flint"}}}`)
		default:
			t.Error("unexpected operation", op)
		}
	})}
	go server.Serve(sock)
	defer server.Close()
	const route = "ryoni/projects/local"
	prefs := filepath.Join(os.Getenv("XDG_STATE_HOME"), "ryoku", "ryoni-engine", "harnesses.json")
	if err := os.MkdirAll(filepath.Dir(prefs), 0700); err != nil {
		t.Fatal(err)
	}
	save := func(content string) {
		t.Helper()
		if err := os.WriteFile(prefs, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(`{"chats":{}}`)
	if !strings.Contains(f.expect(200, token, "POST", route, "{}"), "Flint") {
		t.Error("missing actual model")
	}
	key := kitID(hash(token), "new-thread", "omp\x00\x00")
	f.expect(409, token, "POST", route, `{"model":"`+key+`"}`)
	uncertain.Store(true)
	// The engine may have made the thread before its answer broke, so this is uncertain
	// rather than a failure the phone can simply repeat.
	if !strings.Contains(f.expect(409, token, "POST", route, "{}"), `"code":"uncertain"`) {
		t.Fatal("missing uncertain code")
	}
	uncertain.Store(false)
	save(`{"default":"omp","chats":{}}`)
	f.expect(409, token, "POST", route, "{}")
	save(`{"default":`)
	f.expect(409, token, "POST", route, "{}")
	if n := fallback.Load(); n != 1 {
		t.Fatalf("changed user model unexpectedly: %d", n)
	}
}

func TestRyoniEngineEffortsAreAlwaysAList(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	ryoniEngineWith(t, nil, func(raw map[string]any) (int, string) {
		if raw["op"] == "harnesses" {
			return 0, `{"workspace":{},"harnesses":[{"id":"omp","installed":true,"enabled":true,"signedIn":true}]}`
		}
		return 0, ""
	})
	got := f.expect(200, token, "GET", "ryoni/engines", "")
	if strings.Contains(got, `"efforts":null`) || !strings.Contains(got, `"efforts":[]`) {
		t.Fatalf("efforts must always be a list: %s", got)
	}
}
