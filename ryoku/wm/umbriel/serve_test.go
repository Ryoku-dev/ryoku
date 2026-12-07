package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
)

// serve keeps the provider warm for the shell daemon, so act and caps must
// answer in request order and every other verb must be refused rather than
// silently run in the wrong process.
func TestServeAnswersActAndCapsInOrder(t *testing.T) {
	old := request
	request = func(req any) (json.RawMessage, error) {
		body, _ := json.Marshal(req)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		if m["cmd"] == "msg" {
			return json.RawMessage(`null`), nil
		}
		return json.RawMessage(`[]`), nil
	}
	defer func() { request = old }()

	in := strings.NewReader(`{"id":1,"argv":["caps"]}` + "\n" +
		`{"id":2,"argv":["act","window.close","abc"]}` + "\n" +
		`{"id":3,"argv":["watch"]}` + "\n")
	var out bytes.Buffer
	if err := runServe(in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d replies, want 3:\n%s", len(lines), out.String())
	}
	var reply struct {
		ID  uint64 `json:"id"`
		OK  bool   `json:"ok"`
		Err string `json:"err"`
	}
	for i, want := range []struct {
		id uint64
		ok bool
	}{{1, true}, {2, true}, {3, false}} {
		if err := json.Unmarshal([]byte(lines[i]), &reply); err != nil {
			t.Fatal(err)
		}
		if reply.ID != want.id || reply.OK != want.ok {
			t.Fatalf("reply %d = %+v, want id %d ok %v", i, reply, want.id, want.ok)
		}
	}
}

func TestServeRediscoversSocketAfterTransportFailure(t *testing.T) {
	runtimeDir := t.TempDir()
	oldPath := filepath.Join(runtimeDir, "umbriel-old.sock")
	oldListener, err := net.Listen("unix", oldPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = oldListener.Close() })
	t.Setenv("UMBRIEL_SOCKET", oldPath)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	oldRequests := make(chan string, 1)
	go serveOne(oldListener, oldRequests, "{\"ok\":null}\n")

	input, inputWriter := io.Pipe()
	outputReader, output := io.Pipe()
	t.Cleanup(func() {
		_ = inputWriter.Close()
		_ = outputReader.Close()
		_ = output.Close()
	})
	oldStdout := stdout
	stdout = bufio.NewWriter(io.Discard)
	t.Cleanup(func() { stdout = oldStdout })
	serveDone := make(chan error, 1)
	go func() { serveDone <- runServe(input, output) }()
	replies := bufio.NewReader(outputReader)
	send := func(id uint64) struct {
		ID  uint64 `json:"id"`
		OK  bool   `json:"ok"`
		Err string `json:"err"`
	} {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"id": id, "argv": []string{"act", "window.close", "abc"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := inputWriter.Write(append(body, '\n')); err != nil {
			t.Fatal(err)
		}
		line, err := replies.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			ID  uint64 `json:"id"`
			OK  bool   `json:"ok"`
			Err string `json:"err"`
		}
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}

	if reply := send(1); reply.ID != 1 || !reply.OK {
		t.Fatalf("first reply = %+v, want success", reply)
	}
	<-oldRequests
	if err := oldListener.Close(); err != nil {
		t.Fatal(err)
	}

	newPath := filepath.Join(runtimeDir, "umbriel-new.sock")
	newListener, err := net.Listen("unix", newPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = newListener.Close() })
	newRequests := make(chan string, 1)
	go serveOne(newListener, newRequests, "{\"ok\":null}\n")

	if reply := send(2); reply.ID != 2 || reply.OK || !strings.Contains(reply.Err, "connect") {
		t.Fatalf("stale-socket reply = %+v, want a transport error", reply)
	}
	if reply := send(3); reply.ID != 3 || !reply.OK {
		t.Fatalf("recovered reply = %+v, want success on the replacement socket", reply)
	}
	<-newRequests
	_ = inputWriter.Close()
	if err := <-serveDone; err != nil {
		t.Fatalf("serve: %v", err)
	}
}
