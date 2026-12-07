// Package assist runs harnesses for Oni: asks from the desktop and from
// harnesses, the built-in actions, the harness test, and the sessions a
// person starts with ryoni harness run. Every run happens inside a session,
// shielded unless the harness or the person says otherwise.
package assist

import (
	"context"
	"strings"
	"time"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/logbook"
	"ryoku/oni/wire"
)

// Deps is what the assist ops need from the rest of onid.
type Deps struct {
	// Sessions is the table every run opens its session in; the control
	// role keeps it to label requesters.
	Sessions *Sessions
	// Record writes one line of the request log.
	Record func(logbook.Record)
	// Remember adds a prompt to the recent asks.
	Remember func(prompt string)
	// Broker asks the person about permissions a harness requests over
	// ACP; nil cancels every such request.
	Broker *approve.Broker
}

// Assist runs harnesses on prompts.
type Assist struct {
	sessions *Sessions
	record   func(logbook.Record)
	remember func(string)
	broker   *approve.Broker
}

// New returns an Assist over deps; a nil table gets one of its own.
func New(deps Deps) *Assist {
	a := &Assist{sessions: deps.Sessions, record: deps.Record, remember: deps.Remember, broker: deps.Broker}
	if a.sessions == nil {
		a.sessions = NewSessions(SessionDeps{})
	}
	return a
}

// askTimeout bounds one ask; an agent that is still working after this is
// stopped.
const askTimeout = 5 * time.Minute

// Ask runs the selected harness on text with the local system context and
// returns its final answer.
func (a *Assist) Ask(ctx context.Context, text string) (string, error) {
	rec, err := harness.Selected()
	if err != nil {
		return "", err
	}
	return a.ask(ctx, rec, text)
}

func (a *Assist) ask(ctx context.Context, rec harness.Record, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", wire.NewError(wire.CodeInvalid, "Enter a message for Oni.")
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	return a.run(ctx, rec, harness.ModelSettings(), func(ctx context.Context, _ string, rec harness.Record, shielded bool) (string, error) {
		return systemPrompt(ctx, text, rec.RunACP, shielded)
	})
}

// testPrompt is the fixed tiny ask the harness test sends.
const testPrompt = "Reply with the single word OK and nothing else."

// testTimeout bounds the harness test.
const testTimeout = 2 * time.Minute

// Test runs a tiny fixed prompt on rec and reports the answer and how long
// it took. A model choice belongs to the selected harness, so another
// harness answers with its own default model.
func (a *Assist) Test(ctx context.Context, rec harness.Record, step func(string)) wire.HarnessTestResult {
	sel := harness.Selection{}
	if selected, err := harness.Selected(); err == nil && selected.ID == rec.ID {
		sel = harness.ModelSettings()
	}
	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	step("Asking " + rec.Name + " for a one-word answer.")
	start := time.Now()
	answer, err := a.run(ctx, rec, sel, func(context.Context, string, harness.Record, bool) (string, error) {
		step("Waiting for " + rec.Name + " to answer.")
		return testPrompt, nil
	})
	result := wire.HarnessTestResult{Ms: int(time.Since(start).Milliseconds())}
	if err != nil {
		result.Text = failure(err).Error()
		return result
	}
	result.OK, result.Text = true, answer
	return result
}
