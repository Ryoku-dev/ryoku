package harness

import "bytes"

// OutputLimit bounds what Oni keeps from one harness process; an answer must
// still fit a single daemon reply.
const OutputLimit = 256 << 10

// OutputBuffer keeps the first OutputLimit bytes of a harness stream and keeps
// draining a noisy child after the limit is reached.
type OutputBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *OutputBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := OutputLimit - b.Len()
	if len(p) > remaining {
		b.overflow = true
		p = p[:remaining]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}

// Overflowed reports whether the stream exceeded OutputLimit.
func (b *OutputBuffer) Overflowed() bool { return b.overflow }
