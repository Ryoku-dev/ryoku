// Package savers trims tool-result text before it reaches a model, so long,
// noisy or repeated output costs fewer tokens. Every rule is a pure function of
// the conversation so far: the same turns always give the same bytes, which
// keeps a provider's prompt cache matching turn after turn.
package savers

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// Level is how hard the savers work.
type Level string

const (
	Off    Level = "off"
	Safe   Level = "safe"
	Strong Level = "strong"
)

// repeatMin is the size a repeated result must exceed before a pointer is
// cheaper and still unambiguous to the model.
const repeatMin = 512

// Session is one request's view of a conversation's tool results. It is not
// safe for concurrent use; a request walks its conversation in order.
type Session struct {
	level Level
	store Store
	seen  map[[sha256.Size]byte]int
	count int
	saved int
}

// NewSession starts a view at the given level. A nil store means nothing is
// ever cut, because a cut must always be recoverable.
func NewSession(level Level, store Store) *Session {
	if level != Safe && level != Strong {
		// Savers are opt-in: a level this package does not know changes nothing.
		level = Off
	}
	return &Session{level: level, store: store, seen: map[[sha256.Size]byte]int{}}
}

// Keep writes the originals of the results this session cut, so `ryoni
// saved` finds them. Call it once a provider has taken the request.
func (s *Session) Keep() error {
	if s.store == nil {
		return nil
	}
	return s.store.Keep()
}

// Drop gives back the room held for the originals of a request no provider
// took, so nothing is written for it. After Keep it does nothing.
func (s *Session) Drop() {
	if s.store != nil {
		s.store.Drop()
	}
}

// ToolResult returns the text to send in place of one tool result. Call it once
// per tool result, in conversation order.
func (s *Session) ToolResult(text string) string {
	if s.level == Off {
		return text
	}
	s.count++
	out := s.reduce(text)
	s.saved += len(text) - len(out)
	return out
}

// SavedBytes is the number of bytes removed so far.
func (s *Session) SavedBytes() int {
	return s.saved
}

func (s *Session) reduce(text string) string {
	raw := []byte(text)
	sum := sha256.Sum256(raw)
	if first, ok := s.seen[sum]; ok {
		if len(text) > repeatMin {
			return repeatPointer(first)
		}
	} else {
		s.seen[sum] = s.count
	}
	// Binary output and structured data lose meaning when lines are rewritten.
	if !utf8.Valid(raw) || json.Valid(raw) {
		return text
	}
	out := clean(text)
	if s.level == Strong {
		out = s.cut(text, collapse(out))
	}
	return out
}

func repeatPointer(first int) string {
	return fmt.Sprintf("[Oni: this tool result is identical to tool result %d of this conversation, so it was left out.]", first)
}
