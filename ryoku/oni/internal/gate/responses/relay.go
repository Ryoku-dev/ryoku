package responses

import (
	"bytes"
	"encoding/json"
	"net/http"

	"ryoku/oni/internal/llm"
)

// relay is a streaming answer made of the provider's own events, which a
// Responses provider sent for the client's own body. They go to the client
// unchanged, so nothing the neutral form cannot show is lost.
type relay struct {
	// decided is set by the first delta: an answer is relayed when that
	// delta carries the provider's bytes, and rendered otherwise.
	decided bool
	on      bool
	// closed marks a relayed closing event (completed, incomplete, failed
	// or error), after which the answer needs nothing more.
	closed bool
	// nextSeq follows the provider's sequence numbers, for an error event
	// this codec adds after them.
	nextSeq int
	// open marks relayed bytes that stop inside an event, which a further
	// event must first close.
	open bool
	p    sseParser
}

// relaying writes a relayed delta and reports whether the delta was handled
// that way. A delta without bytes in a relayed answer, or with bytes in a
// rendered one, cannot be mixed in faithfully: the first is dropped, the
// second is rendered from its neutral fields.
func (r *responder) relaying(d llm.Delta) bool {
	if !r.stream {
		return false
	}
	if !r.relay.decided {
		r.relay.decided = true
		r.relay.on = d.Raw != nil
	}
	if !r.relay.on {
		return false
	}
	if len(d.Raw) == 0 {
		return true
	}
	if !r.started {
		r.started = true
		h := r.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		r.w.WriteHeader(http.StatusOK)
	}
	if r.err == nil {
		if _, err := r.w.Write(d.Raw); err != nil {
			r.err = err
		} else if f, ok := r.w.(http.Flusher); ok {
			f.Flush()
		}
	}
	r.watch(d.Raw)
	r.relay.open = r.relay.p.hasData || d.Raw[len(d.Raw)-1] != '\n'
	return true
}

// watch reads the relayed events for a closing one and the last sequence
// number.
func (r *responder) watch(raw []byte) {
	for len(raw) > 0 {
		line := raw
		if i := bytes.IndexByte(raw, '\n'); i >= 0 {
			line, raw = raw[:i+1], raw[i+1:]
		} else {
			raw = nil
		}
		ev, ok := r.relay.p.line(line)
		if !ok {
			continue
		}
		var head struct {
			Type           string `json:"type"`
			SequenceNumber *int   `json:"sequence_number"`
		}
		if json.Unmarshal(ev.data, &head) != nil {
			continue
		}
		if head.Type == "" {
			head.Type = ev.name
		}
		if head.SequenceNumber != nil && *head.SequenceNumber >= r.relay.nextSeq {
			r.relay.nextSeq = *head.SequenceNumber + 1
		}
		switch head.Type {
		case "response.completed", "response.incomplete", "response.failed", "error":
			r.relay.closed = true
		}
	}
}
