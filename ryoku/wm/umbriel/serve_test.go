package main

import (
	"bytes"
	"encoding/json"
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
