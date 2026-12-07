// Package anthropic speaks Anthropic Messages for the Gate, both as the
// endpoint Claude Code and other Anthropic clients call and as the protocol
// of providers that serve it (the Anthropic API with a key, and the
// Anthropic-shaped endpoints other vendors offer).
//
// References: platform.claude.com/docs/en/api/messages,
// /api/messages-count-tokens, /api/models-list, /api/errors,
// /build-with-claude/streaming, /build-with-claude/extended-thinking and
// /build-with-claude/adaptive-thinking, read on 2026-12-06, and requests
// recorded from claude 2.1.332 (testdata/claude-*.json).
package anthropic

import (
	"crypto/rand"
	"encoding/hex"

	"ryoku/oni/internal/gate/proto"
)

// Version is the anthropic-version header every request to a provider
// carries unless the client sent its own.
const Version = "2023-06-01"

// messagesPath is the protocol's own path under a provider's base URL.
const messagesPath = "/v1/messages"

// extraPrefix namespaces this protocol's settings in llm.Request.Extra.
const extraPrefix = "anthropic."

// Codec is the Anthropic Messages protocol. The zero value is ready.
type Codec struct{}

// New returns the codec.
func New() Codec { return Codec{} }

// Kind names the protocol.
func (Codec) Kind() proto.Kind { return proto.Anthropic }

var _ proto.Codec = Codec{}

// newID is a fresh id with the given prefix, shaped like Anthropic's own
// (letters, digits and underscores only, which tool-use ids must be).
func newID(prefix string) string {
	b := make([]byte, 12)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
