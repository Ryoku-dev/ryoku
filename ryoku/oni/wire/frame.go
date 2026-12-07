package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
)

// Ready is the byte a server writes once it accepted and checked a peer. A
// client that never saw it has sent nothing, so it may safely retry.
const Ready byte = 0x01

// Refused is the byte a server writes in place of Ready when it will not
// serve the peer at all; one message frame with a failed reply follows,
// whose error says why. Retrying would only meet the same refusal.
const Refused byte = 0x02

// Size limits of one frame payload.
const (
	MaxMessage = 4 << 20
	MaxChunk   = 64 << 10
)

// FrameType is the first byte of a frame.
type FrameType byte

const (
	FrameMessage  FrameType = 'J'
	FrameInput    FrameType = 'I'
	FrameInputEnd FrameType = 'C'
	FrameOutput   FrameType = 'O'
	FrameError    FrameType = 'E'
)

// Frame is one unit on the wire.
type Frame struct {
	Type    FrameType
	Payload []byte
}

func frameLimit(t FrameType) (int, bool) {
	switch t {
	case FrameMessage:
		return MaxMessage, true
	case FrameInput, FrameOutput, FrameError:
		return MaxChunk, true
	case FrameInputEnd:
		return 0, true
	}
	return 0, false
}

// ReadFrame reads one frame. It checks the type and the length before it
// allocates, so a hostile peer cannot make it reserve more than a cap. A
// clean end before the first byte returns io.EOF; a frame cut short returns
// io.ErrUnexpectedEOF.
func ReadFrame(r io.Reader) (Frame, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:1]); err != nil {
		return Frame{}, err
	}
	if _, err := io.ReadFull(r, head[1:]); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return Frame{}, err
	}
	t := FrameType(head[0])
	limit, ok := frameLimit(t)
	if !ok {
		return Frame{}, NewError(CodeInvalid, fmt.Sprintf("the frame type %q is unknown", head[0]))
	}
	n := binary.BigEndian.Uint32(head[1:])
	if uint64(n) > uint64(limit) {
		return Frame{}, NewError(CodeTooLarge, fmt.Sprintf("a %c frame of %d bytes is over its limit of %d bytes", t, n, limit))
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return Frame{}, err
	}
	return Frame{Type: t, Payload: payload}, nil
}

// WriteFrame writes one frame in a single gathered write.
func WriteFrame(w io.Writer, t FrameType, payload []byte) error {
	limit, ok := frameLimit(t)
	if !ok {
		return NewError(CodeInvalid, fmt.Sprintf("the frame type %q is unknown", byte(t)))
	}
	if len(payload) > limit {
		return NewError(CodeTooLarge, fmt.Sprintf("a %c frame of %d bytes is over its limit of %d bytes", t, len(payload), limit))
	}
	var head [5]byte
	head[0] = byte(t)
	binary.BigEndian.PutUint32(head[1:], uint32(len(payload)))
	if len(payload) == 0 {
		_, err := w.Write(head[:])
		return err
	}
	bufs := net.Buffers{head[:], payload}
	_, err := bufs.WriteTo(w)
	return err
}
