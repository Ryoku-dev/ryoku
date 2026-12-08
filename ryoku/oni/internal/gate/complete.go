package gate

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// HelperClient is the client id Oni Helper's answers are booked under.
const HelperClient = "oni-helper"

// Completion is one streamed answer onid asks for itself, without the
// HTTP endpoint: Oni Helper's quick actions.
type Completion struct {
	// Model is a Gate model id (provider/model or oni/<route>); "" is Auto,
	// which takes the route Class asks for.
	Model string
	// Class is catalog.ClassLight, ClassStandard or ClassStrong: light goes
	// to the fast route, strong to the smart one, standard to auto.
	Class    string
	Messages []llm.Message
	// MaxTokens bounds the answer; 0 leaves it to the model.
	MaxTokens int
	// Conversation keeps one answering model for a thread.
	Conversation string
}

// CompletionResult is who answered and what it cost. Model and Provider
// are ids; ModelName and ProviderName the names to show.
type CompletionResult struct {
	Text         string
	Model        string
	Provider     string
	ModelName    string
	ProviderName string
	Input        int
	Output       int
}

// AutoModel is the route Auto takes for a class.
func AutoModel(class string) string {
	switch class {
	case catalog.ClassLight:
		return routePrefix + "fast"
	case catalog.ClassStrong:
		return routePrefix + "smart"
	}
	return routePrefix + "auto"
}

// Usable says in a sentence why model cannot answer now, "" when it can:
// an unknown model or route, or nothing in use for Auto.
func (g *Gate) Usable(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		model = routePrefix + "auto"
	}
	if _, p := g.resolve(client{id: HelperClient}, proto.Chat, model); p != nil {
		return p.Message
	}
	if !strings.HasPrefix(model, routePrefix) {
		return ""
	}
	for _, m := range g.router.Models(context.Background(), false) {
		if m.Available {
			return ""
		}
	}
	return "The Gate has no model it can use."
}

// Complete streams one answer through the router: each piece of text goes
// to delta as it arrives. The request is booked in the ledger like any
// other. A refusal or a provider failure is a wire error with the Gate's
// sentence; a cancelled context is CodeCancelled.
func (g *Gate) Complete(ctx context.Context, c Completion, delta func(string)) (CompletionResult, error) {
	model := strings.TrimSpace(c.Model)
	if model == "" {
		model = AutoModel(c.Class)
	}
	acct := &account{g: g, client: HelperClient, protocol: proto.Chat, requested: model, stream: true, started: g.now()}
	res, p := g.resolve(client{id: HelperClient}, proto.Chat, model)
	if p != nil {
		acct.refused(model, *p)
		return CompletionResult{}, wire.NewError(wire.CodeUnavailable, p.Message)
	}
	plan := res.plan
	g.mu.Lock()
	plan.Sticky = time.Duration(g.cfg.StickyMinutes) * time.Minute
	g.mu.Unlock()
	plan.Conversation, plan.Client = c.Conversation, HelperClient
	req := llm.Request{Model: model, Messages: c.Messages, MaxTokens: c.MaxTokens, User: c.Conversation}
	ctx, t, untrack := g.track(ctx, &req)
	defer untrack()
	stream, err := g.router.Stream(ctx, req, plan)
	var text strings.Builder
	if err == nil {
		defer stream.Close()
		for {
			var d llm.Delta
			if d, err = stream.Next(); err != nil {
				break
			}
			if d.Text != "" {
				if text.Len() == 0 {
					acct.ttfb = g.now().Sub(acct.started)
				}
				text.WriteString(d.Text)
				delta(d.Text)
			}
		}
	}
	if errors.Is(err, io.EOF) {
		final := stream.Final()
		acct.routed(final, t, nil, nil, false)
		modelName, providerName := g.Names(final.Model)
		return CompletionResult{
			Text: text.String(), Provider: final.Provider, Model: strings.TrimPrefix(final.Model, final.Provider+"/"),
			ModelName: modelName, ProviderName: providerName,
			Input: final.Usage.Input, Output: final.Usage.Output,
		}, nil
	}
	if ctx.Err() != nil {
		acct.routed(llm.Final{}, t, nil, nil, true)
		return CompletionResult{}, wire.NewError(wire.CodeCancelled, "The answer was stopped.")
	}
	failure := g.problemOf(ctx, err)
	acct.routed(llm.Final{}, t, nil, failure, false)
	return CompletionResult{}, wire.NewError(wire.CodeUnavailable, failure.Message)
}
