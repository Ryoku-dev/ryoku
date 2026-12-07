package chat

import (
	"errors"
	"io"

	"ryoku/oni/internal/gate/textcalls"
	"ryoku/oni/internal/llm"
)

// dialectStream reads a text-dialect model's answer: its text goes through
// the dialect scanner, which takes the call markup out and gives the calls.
// Calls the server parsed itself pass through, and the scanner then lets the
// rest of the text be.
type dialectStream struct {
	inner    *stream
	scanner  textcalls.Scanner
	scanning bool
	queue    []llm.Delta
	done     bool
	// parsed counts calls read from text; fabricated is a model that wrote
	// a tool's result itself, after which nothing it says is kept
	parsed     int
	fabricated bool
}

func (d *dialectStream) Next() (llm.Delta, error) {
	for {
		if len(d.queue) > 0 {
			delta := d.queue[0]
			d.queue = d.queue[1:]
			return delta, nil
		}
		if d.done {
			return llm.Delta{}, io.EOF
		}
		delta, err := d.inner.Next()
		if errors.Is(err, io.EOF) {
			if d.scanning {
				d.push(d.scanner.Flush(d.inner.meter.finish == llm.FinishLength))
				d.scanning = false
			}
			d.done = true
			continue
		}
		if err != nil {
			return delta, err
		}
		if delta.Reasoning != "" || delta.Signature != "" {
			d.queue = append(d.queue, llm.Delta{Reasoning: delta.Reasoning, Signature: delta.Signature})
		}
		native := delta.ToolStart != nil || delta.ToolArgs != nil || len(delta.ToolCalls) > 0
		if d.scanning && native {
			// the server parses calls itself: what the scanner holds is text
			d.push(d.scanner.Flush(false))
			d.scanning = false
		}
		if delta.Text != "" {
			if d.scanning {
				d.push(d.scanner.Feed(delta.Text))
			} else {
				d.queue = append(d.queue, llm.Delta{Text: delta.Text})
			}
		}
		if d.fabricated {
			_ = d.inner.Close()
			d.done = true
			continue
		}
		if native {
			d.queue = append(d.queue, llm.Delta{ToolStart: delta.ToolStart, ToolArgs: delta.ToolArgs, ToolCalls: delta.ToolCalls})
		}
	}
}

// push turns scanner events into deltas. A call's start goes out with the
// whole call: a call the scanner gives up on (broken, cut, or released as
// text past its bound) then leaves no started call behind at the client.
func (d *dialectStream) push(events []textcalls.Event) {
	for _, event := range events {
		if event.Fabricated {
			d.fabricated = true
		}
		if event.Text != "" || event.Reasoning != "" {
			d.queue = append(d.queue, llm.Delta{Text: event.Text, Reasoning: event.Reasoning})
		}
		if event.Call != nil {
			d.parsed++
			call := *event.Call
			d.queue = append(d.queue,
				llm.Delta{ToolStart: &llm.ToolCall{ID: call.ID, Name: call.Name}},
				llm.Delta{ToolCalls: []llm.ToolCall{call}},
			)
		}
	}
}

func (d *dialectStream) Final() llm.Final {
	final := d.inner.Final()
	if d.parsed > 0 && (final.Finish == llm.FinishStop || d.fabricated) {
		final.Finish = llm.FinishToolCalls
	}
	return final
}

func (d *dialectStream) Close() error { return d.inner.Close() }
