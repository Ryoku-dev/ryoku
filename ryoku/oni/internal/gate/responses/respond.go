package responses

import (
	"encoding/json"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Output item kinds.
const (
	kindMessage   = "message"
	kindReasoning = "reasoning"
	kindFunction  = "function_call"
	kindCustom    = "custom_tool_call"
)

// outItem is one output item while it is written.
type outItem struct {
	kind  string
	index int
	id    string
	// text is the message text, the reasoning summary, the function
	// arguments or the custom tool input.
	text strings.Builder
	// summaryOpen marks a reasoning item whose summary part was announced.
	summaryOpen bool
	encrypted   string
	callID      string
	name        string
	namespace   string
	// streamed marks a function call whose arguments went out in pieces.
	streamed bool
	done     bool
	status   string
}

// responder answers a Responses client, as a stream of events or as one
// response object.
type responder struct {
	w      http.ResponseWriter
	in     *proto.Inbound
	st     *state
	stream bool

	started  bool
	finished bool
	err      error
	// over is the fault of an answer part that went past maxHeld; the
	// Gate then fails the answer.
	over    *proto.Problem
	seq     int
	id      string
	created int64

	items []*outItem
	// cur is the open message or reasoning item.
	cur *outItem
	// calls are this turn's tool calls in the order they started; a
	// ToolArgDelta's Index is a position in it.
	calls []*outItem

	relay relay
}

// Responder answers in.Stream or not, as the client asked.
func (Codec) Responder(w http.ResponseWriter, in *proto.Inbound) proto.Responder {
	st, _ := in.State.(*state)
	if st == nil {
		st = &state{}
	}
	return &responder{w: w, in: in, st: st, stream: in.Stream}
}

func (r *responder) Delta(d llm.Delta) error {
	if r.finished {
		return r.err
	}
	if r.over != nil {
		return r.over
	}
	if r.relaying(d) {
		return r.err
	}
	r.begin()
	if d.Reasoning != "" {
		r.reasoning(d.Reasoning)
	}
	if d.Signature != "" {
		r.signature(d.Signature)
	}
	if d.Text != "" {
		r.text(d.Text)
	}
	if d.ToolStart != nil {
		r.startCall(d.ToolStart.ID, d.ToolStart.Name)
	}
	if d.ToolArgs != nil {
		r.args(*d.ToolArgs)
	}
	for _, c := range d.ToolCalls {
		r.wholeCall(c)
	}
	if r.over != nil {
		return r.over
	}
	return r.err
}

// hold adds s to an item's text unless that passes maxHeld.
func (r *responder) hold(it *outItem, s string) bool {
	if it.text.Len()+len(s) > maxHeld {
		if r.over == nil {
			r.over = tooBig("an answer part longer than 16 MiB")
		}
		return false
	}
	it.text.WriteString(s)
	return true
}

func (r *responder) Finish(final llm.Final) error {
	if r.finished {
		return r.err
	}
	if r.relay.on {
		// The provider's own closing events already went out.
		r.finished = true
		return r.err
	}
	r.begin()
	status := "completed"
	if final.Finish == llm.FinishLength || final.Finish == llm.FinishFilter {
		status = "incomplete"
	}
	r.closeCurrent(status)
	for _, c := range r.calls {
		r.finishCall(c, "", status)
	}
	r.finished = true
	obj := r.object(status)
	obj["usage"] = usage(final.Usage)
	if status == "incomplete" {
		reason := "max_output_tokens"
		if final.Finish == llm.FinishFilter {
			reason = "content_filter"
		}
		obj["incomplete_details"] = map[string]any{"reason": reason}
	} else {
		obj["completed_at"] = now()
	}
	if !r.stream {
		writeJSON(r.w, http.StatusOK, obj)
		return nil
	}
	r.emit("response."+status, map[string]any{"response": obj})
	return r.err
}

func (r *responder) Fail(p proto.Problem) error {
	if r.finished {
		return r.err
	}
	r.finished = true
	if !r.stream || !r.started {
		Codec{}.WriteProblem(r.w, p)
		return nil
	}
	if r.relay.on {
		if r.relay.closed {
			return r.err
		}
		r.id, r.created, r.seq = newID("resp_"), now(), r.relay.nextSeq
		if r.relay.open && r.err == nil {
			_, r.err = r.w.Write([]byte("\n\n"))
		}
	}
	obj := r.object("failed")
	obj["error"] = map[string]any{"code": streamCode(p.Code), "message": p.Message}
	r.emit("response.failed", map[string]any{"response": obj})
	return r.err
}

// begin opens the answer: for a stream, the created and in-progress events.
func (r *responder) begin() {
	if r.started {
		return
	}
	r.started = true
	r.id = newID("resp_")
	r.created = now()
	if !r.stream {
		return
	}
	h := r.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	r.w.WriteHeader(http.StatusOK)
	r.emit("response.created", map[string]any{"response": r.object("in_progress")})
	r.emit("response.in_progress", map[string]any{"response": r.object("in_progress")})
}

// emit writes one event; a stream that failed to write stays silent.
func (r *responder) emit(kind string, fields map[string]any) {
	if !r.stream || r.err != nil {
		return
	}
	fields["type"] = kind
	fields["sequence_number"] = r.seq
	r.seq++
	data, err := json.Marshal(fields)
	if err != nil {
		r.err = err
		return
	}
	var b strings.Builder
	b.Grow(len(data) + len(kind) + 16)
	b.WriteString("event: ")
	b.WriteString(kind)
	b.WriteString("\ndata: ")
	b.Write(data)
	b.WriteString("\n\n")
	if _, err := r.w.Write([]byte(b.String())); err != nil {
		r.err = err
		return
	}
	if f, ok := r.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *responder) open(kind, id string) *outItem {
	it := &outItem{kind: kind, index: len(r.items), id: id, status: "in_progress"}
	r.items = append(r.items, it)
	return it
}

func (r *responder) added(it *outItem) {
	r.emit("response.output_item.added", map[string]any{"output_index": it.index, "item": it.object()})
}

func (r *responder) itemDone(it *outItem, status string) {
	it.done = true
	it.status = status
	r.emit("response.output_item.done", map[string]any{"output_index": it.index, "item": it.object()})
}

// closeCurrent ends the open message or reasoning item.
func (r *responder) closeCurrent(status string) {
	it := r.cur
	if it == nil {
		return
	}
	r.cur = nil
	switch it.kind {
	case kindMessage:
		text := it.text.String()
		r.emit("response.output_text.done", map[string]any{"item_id": it.id, "output_index": it.index, "content_index": 0, "text": text, "logprobs": []any{}})
		r.emit("response.content_part.done", map[string]any{"item_id": it.id, "output_index": it.index, "content_index": 0, "part": outputText(text)})
	case kindReasoning:
		r.closeSummary(it)
	}
	r.itemDone(it, status)
}

func (r *responder) closeSummary(it *outItem) {
	if !it.summaryOpen {
		return
	}
	text := it.text.String()
	r.emit("response.reasoning_summary_text.done", map[string]any{"item_id": it.id, "output_index": it.index, "summary_index": 0, "text": text})
	r.emit("response.reasoning_summary_part.done", map[string]any{"item_id": it.id, "output_index": it.index, "summary_index": 0, "part": map[string]any{"type": "summary_text", "text": text}})
}

func (r *responder) reasoning(text string) {
	if r.cur == nil || r.cur.kind != kindReasoning {
		r.closeCurrent("completed")
		r.cur = r.open(kindReasoning, newID(ownReasoningPrefix))
		r.added(r.cur)
	}
	it := r.cur
	if !it.summaryOpen {
		it.summaryOpen = true
		r.emit("response.reasoning_summary_part.added", map[string]any{"item_id": it.id, "output_index": it.index, "summary_index": 0, "part": map[string]any{"type": "summary_text", "text": ""}})
	}
	if !r.hold(it, text) {
		return
	}
	r.emit("response.reasoning_summary_text.delta", map[string]any{"item_id": it.id, "output_index": it.index, "summary_index": 0, "delta": text})
}

// signature closes the reasoning block it seals. The client replays the
// reasoning item with it as encrypted_content, which Decode turns back into
// the same signature.
func (r *responder) signature(sig string) {
	if r.cur == nil || r.cur.kind != kindReasoning {
		r.closeCurrent("completed")
		r.cur = r.open(kindReasoning, newID(ownReasoningPrefix))
		r.added(r.cur)
	}
	r.cur.encrypted = sig
	// A Responses provider's own item keeps its id beside its seal. A whole
	// answer has not shown its id yet, so it can wear the provider's; a
	// stream already announced it, and the client replays the seal as it is.
	if id, encrypted := openReasoning(sig); id != "" && !r.stream {
		r.cur.id, r.cur.encrypted = id, encrypted
	}
	r.closeCurrent("completed")
}

func (r *responder) text(text string) {
	if r.cur == nil || r.cur.kind != kindMessage {
		r.closeCurrent("completed")
		r.cur = r.open(kindMessage, newID("msg_"))
		r.added(r.cur)
		r.emit("response.content_part.added", map[string]any{"item_id": r.cur.id, "output_index": r.cur.index, "content_index": 0, "part": outputText("")})
	}
	if !r.hold(r.cur, text) {
		return
	}
	r.emit("response.output_text.delta", map[string]any{"item_id": r.cur.id, "output_index": r.cur.index, "content_index": 0, "delta": text, "logprobs": []any{}})
}

func (r *responder) findCall(id string, index int) *outItem {
	if id != "" {
		for _, c := range r.calls {
			if c.callID == id {
				return c
			}
		}
		return nil
	}
	if index >= 0 && index < len(r.calls) {
		return r.calls[index]
	}
	return nil
}

func (r *responder) startCall(id, name string) *outItem {
	if c := r.findCall(id, -1); c != nil {
		return c
	}
	r.closeCurrent("completed")
	kind, prefix := kindFunction, "fc_"
	if r.st.custom[name] {
		kind, prefix = kindCustom, "ctc_"
	}
	c := r.open(kind, newID(prefix))
	c.callID = id
	if c.callID == "" {
		c.callID = newID("call_")
	}
	c.name = name
	if s, ok := r.st.spaces[name]; ok {
		c.namespace, c.name = s.namespace, s.name
	}
	r.calls = append(r.calls, c)
	r.added(c)
	return c
}

func (r *responder) args(a llm.ToolArgDelta) {
	c := r.findCall(a.ID, a.Index)
	if c == nil {
		c = r.startCall(a.ID, a.Name)
	}
	// A custom tool's input arrives whole: the fragments a function-only
	// provider streams are pieces of the JSON wrapper around it.
	if c.done || c.kind != kindFunction || a.Fragment == "" {
		return
	}
	if !r.hold(c, a.Fragment) {
		return
	}
	c.streamed = true
	r.emit("response.function_call_arguments.delta", map[string]any{"item_id": c.id, "output_index": c.index, "delta": a.Fragment})
}

func (r *responder) wholeCall(call llm.ToolCall) {
	c := r.findCall(call.ID, -1)
	if c == nil && call.ID == "" {
		for _, open := range r.calls {
			if !open.done && (call.Name == "" || open.name == call.Name || r.st.spaces[call.Name].name == open.name) {
				c = open
				break
			}
		}
	}
	if c == nil {
		c = r.startCall(call.ID, call.Name)
	}
	r.finishCall(c, call.Arguments, "completed")
}

// finishCall ends a call with its whole arguments, or with what streamed
// when none came.
func (r *responder) finishCall(c *outItem, whole, status string) {
	if c.done {
		return
	}
	if c.kind == kindCustom {
		if whole != "" {
			c.text.Reset()
			r.hold(c, whole)
		}
		input := c.text.String()
		if input != "" {
			r.emit("response.custom_tool_call_input.delta", map[string]any{"item_id": c.id, "output_index": c.index, "delta": input})
		}
		r.emit("response.custom_tool_call_input.done", map[string]any{"item_id": c.id, "output_index": c.index, "input": input})
		r.itemDone(c, status)
		return
	}
	if whole != "" {
		if !c.streamed {
			r.emit("response.function_call_arguments.delta", map[string]any{"item_id": c.id, "output_index": c.index, "delta": whole})
		}
		c.text.Reset()
		r.hold(c, whole)
	}
	if c.text.Len() == 0 {
		c.text.WriteString("{}")
		r.emit("response.function_call_arguments.delta", map[string]any{"item_id": c.id, "output_index": c.index, "delta": "{}"})
	}
	r.emit("response.function_call_arguments.done", map[string]any{"item_id": c.id, "output_index": c.index, "name": c.name, "arguments": c.text.String()})
	r.itemDone(c, status)
}
