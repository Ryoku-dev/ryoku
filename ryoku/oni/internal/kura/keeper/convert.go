package keeper

import (
	"time"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/wire"
)

// millis is a time on the wire; a zero time is 0.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func toWireBinding(b store.Binding) wire.Binding {
	out := wire.Binding{
		ID: b.ID, Kind: string(b.Kind), Host: b.Host, PathPrefix: b.PathPrefix, Program: b.Program,
		AppID: b.AppID, Title: b.Title, Mode: string(b.Mode), Methods: b.Methods,
		AllowHTTP: b.AllowHTTP, AllowPrivate: b.AllowPrivate, Pinned: b.Pinned,
	}
	if out.Methods == nil {
		out.Methods = []string{}
	}
	if b.Attach != nil {
		out.Attach = wire.Attach{Type: b.Attach.Type, Name: b.Attach.Name, Prefix: b.Attach.Prefix}
	}
	return out
}

func toStoreBinding(b wire.Binding) store.Binding {
	out := store.Binding{
		ID: b.ID, Kind: store.BindingKind(b.Kind), Mode: store.Mode(b.Mode), Host: b.Host, Methods: b.Methods,
		PathPrefix: b.PathPrefix, AllowHTTP: b.AllowHTTP, AllowPrivate: b.AllowPrivate, Program: b.Program,
		AppID: b.AppID, Title: b.Title,
	}
	if b.Attach != (wire.Attach{}) {
		out.Attach = &store.Attach{Type: b.Attach.Type, Name: b.Attach.Name, Prefix: b.Attach.Prefix}
	}
	return out
}

func toWireItem(item store.Item) wire.Item {
	out := wire.Item{
		ID: item.ID, Kind: string(item.Kind), Name: item.Name, Set: item.Set, Provider: item.Provider,
		Note: item.Note, Username: item.Username, HasCode: item.HasCode, Created: millis(item.Created),
		Updated: millis(item.Updated), Uses: item.Uses, Size: item.Size, Bindings: make([]wire.Binding, len(item.Bindings)),
	}
	if item.LastUsed != nil {
		out.LastUsed = millis(*item.LastUsed)
	}
	for i, b := range item.Bindings {
		out.Bindings[i] = toWireBinding(b)
	}
	return out
}

// toStoreInput maps an item to save. Its secret fields become byte slices
// the caller wipes once the store has copied them.
func toStoreInput(in wire.ItemInput) store.ItemInput {
	out := store.ItemInput{
		ID: in.ID, Kind: store.Kind(in.Kind),
		Set: &in.Set, Provider: &in.Provider, Note: &in.Note, Username: in.Username,
	}
	if in.Name != "" {
		out.Name = &in.Name
	}
	if in.Value != nil {
		out.Value = []byte(*in.Value)
	}
	if in.Password != nil {
		out.Password = []byte(*in.Password)
	}
	if in.CodeSeed != nil {
		out.OTP = &store.OTPInput{Seed: *in.CodeSeed}
	}
	if in.Bindings != nil {
		bindings := make([]store.Binding, len(in.Bindings))
		for i, b := range in.Bindings {
			bindings[i] = toStoreBinding(b)
		}
		out.Bindings = &bindings
	}
	return out
}

func toWireEvent(e store.Event) wire.KuraEvent {
	return wire.KuraEvent{
		Time: millis(e.Time), Item: e.Item, Kind: e.Kind, Target: e.Target, Requester: e.Requester,
		Verdict: e.Verdict, Outcome: e.Outcome, Note: e.Note,
	}
}

func toWireGrant(g store.Grant) wire.KuraGrant {
	out := wire.KuraGrant{ID: g.ID, Item: g.Item, Kind: g.Kind, Target: g.Target, Scope: g.Scope, Requester: g.Requester, Created: millis(g.Created)}
	if g.Expires != nil {
		out.Expires = millis(*g.Expires)
	}
	return out
}

func toWireSet(s store.Set) wire.Set {
	return wire.Set{ID: s.ID, Name: s.Name, Path: s.Path, Items: s.Items}
}
