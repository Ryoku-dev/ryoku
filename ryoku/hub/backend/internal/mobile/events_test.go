package mobile

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSelectionEvents(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	streams := make(chan net.Conn, 4)
	f.Shell = func() (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			cmd, _ := bufio.NewReader(server).ReadString('\n')
			if cmd == "subscribe clipboard\n" {
				fmt.Fprintln(server, `{"entries":[{"id":92,"at":1234,"preview":"not for the phone"}]}`)
				streams <- server
				return
			}
			defer server.Close()
			if cmd != "lock status\n" {
				t.Errorf("unexpected shell request %q", cmd)
			}
			fmt.Fprintln(server, "unlocked")
		}()
		return client, nil
	}
	f.server.Close()
	f.server = httptest.NewTLSServer(f.handler())
	t.Cleanup(f.server.Close)
	next := func() net.Conn {
		select {
		case conn := <-streams:
			return conn
		case <-time.After(2 * time.Second):
			t.Fatal("missing clipboard subscription")
			return nil
		}
	}
	poll := func(prev string) activity {
		code, data := f.request(token, "GET", "events", nil, map[string]string{"X-Ryoku-Clipboard": "1", "X-Ryoku-Revision": prev})
		var event activity
		if code != 200 || json.Unmarshal([]byte(data), &event) != nil || strings.Contains(data, "not for the phone") {
			t.Errorf("invalid selection response (%d)", code)
		}
		return event
	}
	if strings.Contains(f.expect(200, token, "GET", "events", ""), "clipRevision") || len(streams) != 0 {
		t.Fatal("read selection without opt-in")
	}
	initial := poll("")
	next().Close()
	if !initial.Clipboard || !initial.Unlocked || !validID(initial.ClipRevision) || !validID(initial.Revision) {
		t.Fatal("invalid initial revision")
	}
	changed := make(chan activity, 1)
	go func() { changed <- poll(initial.Revision) }()
	conn := next()
	defer conn.Close()
	if !f.connected(id) || f.command("status")["devices"].([]any)[0].(map[string]any)["active"] != true {
		t.Fatal("phone not shown as connected")
	}
	fmt.Fprintln(conn, `{"entries":[{"id":92,"at":5678,"preview":"not for the phone"}]}`)
	select {
	case change := <-changed:
		if !validID(change.ClipRevision) || initial.ClipRevision == change.ClipRevision || initial.Revision == change.Revision {
			t.Fatal("copy did not wake phone")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no response to selection")
	}
	f.command("allow", "clipboard", "off")
	if event := poll(""); event.ClipRevision != "" || event.Clipboard || len(streams) != 0 {
		t.Fatal("selection watched while disabled")
	}
}

func TestEventRevocation(t *testing.T) {
	f := setup(t)
	token, id := f.pair()
	var event activity
	if json.Unmarshal([]byte(f.expect(200, token, "GET", "events", "")), &event) != nil || !validID(event.Revision) {
		t.Fatal("invalid events response")
	}
	response := make(chan int, 1)
	go func() {
		code, _ := f.request(token, "GET", "events", nil, map[string]string{"X-Ryoku-Revision": event.Revision})
		response <- code
	}()
	deadline := time.Now().Add(time.Second)
	for !f.connected(id) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !f.connected(id) {
		t.Fatal("no waiting subscription")
	}
	f.command("revoke", id)
	select {
	case code := <-response:
		if code != 401 {
			t.Fatalf("revoked phone received %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("long poll outlived revocation")
	}
}
