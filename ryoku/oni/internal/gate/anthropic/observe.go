package anthropic

import (
	"bytes"
	"encoding/json"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// streamEvent is one server-sent event's data, every type at once.
type streamEvent struct {
	Type         string          `json:"type"`
	Message      *wireMessageOut `json:"message"`
	Index        int             `json:"index"`
	ContentBlock *wireBlock      `json:"content_block"`
	Delta        *wireDelta      `json:"delta"`
	Usage        *wireUsage      `json:"usage"`
	Error        *errorDetail    `json:"error"`
}

// wireMessageOut is a message object as a provider answers it.
type wireMessageOut struct {
	Type       string       `json:"type"`
	Model      string       `json:"model"`
	Content    []wireBlock  `json:"content"`
	StopReason *string      `json:"stop_reason"`
	Usage      *wireUsage   `json:"usage"`
	Error      *errorDetail `json:"error"`
}

type wireDelta struct {
	Type        string  `json:"type"`
	Text        string  `json:"text"`
	Thinking    string  `json:"thinking"`
	Signature   string  `json:"signature"`
	PartialJSON string  `json:"partial_json"`
	StopReason  *string `json:"stop_reason"`
}

// wireUsage is a usage object; message_delta repeats any of its counts,
// cumulative, so each one present replaces the last.
type wireUsage struct {
	InputTokens              *int `json:"input_tokens"`
	OutputTokens             *int `json:"output_tokens"`
	CacheCreationInputTokens *int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     *int `json:"cache_read_input_tokens"`
}

// tally gathers what an answer reports about itself.
type tally struct {
	model                         string
	input, output, cacheR, cacheW int
	stop                          string
	calls                         bool
}

func (t *tally) usage(u *wireUsage) {
	if u == nil {
		return
	}
	set := func(dst *int, v *int) {
		if v != nil {
			*dst = *v
		}
	}
	set(&t.input, u.InputTokens)
	set(&t.output, u.OutputTokens)
	set(&t.cacheW, u.CacheCreationInputTokens)
	set(&t.cacheR, u.CacheReadInputTokens)
}

// event takes one parsed event into the tally.
func (t *tally) event(ev *streamEvent) {
	switch ev.Type {
	case "message_start":
		if ev.Message != nil {
			t.model = ev.Message.Model
			t.usage(ev.Message.Usage)
		}
	case "content_block_start":
		if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
			t.calls = true
		}
	case "message_delta":
		if ev.Delta != nil && ev.Delta.StopReason != nil {
			t.stop = *ev.Delta.StopReason
		}
		t.usage(ev.Usage)
	}
}

// message takes a whole message object into the tally.
func (t *tally) message(m *wireMessageOut) {
	t.model = m.Model
	t.usage(m.Usage)
	if m.StopReason != nil {
		t.stop = *m.StopReason
	}
	for _, b := range m.Content {
		if b.Type == "tool_use" {
			t.calls = true
		}
	}
}

func (t *tally) final() llm.Final {
	return llm.Final{
		Model:  t.model,
		Finish: finishReason(t.stop, t.calls),
		Usage: llm.Usage{
			Input:      t.input + t.cacheR + t.cacheW,
			Output:     t.output,
			CacheRead:  t.cacheR,
			CacheWrite: t.cacheW,
		},
	}
}

// finishReason maps a stop reason; an answer cut off before saying one ends
// as it looks.
func finishReason(stop string, calls bool) string {
	switch stop {
	case "tool_use":
		return llm.FinishToolCalls
	case "max_tokens", "model_context_window_exceeded":
		return llm.FinishLength
	case "refusal":
		return llm.FinishFilter
	case "":
		if calls {
			return llm.FinishToolCalls
		}
	}
	return llm.FinishStop
}

// sseReader turns text/event-stream lines into events. An event's data
// lines count whole (prefix and line end included) against maxEvent, and its
// data is kept in one buffer that never grows past it. With bare set it
// keeps no data and only says where events end, for a reader that keeps
// each event's bytes itself.
type sseReader struct {
	data []byte
	size int
	bare bool
	seen bool
}

var dataField = []byte("data:")

// line takes one line, with or without its end, and returns the data of an
// event it completes, valid until the next line; over reports an event that
// grew past maxEvent, whose data is then dropped.
func (s *sseReader) line(l []byte) (data []byte, ok, over bool) {
	sent := len(l)
	if !bytes.HasSuffix(l, []byte("\n")) {
		sent++
	}
	l = bytes.TrimRight(l, "\r\n")
	if len(l) == 0 {
		if !s.seen {
			return nil, false, false
		}
		data = s.data
		s.data, s.size, s.seen = s.data[:0], 0, false
		return data, true, false
	}
	v, found := bytes.CutPrefix(l, dataField)
	if !found {
		return nil, false, false
	}
	if s.size+sent > maxEvent {
		s.data, s.size, s.seen = nil, 0, false
		return nil, false, true
	}
	s.size += sent
	if !s.bare {
		if s.seen {
			s.data = appendBounded(s.data, []byte("\n"), maxEvent)
		}
		s.data = appendBounded(s.data, bytes.TrimPrefix(v, []byte(" ")), maxEvent)
	}
	s.seen = true
	return nil, false, false
}

// flush returns an event the stream ended in the middle of.
func (s *sseReader) flush() ([]byte, bool) {
	data, ok, _ := s.line(nil)
	return data, ok
}

// eventData is the data of the event whose bytes are raw, walked in place
// into one buffer.
func eventData(raw []byte) []byte {
	var data []byte
	first := true
	for len(raw) > 0 {
		line := raw
		if i := bytes.IndexByte(raw, '\n'); i >= 0 {
			line, raw = raw[:i], raw[i+1:]
		} else {
			raw = nil
		}
		v, found := bytes.CutPrefix(bytes.TrimSuffix(line, []byte("\r")), dataField)
		if !found {
			continue
		}
		if !first {
			data = append(data, '\n')
		}
		data = append(data, bytes.TrimPrefix(v, []byte(" "))...)
		first = false
	}
	return data
}

// appendBounded appends src to dst, growing it at most to limit, so a
// buffer near its limit never holds spare room past it. The caller has
// checked that the result fits.
func appendBounded(dst, src []byte, limit int) []byte {
	if need := len(dst) + len(src); need > cap(dst) {
		grown := make([]byte, len(dst), min(max(2*cap(dst), need), limit))
		copy(grown, dst)
		dst = grown
	}
	return append(dst, src...)
}

// Observe watches a passed-through answer.
func (Codec) Observe(stream bool) proto.Observer {
	return &observer{stream: stream}
}

type observer struct {
	stream   bool
	buf      bytes.Buffer
	overflow bool
	sse      sseReader
	t        tally
}

// Write watches p. Past a limit (a whole answer over maxBuffer, a line over
// maxLine, an event over maxEvent) the observer stops watching and drops
// what it kept; the relay goes on regardless.
func (o *observer) Write(p []byte) (int, error) {
	n := len(p)
	if o.overflow {
		return n, nil
	}
	if !o.stream {
		if o.buf.Len()+len(p) > maxBuffer {
			o.stop()
		} else {
			o.buf.Write(p)
		}
		return n, nil
	}
	for len(p) > 0 && !o.overflow {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			if o.buf.Len()+len(p) > maxLine {
				o.stop()
			} else {
				o.buf.Write(p)
			}
			break
		}
		if o.buf.Len()+i > maxLine {
			o.stop()
			break
		}
		o.buf.Write(p[:i+1])
		p = p[i+1:]
		o.feed(o.buf.Bytes())
		o.buf.Reset()
	}
	return n, nil
}

func (o *observer) stop() {
	o.overflow = true
	o.buf = bytes.Buffer{}
	o.sse = sseReader{}
}

func (o *observer) feed(line []byte) {
	data, ok, over := o.sse.line(line)
	if over {
		o.stop()
		return
	}
	if !ok {
		return
	}
	var ev streamEvent
	if json.Unmarshal(data, &ev) == nil {
		o.t.event(&ev)
	}
}

func (o *observer) Final() llm.Final {
	if o.stream {
		if o.buf.Len() > 0 {
			o.feed(o.buf.Bytes())
			o.buf.Reset()
		}
		if data, ok := o.sse.flush(); ok {
			var ev streamEvent
			if json.Unmarshal(data, &ev) == nil {
				o.t.event(&ev)
			}
		}
		return o.t.final()
	}
	if o.buf.Len() > 0 {
		var m wireMessageOut
		if json.Unmarshal(o.buf.Bytes(), &m) == nil && m.Type == "message" {
			o.t.message(&m)
		}
		o.buf.Reset()
	}
	return o.t.final()
}
