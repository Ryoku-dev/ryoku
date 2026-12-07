package chat

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

// endless is a provider that never stops sending: a head, then body
// repeated without end. Every mebibyte it measures the live heap, so a
// test can tell what the reader held.
type endless struct {
	head, body []byte
	sent, next int
	peak       uint64
	base       uint64
	limit      int
}

func newEndless(head, body string, limit int) *endless {
	e := &endless{head: []byte(head), body: []byte(body), limit: limit, next: 1 << 20}
	e.base = liveHeap()
	return e
}

func liveHeap() uint64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}

func (e *endless) Read(p []byte) (int, error) {
	if e.sent >= e.next {
		if live := liveHeap(); live > e.base && live-e.base > e.peak {
			e.peak = live - e.base
		}
		e.next += 1 << 20
	}
	if e.sent > e.limit {
		// far past every bound: a reader still asking holds nothing back
		return 0, io.EOF
	}
	n := 0
	for n < len(p) {
		source := e.body
		offset := e.sent - len(e.head)
		if e.sent < len(e.head) {
			source, offset = e.head, e.sent
		} else {
			offset %= len(e.body)
		}
		copied := copy(p[n:], source[offset:])
		n += copied
		e.sent += copied
	}
	return n, nil
}

func (e *endless) Close() error { return nil }

// drain reads a stream to its end and returns how it ended.
func drain(stream llm.Stream) error {
	defer stream.Close()
	for {
		if _, err := stream.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func TestEndlessProviderStreamsStopAtTheirBounds(t *testing.T) {
	args := strings.Repeat("x", 64<<10)
	cases := map[string]struct {
		head, body string
		bound      int
	}{
		"an endless line":                    {"data: ", "x", maxLine},
		"data lines without a blank line":    {"", "data: " + strings.Repeat("x", 1<<10) + "\n", maxEvent},
		"comment lines without a blank line": {"", ": " + strings.Repeat("x", 1<<10) + "\n", maxEvent},
		"endless tool call arguments": {
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":\"read\",\"arguments\":\"\"}}]}}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"" + args + "\"}}]}}]}\n\n",
			maxArguments,
		},
	}
	requests := map[string]llm.Request{
		"translated":    {Tools: []llm.Tool{{Name: "read"}}},
		"same protocol": {Tools: []llm.Tool{{Name: "read"}}, Origin: &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}},
	}
	for name, tc := range cases {
		for mode, req := range requests {
			t.Run(name+"/"+mode, func(t *testing.T) {
				provider := newEndless(tc.head, tc.body, 8*tc.bound)
				err := drain(testCodec().Stream(&http.Response{Body: provider}, req, nativeTarget))
				var problem *proto.Problem
				if !errors.As(err, &problem) || problem.Code != proto.CodeUpstream || !strings.HasSuffix(problem.Message, ".") {
					t.Fatalf("the stream ended with %v", err)
				}
				if provider.sent > 2*tc.bound {
					t.Fatalf("the reader took %d bytes before it stopped", provider.sent)
				}
				if provider.peak >= uint64(2*tc.bound) {
					t.Fatalf("the reader held %d bytes, the bound is %d", provider.peak, tc.bound)
				}
			})
		}
	}
}

func TestEndlessTextDialectCallIsReleasedAsText(t *testing.T) {
	head := "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"<tool_call>{\\\"name\\\":\\\"read\\\",\\\"arguments\\\":{\\\"path\\\":\\\"\"}}]}\n\n"
	body := "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"" + strings.Repeat("x", 64<<10) + "\"}}]}\n\n"
	provider := newEndless(head, body, 3*maxEvent)
	target := proto.Target{Abilities: proto.Abilities{ToolDialect: textcalls.Hermes}}
	stream := testCodec().Stream(&http.Response{Body: provider}, llm.Request{Tools: []llm.Tool{{Name: "read"}}}, target)
	defer stream.Close()
	text := 0
	for {
		delta, err := stream.Next()
		if err != nil {
			break
		}
		if delta.ToolStart != nil || len(delta.ToolCalls) > 0 {
			t.Fatalf("an unclosed call was started: %#v", delta)
		}
		text += len(delta.Text)
	}
	if text < maxEvent || provider.peak >= 2*maxEvent {
		t.Fatalf("released %d bytes as text while holding up to %d", text, provider.peak)
	}
}

func TestALargeLegitimateEventStillPasses(t *testing.T) {
	text := strings.Repeat("y", 4<<20)
	body := sse(`{"choices":[{"index":0,"delta":{"content":"`+text+`"},"finish_reason":"stop"}]}`, `[DONE]`)
	for mode, req := range map[string]llm.Request{"translated": {}, "same protocol": {Origin: &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}}} {
		deltas, err := collect(t, testCodec().Stream(response(body), req, nativeTarget))
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		got := 0
		for _, delta := range deltas {
			got += len(delta.Text)
		}
		if got != len(text) {
			t.Fatalf("%s: %d bytes of text, want %d", mode, got, len(text))
		}
	}
	args := `{"content":"` + strings.Repeat("z", 4<<20) + `"}`
	call := sse(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"write","arguments":`+string(marshal(args))+`}}]},"finish_reason":"tool_calls"}]}`, `[DONE]`)
	deltas, err := collect(t, testCodec().Stream(response(call), llm.Request{}, nativeTarget))
	if err != nil || len(deltas[len(deltas)-1].ToolCalls) != 1 || deltas[len(deltas)-1].ToolCalls[0].Arguments != args {
		t.Fatalf("a 4 MiB tool call: %v", err)
	}
}

func TestWholeBodyFromAServerThatIgnoredStreamIsBounded(t *testing.T) {
	// short lines, so only the bound on a whole answer can stop it
	provider := newEndless("{\"choices\":[{\"index\":0,\"message\":{\"content\":\"\n", strings.Repeat("x", 1023)+"\n", 4*maxEvent)
	err := drain(testCodec().Stream(&http.Response{Body: provider}, llm.Request{}, nativeTarget))
	var problem *proto.Problem
	if !errors.As(err, &problem) || problem.Code != proto.CodeUpstream || provider.peak >= 2*maxEvent {
		t.Fatalf("ended with %v holding %d", err, provider.peak)
	}
}

func TestObserveStopsWatchingButNeverTheRelay(t *testing.T) {
	for name, tc := range map[string]struct {
		stream bool
		piece  string
	}{
		"an endless line":   {true, "data: " + strings.Repeat("x", 64<<10)},
		"an endless answer": {false, strings.Repeat("x", 64<<10)},
	} {
		t.Run(name, func(t *testing.T) {
			observer := testCodec().Observe(tc.stream)
			base := liveHeap()
			var peak uint64
			for written := 0; written < 2*maxEvent; written += len(tc.piece) {
				if n, err := observer.Write([]byte(tc.piece)); n != len(tc.piece) || err != nil {
					t.Fatalf("Write = %d, %v", n, err)
				}
				if written%(1<<20) == 0 {
					if live := liveHeap(); live > base && live-base > peak {
						peak = live - base
					}
				}
			}
			bound := uint64(maxLine)
			if !tc.stream {
				bound = maxEvent
			}
			if peak >= 2*bound {
				t.Fatalf("the watcher held %d bytes", peak)
			}
			late := "\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":1}}\n"
			_, _ = observer.Write([]byte(late))
			if final := observer.Final(); final.Usage.Input != 0 || !final.Usage.Estimated {
				t.Fatalf("a stopped watcher kept reading: %#v", final)
			}
		})
	}
}

func TestResponderBoundsAWholeAnswer(t *testing.T) {
	in := decodeOK(t, nil, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	responder := testCodec().Responder(httptest.NewRecorder(), in)
	piece := strings.Repeat("x", 1<<20)
	var err error
	for i := 0; i <= maxEvent/len(piece) && err == nil; i++ {
		err = responder.Delta(llm.Delta{Text: piece})
	}
	var problem *proto.Problem
	if !errors.As(err, &problem) || problem.Code != proto.CodeUpstream {
		t.Fatalf("a whole answer past the bound ended with %v", err)
	}

	streaming := testCodec().Responder(httptest.NewRecorder(), decodeOK(t, nil, `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	for i := 0; i <= maxEvent/len(piece); i++ {
		if err := streaming.Delta(llm.Delta{Text: piece}); err != nil {
			t.Fatalf("a streamed answer keeps no text, so its length is no bound: %v", err)
		}
	}
	call := strings.Repeat("a", 9<<20)
	_ = streaming.Delta(llm.Delta{ToolStart: &llm.ToolCall{ID: "c", Name: "write"}})
	_ = streaming.Delta(llm.Delta{ToolArgs: &llm.ToolArgDelta{ID: "c", Name: "write", Fragment: call}})
	if err := streaming.Delta(llm.Delta{ToolCalls: []llm.ToolCall{{ID: "c", Name: "write", Arguments: call}}}); err != nil {
		t.Fatalf("a 9 MiB call counted twice: %v", err)
	}
}

// peakDuring runs f and returns the most the heap in use grew while it ran,
// sampled often with collection kept eager, so transient copies show.
func peakDuring(f func()) uint64 {
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	stop := make(chan struct{})
	done := make(chan uint64)
	go func() {
		var peak uint64
		for {
			var now runtime.MemStats
			runtime.ReadMemStats(&now)
			if now.HeapInuse > base.HeapInuse && now.HeapInuse-base.HeapInuse > peak {
				peak = now.HeapInuse - base.HeapInuse
			}
			select {
			case <-stop:
				done <- peak
				return
			case <-time.After(50 * time.Microsecond):
			}
		}
	}()
	f()
	close(stop)
	return <-done
}

func TestEmptyDataLinesCostNoMoreThanTheirBytes(t *testing.T) {
	line := "data:\n"
	for name, tc := range map[string]struct {
		lines int
		fault bool
	}{
		"just under the event bound": {(maxEvent - 64) / len(line), false},
		"past the event bound":       {24 << 20 / len(line), true},
	} {
		for mode, req := range map[string]llm.Request{"translated": {}, "same protocol": {Origin: &llm.Origin{Protocol: protocolName, Raw: []byte(`{}`)}}} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				body := []byte(strings.Repeat(line, tc.lines) + "\ndata: [DONE]\n\n")
				var err error
				peak := peakDuring(func() {
					err = drain(testCodec().Stream(&http.Response{Body: io.NopCloser(bytes.NewReader(body))}, req, nativeTarget))
				})
				var problem *proto.Problem
				if tc.fault != (errors.As(err, &problem) && problem.Code == proto.CodeUpstream) {
					t.Fatalf("the stream ended with %v", err)
				}
				if peak >= 2*maxEvent {
					t.Fatalf("the heap grew %d MiB reading %d MiB", peak>>20, len(body)>>20)
				}
				runtime.KeepAlive(body)
			})
		}
	}
}
