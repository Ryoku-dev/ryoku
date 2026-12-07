// Package proto is what a wire protocol gives the Gate: decoding a client's
// request into the neutral form, answering in the client's own shape, and
// speaking the same protocol to a provider. The Gate knows no protocol beyond
// this interface, so adding one never touches routing.
package proto

import (
	"io"
	"net/http"

	"ryoku/oni/internal/llm"
)

// Kind names a protocol.
type Kind string

const (
	Chat      Kind = "chat"      // OpenAI Chat Completions
	Anthropic Kind = "anthropic" // Anthropic Messages
	Responses Kind = "responses" // OpenAI Responses
)

// Problem is an error the client is told about, in its own protocol's shape.
// Code is one of the wire error codes of this package; Message is a whole
// sentence a person can act on.
type Problem struct {
	Status     int
	Code       string
	Message    string
	RetryAfter int // seconds, 0 for none
}

func (p *Problem) Error() string { return p.Message }

// Problem codes.
const (
	CodeInvalid     = "invalid_request"
	CodeAuth        = "authentication"
	CodeNotFound    = "not_found"
	CodeTooLarge    = "request_too_large"
	CodeRateLimit   = "rate_limit"
	CodeUnavailable = "unavailable"
	CodeLocked      = "kura_locked"
	CodeUpstream    = "upstream"
	CodeInternal    = "internal"
)

// Inbound is one decoded client request.
type Inbound struct {
	Kind Kind
	// Model is the name the client sent, before the Gate resolved it.
	Model  string
	Stream bool
	// Request is the neutral form. Its Model equals Model.
	Request llm.Request
	// Raw is the body as received, kept for pass-through.
	Raw []byte
	// CountOnly marks a request that only wants its input tokens counted.
	CountOnly bool
	// Conversation is a stable key for this conversation when the protocol
	// carries one, empty otherwise.
	Conversation string
	// Native lists what only a provider speaking this same protocol can
	// honour and whose loss would break the request (a reference to a stored
	// response, a server-side tool the conversation depends on). When it is
	// not empty the Gate routes only to such providers.
	Native []string
	// Lossy lists what a translated request leaves out or shows as a
	// placeholder (an attached document, a server tool definition). Decode
	// never refuses a request for these: the neutral text carries a short
	// placeholder a model can read.
	Lossy []string
	// State is the codec's own data for its Responder.
	State any
}

// Abilities are what the routed model can take.
type Abilities struct {
	Tools           bool
	Vision          bool
	Reasoning       bool
	ReplayReasoning bool
	// ToolDialect names a text tool-call dialect for models without native
	// tool calls, empty for native.
	ToolDialect string
	Context     int
	MaxOutput   int
}

// Target is the provider endpoint a request goes to.
type Target struct {
	// BaseURL is the provider's base, without the protocol's own path.
	BaseURL string
	// Model is the provider's id for the model.
	Model     string
	Headers   http.Header
	Abilities Abilities
}

// ModelInfo is one entry of a model listing.
type ModelInfo struct {
	ID      string
	Name    string
	Owner   string
	Context int
	Created int64
}

// Responder writes the answer to the client in its protocol. Nothing is
// written before the first call, so a failure before any delta is still a
// plain HTTP error.
type Responder interface {
	Delta(llm.Delta) error
	Finish(llm.Final) error
	// Fail ends the answer with a problem: an HTTP error when nothing was
	// written yet, the protocol's in-stream error otherwise.
	Fail(Problem) error
}

// Observer watches the bytes of a passed-through answer and reports what it
// learned. It never changes them.
type Observer interface {
	io.Writer
	// Final is valid once the answer ended.
	Final() llm.Final
}

// Codec is one protocol, both directions.
type Codec interface {
	Kind() Kind

	// Decode turns a client request into the neutral form.
	Decode(header http.Header, body []byte) (*Inbound, *Problem)
	// Responder answers in.Stream or not, as the client asked.
	Responder(w http.ResponseWriter, in *Inbound) Responder
	// WriteProblem writes a whole error response in this protocol's shape.
	WriteProblem(w http.ResponseWriter, p Problem)
	// WriteCount answers a CountOnly request.
	WriteCount(w http.ResponseWriter, in *Inbound, tokens int)
	// WriteModels answers a model listing.
	WriteModels(w http.ResponseWriter, models []ModelInfo)

	// Upstream builds the provider request. When req.Origin is in this
	// codec's protocol the body is Origin.Raw through Rewrite with the model
	// set to target.Model, streaming switched on, and the protocol's own
	// headers carried over from Origin.Header; otherwise the request is
	// rendered from the neutral form. It always asks for a stream and
	// carries no credential.
	Upstream(req llm.Request, target Target) (*http.Request, error)
	// Stream reads a provider's streamed answer to the request Upstream
	// built from req and target, as neutral deltas. It owns and closes the
	// response body, and needs nothing from resp.Request.
	Stream(resp *http.Response, req llm.Request, target Target) llm.Stream
	// ErrorText pulls the human message out of a provider's error body.
	ErrorText(body []byte) string

	// Rewrite prepares a body for pass-through to a provider that speaks this
	// same protocol: it sets the model name and passes every tool-result
	// text through tool, changing nothing else. A nil tool leaves them.
	Rewrite(raw []byte, model string, tool func(string) string) ([]byte, error)
	// Observe returns a watcher for a passed-through answer.
	Observe(stream bool) Observer
}
