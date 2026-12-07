package bot

import (
	"context"

	"ryoku/oni/wire"
)

// Grants is Kura's side of a bot's grants: the uses of stored items the
// person allowed a bot, ahead in Kura or by an answer, whose requester is
// "bot:<id>". Listing and taking one back need no passphrase; making one
// does, so that is Kura's own, person-only op.
type Grants interface {
	Grants(ctx context.Context, requester string) (wire.BotGrantsResult, error)
	RevokeGrant(ctx context.Context, requester, id string) error
}

// grantRequester is the requester Kura's grants name for bot id.
func grantRequester(id string) string { return "bot:" + id }

// BotGrants lists the Kura grants bot id holds.
func (b *Bots) BotGrants(ctx context.Context, id string) (wire.BotGrantsResult, error) {
	if _, err := b.load(id); err != nil {
		return wire.BotGrantsResult{}, err
	}
	if b.o.Grants == nil {
		return wire.BotGrantsResult{}, wire.NewError(wire.CodeUnavailable, "Kura is not available here.")
	}
	out, err := b.o.Grants.Grants(ctx, grantRequester(id))
	if out.Grants == nil {
		out.Grants = []wire.KuraGrant{}
	}
	return out, err
}

// RevokeGrant takes back one Kura grant of a bot; a grant of anyone else
// is not found.
func (b *Bots) RevokeGrant(ctx context.Context, ref wire.BotGrantRef) error {
	if _, err := b.load(ref.ID); err != nil {
		return err
	}
	if b.o.Grants == nil {
		return wire.NewError(wire.CodeUnavailable, "Kura is not available here.")
	}
	if err := b.o.Grants.RevokeGrant(ctx, grantRequester(ref.ID), ref.Grant); err != nil {
		return err
	}
	b.changed(ref.ID)
	return nil
}
