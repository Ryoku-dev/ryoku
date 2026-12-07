package responses

import (
	"bytes"
	"encoding/json"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Observe returns a watcher for a passed-through answer: it reads the same
// events Stream reads, so it reports the same usage, model and finish. It
// keeps the same caps as Stream; an answer past one is still relayed whole,
// and the watcher stops watching it.
func (Codec) Observe(stream bool) proto.Observer {
	return &observer{stream: stream, r: newReader(), pending: capBuf{limit: maxLine}, whole: capBuf{limit: maxEvent}}
}

type observer struct {
	stream  bool
	r       *reader
	p       sseParser
	pending capBuf
	whole   capBuf
	closed  bool
	// stopped marks an answer that went past a cap: what was learned before
	// stands, the rest is not read.
	stopped bool
}

// Write never fails, so the relay it watches never stops because of it.
func (o *observer) Write(b []byte) (int, error) {
	n := len(b)
	if o.stopped || o.closed {
		return n, nil
	}
	if !o.stream {
		if !o.whole.write(b) {
			o.stop()
		}
		return n, nil
	}
	for len(b) > 0 && !o.stopped {
		chunk := b
		i := bytes.IndexByte(b, '\n')
		if i >= 0 {
			chunk = b[:i+1]
		}
		b = b[len(chunk):]
		if !o.pending.write(chunk) {
			o.stop()
			break
		}
		if i >= 0 {
			o.line(o.pending.b)
			o.pending.reset()
		}
	}
	return n, nil
}

func (o *observer) line(l []byte) {
	ev, ok := o.p.line(l)
	if o.p.over {
		o.stop()
		return
	}
	if ok {
		o.r.event(ev)
		o.r.out = o.r.out[:0]
	}
	if o.r.ended && o.r.failure != nil {
		// A cap the reader keeps, or the provider's own failure: either way
		// nothing later changes what is reported.
		o.stop()
	}
}

// stop ends the watching and lets go of what it held.
func (o *observer) stop() {
	o.stopped = true
	o.pending = capBuf{}
	o.whole = capBuf{}
	o.p = sseParser{}
}

func (o *observer) Final() llm.Final {
	if !o.closed {
		o.closed = true
		switch {
		case o.stopped:
			o.r.end()
		case o.stream:
			if len(o.pending.b) > 0 {
				o.line(o.pending.b)
			}
			if ev, ok := o.p.flush(); ok {
				o.r.event(ev)
			}
			o.r.end()
		default:
			var resp responseFields
			if json.Unmarshal(o.whole.b, &resp) == nil {
				for i, it := range resp.Output {
					o.r.itemDone(i, it)
				}
				o.r.finish(resp)
			} else {
				o.r.end()
			}
		}
	}
	return o.r.final
}
