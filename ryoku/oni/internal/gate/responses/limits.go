package responses

import (
	"errors"

	"ryoku/oni/internal/gate/proto"
)

// Caps on what a provider's answer may make this codec hold, so a provider
// that never ends a line, an event or a tool call cannot grow the Gate's
// memory without limit.
const (
	maxLine  = 8 << 20  // one line of the stream
	maxEvent = 16 << 20 // one event's data, and the bytes kept to relay it
	maxHeld  = 16 << 20 // any other text held while it is assembled
	// maxItems caps the output items one answer may announce, as each is
	// remembered until the answer ends.
	maxItems = 1 << 16
)

var errLineTooLong = errors.New("line too long")

// tooBig is the upstream fault for a provider that went past a cap.
func tooBig(what string) *proto.Problem {
	return &proto.Problem{
		Status:  502,
		Code:    proto.CodeUpstream,
		Message: "The provider sent " + what + ", more than the Gate accepts, so the answer was stopped.",
	}
}

// capBuf is a byte buffer that refuses to grow past its limit. It grows four
// times at a step, so the memory it allocates on the way to the limit stays
// under one and a half times the limit.
type capBuf struct {
	b     []byte
	limit int
}

func (c *capBuf) grow(n int) bool {
	need := len(c.b) + n
	if need > c.limit {
		return false
	}
	if need > cap(c.b) {
		size := min(max(need, 4*cap(c.b), 4096), c.limit)
		b := make([]byte, len(c.b), size)
		copy(b, c.b)
		c.b = b
	}
	return true
}

func (c *capBuf) write(p []byte) bool {
	if !c.grow(len(p)) {
		return false
	}
	c.b = append(c.b, p...)
	return true
}

func (c *capBuf) writeString(s string) bool {
	if !c.grow(len(s)) {
		return false
	}
	c.b = append(c.b, s...)
	return true
}

// reset empties the buffer, letting a large one go so one big event does not
// pin its memory for the rest of the answer.
func (c *capBuf) reset() {
	if cap(c.b) > 1<<20 {
		c.b = nil
		return
	}
	c.b = c.b[:0]
}
