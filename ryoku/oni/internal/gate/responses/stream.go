package responses

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Stream reads a provider's streamed answer. A provider that answers with
// one response object instead of events is read the same way. When the
// request was the client's own body, every event also keeps its exact bytes
// in Delta.Raw, so a Responses client gets the provider's stream unchanged.
func (Codec) Stream(resp *http.Response, req llm.Request, target proto.Target) llm.Stream {
	s := &stream{
		body: resp.Body,
		lr:   lineReader{br: bufio.NewReaderSize(resp.Body, 64<<10)},
		r:    newReader(),
		raw:  req.Origin != nil && req.Origin.Protocol == string(proto.Responses),
		held: capBuf{limit: maxEvent},
	}
	if media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); media == "application/json" {
		// One JSON object cannot be relayed as events; the Responder renders
		// it from the neutral form instead.
		s.raw = false
		s.whole()
	}
	return s
}

type stream struct {
	body io.ReadCloser
	lr   lineReader
	p    sseParser
	r    *reader
	done bool
	err  error
	// raw keeps the provider's bytes; held are those read since the last
	// delta took its share.
	raw  bool
	held capBuf
}

func (s *stream) Next() (llm.Delta, error) {
	for {
		if len(s.r.out) > 0 {
			d := s.r.out[0]
			s.r.out = s.r.out[1:]
			return d, nil
		}
		if s.r.failure != nil {
			s.fail(s.r.failure)
		}
		if s.err != nil {
			return llm.Delta{}, s.err
		}
		// A relayed stream is read to its end, so bytes after the closing
		// event still reach the client.
		if s.done || (s.r.ended && !s.raw) {
			s.close()
			return llm.Delta{}, io.EOF
		}
		line, err := s.lr.next()
		if errors.Is(err, errLineTooLong) {
			s.fail(tooBig("a line longer than 8 MiB"))
			continue
		}
		if len(line) > 0 {
			if s.raw && !s.held.write(line) {
				s.fail(tooBig("an event longer than 16 MiB"))
				continue
			}
			ev, ok := s.p.line(line)
			switch {
			case s.p.over:
				s.fail(tooBig("an event longer than 16 MiB"))
				continue
			case ok:
				s.event(ev)
			case s.raw && len(bytes.TrimRight(line, "\r\n")) == 0 && !s.p.hasData:
				// A blank line that ends no event closes a keep-alive
				// comment: pass it on now so the client's connection stays
				// alive too.
				s.relayHeld()
			}
		}
		if err != nil {
			if ev, ok := s.p.flush(); ok {
				s.event(ev)
			}
			s.relayHeld()
			s.r.end()
			s.done = true
			if !errors.Is(err, io.EOF) {
				s.err = err
			}
		}
	}
}

// fail ends the stream with err and lets go of what it held.
func (s *stream) fail(err *proto.Problem) {
	s.err, s.r.failure = err, nil
	s.held = capBuf{}
	s.p = sseParser{}
	s.lr.buf = capBuf{}
	s.close()
}

// event reads one event and, when relaying, gives its bytes to the first
// delta it produced, or to a delta of its own when it produced none.
func (s *stream) event(ev sseEvent) {
	first := len(s.r.out)
	s.r.event(ev)
	if !s.raw || len(s.held.b) == 0 {
		return
	}
	b := bytes.Clone(s.held.b)
	s.held.reset()
	if len(s.r.out) > first {
		s.r.out[first].Raw = b
		return
	}
	s.r.out = append(s.r.out, llm.Delta{Raw: b})
}

// relayHeld passes on bytes no event claimed.
func (s *stream) relayHeld() {
	if !s.raw || len(s.held.b) == 0 {
		return
	}
	s.r.out = append(s.r.out, llm.Delta{Raw: bytes.Clone(s.held.b)})
	s.held.reset()
}

// whole reads a response object answer at once; it is one event, so it has
// an event's cap.
func (s *stream) whole() {
	data, err := io.ReadAll(io.LimitReader(s.body, maxEvent+1))
	s.done = true
	if err != nil {
		s.err = err
		return
	}
	if len(data) > maxEvent {
		s.fail(tooBig("an answer longer than 16 MiB"))
		return
	}
	var resp responseFields
	if json.Unmarshal(data, &resp) != nil {
		s.err = &proto.Problem{Status: 502, Code: proto.CodeUpstream, Message: "The provider's answer could not be read."}
		return
	}
	for i, it := range resp.Output {
		if it.Type == kindFunction || it.Type == kindCustom {
			s.r.startCall(i, it)
		}
		s.r.itemDone(i, it)
	}
	s.r.finish(resp)
}

func (s *stream) Final() llm.Final { return s.r.final }

func (s *stream) close() {
	if s.body != nil {
		s.body.Close()
		s.body = nil
	}
}

func (s *stream) Close() error {
	s.close()
	return nil
}
