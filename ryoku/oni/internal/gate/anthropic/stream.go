package anthropic

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Provider stream limits. Nothing a stream keeps grows past them, whatever
// the provider sends: one line, one event (its data, and its bytes kept for
// a raw relay), one buffer of anything else (tool-call arguments, a whole
// unstreamed answer), the blocks open at once, and an error body read for
// its message.
const (
	maxLine      = 8 << 20
	maxEvent     = 16 << 20
	maxBuffer    = 16 << 20
	maxOpen      = 1024
	maxErrorBody = 1 << 20
)

// tooLarge is the upstream fault for a provider that sent more than a limit
// allows; what names it as a reader would.
func tooLarge(what string) *proto.Problem {
	return &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: "The provider sent " + what + " larger than the Gate accepts."}
}

// Stream reads a provider's answer: an event stream, or a whole message
// from a provider that ignored the stream switch. Keep-alive comments, ping
// and unknown events are skipped; a stream that ends without message_stop
// ends there. Blocks only Anthropic runs (server tool calls and their
// results) are left out of the neutral answer.
//
// When Upstream sent the client's own body, every event's bytes, framing
// included, also ride on the delta it produced (Raw), or on a delta of their
// own when it produced none, so a client of this protocol gets the
// provider's answer unchanged. A whole message from a provider that ignored
// the stream switch has no events to keep and is rendered from its deltas.
func (Codec) Stream(resp *http.Response, req llm.Request, target proto.Target) llm.Stream {
	s := &stream{body: resp.Body, br: bufio.NewReaderSize(resp.Body, 64<<10), blocks: map[int]*sblock{}, custom: map[string]bool{}}
	s.raw = req.Origin != nil && req.Origin.Protocol == string(proto.Anthropic)
	// A raw relay keeps each event's bytes, which hold its data too.
	s.sse.bare = s.raw
	for _, t := range req.Tools {
		if t.Kind == llm.ToolCustom {
			s.custom[t.Name] = true
		}
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		typ, msg := errorFields(body)
		s.fail(problemFor(typ, resp.StatusCode, msg))
	}
	return s
}

type stream struct {
	body   io.ReadCloser
	br     *bufio.Reader
	sse    sseReader
	t      tally
	queue  []llm.Delta
	blocks map[int]*sblock
	ncalls int
	custom map[string]bool
	begun  bool
	done   bool
	err    error
	// raw keeps the provider's bytes; held are those of the event being read.
	raw  bool
	held []byte
	// line is the buffer one line is read into, reused.
	line []byte
}

// sblock is one content block being read.
type sblock struct {
	kind   string
	call   int
	id     string
	name   string
	args   bytes.Buffer
	start  string
	custom bool
}

func (s *stream) fail(err error) {
	s.err, s.done = err, true
}

func (s *stream) Next() (llm.Delta, error) {
	for {
		if len(s.queue) > 0 {
			d := s.queue[0]
			s.queue = s.queue[1:]
			return d, nil
		}
		if s.done {
			if s.err != nil {
				return llm.Delta{}, s.err
			}
			return llm.Delta{}, io.EOF
		}
		if !s.begun {
			s.begun = true
			if s.whole() {
				continue
			}
		}
		line, err := s.readLine()
		if err != nil && !errors.Is(err, io.EOF) {
			s.fail(err)
			continue
		}
		data, ok, over := s.sse.line(line)
		if over {
			s.fail(tooLarge("an event"))
			continue
		}
		if ok {
			s.event(s.dataOf(data))
		}
		if errors.Is(err, io.EOF) {
			if data, ok := s.sse.flush(); ok && !s.done {
				s.event(s.dataOf(data))
			}
			if len(s.held) > 0 {
				s.queue = append(s.queue, llm.Delta{Raw: s.held})
				s.held = nil
			}
			s.done = true
		}
	}
}

// dataOf is an event's data: as read, or out of its held bytes when the
// stream is relayed raw.
func (s *stream) dataOf(data []byte) []byte {
	if s.raw {
		return eventData(s.held)
	}
	return data
}

// readLine reads one line with its end, at most maxLine long, keeping its
// bytes when the answer is relayed raw. Nothing is kept past a limit.
func (s *stream) readLine() ([]byte, error) {
	s.line = s.line[:0]
	for {
		part, err := s.br.ReadSlice('\n')
		if len(s.line)+len(part) > maxLine {
			return nil, tooLarge("a line of its stream")
		}
		s.line = appendBounded(s.line, part, maxLine)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if s.raw {
			if len(s.held)+len(s.line) > maxEvent {
				return nil, tooLarge("an event")
			}
			s.held = appendBounded(s.held, s.line, maxEvent)
		}
		return s.line, err
	}
}

// whole reads an unstreamed answer when the body starts as a JSON object.
// Leading white space is only looked at, so a raw stream keeps it.
func (s *stream) whole() bool {
	for i := 1; ; i++ {
		b, err := s.br.Peek(i)
		if err != nil {
			return false
		}
		switch b[i-1] {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
		default:
			return false
		}
		break
	}
	body, err := io.ReadAll(io.LimitReader(s.br, maxBuffer+1))
	if err != nil {
		s.fail(err)
		return true
	}
	if len(body) > maxBuffer {
		s.fail(tooLarge("an answer"))
		return true
	}
	var m wireMessageOut
	if err := json.Unmarshal(body, &m); err != nil {
		s.fail(problemFor("", 502, "The provider answered with a body that is not valid JSON."))
		return true
	}
	if m.Type == "error" || m.Error != nil {
		typ, msg := errorFields(body)
		s.fail(problemFor(typ, 0, msg))
		return true
	}
	s.t.message(&m)
	for _, b := range m.Content {
		switch b.Type {
		case "text":
			if b.Text != "" {
				s.queue = append(s.queue, llm.Delta{Text: b.Text})
			}
		case "thinking":
			s.queue = append(s.queue, llm.Delta{Reasoning: b.Thinking, Signature: b.Signature})
		case "redacted_thinking":
			s.queue = append(s.queue, llm.Delta{Signature: redactedPrefix + b.Data})
		case "tool_use":
			blk := &sblock{kind: "tool_use", call: s.ncalls, id: b.ID, name: b.Name, custom: s.custom[b.Name]}
			s.ncalls++
			if !isNull(b.Input) {
				blk.start = string(b.Input)
			}
			s.queue = append(s.queue, llm.Delta{ToolStart: &llm.ToolCall{ID: b.ID, Name: b.Name}}, llm.Delta{ToolCalls: []llm.ToolCall{blk.whole()}})
		}
	}
	s.done = true
	return true
}

// event reads one event; its held bytes go on the first delta it produced,
// or on one of their own.
func (s *stream) event(data []byte) {
	before := len(s.queue)
	s.read(data)
	if !s.raw {
		return
	}
	if len(s.queue) > before {
		s.queue[before].Raw = s.held
	} else {
		s.queue = append(s.queue, llm.Delta{Raw: s.held})
	}
	s.held = nil
}

func (s *stream) read(data []byte) {
	var ev streamEvent
	if json.Unmarshal(data, &ev) != nil {
		return
	}
	s.t.event(&ev)
	switch ev.Type {
	case "content_block_start":
		s.blockStart(ev.Index, ev.ContentBlock)
	case "content_block_delta":
		s.blockDelta(ev.Index, ev.Delta)
	case "content_block_stop":
		s.blockStop(ev.Index)
	case "message_stop":
		s.done = true
	case "error":
		typ, msg := "", ""
		if ev.Error != nil {
			typ, msg = ev.Error.Type, ev.Error.Message
		}
		s.fail(problemFor(typ, 0, msg))
	}
}

func (s *stream) blockStart(i int, b *wireBlock) {
	if b == nil {
		return
	}
	if _, open := s.blocks[i]; !open && len(s.blocks) >= maxOpen {
		s.fail(&proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: "The provider opened more content blocks at once than the Gate accepts."})
		return
	}
	blk := &sblock{kind: b.Type}
	s.blocks[i] = blk
	switch b.Type {
	case "text":
		if b.Text != "" {
			s.queue = append(s.queue, llm.Delta{Text: b.Text})
		}
	case "thinking":
		if b.Thinking != "" {
			s.queue = append(s.queue, llm.Delta{Reasoning: b.Thinking})
		}
	case "redacted_thinking":
		s.queue = append(s.queue, llm.Delta{Signature: redactedPrefix + b.Data})
	case "tool_use":
		blk.call, blk.id, blk.name, blk.custom = s.ncalls, b.ID, b.Name, s.custom[b.Name]
		s.ncalls++
		if !isNull(b.Input) {
			blk.start = string(b.Input)
		}
		s.queue = append(s.queue, llm.Delta{ToolStart: &llm.ToolCall{ID: b.ID, Name: b.Name}})
	}
}

func (s *stream) blockDelta(i int, d *wireDelta) {
	blk := s.blocks[i]
	if d == nil || blk == nil {
		return
	}
	switch d.Type {
	case "text_delta":
		if blk.kind == "text" && d.Text != "" {
			s.queue = append(s.queue, llm.Delta{Text: d.Text})
		}
	case "thinking_delta":
		if blk.kind == "thinking" && d.Thinking != "" {
			s.queue = append(s.queue, llm.Delta{Reasoning: d.Thinking})
		}
	case "signature_delta":
		if blk.kind == "thinking" && d.Signature != "" {
			s.queue = append(s.queue, llm.Delta{Signature: d.Signature})
		}
	case "input_json_delta":
		if blk.kind != "tool_use" || d.PartialJSON == "" {
			return
		}
		if blk.args.Len()+len(d.PartialJSON) > maxBuffer {
			s.fail(tooLarge("tool call arguments"))
			return
		}
		blk.args.WriteString(d.PartialJSON)
		if !blk.custom {
			s.queue = append(s.queue, llm.Delta{ToolArgs: &llm.ToolArgDelta{Index: blk.call, ID: blk.id, Name: blk.name, Fragment: d.PartialJSON}})
		}
	}
}

func (s *stream) blockStop(i int) {
	blk := s.blocks[i]
	delete(s.blocks, i)
	if blk == nil || blk.kind != "tool_use" {
		return
	}
	s.queue = append(s.queue, llm.Delta{ToolCalls: []llm.ToolCall{blk.whole()}})
}

// whole is the finished call: the streamed arguments, else the input the
// block started with; a custom tool's text comes out of its wrapper.
func (b *sblock) whole() llm.ToolCall {
	args := b.args.String()
	if args == "" {
		args = b.start
	}
	if args == "" {
		args = "{}"
	}
	if b.custom {
		var w struct {
			Input *string `json:"input"`
		}
		if json.Unmarshal([]byte(args), &w) == nil && w.Input != nil {
			args = *w.Input
		}
	} else {
		var buf bytes.Buffer
		if json.Compact(&buf, []byte(args)) == nil {
			args = buf.String()
		}
	}
	return llm.ToolCall{ID: b.id, Name: b.name, Arguments: args}
}

func (s *stream) Final() llm.Final { return s.t.final() }

func (s *stream) Close() error { return s.body.Close() }
