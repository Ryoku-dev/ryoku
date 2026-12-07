package approve

import (
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register answers the approval and rule ops with b.
func Register(r opmux.Registrar, b *Broker) {
	r.Handle(wire.OpApprovalsList, func(opmux.Call) (any, error) {
		return wire.ApprovalsListResult{Pending: b.Pending()}, nil
	})
	r.Handle(wire.OpApprovalsAnswer, func(c opmux.Call) (any, error) {
		var args wire.ApprovalsAnswerArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := b.Answer(args.ID, args.Verdict); err != nil {
			return nil, err
		}
		return wire.Empty{}, nil
	})
	r.Handle(wire.OpApprovalsGrants, func(opmux.Call) (any, error) {
		return wire.ApprovalsGrantsResult{Grants: b.Grants()}, nil
	})
	r.Handle(wire.OpApprovalsGrantRevoke, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := b.Revoke(args.ID); err != nil {
			return nil, err
		}
		return wire.Empty{}, nil
	})
	r.Handle(wire.OpRulesGet, func(opmux.Call) (any, error) {
		return wire.RulesGetResult{Tools: b.Rules()}, nil
	})
	r.Handle(wire.OpRulesSet, func(c opmux.Call) (any, error) {
		var args wire.RulesSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := b.SetRule(args.Class, args.Mode); err != nil {
			return nil, err
		}
		return wire.RulesGetResult{Tools: b.Rules()}, nil
	})
}
