package responses

import (
	"bufio"
	"bytes"
)

// sseEvent is one server-sent event. Its data is valid until the parser
// reads its next line.
type sseEvent struct {
	name string
	data []byte
}

// sseParser assembles server-sent events from lines. Comment lines, which
// providers send to keep a connection open, are skipped. An event whose data
// grows past maxEvent sets over, and the parser takes nothing more.
type sseParser struct {
	name    string
	data    capBuf
	hasData bool
	over    bool
}

// line takes one line, with or without its line ending, and returns the
// event it completes.
func (p *sseParser) line(l []byte) (sseEvent, bool) {
	if p.over {
		return sseEvent{}, false
	}
	l = bytes.TrimRight(l, "\r\n")
	if len(l) == 0 {
		return p.flush()
	}
	if l[0] == ':' {
		return sseEvent{}, false
	}
	field, value, _ := bytes.Cut(l, []byte(":"))
	value = bytes.TrimPrefix(value, []byte(" "))
	switch string(field) {
	case "event":
		p.name = string(value)
	case "data":
		p.data.limit = maxEvent
		ok := !p.hasData || p.data.write([]byte{'\n'})
		if !ok || !p.data.write(value) {
			p.over = true
			return sseEvent{}, false
		}
		p.hasData = true
	}
	return sseEvent{}, false
}

// flush returns the event in progress, as a blank line or the end of the
// stream completes it.
func (p *sseParser) flush() (sseEvent, bool) {
	if !p.hasData || p.over {
		p.name = ""
		return sseEvent{}, false
	}
	ev := sseEvent{name: p.name, data: p.data.b}
	p.name = ""
	p.data.reset()
	p.hasData = false
	return ev, true
}

// lineReader reads lines of at most maxLine bytes.
type lineReader struct {
	br  *bufio.Reader
	buf capBuf
}

// next returns the next line with its ending, valid until the next call. A
// line past maxLine is errLineTooLong; the bytes it held are let go.
func (r *lineReader) next() ([]byte, error) {
	r.buf.limit = maxLine
	r.buf.reset()
	for {
		frag, err := r.br.ReadSlice('\n')
		if err != bufio.ErrBufferFull && len(r.buf.b) == 0 {
			return frag, err
		}
		if !r.buf.write(frag) {
			r.buf.b = nil
			return nil, errLineTooLong
		}
		if err != bufio.ErrBufferFull {
			return r.buf.b, err
		}
	}
}
