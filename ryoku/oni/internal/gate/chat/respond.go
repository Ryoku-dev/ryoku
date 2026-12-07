package chat

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// The answer in OpenAI's shapes: chat.completion.chunk frames while
// streaming, one chat.completion object otherwise.

type completionOut struct {
	ID      string      `json:"id"`
	Object  string      `json:"object"`
	Created int64       `json:"created"`
	Model   string      `json:"model"`
	Choices []choiceOut `json:"choices"`
	Usage   *usageOut   `json:"usage,omitempty"`
}

type choiceOut struct {
	Index        int         `json:"index"`
	Delta        *deltaOut   `json:"delta,omitempty"`
	Message      *messageOut `json:"message,omitempty"`
	Logprobs     *struct{}   `json:"logprobs"`
	FinishReason *string     `json:"finish_reason"`
}

type deltaOut struct {
	Role             string         `json:"role,omitempty"`
	Content          *string        `json:"content,omitempty"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	ToolCalls        []toolDeltaOut `json:"tool_calls,omitempty"`
}

type toolDeltaOut struct {
	Index    int          `json:"index"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function *functionOut `json:"function,omitempty"`
	Custom   *customOut   `json:"custom,omitempty"`
}

type functionOut struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type customOut struct {
	Name  string `json:"name,omitempty"`
	Input string `json:"input"`
}

type messageOut struct {
	Role             string        `json:"role"`
	Content          *string       `json:"content"`
	Refusal          *string       `json:"refusal"`
	ReasoningContent string        `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCallOut `json:"tool_calls,omitempty"`
}

type toolCallOut struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function *functionOut `json:"function,omitempty"`
	Custom   *customOut   `json:"custom,omitempty"`
}

type usageOut struct {
	PromptTokens            int               `json:"prompt_tokens"`
	CompletionTokens        int               `json:"completion_tokens"`
	TotalTokens             int               `json:"total_tokens"`
	PromptTokensDetails     promptDetails     `json:"prompt_tokens_details"`
	CompletionTokensDetails completionDetails `json:"completion_tokens_details"`
}

type promptDetails struct {
	CachedTokens int `json:"cached_tokens"`
	// CacheWriteTokens is OpenRouter's name for prompt tokens written to the
	// cache; OpenAI has none.
	CacheWriteTokens int `json:"cache_write_tokens,omitempty"`
}

type completionDetails struct {
	ReasoningTokens int `json:"reasoning_tokens"`
}

func usageOf(u llm.Usage) *usageOut {
	return &usageOut{
		PromptTokens: u.Input, CompletionTokens: u.Output, TotalTokens: u.Input + u.Output,
		PromptTokensDetails:     promptDetails{CachedTokens: u.CacheRead, CacheWriteTokens: u.CacheWrite},
		CompletionTokensDetails: completionDetails{ReasoningTokens: u.Reasoning},
	}
}

// callOut is one tool call of the answer, in the order it started.
type callOut struct {
	id, name string
	custom   bool
	sent     strings.Builder
	whole    *string
}

// Responder answers the client as it asked: streamed or whole.
func (c *Codec) Responder(w http.ResponseWriter, in *proto.Inbound) proto.Responder {
	state, _ := in.State.(*inboundState)
	if state == nil {
		state = &inboundState{}
	}
	flusher, _ := w.(http.Flusher)
	return &responder{
		w: w, flusher: flusher, stream: in.Stream, state: state, codec: c,
		id: "chatcmpl-" + c.newID(), created: c.now().Unix(), model: in.Model,
	}
}

type responder struct {
	w       http.ResponseWriter
	flusher http.Flusher
	codec   *Codec
	stream  bool
	state   *inboundState
	id      string
	created int64
	model   string

	started, ended bool
	// raw says the provider's own events are being passed on; tail is
	// their last bytes, to end a cut event before an error frame
	raw       bool
	tail      []byte
	calls     []*callOut
	text      strings.Builder
	reasoning strings.Builder
	// held counts the bytes kept for the answer: all of it for a whole
	// answer, the tool call arguments while streaming
	held int
}

func (r *responder) Delta(d llm.Delta) error {
	if r.ended {
		return nil
	}
	if r.stream {
		if len(d.Raw) > 0 && !r.started {
			r.passRaw(d.Raw)
			return nil
		}
		if r.raw {
			// the provider's events carried this already
			return nil
		}
	} else {
		r.held += len(d.Text) + len(d.Reasoning)
	}
	if d.Reasoning != "" {
		if !r.stream {
			r.reasoning.WriteString(d.Reasoning)
		}
		r.send(deltaOut{ReasoningContent: d.Reasoning})
	}
	if d.Text != "" {
		if !r.stream {
			r.text.WriteString(d.Text)
		}
		text := d.Text
		r.send(deltaOut{Content: &text})
	}
	if d.ToolStart != nil {
		r.start(d.ToolStart.ID, d.ToolStart.Name)
	}
	if d.ToolArgs != nil {
		r.fragment(*d.ToolArgs)
	}
	for _, call := range d.ToolCalls {
		r.complete(call)
	}
	if r.held > maxEvent {
		return fault("The answer is longer than 16 MiB, the most one answer may hold.")
	}
	if len(r.calls) > maxCalls {
		return fault("The answer started more than 1024 tool calls.")
	}
	return nil
}

// passRaw writes a provider event of this same protocol as it came. The
// usage chunk the Gate asked for on the client's behalf is held back from a
// client that did not ask for it.
func (r *responder) passRaw(raw []byte) {
	if !r.raw {
		r.raw = true
		header := r.w.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("X-Accel-Buffering", "no")
		r.w.WriteHeader(http.StatusOK)
	}
	if !r.state.includeUsage && usageOnly(raw) {
		return
	}
	_, _ = r.w.Write(raw)
	if r.flusher != nil {
		r.flusher.Flush()
	}
	r.tail = append(r.tail[:0], raw[max(0, len(raw)-2):]...)
}

// usageOnly says an event is the closing usage chunk: no choices, usage set.
func usageOnly(raw []byte) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		data, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "data:")
		if !ok {
			continue
		}
		var chunk struct {
			Choices []json.RawMessage `json:"choices"`
			Usage   json.RawMessage   `json:"usage"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(data)), &chunk) == nil && len(chunk.Choices) == 0 && !isNull(chunk.Usage) {
			return true
		}
	}
	return false
}

// find returns the call with id, or the oldest unfinished call named name
// for a stream that gave no id.
func (r *responder) find(id, name string) (int, *callOut) {
	for i, call := range r.calls {
		if id != "" && call.id == id {
			return i, call
		}
	}
	if id == "" {
		for i, call := range r.calls {
			if call.whole == nil && call.name == name {
				return i, call
			}
		}
	}
	return -1, nil
}

func (r *responder) start(id, name string) (int, *callOut) {
	if index, call := r.find(id, name); call != nil {
		return index, call
	}
	if id == "" {
		id = "call_" + strconv.Itoa(len(r.calls))
	}
	call := &callOut{id: id, name: name, custom: r.state.custom[name]}
	r.calls = append(r.calls, call)
	index := len(r.calls) - 1
	piece := toolDeltaOut{Index: index, ID: id}
	if call.custom {
		piece.Type, piece.Custom = "custom", &customOut{Name: name}
	} else {
		piece.Type, piece.Function = "function", &functionOut{Name: name}
	}
	r.send(deltaOut{ToolCalls: []toolDeltaOut{piece}})
	return index, call
}

func (r *responder) fragment(args llm.ToolArgDelta) {
	index, call := r.find(args.ID, args.Name)
	if call == nil && args.ID == "" && args.Index >= 0 && args.Index < len(r.calls) {
		index, call = args.Index, r.calls[args.Index]
	}
	if call == nil {
		index, call = r.start(args.ID, args.Name)
	}
	if call.whole != nil || args.Fragment == "" {
		return
	}
	r.held += len(args.Fragment)
	call.sent.WriteString(args.Fragment)
	r.sendArguments(index, call, args.Fragment)
}

// complete settles a whole call: what its fragments have not sent yet goes
// out as one more piece.
func (r *responder) complete(whole llm.ToolCall) {
	index, call := r.start(whole.ID, whole.Name)
	if call.whole != nil {
		return
	}
	arguments := whole.Arguments
	call.whole = &arguments
	sent := call.sent.String()
	if rest, ok := strings.CutPrefix(arguments, sent); ok && rest != "" {
		r.sendArguments(index, call, rest)
	}
	// the whole arguments replace the fragments kept so far
	r.held += len(arguments) - len(sent)
	call.sent = strings.Builder{}
}

func (r *responder) sendArguments(index int, call *callOut, piece string) {
	out := toolDeltaOut{Index: index}
	if call.custom {
		out.Custom = &customOut{Input: piece}
	} else {
		out.Function = &functionOut{Arguments: piece}
	}
	r.send(deltaOut{ToolCalls: []toolDeltaOut{out}})
}

// send writes one chunk while streaming; whole answers only collect.
func (r *responder) send(delta deltaOut) {
	if !r.stream {
		return
	}
	r.open()
	r.frame(r.chunk(&delta, nil))
}

// open writes the headers and the role chunk before the first piece.
func (r *responder) open() {
	if r.started {
		return
	}
	r.started = true
	header := r.w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	r.w.WriteHeader(http.StatusOK)
	empty := ""
	r.frame(r.chunk(&deltaOut{Role: "assistant", Content: &empty}, nil))
}

func (r *responder) chunk(delta *deltaOut, finish *string) completionOut {
	return completionOut{
		ID: r.id, Object: "chat.completion.chunk", Created: r.created, Model: r.model,
		Choices: []choiceOut{{Delta: delta, FinishReason: finish}},
	}
}

func (r *responder) frame(value any) {
	r.write("data: " + string(marshal(value)) + "\n\n")
}

func (r *responder) write(s string) {
	_, _ = r.w.Write([]byte(s))
	if r.flusher != nil {
		r.flusher.Flush()
	}
}

// finishReason is the stop reason OpenAI clients know. A turn with calls
// says tool_calls even when the provider said stop, as some local servers
// do, since clients run the calls only then.
func (r *responder) finishReason(final llm.Final) string {
	switch final.Finish {
	case llm.FinishLength, llm.FinishFilter, llm.FinishToolCalls:
		return final.Finish
	}
	if len(r.calls) > 0 {
		return llm.FinishToolCalls
	}
	return llm.FinishStop
}

func (r *responder) Finish(final llm.Final) error {
	if r.ended {
		return nil
	}
	r.ended = true
	if r.raw {
		// the provider's own closing events went out already
		return nil
	}
	finish := r.finishReason(final)
	if r.stream {
		r.open()
		r.frame(r.chunk(&deltaOut{}, &finish))
		if r.state.includeUsage {
			r.frame(completionOut{
				ID: r.id, Object: "chat.completion.chunk", Created: r.created, Model: r.model,
				Choices: []choiceOut{}, Usage: usageOf(final.Usage),
			})
		}
		r.write("data: [DONE]\n\n")
		return nil
	}
	message := &messageOut{Role: "assistant", ReasoningContent: r.reasoning.String()}
	for _, call := range r.calls {
		arguments := call.sent.String()
		if call.whole != nil {
			arguments = *call.whole
		}
		out := toolCallOut{ID: call.id}
		if call.custom {
			out.Type, out.Custom = "custom", &customOut{Name: call.name, Input: arguments}
		} else {
			out.Type, out.Function = "function", &functionOut{Name: call.name, Arguments: arguments}
		}
		message.ToolCalls = append(message.ToolCalls, out)
	}
	// a turn that is only tool calls has null content, as OpenAI sends it
	if text := r.text.String(); text != "" || len(r.calls) == 0 {
		message.Content = &text
	}
	model := firstNonEmpty(final.Model, r.model)
	writeJSON(r.w, http.StatusOK, completionOut{
		ID: r.id, Object: "chat.completion", Created: r.created, Model: model,
		Choices: []choiceOut{{Message: message, FinishReason: &finish}}, Usage: usageOf(final.Usage),
	})
	return nil
}

// Fail ends the answer with p: an HTTP error while nothing is written, an
// error frame in the stream otherwise, which OpenAI's SDKs raise as an API
// error.
func (r *responder) Fail(p proto.Problem) error {
	if r.ended {
		return nil
	}
	r.ended = true
	if !r.started && !r.raw {
		r.codec.WriteProblem(r.w, p)
		return nil
	}
	if r.raw {
		// a provider event cut short is closed first, so the error frame
		// stands on its own
		switch {
		case len(r.tail) == 0, string(r.tail) == "\n\n":
		case r.tail[len(r.tail)-1] == '\n':
			r.write("\n")
		default:
			r.write("\n\n")
		}
	}
	_, body := problemShape(p)
	r.frame(errorBody{Error: body})
	return nil
}
