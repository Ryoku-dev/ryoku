package anthropic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// redactedPrefix marks a Delta.Signature that carries a redacted thinking
// block's data rather than a thinking block's signature: the neutral stream
// has no other place for it, and only this codec reads it back.
const redactedPrefix = "redacted_thinking:"

// Reasoning without a signature (from any provider other than Anthropic) is
// left out of the answer. Claude Code sends every thinking block back on the
// next turn, and the Anthropic API refuses a thinking block whose signature
// it did not make, so showing it would break the conversation as soon as it
// reached a Claude model. Signed reasoning is shown, which needs the whole
// block buffered until its signature arrives.

// Responder answers in Messages, streamed or whole. A streaming client gets
// a provider's own events unchanged when the deltas carry them (Raw), and
// this codec's rendering otherwise; a client that did not stream always gets
// the whole message built from the neutral fields.
func (Codec) Responder(w http.ResponseWriter, in *proto.Inbound) proto.Responder {
	return &responder{w: w, in: in, stream: in.Stream, id: newID("msg_")}
}

type responder struct {
	w      http.ResponseWriter
	in     *proto.Inbound
	stream bool
	id     string

	started bool
	done    bool
	next    int
	// openText is the index of the open text block, -1 for none.
	openText  int
	textOpen  bool
	reasoning strings.Builder
	calls     []*call
	active    *call
	queue     []*call
	anyCall   bool

	// content is the whole answer, for a client that did not stream.
	content []*respBlock

	// raw marks a streamed answer relayed as the provider's own bytes;
	// rawError that they already carried an error event.
	raw      bool
	rawError bool
}

// call is one tool call on its way to the client.
type call struct {
	// src is the id the stream gave, id the one the client sees.
	src, id, name string
	block         int
	opened        bool
	closed        bool
	sent          strings.Builder
	buf           strings.Builder
	whole         *string
}

type respBlock struct {
	Type      string          `json:"type"`
	Text      *string         `json:"text,omitempty"`
	Thinking  *string         `json:"thinking,omitempty"`
	Signature *string         `json:"signature,omitempty"`
	Data      string          `json:"data,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	// buf gathers a whole answer's text, thinking or tool arguments.
	buf strings.Builder
}

type textDelta struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type thinkingDelta struct {
	Type     string `json:"type"`
	Thinking string `json:"thinking"`
}

type signatureDelta struct {
	Type      string `json:"type"`
	Signature string `json:"signature"`
}

type jsonDelta struct {
	Type        string `json:"type"`
	PartialJSON string `json:"partial_json"`
}

// usage is the API's usage object.
type usage struct {
	InputTokens              int `json:"input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	OutputTokens             int `json:"output_tokens"`
}

func usageOf(u llm.Usage) usage {
	return usage{
		InputTokens:              max(u.Input-u.CacheRead-u.CacheWrite, 0),
		CacheCreationInputTokens: u.CacheWrite,
		CacheReadInputTokens:     u.CacheRead,
		OutputTokens:             u.Output,
	}
}

// message is the API's message object; content is empty in message_start.
type message struct {
	ID           string       `json:"id"`
	Type         string       `json:"type"`
	Role         string       `json:"role"`
	Model        string       `json:"model"`
	Content      []*respBlock `json:"content"`
	StopReason   *string      `json:"stop_reason"`
	StopSequence *string      `json:"stop_sequence"`
	Usage        usage        `json:"usage"`
}

// Event payloads, fields in the order the API writes them.
type startEvent struct {
	Type    string  `json:"type"`
	Message message `json:"message"`
}

type blockStartEvent struct {
	Type         string     `json:"type"`
	Index        int        `json:"index"`
	ContentBlock *respBlock `json:"content_block"`
}

type blockDeltaEvent struct {
	Type  string `json:"type"`
	Index int    `json:"index"`
	Delta any    `json:"delta"`
}

type blockStopEvent struct {
	Type  string `json:"type"`
	Index int    `json:"index"`
}

type messageDelta struct {
	StopReason   string  `json:"stop_reason"`
	StopSequence *string `json:"stop_sequence"`
}

type messageDeltaEvent struct {
	Type  string       `json:"type"`
	Delta messageDelta `json:"delta"`
	Usage usage        `json:"usage"`
}

type typeOnly struct {
	Type string `json:"type"`
}

var (
	errDone  = errors.New("the answer has already ended")
	errMixed = errors.New("an answer cannot mix the provider's own events with rendered ones")
)

func (r *responder) Delta(d llm.Delta) error {
	if r.done {
		return errDone
	}
	if r.stream {
		switch {
		case d.Raw != nil && (r.raw || !r.started):
			return r.writeRaw(d.Raw)
		case d.Raw != nil || r.raw:
			return errMixed
		}
	}
	if d.Reasoning != "" {
		if r.reasoning.Len()+len(d.Reasoning) > maxBuffer {
			return tooLarge("reasoning")
		}
		r.reasoning.WriteString(d.Reasoning)
	}
	if d.Signature != "" {
		if err := r.signed(d.Signature); err != nil {
			return err
		}
	}
	if d.Text != "" {
		if err := r.text(d.Text); err != nil {
			return err
		}
	}
	if d.ToolStart != nil {
		r.reasoning.Reset()
		c := &call{src: d.ToolStart.ID, id: d.ToolStart.ID, name: d.ToolStart.Name}
		r.calls = append(r.calls, c)
		if err := r.enqueue(c); err != nil {
			return err
		}
	}
	if d.ToolArgs != nil {
		if err := r.toolArgs(*d.ToolArgs); err != nil {
			return err
		}
	}
	for i, tc := range d.ToolCalls {
		if err := r.wholeCall(i, tc); err != nil {
			return err
		}
	}
	return nil
}

// signed closes the buffered reasoning as one thinking block with sig, or
// writes a redacted thinking block.
func (r *responder) signed(sig string) error {
	if err := r.settle(); err != nil {
		return err
	}
	thought := r.reasoning.String()
	r.reasoning.Reset()
	if data, ok := strings.CutPrefix(sig, redactedPrefix); ok {
		i, err := r.start(&respBlock{Type: "redacted_thinking", Data: data})
		if err != nil {
			return err
		}
		return r.stop(i)
	}
	i, err := r.start(&respBlock{Type: "thinking", Thinking: new(""), Signature: new("")})
	if err != nil {
		return err
	}
	if thought != "" {
		if err := r.delta(i, thinkingDelta{Type: "thinking_delta", Thinking: thought}); err != nil {
			return err
		}
	}
	if err := r.delta(i, signatureDelta{Type: "signature_delta", Signature: sig}); err != nil {
		return err
	}
	return r.stop(i)
}

func (r *responder) text(s string) error {
	r.reasoning.Reset()
	if !r.textOpen {
		if err := r.settle(); err != nil {
			return err
		}
		i, err := r.start(&respBlock{Type: "text", Text: new("")})
		if err != nil {
			return err
		}
		r.openText, r.textOpen = i, true
	}
	return r.delta(r.openText, textDelta{Type: "text_delta", Text: s})
}

// settle closes the open text block and every tool call still on its way,
// before a block of another kind starts.
func (r *responder) settle() error {
	if r.textOpen {
		r.textOpen = false
		if err := r.stop(r.openText); err != nil {
			return err
		}
	}
	for r.active != nil || len(r.queue) > 0 {
		if r.active == nil {
			next := r.queue[0]
			r.queue = r.queue[1:]
			if err := r.open(next); err != nil {
				return err
			}
			continue
		}
		if err := r.finishCall(r.active); err != nil {
			return err
		}
	}
	return nil
}

// maxBlocks bounds the content blocks and tool calls of one answer.
const maxBlocks = 4096

var errTooManyBlocks = &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: "The provider's answer has more content blocks than the Gate accepts."}

// enqueue opens c now when no call is open, or after the one that is.
func (r *responder) enqueue(c *call) error {
	if len(r.calls) > maxBlocks {
		return errTooManyBlocks
	}
	r.anyCall = true
	if r.active != nil {
		r.queue = append(r.queue, c)
		return nil
	}
	if r.textOpen {
		r.textOpen = false
		if err := r.stop(r.openText); err != nil {
			return err
		}
	}
	return r.open(c)
}

func (r *responder) open(c *call) error {
	if c.id == "" {
		c.id = newID("toolu_")
	}
	i, err := r.start(&respBlock{Type: "tool_use", ID: c.id, Name: c.name, Input: json.RawMessage("{}")})
	if err != nil {
		return err
	}
	c.block, c.opened = i, true
	r.active = c
	if c.whole != nil {
		return r.finishCall(c)
	}
	if c.buf.Len() > 0 {
		s := c.buf.String()
		c.buf.Reset()
		return r.args(c, s)
	}
	return nil
}

func (r *responder) args(c *call, s string) error {
	if c.sent.Len()+len(s) > maxBuffer {
		return tooLarge("tool call arguments")
	}
	c.sent.WriteString(s)
	return r.delta(c.block, jsonDelta{Type: "input_json_delta", PartialJSON: s})
}

// finishCall writes what the client has not seen of c's arguments and closes
// its block, then opens the next waiting call.
func (r *responder) finishCall(c *call) error {
	rest := c.buf.String()
	if c.whole != nil {
		sent := c.sent.String()
		rest = ""
		if strings.HasPrefix(*c.whole, sent) {
			rest = (*c.whole)[len(sent):]
		}
	}
	if rest != "" {
		if err := r.args(c, rest); err != nil {
			return err
		}
	}
	c.closed = true
	r.active = nil
	if err := r.stop(c.block); err != nil {
		return err
	}
	if len(r.queue) > 0 {
		next := r.queue[0]
		r.queue = r.queue[1:]
		return r.open(next)
	}
	return nil
}

// find is the call a stream names by id, or by its position when the
// stream gave no id.
func (r *responder) find(index int, id string) *call {
	if id != "" {
		for _, c := range r.calls {
			if c.src == id {
				return c
			}
		}
	}
	if index >= 0 && index < len(r.calls) && (id == "" || r.calls[index].src == "") {
		return r.calls[index]
	}
	return nil
}

func (r *responder) toolArgs(a llm.ToolArgDelta) error {
	c := r.find(a.Index, a.ID)
	if c == nil {
		c = &call{src: a.ID, id: a.ID, name: a.Name}
		r.calls = append(r.calls, c)
		if err := r.enqueue(c); err != nil {
			return err
		}
	}
	if c.closed || a.Fragment == "" {
		return nil
	}
	if c == r.active {
		return r.args(c, a.Fragment)
	}
	if c.buf.Len()+len(a.Fragment) > maxBuffer {
		return tooLarge("tool call arguments")
	}
	c.buf.WriteString(a.Fragment)
	return nil
}

func (r *responder) wholeCall(i int, tc llm.ToolCall) error {
	c := r.find(i, tc.ID)
	if c == nil {
		r.reasoning.Reset()
		c = &call{src: tc.ID, id: tc.ID, name: tc.Name}
		r.calls = append(r.calls, c)
		args := tc.Arguments
		c.whole = &args
		return r.enqueue(c)
	}
	if c.closed {
		return nil
	}
	args := tc.Arguments
	c.whole = &args
	if c.name == "" {
		c.name = tc.Name
	}
	if c == r.active {
		return r.finishCall(c)
	}
	return nil
}

func (r *responder) Finish(f llm.Final) error {
	if r.done {
		return errDone
	}
	if err := r.settle(); err != nil {
		return err
	}
	r.done = true
	if r.raw {
		return nil
	}
	stop := stopReason(f.Finish, r.anyCall)
	u := usageOf(f.Usage)
	if !r.stream {
		return r.writeWhole(stop, u)
	}
	if err := r.begin(); err != nil {
		return err
	}
	if err := r.event("message_delta", messageDeltaEvent{Type: "message_delta", Delta: messageDelta{StopReason: stop}, Usage: u}); err != nil {
		return err
	}
	return r.event("message_stop", typeOnly{Type: "message_stop"})
}

// stopReason maps a neutral finish reason, keeping tool_use whenever the
// answer asked for a tool, which is what makes a client run it.
func stopReason(finish string, calls bool) string {
	switch {
	case calls && (finish == llm.FinishToolCalls || finish == llm.FinishStop || finish == ""):
		return "tool_use"
	case finish == llm.FinishLength:
		return "max_tokens"
	case finish == llm.FinishFilter:
		return "refusal"
	}
	return "end_turn"
}

func (r *responder) Fail(p proto.Problem) error {
	if r.done {
		return errDone
	}
	r.done = true
	if !r.started {
		writeProblem(r.w, p, "req_"+strings.TrimPrefix(r.id, "msg_"))
		return nil
	}
	if r.rawError {
		return nil
	}
	typ, _ := errorType(p.Code)
	return r.event("error", errorBody{Type: "error", Error: errorDetail{Type: typ, Message: p.Message}})
}

// writeRaw relays the provider's own events, opening the response first.
func (r *responder) writeRaw(b []byte) error {
	if !r.started {
		r.started, r.raw = true, true
		h := r.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		r.w.WriteHeader(http.StatusOK)
	}
	if bytes.HasPrefix(b, []byte("event: error")) || bytes.Contains(b, []byte("\nevent: error")) {
		r.rawError = true
	}
	if _, err := r.w.Write(b); err != nil {
		return err
	}
	return r.flush()
}

func (r *responder) writeWhole(stop string, u usage) error {
	for _, b := range r.content {
		switch b.Type {
		case "text":
			b.Text = new(b.buf.String())
		case "thinking":
			b.Thinking = new(b.buf.String())
		case "tool_use":
			b.Input = toolInput(b.buf.String())
		}
	}
	content := r.content
	if content == nil {
		content = []*respBlock{}
	}
	m := message{ID: r.id, Type: "message", Role: "assistant", Model: r.in.Model, Content: content, StopReason: &stop, Usage: u}
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	r.w.Header().Set("Content-Type", "application/json")
	r.w.WriteHeader(http.StatusOK)
	_, err = r.w.Write(body)
	return err
}

// toolInput is a call's arguments as the input object a whole message
// carries; arguments that are no JSON object become an empty one, as the
// API's own accumulation does for a call without arguments.
func toolInput(args string) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(args), &obj) != nil || obj == nil {
		return json.RawMessage("{}")
	}
	return json.RawMessage(args)
}

// begin writes the headers and message_start once.
func (r *responder) begin() error {
	if r.started {
		return nil
	}
	r.started = true
	h := r.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	r.w.WriteHeader(http.StatusOK)
	m := message{
		ID: r.id, Type: "message", Role: "assistant", Model: r.in.Model, Content: []*respBlock{},
		Usage: usage{InputTokens: llm.EstimateRequest(r.in.Request)},
	}
	return r.event("message_start", startEvent{Type: "message_start", Message: m})
}

func (r *responder) start(b *respBlock) (int, error) {
	if r.next >= maxBlocks {
		return 0, errTooManyBlocks
	}
	i := r.next
	r.next++
	if !r.stream {
		r.content = append(r.content, b)
		return i, nil
	}
	if err := r.begin(); err != nil {
		return i, err
	}
	if err := r.event("content_block_start", blockStartEvent{Type: "content_block_start", Index: i, ContentBlock: b}); err != nil {
		return i, err
	}
	if i == 0 {
		return i, r.event("ping", typeOnly{Type: "ping"})
	}
	return i, nil
}

func (r *responder) delta(i int, d any) error {
	if !r.stream {
		b := r.content[i]
		var more string
		switch d := d.(type) {
		case textDelta:
			more = d.Text
		case thinkingDelta:
			more = d.Thinking
		case jsonDelta:
			more = d.PartialJSON
		case signatureDelta:
			b.Signature = new(d.Signature)
		}
		if b.buf.Len()+len(more) > maxBuffer {
			return tooLarge("an answer")
		}
		b.buf.WriteString(more)
		return nil
	}
	return r.event("content_block_delta", blockDeltaEvent{Type: "content_block_delta", Index: i, Delta: d})
}

func (r *responder) stop(i int) error {
	if !r.stream {
		return nil
	}
	return r.event("content_block_stop", blockStopEvent{Type: "content_block_stop", Index: i})
}

func (r *responder) event(name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(r.w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	return r.flush()
}

func (r *responder) flush() error {
	if err := http.NewResponseController(r.w).Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}
