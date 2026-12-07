package route

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

// errorBodyBytes bounds how much of a refusal is read for its message.
const errorBodyBytes = 64 << 10

// attempt asks one candidate, in the protocol its provider speaks, and
// returns its answer once the provider accepted the request. A refusal
// comes back as an *upstreamError, a request the codec cannot build as a
// *renderError. The answer must have started by deadline.
func (r *Router) attempt(ctx context.Context, req llm.Request, c candidate, deadline time.Time) (llm.Stream, error) {
	codec := r.opts.Codecs[c.e.p.Protocol]
	if c.e.p.PlainSchemas && len(req.Tools) > 0 {
		req.Tools = plainTools(req.Tools)
	}
	target := proto.Target{
		BaseURL: c.e.p.BaseURL,
		Model:   c.m.ID,
		Headers: extraHeaders(c.e.p.ExtraHeaders),
		Abilities: proto.Abilities{
			// a model whose tool support nobody knows is only reached when
			// named, so it is sent the tools
			Tools:           c.m.Tools || c.m.ToolsUnknown,
			Vision:          c.m.Vision,
			Reasoning:       c.m.Reasoning,
			ReplayReasoning: c.m.ReplayReasoning,
			ToolDialect:     c.m.ToolDialect,
			Context:         c.m.Context,
		},
	}
	httpReq, err := codec.Upstream(req, target)
	if err != nil {
		return nil, &renderError{err}
	}
	remaining := deadline.Sub(r.now())
	if remaining <= 0 {
		return nil, context.DeadlineExceeded
	}
	attemptCtx, cancel := context.WithCancel(ctx)
	httpReq = httpReq.WithContext(attemptCtx)
	ch := make(chan sent, 1)
	go func() {
		resp, err := r.send(attemptCtx, c.e, httpReq)
		ch <- sent{resp, err}
	}()
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	var got sent
	select {
	case got = <-ch:
	case <-ctx.Done():
		cancel()
		dropLate(ch)
		return nil, ctx.Err()
	case <-timer.C:
		cancel()
		dropLate(ch)
		return nil, context.DeadlineExceeded
	}
	if got.err != nil {
		cancel()
		return nil, got.err
	}
	resp := got.resp
	if !c.local() {
		if windows := headerWindows(c.e.p.ID, resp.Header, r.now()); len(windows) > 0 {
			_ = r.opts.Ledger.ObserveLimits(c.e.p.ID, windows)
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyBytes))
		_ = resp.Body.Close()
		cancel()
		text := codec.ErrorText(body)
		if text == "" {
			text = string(body)
		}
		return nil, &upstreamError{status: resp.StatusCode, text: text, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), r.now())}
	}
	return &attemptStream{Stream: codec.Stream(resp, req, target), cancel: cancel}, nil
}

// sent is what sending a request gave.
type sent struct {
	resp *http.Response
	err  error
}

// dropLate closes an answer that arrives after its attempt was given up.
func dropLate(ch <-chan sent) {
	go func() {
		if got := <-ch; got.resp != nil {
			_ = got.resp.Body.Close()
		}
	}()
}

// attemptStream is a provider's answer that holds its request open until
// it is closed.
type attemptStream struct {
	llm.Stream
	cancel context.CancelFunc
}

func (s *attemptStream) Close() error {
	err := s.Stream.Close()
	s.cancel()
	return err
}

func extraHeaders(extra map[string]string) http.Header {
	if len(extra) == 0 {
		return nil
	}
	header := make(http.Header, len(extra))
	for key, value := range extra {
		header.Set(key, value)
	}
	return header
}

// plainTools are tools with the schema keywords some providers refuse taken
// out of their parameters.
func plainTools(tools []llm.Tool) []llm.Tool {
	out := make([]llm.Tool, len(tools))
	copy(out, tools)
	for i := range out {
		var schema any
		if len(out[i].Parameters) == 0 || json.Unmarshal(out[i].Parameters, &schema) != nil {
			continue
		}
		if cleaned, err := json.Marshal(stripSchemaKeywords(schema)); err == nil {
			out[i].Parameters = cleaned
		}
	}
	return out
}

func stripSchemaKeywords(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cleaned := make(map[string]any, len(typed))
		for key, child := range typed {
			if key != "additionalProperties" && key != "$schema" {
				cleaned[key] = stripSchemaKeywords(child)
			}
		}
		return cleaned
	case []any:
		cleaned := make([]any, len(typed))
		for i := range typed {
			cleaned[i] = stripSchemaKeywords(typed[i])
		}
		return cleaned
	}
	return value
}
