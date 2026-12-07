package chat

import (
	"bytes"
	"encoding/json"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// Observe watches a passed-through answer: chunk lines while streaming, the
// completion object otherwise. It reads with the same meter as Stream and
// the same bounds: a line past maxLine or a whole answer past maxEvent stops
// the watching, never the relay, and Final reports what was seen before.
func (c *Codec) Observe(stream bool) proto.Observer {
	return &observer{stream: stream}
}

type observer struct {
	stream  bool
	meter   meter
	pending []byte
	whole   bytes.Buffer
	stopped bool
	ended   bool
}

func (o *observer) Write(p []byte) (int, error) {
	n := len(p)
	if o.stopped {
		return n, nil
	}
	if !o.stream {
		if o.whole.Len()+len(p) > maxEvent {
			o.stop()
			return n, nil
		}
		o.whole.Write(p)
		return n, nil
	}
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			if len(o.pending)+len(p) > maxLine {
				o.stop()
				return n, nil
			}
			o.pending = append(o.pending, p...)
			break
		}
		if len(o.pending)+end > maxLine {
			o.stop()
			return n, nil
		}
		o.pending = append(o.pending, p[:end]...)
		o.line(string(o.pending))
		o.pending = o.pending[:0]
		p = p[end+1:]
	}
	return n, nil
}

func (o *observer) stop() {
	o.stopped = true
	o.pending = nil
	o.whole = bytes.Buffer{}
}

func (o *observer) line(line string) {
	data, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "data:")
	if !ok {
		return
	}
	data = strings.TrimSpace(data)
	if data == "" || data == "[DONE]" {
		return
	}
	var ch chunkIn
	if json.Unmarshal([]byte(data), &ch) == nil {
		o.meter.chunk(&ch)
	}
}

func (o *observer) Final() llm.Final {
	if !o.ended {
		o.ended = true
		if o.stream {
			o.line(string(o.pending))
			o.pending = nil
		} else {
			var ch chunkIn
			if json.Unmarshal(o.whole.Bytes(), &ch) == nil {
				o.meter.chunk(&ch)
			}
		}
	}
	return o.meter.final()
}
