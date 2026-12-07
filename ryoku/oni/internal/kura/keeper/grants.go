package keeper

import (
	"strings"
	"time"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Grants made ahead. The person may give a bot the use of an item before
// any of its runs asks, so an unattended run does not stop to ask. Only a
// connection that proved the passphrase makes one; onid, over the link,
// may list a requester's grants and take one back, which only narrows
// what a bot may do.

// botRequester reports a requester a grant may be made ahead for: a bot,
// as "bot:<id>".
func botRequester(r string) bool {
	id, ok := strings.CutPrefix(r, "bot:")
	if !ok || id == "" || len(id) > 40 || id[0] == '-' {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// grantKinds pairs a use with the bindings it goes through. A fill is
// approved for the window it types into, which no grant made ahead can
// name.
var grantKinds = map[string]store.BindingKind{"http": store.BindHost, "run": store.BindProgram}

// adminGrantAdd gives a bot the use of an item at one of its bindings, or
// at each binding of the kind, with no session, so every run of the bot
// goes without asking until the grant ends or is revoked.
func (k *Keeper) adminGrantAdd(c *call) (any, error) {
	var a wire.KuraGrantAddArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	bind, ok := grantKinds[a.Kind]
	if !ok {
		if a.Kind == "fill" {
			return nil, invalidArgs("A fill is approved for the window it types into, so it cannot be granted ahead.")
		}
		return nil, invalidArgs("A grant is for http or run.")
	}
	if !botRequester(a.Requester) {
		return nil, invalidArgs("A grant made ahead is for a bot, named bot:<id>.")
	}
	var expires *time.Time
	if a.Expires > 0 {
		t := time.UnixMilli(a.Expires)
		expires = &t
	}
	v, err := k.vaultFor()
	if err != nil {
		return nil, err
	}
	items, err := v.Items(store.ItemFilter{})
	if err != nil {
		return nil, storeError(err)
	}
	var item *store.Item
	for i := range items {
		if items[i].ID == a.Item || items[i].Name == a.Item {
			item = &items[i]
			break
		}
	}
	if item == nil {
		return nil, wire.NewError(wire.CodeNotFound, "There is no stored item called "+shownText(a.Item, 80)+".")
	}
	out := wire.KuraGrantsResult{Grants: []wire.KuraGrant{}}
	for _, b := range item.Bindings {
		target := bindingTarget(b)
		if b.Kind != bind || (a.Target != "" && a.Target != target) {
			continue
		}
		g, err := v.AddGrant(store.GrantInput{ItemID: item.ID, Kind: a.Kind, Requester: a.Requester, Target: target, Expires: expires})
		if err != nil {
			return nil, storeError(err)
		}
		out.Grants = append(out.Grants, toWireGrant(g))
	}
	if len(out.Grants) == 0 {
		if a.Target != "" {
			return nil, invalidArgs(item.Name + " has no " + a.Kind + " binding for " + shownText(a.Target, 120) + "; a grant goes only where the item is bound.")
		}
		return nil, invalidArgs(item.Name + " has no " + a.Kind + " binding; bind it first, then grant its use.")
	}
	k.note(v, c, "change", item.Name, "grant for "+a.Requester)
	return out, nil
}

// linkGrants lists the grants one requester holds; a locked Kura says so.
func (k *Keeper) linkGrants(c opmux.Call) (any, error) {
	var a wire.LinkGrantsArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if strings.TrimSpace(a.Requester) == "" {
		return nil, invalidArgs("Name whose grants to list.")
	}
	v, _ := k.current()
	if v == nil {
		return wire.BotGrantsResult{Locked: true, Grants: []wire.KuraGrant{}}, nil
	}
	grants, err := v.Grants("")
	if err != nil {
		if err == store.ErrLocked {
			return wire.BotGrantsResult{Locked: true, Grants: []wire.KuraGrant{}}, nil
		}
		return nil, storeError(err)
	}
	out := wire.BotGrantsResult{Grants: []wire.KuraGrant{}}
	for _, g := range grants {
		if g.Requester == a.Requester {
			out.Grants = append(out.Grants, toWireGrant(g))
		}
	}
	return out, nil
}

// linkGrantRevoke takes back one grant, only when it is the named
// requester's.
func (k *Keeper) linkGrantRevoke(c opmux.Call) (any, error) {
	var a wire.LinkGrantRevokeArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, _ := k.current()
	if v == nil {
		return nil, wire.NewError(wire.CodeLocked, store.ErrLocked.Error())
	}
	grants, err := v.Grants("")
	if err != nil {
		return nil, storeError(err)
	}
	for _, g := range grants {
		if g.ID == a.ID && g.Requester == a.Requester && a.Requester != "" {
			if err := v.RevokeGrant(a.ID); err != nil {
				return nil, storeError(err)
			}
			_, _ = v.AppendEvent(store.Event{Kind: "change", Item: g.Item, Target: "grant revoked", Requester: a.Requester, Verdict: "admin", Outcome: "ok"})
			_ = v.Flush()
			return wire.Empty{}, nil
		}
	}
	return nil, wire.NewError(wire.CodeNotFound, "There is no such grant.")
}
