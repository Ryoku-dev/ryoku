// Package llm holds the neutral model request and stream types. The Gate
// decodes each client protocol into them and encodes them for the upstream
// it routes to, so one codec per protocol meets every other through here.
// Content stays the text body of every message, so callers that build plain
// system and user messages ignore the fields a tool-using turn adds.
package llm

import (
	"context"
	"encoding/json"
)

// Role is a chat message role.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Image is an image sent with a user or tool message.
type Image struct {
	Mime string
	Data []byte
}

// ToolCall is one tool call the model asked for. Arguments is the raw JSON
// object the model produced for a function tool, or the free text it wrote
// for a custom tool.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Thinking is one block of an assistant's reasoning, replayed verbatim on the
// next request where the provider needs it. Signature is the provider's seal
// on it (an Anthropic signature, an OpenAI encrypted reasoning id); Redacted
// is reasoning the provider returned only sealed.
type Thinking struct {
	Text      string
	Signature string
	Redacted  []byte
}

// Message is one chat message.
type Message struct {
	Role    Role
	Content string
	// Images ride on user messages, and on tool messages for a tool that
	// returned pictures (a screenshot, an image read). The Gate sends a tool
	// message's images the way the routed model can take them, or says they
	// were left out.
	Images []Image
	// ToolCalls and Thinking ride on assistant messages.
	ToolCalls []ToolCall
	Thinking  []Thinking
	// ToolCallID and Name identify the call a tool message answers; IsError
	// marks a call that failed.
	ToolCallID string
	Name       string
	IsError    bool
	// Cache marks a prompt-cache breakpoint after this message, for shapes
	// with explicit caching; others ignore it.
	Cache bool
}

// Tool kinds: Tool.Kind. Empty is a function tool.
const (
	ToolFunction = "function"
	ToolCustom   = "custom"
)

// Tool is a tool the model may call. A function tool takes a JSON object
// described by Parameters, a JSON Schema. A custom tool takes free text,
// shaped by Format (a grammar or plain text, in the Responses shape) when
// the client gave one.
type Tool struct {
	Kind        string
	Name        string
	Description string
	Parameters  json.RawMessage
	Format      json.RawMessage
}

// Reasoning effort: Request.Reasoning. Empty leaves it to the provider.
const (
	EffortOff    = "off"
	EffortLow    = "low"
	EffortMedium = "medium"
	EffortHigh   = "high"
)

// Tool choices beside a tool's name: Request.ToolChoice. Empty is auto when
// tools are sent.
const (
	ToolChoiceAuto     = "auto"
	ToolChoiceNone     = "none"
	ToolChoiceRequired = "required"
)

// Request is one model request. Model is a route (oni/auto, oni/fast,
// oni/smart, oni/local or one the user named) or an exact provider/model.
// An exact model fails over to auto unless Strict is set, which a model the
// user pinned for the conversation does: it must not silently change.
type Request struct {
	Model     string
	Strict    bool
	LocalOnly bool
	// Light is Oni's own small work (titles, summaries, classifiers): with
	// no exact model it goes to the smallest local model that fits, never to
	// a paid one. A client request never sets it.
	Light       bool
	Messages    []Message
	Tools       []Tool
	Temperature *float64
	TopP        *float64
	MaxTokens   int
	// Reasoning is how hard a model with reasoning thinks: one of the
	// Effort values, or empty for the provider's default.
	Reasoning string
	// ToolChoice is one of the ToolChoice values or a tool's name, which
	// forces that tool.
	ToolChoice string
	// ParallelToolCalls says whether the model may ask for several calls in
	// one turn; nil leaves it to the provider.
	ParallelToolCalls *bool
	Stop              []string
	// ResponseFormat is the client's structured output request (a JSON
	// schema or JSON mode) in the Chat Completions shape; a codec for another
	// protocol translates it.
	ResponseFormat json.RawMessage
	// User is a stable key for the conversation, such as a session or user
	// id the client sent, which keeps one answering model for it.
	User     string
	Metadata map[string]string
	// Extra holds settings of the client's protocol that no field above
	// carries, keyed "<protocol>.<name>" ("chat.logit_bias"). A codec renders
	// only the keys of its own protocol and ignores the rest.
	Extra map[string]json.RawMessage
	// Origin is the request as the client sent it. A provider that speaks
	// the client's own protocol is sent this body with only the model name
	// changed, so nothing the neutral form cannot carry is lost. Nil for a
	// request Oni builds itself.
	Origin *Origin
}

// Origin is a client's own request.
type Origin struct {
	// Protocol names the wire protocol of Raw: "chat", "anthropic" or
	// "responses".
	Protocol string
	// Raw is the body, with tool results already passed through the savers.
	Raw []byte
	// Header is the client's request headers.
	Header map[string][]string
}

// ToolArgDelta is one fragment of a tool call's arguments while the model
// writes them. Index is the call's position in the turn.
type ToolArgDelta struct {
	Index    int
	ID       string
	Name     string
	Fragment string
}

// Delta is one streamed increment. A tool call streams as ToolStart once its
// id and name are known, then zero or more ToolArgs fragments, then the whole
// call once in ToolCalls. A consumer must accept a stream that skips the
// fragments and sends only ToolStart and the whole call, as a provider that
// does not stream arguments does. Signature closes the current reasoning
// block.
//
// Raw is the provider's own bytes for this increment: whole stream events,
// framing included. A codec sets it only while it reads the answer to a
// request it sent as the client's own body (Request.Origin in its
// protocol), and then every byte of the provider's stream appears in some
// delta's Raw, in order; an event the neutral fields cannot show travels as
// a delta with Raw alone. The same codec, answering a streaming client,
// writes Raw unchanged in place of its own rendering, so such an answer
// loses nothing. Anything else ignores Raw.
type Delta struct {
	Text      string
	Reasoning string
	Signature string
	ToolStart *ToolCall
	ToolArgs  *ToolArgDelta
	ToolCalls []ToolCall
	Raw       []byte
}

// Usage counts tokens; Estimated marks counts the provider did not report.
// CacheRead and CacheWrite are the input tokens served from and written to
// the provider's prompt cache, part of Input. Reasoning is the output tokens
// spent thinking, part of Output.
type Usage struct {
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
	Reasoning  int
	Estimated  bool
}

// Finish reasons.
const (
	FinishStop      = "stop"
	FinishToolCalls = "tool_calls"
	FinishLength    = "length"
	FinishFilter    = "content_filter"
)

// Final describes a finished stream.
type Final struct {
	// Model is the provider/model that answered.
	Model    string
	Provider string
	Finish   string
	Usage    Usage
	// Attempts counts the upstream calls made, failovers included.
	Attempts int
	// Context is the context window in tokens of the model that answered, 0
	// when unknown.
	Context int
	// Reason is why this model answered, as the Gate records it.
	Reason string
}

// Stream yields deltas. Next returns io.EOF after the last delta; Final is
// valid from then on.
type Stream interface {
	Next() (Delta, error)
	Final() Final
	Close() error
}

// NoRoute is the error for a request that nothing in use can take. Its text
// already says why and what to do, so a caller shows it as it is.
type NoRoute struct {
	Reason   string
	NoVision bool
}

func (e *NoRoute) Error() string { return e.Reason }

// Client starts model requests.
type Client interface {
	Stream(ctx context.Context, req Request) (Stream, error)
}
