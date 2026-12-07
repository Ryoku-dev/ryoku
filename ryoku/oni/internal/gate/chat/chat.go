// Package chat is the OpenAI Chat Completions protocol for the Gate: it
// decodes a client's POST /v1/chat/completions, answers in chat.completion
// chunks or one chat.completion object, and speaks the same protocol to any
// provider under its base URL at /chat/completions. A model without native
// tool calls is given its tools as prompt text in a textcalls dialect and its
// text is read back into calls.
//
// References: the Chat Completions create and streaming-events pages of the
// OpenAI API reference (developers.openai.com/api/reference/resources/chat),
// and the error codes guide (developers.openai.com/api/docs/guides/error-codes).
package chat

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

// protocolName is how llm.Origin and Extra keys name this protocol.
const protocolName = string(proto.Chat)

// extraPrefix namespaces this protocol's settings in llm.Request.Extra.
const extraPrefix = protocolName + "."

// Codec is the Chat Completions protocol. The zero value is not ready; use
// New.
type Codec struct {
	now   func() time.Time
	newID func() string
}

var _ proto.Codec = (*Codec)(nil)

// New returns the Chat Completions codec.
func New() *Codec {
	return &Codec{now: time.Now, newID: randomHex}
}

// Kind names the protocol.
func (c *Codec) Kind() proto.Kind { return proto.Chat }

func randomHex() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// useOrigin says whether the provider request is the client's own body: the
// client spoke this protocol and the model needs no text tool dialect, which
// only the neutral form can render.
func useOrigin(req llm.Request, target proto.Target) bool {
	if req.Origin == nil || req.Origin.Protocol != protocolName {
		return false
	}
	return modelDialect(target) == "" || len(req.Tools) == 0
}

// textDialect is the dialect a request's tools are written in, empty for
// native tool calls.
func textDialect(req llm.Request, target proto.Target) string {
	if len(req.Tools) == 0 || useOrigin(req, target) {
		return ""
	}
	return modelDialect(target)
}

// modelDialect is the target's text dialect, empty for a model with native
// tool calls ("native" or no name).
func modelDialect(target proto.Target) string {
	if textcalls.Valid(target.Abilities.ToolDialect) {
		return target.Abilities.ToolDialect
	}
	return ""
}
