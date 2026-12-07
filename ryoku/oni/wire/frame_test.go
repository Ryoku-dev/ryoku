package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"testing/iotest"
)

func TestFrameRoundTripThroughPartialReads(t *testing.T) {
	frames := []Frame{
		{FrameMessage, []byte(`{"id":1,"op":"tool"}`)},
		{FrameInput, []byte("stdin bytes")},
		{FrameInputEnd, []byte{}},
		{FrameOutput, bytes.Repeat([]byte{'o'}, MaxChunk)},
		{FrameError, []byte("warning\n")},
	}
	var buf bytes.Buffer
	for _, f := range frames {
		if err := WriteFrame(&buf, f.Type, f.Payload); err != nil {
			t.Fatalf("write %c: %v", f.Type, err)
		}
	}
	r := iotest.OneByteReader(&buf)
	for _, want := range frames {
		got, err := ReadFrame(r)
		if err != nil {
			t.Fatalf("read %c: %v", want.Type, err)
		}
		if got.Type != want.Type || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("read %c with %d bytes, want %c with %d bytes", got.Type, len(got.Payload), want.Type, len(want.Payload))
		}
	}
	if _, err := ReadFrame(r); !errors.Is(err, io.EOF) {
		t.Fatalf("after the last frame got %v, want io.EOF", err)
	}
}

func TestFrameCutShort(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, FrameOutput, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	whole := buf.Bytes()
	for _, n := range []int{1, 3, 5, 7} {
		if _, err := ReadFrame(bytes.NewReader(whole[:n])); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("frame cut at %d bytes: got %v, want io.ErrUnexpectedEOF", n, err)
		}
	}
}

func header(t FrameType, n uint32) []byte {
	h := []byte{byte(t), 0, 0, 0, 0}
	binary.BigEndian.PutUint32(h[1:], n)
	return h
}

func TestFrameSizeCaps(t *testing.T) {
	cases := []struct {
		t     FrameType
		limit int
	}{
		{FrameMessage, MaxMessage},
		{FrameInput, MaxChunk},
		{FrameOutput, MaxChunk},
		{FrameError, MaxChunk},
		{FrameInputEnd, 0},
	}
	for _, c := range cases {
		// Only the header is present: a reader that checked the length after
		// allocating would report a short read instead of the cap.
		_, err := ReadFrame(bytes.NewReader(header(c.t, uint32(c.limit)+1)))
		if CodeOf(err) != CodeTooLarge {
			t.Errorf("reading a %c frame over its cap: got %v, want too_large", c.t, err)
		}
		if err := WriteFrame(io.Discard, c.t, make([]byte, c.limit+1)); CodeOf(err) != CodeTooLarge {
			t.Errorf("writing a %c frame over its cap: got %v, want too_large", c.t, err)
		}
		if err := WriteFrame(io.Discard, c.t, make([]byte, c.limit)); err != nil {
			t.Errorf("writing a %c frame at its cap: %v", c.t, err)
		}
	}
}

func TestFrameUnknownType(t *testing.T) {
	if _, err := ReadFrame(bytes.NewReader(header('X', 0))); CodeOf(err) != CodeInvalid {
		t.Fatalf("got %v, want invalid", err)
	}
}

func TestConnWriteChunkSplitsAtCap(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	payload := bytes.Repeat([]byte("0123456789"), (2*MaxChunk+5)/10+1)
	go func() {
		c := NewConn(a)
		_ = c.WriteChunk(FrameOutput, payload)
		_ = c.WriteChunk(FrameInputEnd, nil)
	}()
	r := NewConn(b)
	var got []byte
	for {
		f, err := r.ReadFrame()
		if err != nil {
			t.Fatal(err)
		}
		if f.Type == FrameInputEnd {
			break
		}
		if f.Type != FrameOutput || len(f.Payload) > MaxChunk {
			t.Fatalf("got a %c frame of %d bytes", f.Type, len(f.Payload))
		}
		got = append(got, f.Payload...)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled %d bytes, want %d", len(got), len(payload))
	}
}

func TestConnRefusesMessageWhereChunkArrives(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() { _ = NewConn(a).WriteChunk(FrameOutput, []byte("x")) }()
	if _, err := NewConn(b).ReadMessage(); CodeOf(err) != CodeInvalid {
		t.Fatalf("got %v, want invalid", err)
	}
}
