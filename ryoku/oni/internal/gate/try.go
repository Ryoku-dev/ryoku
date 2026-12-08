package gate

import (
	"context"
	"errors"
	"io"
	"strings"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// tryPrompt is what gate.test asks: short to answer, cheap to send.
const tryPrompt = "Reply with the single word: ready."

// Test sends a short prompt to a route or an exact model and returns the
// answer, who gave it and what it cost; each piece of text goes to delta
// as it arrives. A failure is a result, not an error, so the app can show
// it beside the model.
func (g *Gate) Test(ctx context.Context, model string, delta func(string)) (wire.GateTestResult, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		model = routePrefix + "auto"
	}
	acct := &account{g: g, protocol: proto.Chat, requested: model, started: g.now()}
	res, p := g.resolve(client{}, proto.Chat, model)
	if p != nil {
		acct.refused(model, *p)
		return wire.GateTestResult{Error: p.Message}, nil
	}
	req := llm.Request{Model: model, Messages: []llm.Message{{Role: llm.RoleUser, Content: tryPrompt}}, MaxTokens: 64}
	ctx, t, untrack := g.track(ctx, &req)
	defer untrack()
	result := wire.GateTestResult{}
	stream, err := g.router.Stream(ctx, req, res.plan)
	if err == nil {
		defer stream.Close()
		var text strings.Builder
		for {
			var d llm.Delta
			if d, err = stream.Next(); err != nil {
				break
			}
			if d.Text != "" {
				text.WriteString(d.Text)
				delta(d.Text)
			}
		}
		result.Text = text.String()
	}
	result.Ms = int(g.now().Sub(acct.started).Milliseconds())
	if errors.Is(err, io.EOF) {
		final := stream.Final()
		acct.routed(final, t, nil, nil, false)
		result.OK, result.Provider = true, final.Provider
		result.Model = strings.TrimPrefix(final.Model, final.Provider+"/")
		result.Input, result.Output = final.Usage.Input, final.Usage.Output
		result.ModelName, result.ProviderName = g.Names(final.Model)
		return result, nil
	}
	if ctx.Err() != nil {
		acct.routed(llm.Final{}, t, nil, nil, true)
		return wire.GateTestResult{}, wire.NewError(wire.CodeCancelled, "The test was cancelled.")
	}
	failure := g.problemOf(ctx, err)
	acct.routed(llm.Final{}, t, nil, failure, false)
	result.Provider, result.Model, _, _ = t.snapshot()
	if result.Provider != "" {
		result.ModelName, result.ProviderName = g.Names(result.Provider + "/" + strings.TrimPrefix(result.Model, result.Provider+"/"))
	}
	result.Error = failure.Message
	return result, nil
}
