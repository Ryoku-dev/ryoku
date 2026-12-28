package mobile

import (
	"strings"
	"testing"
)

func TestRyoniBusySendBecomesAQueueOffer(t *testing.T) {
	f, _ := kitFixture(t)
	token, id := f.pair()
	f.command("allow", "ryoni", "on", id)
	calls := make(chan map[string]string, 24)
	ryoniEngineWith(t, calls, func(raw map[string]any) (int, string) {
		switch raw["op"] {
		case "omp-send":
			return 400, `{"error":"Ryoni is already working in this conversation."}`
		case "omp-chat-activity":
			return 0, `{"workspace":{},"ompChatActivity":{"two":{"working":true}}}`
		}
		return 0, ""
	})
	key := kitID(hash(token), "thread", "two")
	route := "ryoni/threads/" + key
	body := `{"action":"send","text":"next step","request":"` + strings.Repeat("b", 32) + `"}`
	got := f.expect(409, token, "POST", route, body)
	if !strings.Contains(got, "already working in this conversation") || !strings.Contains(got, "busy") {
		t.Fatalf("busy was not passed on: %s", got)
	}
	// The refusal leaves no row behind, so the phone may offer the same text again.
	if len(f.ledger()) != 0 {
		t.Fatalf("a refusal stayed in the ledger: %+v", f.ledger())
	}
	f.expect(409, token, "POST", route, body)
	if got := counted(calls, "omp-send"); got != 2 {
		t.Fatalf("the second send ran %d times; a kept row would replay", got)
	}
	// The same text as a queue is another call the engine takes.
	queue := `{"action":"queue","text":"next step","request":"` + strings.Repeat("a", 32) + `"}`
	f.expect(200, token, "POST", route, queue)
	if got := counted(calls, "omp-chat-queue"); got != 1 {
		t.Fatalf("the queue ran %d times", got)
	}
	// Busy is what the engine says about that thread, not what the words look like:
	// the same refusal on a thread that is idle stays a plain failure.
	busy := "ryoni/threads/" + kitID(hash(token), "thread", "secret-id")
	got = f.expect(409, token, "POST", busy, `{"action":"send","text":"later","request":"`+strings.Repeat("e", 32)+`"}`)
	if strings.Contains(got, "busy") {
		t.Fatalf("an idle thread was called busy: %s", got)
	}
}

// counted says how often the engine was asked for one op.
func counted(calls chan map[string]string, want string) int {
	got := 0
	for _, op := range drained(calls) {
		if op["op"] == want {
			got++
		}
	}
	return got
}
