package chat

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

// Nothing read from a provider grows past these, however much it sends.
const (
	// maxLine bounds one line of the stream.
	maxLine = 8 << 20
	// maxEvent bounds one event with all its lines, the bytes kept of it,
	// and a whole answer from a server that ignored stream.
	maxEvent = 16 << 20
	// maxArguments bounds the tool call arguments of one turn being put
	// together; maxCalls bounds how many calls one turn may start.
	maxArguments = 16 << 20
	maxCalls     = 1024
)

// fault is a provider stream that broke a bound: an upstream failure the
// Gate reports as it reports any other.
func fault(message string) error {
	return &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: message}
}

// Stream reads a provider's chat completion stream as neutral deltas. A
// tool call streams as ToolStart once its name is known, its argument
// fragments as they come, and the whole call when the turn ends. A model
// with a text dialect has its calls read out of its text.
func (c *Codec) Stream(resp *http.Response, req llm.Request, target proto.Target) llm.Stream {
	s := newStream(resp.Body, useOrigin(req, target))
	if !useOrigin(req, target) {
		s.wrapped = customNames(req.Tools)
	}
	dialect := textDialect(req, target)
	if dialect == "" {
		return s
	}
	scanner := textcalls.ForDialect(dialect, textcalls.Options{
		Tools: req.Tools,
		// a model that needs a text dialect is a small local one, whose
		// server may leave <think> in the text
		Thinking: true,
	})
	return &dialectStream{inner: s, scanner: scanner, scanning: true}
}

// chunkIn is one chat.completion.chunk, or a whole chat.completion from a
// server that ignored stream. Text fields are raw because providers disagree
// on their types.
type chunkIn struct {
	Model   string     `json:"model"`
	Choices []choiceIn `json:"choices"`
	Usage   *usageIn   `json:"usage"`
	Timings *struct {
		CacheN  int `json:"cache_n"`
		PromptN int `json:"prompt_n"`
	} `json:"timings"`
	Error json.RawMessage `json:"error"`
}

type choiceIn struct {
	Index        int       `json:"index"`
	Delta        *answerIn `json:"delta"`
	Message      *answerIn `json:"message"`
	FinishReason string    `json:"finish_reason"`
}

// answerIn is a streamed delta or the message of a whole answer.
type answerIn struct {
	Content          json.RawMessage `json:"content"`
	Refusal          json.RawMessage `json:"refusal"`
	ReasoningContent json.RawMessage `json:"reasoning_content"`
	Reasoning        json.RawMessage `json:"reasoning"`
	Thinking         json.RawMessage `json:"thinking"`
	ToolCalls        []toolCallIn    `json:"tool_calls"`
}

type toolCallIn struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function *struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
	Custom *struct {
		Name  string `json:"name"`
		Input string `json:"input"`
	} `json:"custom"`
}

func (m *answerIn) text() string {
	text := contentText(m.Content)
	var refusal string
	if json.Unmarshal(m.Refusal, &refusal) == nil {
		text += refusal
	}
	return text
}

// reasoning reads the three spellings providers use for streamed thought.
func (m *answerIn) reasoning() string {
	for _, raw := range []json.RawMessage{m.ReasoningContent, m.Reasoning, m.Thinking} {
		var text string
		if json.Unmarshal(raw, &text) == nil && text != "" {
			return text
		}
	}
	return ""
}

func contentText(raw json.RawMessage) string {
	if isNull(raw) {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		for _, part := range parts {
			text += part.Text
		}
	}
	return text
}

// usageIn is every way the providers here count tokens, prompt cache
// included: OpenAI's details, DeepSeek's hit counts, OpenRouter's cache
// writes and the Anthropic names some compatible servers keep.
type usageIn struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	InputTokens         int `json:"input_tokens"`
	OutputTokens        int `json:"output_tokens"`
	PromptTokensDetails *struct {
		CachedTokens     int `json:"cached_tokens"`
		CacheWriteTokens int `json:"cache_write_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
	PromptCacheHitTokens     int `json:"prompt_cache_hit_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

func (u *usageIn) usage() llm.Usage {
	usage := llm.Usage{Input: firstNonZero(u.PromptTokens, u.InputTokens), Output: firstNonZero(u.CompletionTokens, u.OutputTokens)}
	write := u.CacheCreationInputTokens
	read := firstNonZero(u.PromptCacheHitTokens, u.CacheReadInputTokens)
	if u.PromptTokensDetails != nil {
		read = firstNonZero(u.PromptTokensDetails.CachedTokens, read)
		write = firstNonZero(u.PromptTokensDetails.CacheWriteTokens, write)
	}
	if u.CompletionTokensDetails != nil {
		usage.Reasoning = u.CompletionTokensDetails.ReasoningTokens
	}
	usage.CacheRead, usage.CacheWrite = read, write
	// Anthropic's names count the cache beside the input, not in it
	if usage.Input < read+write {
		usage.Input += read + write
	}
	return usage
}

func firstNonZero(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func normalizeFinish(reason string) string {
	switch reason {
	case "stop", "eos", "end_turn", "stop_sequence":
		return llm.FinishStop
	case "tool_calls", "function_call", "tool_use":
		return llm.FinishToolCalls
	case "length", "max_tokens":
		return llm.FinishLength
	case "content_filter":
		return llm.FinishFilter
	}
	return reason
}

// errorMessage reads a provider's in-stream error object or string.
func errorMessage(raw json.RawMessage) string {
	var shaped struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &shaped) == nil && shaped.Message != "" {
		return shaped.Message
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && text != "" {
		return text
	}
	return "The provider's stream ended with an error."
}

// meter keeps what a finished answer reports: model, finish reason and
// usage. Stream and Observe share it, so both report the same numbers.
type meter struct {
	model      string
	finish     string
	usage      llm.Usage
	usageKnown bool
	// cacheN and promptN are llama.cpp's timings: prompt tokens served from
	// its cache and tokens it evaluated, on the last chunk
	cacheN, promptN int
	streamed        int
	calls           bool
}

func (m *meter) chunk(ch *chunkIn) {
	if ch.Model != "" {
		m.model = ch.Model
	}
	if ch.Usage != nil {
		m.usage, m.usageKnown = ch.Usage.usage(), true
	}
	if ch.Timings != nil {
		m.cacheN, m.promptN = ch.Timings.CacheN, ch.Timings.PromptN
	}
	for _, choice := range ch.Choices {
		if choice.Index != 0 {
			continue
		}
		if choice.FinishReason != "" {
			m.finish = normalizeFinish(choice.FinishReason)
		}
		for _, body := range []*answerIn{choice.Delta, choice.Message} {
			if body == nil {
				continue
			}
			m.streamed += len(body.text()) + len(body.reasoning())
			for _, call := range body.ToolCalls {
				m.calls = true
				if call.Function != nil {
					m.streamed += len(call.Function.Arguments)
				}
			}
		}
	}
}

func (m *meter) final() llm.Final {
	usage := m.usage
	if m.cacheN > 0 && usage.CacheRead == 0 {
		usage.CacheRead = m.cacheN
		// llama.cpp counts only the tokens it evaluated as the prompt
		if usage.Input == m.promptN {
			usage.Input += m.cacheN
		}
	}
	if !m.usageKnown {
		// the Gate estimates the prompt from the request it sent
		usage = llm.Usage{Output: (m.streamed + 3) / 4, Estimated: true}
	}
	finish := m.finish
	if finish == "" || (finish == llm.FinishStop && m.calls) {
		finish = llm.FinishStop
		if m.calls {
			finish = llm.FinishToolCalls
		}
	}
	return llm.Final{Model: m.model, Finish: finish, Usage: usage}
}

// callIn gathers one streamed tool call.
type callIn struct {
	position int
	id, name string
	args     strings.Builder
	started  bool
	// custom is a call the provider made in the custom shape, whose input is
	// already free text
	custom bool
}

// stream reads one provider answer.
type stream struct {
	body    io.ReadCloser
	reader  *bufio.Reader
	meter   meter
	queue   []llm.Delta
	calls   []*callIn
	byIndex map[int]*callIn
	// settled counts calls already given whole, so a later batch keeps
	// counting positions on
	settled int
	// wrapped names custom tools sent as functions with one input argument:
	// their calls come back unwrapped, without fragments
	wrapped map[string]bool
	started bool
	// keep says the request was the client's own body: each event's bytes
	// travel on its first delta
	keep bool
	done bool
	// arguments counts the argument bytes of the turn's calls held so far
	arguments int
	close     sync.Once
	closed    error
}

func newStream(body io.ReadCloser, keep bool) *stream {
	return &stream{body: body, reader: bufio.NewReaderSize(body, 64<<10), byIndex: map[int]*callIn{}, keep: keep}
}

func (s *stream) Next() (llm.Delta, error) {
	for {
		if len(s.queue) > 0 {
			delta := s.queue[0]
			s.queue = s.queue[1:]
			return delta, nil
		}
		if s.done {
			return llm.Delta{}, io.EOF
		}
		data, raw, err := s.event()
		if err != nil && !errors.Is(err, io.EOF) {
			s.done = true
			return llm.Delta{}, err
		}
		queued := len(s.queue)
		switch {
		case errors.Is(err, io.EOF) || string(data) == "[DONE]":
			if s.keep && err == nil {
				// what follows the terminator still belongs to the stream
				rest, readErr := readCapped(s.reader, maxEvent-len(raw), "The provider sent more than 16 MiB after the end of its stream.")
				if readErr != nil {
					s.done = true
					return llm.Delta{}, readErr
				}
				raw = append(raw, rest...)
			}
			s.settle()
			s.done = true
		case len(data) > 0:
			var ch chunkIn
			if json.Unmarshal(data, &ch) != nil {
				s.done = true
				return llm.Delta{}, errors.New("The provider's stream held a piece that is not JSON.")
			}
			if !isNull(ch.Error) && len(ch.Choices) == 0 {
				s.done = true
				return llm.Delta{}, errors.New(errorMessage(ch.Error))
			}
			s.meter.chunk(&ch)
			if err := s.read(&ch); err != nil {
				s.done = true
				s.queue = nil
				return llm.Delta{}, err
			}
		}
		s.attach(queued, raw)
	}
}

// attach puts an event's exact bytes on the first delta it produced, or on
// a delta of its own when it produced none, so a client of this same
// protocol can be sent the provider's stream unchanged.
func (s *stream) attach(first int, raw []byte) {
	if !s.keep || len(raw) == 0 {
		return
	}
	if first < len(s.queue) {
		s.queue[first].Raw = raw
		return
	}
	s.queue = append(s.queue, llm.Delta{Raw: raw})
}

// event returns the data of the next server-sent event and the event's
// exact bytes, framing included. A block without data (a comment, a ping, a
// stray blank line) comes back with empty data. A body that is one JSON
// object, from a server that ignored stream, is returned whole as one event
// whose bytes are not kept, since they are no stream a client could be
// sent. io.EOF comes with whatever bytes were left. The event's bytes are
// the only buffer while it is read; its data is taken out once it is whole.
func (s *stream) event() ([]byte, []byte, error) {
	var raw []byte
	for {
		start := len(raw)
		var err error
		raw, err = s.appendLine(raw)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, nil, err
		}
		line := raw[start:]
		if !s.started && bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) {
			s.started, s.keep = true, false
			rest, readErr := readCapped(s.reader, maxEvent-len(raw), "The provider's answer is longer than 16 MiB.")
			if readErr != nil {
				return nil, nil, readErr
			}
			return append(raw, rest...), nil, nil
		}
		if len(raw) > 0 {
			s.started = true
		}
		if errors.Is(err, io.EOF) {
			if len(raw) == 0 {
				return nil, nil, io.EOF
			}
			return eventData(raw), raw, nil
		}
		if len(bytes.TrimRight(line, "\r\n")) == 0 {
			return eventData(raw), raw, nil
		}
	}
}

// appendLine reads one line with its terminator onto raw, failing before a
// line would pass maxLine or the event maxEvent. Every raw byte counts,
// field names and line ends included.
func (s *stream) appendLine(raw []byte) ([]byte, error) {
	start := len(raw)
	for {
		piece, err := s.reader.ReadSlice('\n')
		if len(raw)-start+len(piece) > maxLine {
			return raw, fault("The provider sent a stream line longer than 8 MiB.")
		}
		if len(raw)+len(piece) > maxEvent {
			return raw, fault("The provider sent a stream event longer than 16 MiB.")
		}
		raw = growEvent(raw, len(piece))
		raw = append(raw, piece...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return raw, err
		}
	}
}

// growEvent makes room for n more bytes, doubling but never past maxEvent,
// so an event at its bound holds at most its bound and the half it grew
// from.
func growEvent(raw []byte, n int) []byte {
	if cap(raw)-len(raw) >= n {
		return raw
	}
	grown := make([]byte, len(raw), min(max(2*cap(raw), len(raw)+n, 4096), maxEvent))
	copy(grown, raw)
	return grown
}

// readCapped reads the rest of r, failing with message past limit bytes.
func readCapped(r io.Reader, limit int, message string) ([]byte, error) {
	rest, err := io.ReadAll(io.LimitReader(r, int64(max(limit, 0))+1))
	if err != nil {
		return nil, err
	}
	if len(rest) > limit {
		return nil, fault(message)
	}
	return rest, nil
}

// eventData joins the data lines of a whole event. It walks the event's one
// buffer in place, once to size the data and once to copy it: a slice of
// strings, one per line, would cost a header for every empty data: line,
// many times the bytes it was sent as.
func eventData(raw []byte) []byte {
	size, lines := 0, 0
	dataLines(raw, func(value []byte) {
		size += len(value)
		lines++
	})
	if lines == 0 {
		return nil
	}
	data := make([]byte, 0, size+lines-1)
	written := 0
	dataLines(raw, func(value []byte) {
		if written > 0 {
			data = append(data, '\n')
		}
		written++
		data = append(data, value...)
	})
	return data
}

// dataLines calls each with the value of every data: line of raw.
func dataLines(raw []byte, each func([]byte)) {
	for len(raw) > 0 {
		line := raw
		if end := bytes.IndexByte(raw, '\n'); end >= 0 {
			line, raw = raw[:end], raw[end+1:]
		} else {
			raw = nil
		}
		if value, ok := bytes.CutPrefix(bytes.TrimRight(line, "\r"), []byte("data:")); ok {
			each(bytes.TrimPrefix(value, []byte(" ")))
		}
	}
}

func (s *stream) read(ch *chunkIn) error {
	for _, choice := range ch.Choices {
		if choice.Index != 0 {
			continue
		}
		body := choice.Delta
		if body == nil {
			body = choice.Message
		}
		if body != nil {
			if text, reasoning := body.text(), body.reasoning(); text != "" || reasoning != "" {
				s.queue = append(s.queue, llm.Delta{Text: text, Reasoning: reasoning})
			}
			for _, call := range body.ToolCalls {
				if err := s.toolCall(call); err != nil {
					return err
				}
			}
		}
		if choice.FinishReason != "" {
			s.settle()
		}
	}
	return nil
}

func (s *stream) toolCall(in toolCallIn) error {
	call := s.byIndex[in.Index]
	if call == nil {
		if len(s.calls) >= maxCalls {
			return fault("The provider started more than 1024 tool calls in one turn.")
		}
		call = &callIn{position: s.settled + len(s.calls)}
		s.byIndex[in.Index] = call
		s.calls = append(s.calls, call)
	}
	if in.ID != "" && call.id == "" {
		call.id = in.ID
	}
	var name, fragment string
	switch {
	case in.Custom != nil:
		call.custom = true
		name, fragment = in.Custom.Name, in.Custom.Input
	case in.Function != nil:
		name, fragment = in.Function.Name, argumentsText(in.Function.Arguments)
	}
	if !call.started && name != "" {
		call.name = name
	}
	s.arguments += len(fragment)
	if s.arguments > maxArguments {
		return fault("The provider sent tool call arguments longer than 16 MiB.")
	}
	call.args.WriteString(fragment)
	if call.started || call.name == "" {
		if call.started && fragment != "" && s.fragments(call) {
			s.queue = append(s.queue, llm.Delta{ToolArgs: &llm.ToolArgDelta{Index: call.position, ID: call.id, Name: call.name, Fragment: fragment}})
		}
		return nil
	}
	call.started = true
	if call.id == "" {
		call.id = textcalls.NewID()
	}
	s.queue = append(s.queue, llm.Delta{ToolStart: &llm.ToolCall{ID: call.id, Name: call.name}})
	// arguments that came before the name go out now
	if early := call.args.String(); early != "" && s.fragments(call) {
		s.queue = append(s.queue, llm.Delta{ToolArgs: &llm.ToolArgDelta{Index: call.position, ID: call.id, Name: call.name, Fragment: early}})
	}
	return nil
}

func (s *stream) fragments(call *callIn) bool {
	return call.custom || !s.wrapped[call.name]
}

// settle gives every call of the turn whole, once.
func (s *stream) settle() {
	if len(s.calls) == 0 {
		return
	}
	var calls []llm.ToolCall
	for _, call := range s.calls {
		if !call.started {
			// a call that never named its tool cannot run
			continue
		}
		arguments := call.args.String()
		if !call.custom && s.wrapped[call.name] {
			arguments = unwrapInput(arguments)
		}
		calls = append(calls, llm.ToolCall{ID: call.id, Name: call.name, Arguments: arguments})
	}
	s.settled += len(s.calls)
	s.calls = nil
	s.arguments = 0
	s.byIndex = map[int]*callIn{}
	if len(calls) > 0 {
		s.queue = append(s.queue, llm.Delta{ToolCalls: calls})
	}
}

// unwrapInput reads a custom tool's free text back out of the one input
// argument it was offered with.
func unwrapInput(arguments string) string {
	var wrapped struct {
		Input *string `json:"input"`
	}
	if json.Unmarshal([]byte(arguments), &wrapped) == nil && wrapped.Input != nil {
		return *wrapped.Input
	}
	return arguments
}

func (s *stream) Final() llm.Final { return s.meter.final() }

func (s *stream) Close() error {
	s.close.Do(func() { s.closed = s.body.Close() })
	return s.closed
}
