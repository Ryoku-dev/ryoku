package responses

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// endless is a provider that sends head and then unit forever, up to a
// safety stop far past every cap so a broken cap fails the test instead of
// hanging it.
type endless struct {
	head, unit []byte
	pos        int
	sent       int64
}

const safetyStop = 96 << 20

func (e *endless) Read(p []byte) (int, error) {
	if e.sent >= safetyStop {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) {
		src := e.unit
		if len(e.head) > 0 {
			src = e.head
		}
		c := copy(p[n:], src[e.pos:])
		n += c
		e.pos += c
		if e.pos == len(src) {
			e.pos = 0
			if len(e.head) > 0 {
				e.head = nil
			}
		}
	}
	e.sent += int64(n)
	return n, nil
}

// allocated is the memory f allocates.
func allocated(f func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// drainCounting reads a stream to its end without keeping the deltas, and
// counts the bytes of the fragments it was handed, which belong to the
// consumer.
func drainCounting(s llm.Stream) (handed int, err error) {
	defer s.Close()
	for {
		d, err := s.Next()
		if err != nil {
			if err == io.EOF {
				return handed, nil
			}
			return handed, err
		}
		handed += len(d.Text) + len(d.Reasoning)
		if d.ToolArgs != nil {
			handed += len(d.ToolArgs.Fragment)
		}
	}
}

func endlessStream(head, unit string, origin *llm.Origin) llm.Stream {
	resp := &http.Response{Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(&endless{head: []byte(head), unit: []byte(unit)})}
	return New().Stream(resp, llm.Request{Origin: origin}, fullTarget)
}

func wantUpstreamFault(t *testing.T, err error, mention string) {
	t.Helper()
	var p *proto.Problem
	if !errors.As(err, &p) || p.Code != proto.CodeUpstream || !strings.Contains(p.Message, mention) || !strings.HasSuffix(p.Message, ".") {
		t.Fatalf("got %v, want an upstream fault naming %q", err, mention)
	}
}

var argsHead = `data: {"type":"response.created","response":{"id":"r","status":"in_progress","model":"m"}}` + "\n\n" +
	`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"c1","name":"f","arguments":""}}` + "\n\n"

func argsUnit() string {
	return `data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":0,"delta":"` + strings.Repeat("a", 64<<10) + `"}` + "\n\n"
}

func TestStreamCapsAnEndlessLine(t *testing.T) {
	for _, origin := range []*llm.Origin{nil, {Protocol: "responses"}} {
		var err error
		n := allocated(func() { _, err = drainCounting(endlessStream("data: ", "a", origin)) })
		wantUpstreamFault(t, err, "line longer than 8 MiB")
		if n > 2*maxLine {
			t.Errorf("an endless line allocated %d MiB", n>>20)
		}
	}
}

func TestStreamCapsAnEndlessEvent(t *testing.T) {
	unit := "data: " + strings.Repeat("b", 1024) + "\n"
	var err error
	n := allocated(func() { _, err = drainCounting(endlessStream("", unit, nil)) })
	wantUpstreamFault(t, err, "event longer than 16 MiB")
	if n > 2*maxEvent {
		t.Errorf("endless data lines allocated %d MiB", n>>20)
	}
	// Relayed, the event's bytes are kept too, each under the same cap.
	n = allocated(func() { _, err = drainCounting(endlessStream("", unit, &llm.Origin{Protocol: "responses"})) })
	wantUpstreamFault(t, err, "event longer than 16 MiB")
	if n > 2*(maxEvent+maxEvent) {
		t.Errorf("endless relayed data lines allocated %d MiB", n>>20)
	}
}

func TestStreamCapsEndlessToolArguments(t *testing.T) {
	var err error
	var handed int
	n := allocated(func() { handed, err = drainCounting(endlessStream(argsHead, argsUnit(), nil)) })
	wantUpstreamFault(t, err, "tool call arguments longer than 16 MiB")
	if own := n - uint64(handed); own > 2*maxHeld {
		t.Errorf("endless tool arguments allocated %d MiB beyond what was handed on", own>>20)
	}
}

func TestStreamCapsOutputItems(t *testing.T) {
	var b strings.Builder
	for i := range maxItems + 1 {
		fmt.Fprintf(&b, "data: {\"type\":\"response.output_text.delta\",\"item_id\":\"msg_%d\",\"output_index\":%d,\"delta\":\"x\"}\n\n", i, i)
	}
	_, err := drainCounting(New().Stream(sseResponse([]byte(b.String())), llm.Request{}, fullTarget))
	wantUpstreamFault(t, err, "more than 65536 output items")
}

func TestStreamTakesAFourMiBEvent(t *testing.T) {
	big := strings.Repeat("c", 4<<20)
	body := `data: {"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"delta":"` + big + `"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"status":"completed","model":"m","output":[],"usage":{"input_tokens":3,"output_tokens":4}}}` + "\n\n"
	for _, origin := range []*llm.Origin{nil, {Protocol: "responses"}} {
		deltas, final, err := drain(t, New().Stream(sseResponse([]byte(body)), llm.Request{Origin: origin}, fullTarget))
		if err != nil {
			t.Fatal(err)
		}
		var text string
		var raw []byte
		for _, d := range deltas {
			text += d.Text
			raw = append(raw, d.Raw...)
		}
		if text != big || final.Usage.Output != 4 {
			t.Fatalf("a 4 MiB event came through as %d bytes, final %+v", len(text), final)
		}
		if origin != nil && string(raw) != body {
			t.Fatal("a 4 MiB event was not relayed whole")
		}
	}
	o := New().Observe(true)
	o.Write([]byte(body))
	if f := o.Final(); f.Usage.Output != 4 || f.Finish != llm.FinishStop {
		t.Fatalf("observer missed the answer after a 4 MiB event: %+v", f)
	}
}

// TestObserveStopsWatchingPastACap: the relay must go on, so Write keeps
// accepting everything, while the watcher keeps nothing more.
func TestObserveStopsWatchingPastACap(t *testing.T) {
	chunk := bytes.Repeat([]byte("d"), 1<<20)
	cases := map[string]func(o proto.Observer){
		"endless line": func(o proto.Observer) {
			o.Write([]byte("data: "))
			for range 24 {
				if n, err := o.Write(chunk); n != len(chunk) || err != nil {
					t.Fatalf("Write returned %d, %v", n, err)
				}
			}
		},
		"endless event": func(o proto.Observer) {
			line := append(append([]byte("data: "), chunk...), '\n')
			for range 24 {
				if n, err := o.Write(line); n != len(line) || err != nil {
					t.Fatalf("Write returned %d, %v", n, err)
				}
			}
		},
		"endless arguments": func(o proto.Observer) {
			o.Write([]byte(argsHead))
			unit := []byte(argsUnit())
			for range 384 {
				if n, err := o.Write(unit); n != len(unit) || err != nil {
					t.Fatalf("Write returned %d, %v", n, err)
				}
			}
		},
	}
	for name, feed := range cases {
		t.Run(name, func(t *testing.T) {
			var o proto.Observer
			n := allocated(func() {
				o = New().Observe(true)
				feed(o)
			})
			if !o.(*observer).stopped {
				t.Fatal("the watcher did not stop")
			}
			if n > 2*(maxEvent+maxHeld) {
				t.Fatalf("watching allocated %d MiB", n>>20)
			}
			o.Final()
		})
	}
	whole := New().Observe(false)
	for range 20 {
		whole.Write(chunk)
	}
	if !whole.(*observer).stopped {
		t.Fatal("a whole answer past the cap must stop the watcher")
	}
}

func TestResponderCapsAnAnswerPart(t *testing.T) {
	in, _ := New().Decode(http.Header{}, []byte(`{"model":"m","input":"hi","stream":true}`))
	rec := httptest.NewRecorder()
	r := New().Responder(rec, in)
	part := strings.Repeat("e", 1<<20)
	var err error
	for range 20 {
		if err = r.Delta(llm.Delta{Text: part}); err != nil {
			break
		}
	}
	wantUpstreamFault(t, err, "answer part longer than 16 MiB")
	var p *proto.Problem
	errors.As(err, &p)
	r.Fail(*p)
	events := parseEvents(t, rec.Body.String())
	if last := events[len(events)-1]; last.name != "response.failed" {
		t.Fatalf("the answer ended with %s", last.name)
	}
}
