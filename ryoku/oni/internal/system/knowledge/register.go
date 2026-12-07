package knowledge

import (
	"context"
	"errors"
	"strings"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register answers op context. Local stays the plain entry for callers inside
// the daemon, such as asks, that build context without a request.
func Register(r opmux.Registrar) {
	r.Handle(wire.OpContext, func(call opmux.Call) (any, error) {
		var args wire.Text
		if err := call.Decode(&args); err != nil {
			if wire.CodeOf(err) != "" {
				return nil, err
			}
			return nil, wire.NewError(wire.CodeInvalid, "The context request is not valid: "+err.Error())
		}
		if strings.TrimSpace(args.Text) == "" {
			return nil, wire.NewError(wire.CodeInvalid, "A context request needs the question it is for.")
		}
		ctx := call.Context()
		result, err := Local(ctx, args.Text)
		switch {
		case err == nil:
			return reply(result), nil
		case errors.Is(err, context.Canceled):
			return nil, wire.NewError(wire.CodeCancelled, "The context request was cancelled.")
		case errors.Is(err, context.DeadlineExceeded):
			return nil, wire.NewError(wire.CodeTimeout, "The context request took too long and was stopped.")
		}
		return nil, wire.NewError(wire.CodeUnavailable, err.Error())
	})
}

// reply is result in the protocol's shape, which keeps the field names
// harness skills already read.
func reply(result Result) wire.ContextResult {
	hits := make([]wire.KnowledgeHit, len(result.Knowledge))
	for i, hit := range result.Knowledge {
		hits[i] = wire.KnowledgeHit(hit)
	}
	return wire.ContextResult{
		ClassificationStatus: result.ClassificationStatus,
		KnowledgeStatus:      result.KnowledgeStatus,
		Machine:              wire.MachineContext(result.Machine),
		Knowledge:            hits,
		Guidance:             result.Guidance,
	}
}
