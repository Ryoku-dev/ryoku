package gate

import (
	"bytes"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

// bigAnswer is the size of the answer that must pass without being held.
const bigAnswer = 64 << 20

// maxStopped bounds what a client may read of an answer its codec stops at
// the 16 MiB a part may hold: that part's events, framed.
const maxStopped = 40 << 20

// heapGrowth is the live heap above base, after a collection.
func heapGrowth(base uint64) int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) - int64(base)
}

// TestBigStreamedAnswerIsNotHeld: a 64 MiB streamed answer, routed in the
// client's own protocol, translated, or passed through, reaches the client
// whole while the live heap stays far under its size, so no part of the way
// holds the answer.
func TestBigStreamedAnswerIsNotHeld(t *testing.T) {
	if testing.Short() {
		t.Skip("moves 64 MiB four times")
	}
	e := newEnv(t, nil)
	e.up.mu.Lock()
	e.up.big = bigAnswer
	e.up.mu.Unlock()
	host := newNativeHost(t, e)
	host.mu.Lock()
	host.big = bigAnswer
	host.mu.Unlock()
	routed := e.token("generic", false, map[string]string{"*": "up-chat/m1"})
	passing := e.token("claude", true, map[string]string{"*": mapNative})
	cases := []struct {
		name, path, end string
		header          map[string]string
		body            string
		// stopped is an answer its codec ends with an error at its cap on
		// what one answer part may hold, instead of passing it whole
		stopped bool
	}{
		{"chat in its own protocol", pathChat, "[DONE]", map[string]string{"Authorization": "Bearer " + routed}, requestBody("chat", "up-chat/m1", true, false), false},
		{"translated to Anthropic Messages", pathMessages, "message_stop", map[string]string{"X-Api-Key": routed, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", "up-chat/m1", true, false), false},
		{"translated to OpenAI Responses", pathResponses, "more than the Gate accepts", map[string]string{"Authorization": "Bearer " + routed}, requestBody("responses", "up-chat/m1", true, false), true},
		{"passed through", "/s/" + passing + pathMessages, "message_stop", map[string]string{"Authorization": "Bearer " + harnessCredential, "Anthropic-Version": "2023-06-01"}, requestBody("anthropic", "claude-opus-4-5", true, false), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runtime.GC()
			var base runtime.MemStats
			runtime.ReadMemStats(&base)
			resp := e.post(tc.path, tc.header, tc.body)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d: %s", resp.StatusCode, readBody(t, resp))
			}
			// read half, then look at the heap while the rest is on its way
			buf := make([]byte, 64<<10)
			var tail []byte
			var runs, read int64
			run := []byte("z012345abc")
			take := func(b []byte) {
				// runs are counted across reads, keeping the bytes a run
				// may start in
				joined := append(tail[max(0, len(tail)-len(run)+1):], b...)
				runs += int64(bytes.Count(joined, run))
				read += int64(len(b))
				tail = append(tail, b...)
				if len(tail) > 1<<20 {
					tail = append([]byte(nil), tail[len(tail)-1<<20:]...)
				}
			}
			ended := false
			for read < bigAnswer/2 && !ended {
				n, err := resp.Body.Read(buf)
				take(buf[:n])
				if err == io.EOF {
					ended = true
				} else if err != nil {
					t.Fatal(err)
				}
			}
			if tc.stopped {
				if !ended || read > maxStopped || !strings.Contains(string(tail), tc.end) {
					t.Fatalf("an answer over its codec's cap was not stopped: %d bytes, ending %q", read, string(tail[max(0, len(tail)-300):]))
				}
				return
			}
			if ended {
				t.Fatalf("the answer ended after %d bytes", read)
			}
			if grew := heapGrowth(base.HeapAlloc); grew > bigAnswer/8 {
				t.Fatalf("half way through a %d byte answer the heap holds %d bytes more; it is being held, not streamed", bigAnswer, grew)
			}
			for {
				n, err := resp.Body.Read(buf)
				take(buf[:n])
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			// every piece repeats the run 1024 times; pieces lie back to
			// back, so one more run spans each join
			if want := int64(bigAnswer / len(bigPiece) * 1024); runs < want-int64(bigAnswer/len(bigPiece)) || !strings.Contains(string(tail), tc.end) {
				t.Fatalf("the answer arrived with %d of %d runs, ending %q", runs, want, string(tail[max(0, len(tail)-200):]))
			}
		})
	}
}
