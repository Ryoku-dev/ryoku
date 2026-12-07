package anthropic

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// endless sends head once, then body forever.
type endless struct {
	head, body []byte
	at         int
}

func (e *endless) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(e.head) > 0 {
			k := copy(p[n:], e.head)
			e.head = e.head[k:]
			n += k
			continue
		}
		k := copy(p[n:], e.body[e.at:])
		e.at = (e.at + k) % len(e.body)
		n += k
	}
	return n, nil
}

func (e *endless) Close() error { return nil }

// held is the heap a value keeps alive, measured after a collection.
func held(t *testing.T, build func() any) uint64 {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v := build()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(v)
	if after.HeapAlloc < before.HeapAlloc {
		return 0
	}
	return after.HeapAlloc - before.HeapAlloc
}

// drain reads a stream to its end without keeping its deltas.
func drain(s llm.Stream) error {
	for {
		_, err := s.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func TestStreamLimits(t *testing.T) {
	toolHead := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"m\",\"usage\":{\"input_tokens\":1}}}\n\n" +
		"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"t\",\"name\":\"read\",\"input\":{}}}\n\n"
	fragment := "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"" + strings.Repeat("a", 64<<10) + "\"}}\n\n"
	cases := []struct {
		name   string
		src    *endless
		raw    bool
		limit  int
		saying string
	}{
		{"endless line", &endless{body: []byte("abcdefgh")}, false, maxLine, "a line of its stream"},
		{"endless data lines", &endless{body: []byte("data: " + strings.Repeat("d", 1024) + "\n")}, false, maxEvent, "an event"},
		{"endless data lines relayed raw", &endless{body: []byte("data: " + strings.Repeat("d", 1024) + "\n")}, true, maxEvent, "an event"},
		{"endless empty data lines", &endless{body: []byte(strings.Repeat("data:\n", 1024))}, false, maxEvent, "an event"},
		{"endless empty data lines relayed raw", &endless{body: []byte(strings.Repeat("data:\n", 1024))}, true, maxEvent, "an event"},
		{"endless tool arguments", &endless{head: []byte(toolHead), body: []byte(fragment)}, false, maxBuffer, "tool call arguments"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var err error
			req := llm.Request{}
			if c.raw {
				req.Origin = &llm.Origin{Protocol: "anthropic"}
			}
			kept := held(t, func() any {
				s := Codec{}.Stream(&http.Response{StatusCode: 200, Body: c.src}, req, proto.Target{})
				err = drain(s)
				return s
			})
			var p *proto.Problem
			if !errors.As(err, &p) || p.Code != proto.CodeUpstream || !strings.Contains(p.Message, c.saying) {
				t.Fatalf("stream ended with %v", err)
			}
			if kept > 2*uint64(c.limit) {
				t.Errorf("the stream holds %d bytes, over twice its limit of %d", kept, c.limit)
			}
		})
	}
}

func TestStreamTakesALargeEvent(t *testing.T) {
	text := strings.Repeat("x", 4<<20)
	body := "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"" + text + "\"}}\n\n" +
		"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	for _, origin := range []*llm.Origin{nil, {Protocol: "anthropic"}} {
		deltas, _, err := readAll(t, Codec{}.Stream(providerResponse(200, []byte(body)), llm.Request{Origin: origin}, proto.Target{}))
		if err != nil {
			t.Fatal(err)
		}
		got, raw := "", 0
		for _, d := range deltas {
			got += d.Text
			raw += len(d.Raw)
		}
		if got != text || origin != nil && raw != len(body) {
			t.Errorf("origin %v: %d bytes of text, %d raw", origin, len(got), raw)
		}
	}
}

func TestObserveLimitsStopWatchingNotRelaying(t *testing.T) {
	chunk := []byte(strings.Repeat("z", 64<<10))
	for _, c := range []struct {
		name   string
		stream bool
		first  string
		limit  int
	}{
		{"endless line", true, "", maxLine},
		{"endless data lines", true, "data: ", maxEvent},
		{"endless whole answer", false, "{", maxBuffer},
	} {
		t.Run(c.name, func(t *testing.T) {
			var o proto.Observer
			kept := held(t, func() any {
				o = Codec{}.Observe(c.stream)
				o.Write([]byte(c.first))
				line := chunk
				if c.name == "endless data lines" {
					line = []byte("data: " + strings.Repeat("d", 1024) + "\n")
				}
				for written := 0; written < 3*c.limit; written += len(line) {
					if n, err := o.Write(line); n != len(line) || err != nil {
						t.Fatalf("relay stopped: %d %v", n, err)
					}
				}
				return o
			})
			if kept > 2*uint64(c.limit) {
				t.Errorf("the observer holds %d bytes, over twice its limit of %d", kept, c.limit)
			}
			if !o.(*observer).overflow {
				t.Errorf("the observer kept watching past its limit")
			}
			o.Final()
		})
	}
}

func TestResponderLimits(t *testing.T) {
	big := strings.Repeat("r", maxBuffer/2+1)
	r := Codec{}.Responder(httptest.NewRecorder(), &proto.Inbound{Model: "m", Stream: true})
	r.Delta(llm.Delta{Reasoning: big})
	var p *proto.Problem
	if err := r.Delta(llm.Delta{Reasoning: big}); !errors.As(err, &p) || p.Code != proto.CodeUpstream {
		t.Errorf("held reasoning grew past its limit: %v", err)
	}
	r = Codec{}.Responder(httptest.NewRecorder(), &proto.Inbound{Model: "m"})
	r.Delta(llm.Delta{Text: big})
	if err := r.Delta(llm.Delta{Text: big}); !errors.As(err, &p) {
		t.Errorf("a whole answer's text grew past its limit: %v", err)
	}
	r = Codec{}.Responder(httptest.NewRecorder(), &proto.Inbound{Model: "m", Stream: true})
	var err error
	for i := 0; err == nil && i <= maxBlocks; i++ {
		err = r.Delta(llm.Delta{ToolCalls: []llm.ToolCall{{ID: "c" + strconv.Itoa(i), Name: "n", Arguments: "{}"}}})
	}
	if !errors.Is(err, errTooManyBlocks) {
		t.Errorf("an answer took endless tool calls: %v", err)
	}
}

// TestObserverEmptyDataLines is the review's case: empty data lines cost 6
// bytes each on the wire, so they must count whole against the event cap
// or one event costs many times it in memory.
func TestObserverEmptyDataLines(t *testing.T) {
	chunk := []byte(strings.Repeat("data:\n", 1<<16))
	var o proto.Observer
	kept := held(t, func() any {
		o = Codec{}.Observe(true)
		for range 64 {
			if n, err := o.Write(chunk); n != len(chunk) || err != nil {
				t.Fatalf("relay stopped: %d %v", n, err)
			}
		}
		return o
	})
	if kept > 2*maxEvent {
		t.Errorf("the observer holds %d bytes for one event, over twice the cap of %d", kept, maxEvent)
	}
	if !o.(*observer).overflow {
		t.Errorf("the observer kept watching an event past its cap")
	}
}

func TestObserverTakesALargeEvent(t *testing.T) {
	text := strings.Repeat("x", 4<<20)
	body := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"m\",\"usage\":{\"input_tokens\":7}}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"" + text + "\"}}\n\n" +
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":9}}\n\n"
	o := Codec{}.Observe(true)
	for rest := []byte(body); len(rest) > 0; {
		n := min(32<<10, len(rest))
		o.Write(rest[:n])
		rest = rest[n:]
	}
	if f := o.Final(); f.Usage.Input != 7 || f.Usage.Output != 9 || f.Finish != llm.FinishStop {
		t.Errorf("final %+v", f)
	}
}

func TestDecodeEchoesNoLongValue(t *testing.T) {
	long := strings.Repeat("v", 300)
	body := `{"model":"m","tools":[{"type":"` + long + `","name":"` + long + `"}],"messages":[
		{"role":"user","content":[{"type":"` + long + `"},{"type":"tool_reference","tool_name":"` + long + `"}]},
		{"role":"assistant","content":[{"type":"` + long + `x","name":"` + long + `"}]}]}`
	in, p := Codec{}.Decode(nil, []byte(body))
	if p != nil {
		t.Fatal(p.Message)
	}
	texts := append(append([]string{}, in.Lossy...), in.Native...)
	for _, m := range in.Request.Messages {
		texts = append(texts, m.Content)
	}
	for _, s := range texts {
		if strings.Contains(s, strings.Repeat("v", maxEcho+1)) {
			t.Errorf("a request value is repeated past %d bytes: %.100q", maxEcho, s)
		}
	}
	_, p = Codec{}.Decode(nil, []byte(`{"model":"`+long+`","messages":[{"role":"`+long+`","content":"x"}]}`))
	if p == nil || len(p.Message) > 200 || strings.Contains(p.Message, long[:maxEcho+1]) {
		t.Errorf("model past 256 bytes: %+v", p)
	}
	_, p = Codec{}.Decode(nil, []byte(`{"model":"m","messages":[{"role":"`+long+`","content":"x"}]}`))
	if p == nil || strings.Contains(p.Message, long[:maxEcho+1]) {
		t.Errorf("unknown role: %+v", p)
	}
}
