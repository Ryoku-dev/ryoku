// Package responses speaks the OpenAI Responses API for the Gate, both as the
// endpoint Codex and other Responses clients call (POST /v1/responses) and as
// the protocol of providers that serve it (the OpenAI API with a key, and the
// Responses-shaped endpoints other servers offer).
//
// References: developers.openai.com/api/reference/resources/responses (create,
// object, streaming events, input items) and the generated types of the
// official openai-python SDK (src/openai/types/responses), read on
// 2026-12-06, and requests recorded from codex-cli 0.160.0
// (testdata/codex-*.json).
package responses

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"ryoku/oni/internal/gate/proto"
)

// responsesPath is the protocol's own path under a provider's base URL, which
// already ends in the API version (https://api.openai.com/v1).
const responsesPath = "/responses"

// extraPrefix namespaces this protocol's settings in llm.Request.Extra.
const extraPrefix = "responses."

// Codec is the OpenAI Responses protocol. The zero value is ready.
type Codec struct{}

// New returns the codec.
func New() Codec { return Codec{} }

// Kind names the protocol.
func (Codec) Kind() proto.Kind { return proto.Responses }

var _ proto.Codec = Codec{}

// newID is a fresh id with the given prefix, shaped like OpenAI's own
// (resp_, msg_, fc_, rs_, ctc_ followed by hex). Tests replace it to get
// stable output.
var newID = func(prefix string) string {
	b := make([]byte, 16)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// now is the clock for created_at; tests replace it.
var now = func() int64 { return time.Now().Unix() }
