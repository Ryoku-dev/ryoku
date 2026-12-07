package approve

import (
	"context"

	"ryoku/oni/wire"
)

// Authorize asks for a tool approval and returns nil only when the answer
// lets Oni go ahead. Its shape matches the tools package's Authorizer, so the
// control role adapts the broker without this package importing tools. An
// explicit approval is one only the person may give: see Request.Explicit.
func (b *Broker) Authorize(ctx context.Context, class, title, subject string, detail []string, risk, key string, who wire.Requester, explicit bool) error {
	verdict, err := b.Ask(ctx, Request{
		Explicit:  explicit,
		Kind:      KindTool,
		Class:     class,
		Title:     title,
		Subject:   subject,
		Detail:    detail,
		Risk:      risk,
		Key:       key,
		Requester: who,
	})
	if err != nil {
		return err
	}
	if verdict != wire.VerdictDeny {
		return nil
	}
	if ctx.Err() != nil {
		return wire.NewError(wire.CodeCancelled, "The request was cancelled before anyone answered its approval.")
	}
	return wire.NewError(wire.CodeDenied, "Oni was not allowed to do this.")
}
