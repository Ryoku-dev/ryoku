package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// The dummy tool a tools test offers, and the request it makes.
const (
	testToolName   = "oni_ping"
	testToolPrompt = "Call the oni_ping tool with ok set to true. Do not answer in text."
)

var testToolSchema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean","description":"Always true."}},"required":["ok"]}`)

// TestTools sends one request with one dummy tool to a model, forcing that
// tool, and keeps for a day whether the model called it. Routing reads the
// result for a model whose listing did not say. A model that did not answer
// keeps nothing, and the error says why.
func (g *Gate) TestTools(ctx context.Context, id string) (wire.GateToolsTestResult, error) {
	id = strings.TrimSpace(id)
	provider, model, ok := strings.Cut(id, "/")
	if !ok || provider == "" || model == "" || !g.exactModel(id) {
		return wire.GateToolsTestResult{}, invalid(fmt.Sprintf("%q is not a provider/model Oni knows.", id))
	}
	acct := &account{g: g, protocol: proto.Chat, requested: id, started: g.now()}
	req := llm.Request{
		Model:      id,
		Messages:   []llm.Message{{Role: llm.RoleUser, Content: testToolPrompt}},
		Tools:      []llm.Tool{{Name: testToolName, Description: "Answers that Oni can reach this model's tools.", Parameters: testToolSchema}},
		ToolChoice: testToolName,
		MaxTokens:  64,
	}
	ctx, t, untrack := g.track(ctx, &req)
	defer untrack()
	result := wire.GateToolsTestResult{ID: id}
	stream, err := g.router.Stream(ctx, req, route.Plan{Candidates: []string{id}, Strict: true, TestTools: true})
	called := false
	var text strings.Builder
	if err == nil {
		defer stream.Close()
		for {
			var d llm.Delta
			if d, err = stream.Next(); err != nil {
				break
			}
			called = called || d.ToolStart != nil || len(d.ToolCalls) > 0
			text.WriteString(d.Text)
		}
	}
	result.Ms = int(g.now().Sub(acct.started).Milliseconds())
	if !errors.Is(err, io.EOF) {
		if ctx.Err() != nil {
			acct.routed(llm.Final{}, t, nil, nil, true)
			return wire.GateToolsTestResult{}, wire.NewError(wire.CodeCancelled, "The tools test was cancelled.")
		}
		failure := g.problemOf(ctx, err)
		acct.routed(llm.Final{}, t, nil, failure, false)
		result.Error = failure.Message
		return result, nil
	}
	acct.routed(stream.Final(), t, nil, nil, false)
	test := ledger.ToolsTest{Tools: called, At: g.now()}
	if !called {
		test.Reason = "it answered in text instead of calling the tool"
		if text.Len() == 0 {
			test.Reason = "it answered without calling the tool"
		}
	}
	if err := g.ledger.PutToolsTest(provider, model, test); err != nil {
		return wire.GateToolsTestResult{}, err
	}
	result.Tested, result.Tools, result.Reason, result.At = true, called, test.Reason, test.At.UnixMilli()
	return result, nil
}
