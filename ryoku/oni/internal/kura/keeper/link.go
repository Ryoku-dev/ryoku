package keeper

import (
	"time"

	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/peer"
	"ryoku/oni/wire"
)

// linkServer serves kura-link.sock to the control process that started
// this keeper, and to nothing else.
func (k *Keeper) linkServer(path string) (*server, error) {
	s, err := listen(wire.SideLink, path, func(info peer.Info) bool {
		return info.Pid > 0 && info.Pid == k.cfg.parentPid() && info.SameUser()
	})
	if err != nil {
		return nil, err
	}
	k.registerLink(s)
	return s, nil
}

func (k *Keeper) registerLink(r opmux.Registrar) {
	r.Handle(wire.OpLinkUseHTTP, k.useHTTP)
	r.Handle(wire.OpLinkUseRun, k.useRun)
	r.Handle(wire.OpLinkUseFill, k.useFill)
	r.Handle(wire.OpLinkNames, k.linkNames)
	r.Handle(wire.OpLinkState, func(opmux.Call) (any, error) { return k.state(), nil })
	r.Handle(wire.OpLinkLock, func(opmux.Call) (any, error) {
		k.lock()
		return k.state(), nil
	})
	r.Handle(wire.OpLinkSession, k.linkSession)
	r.Handle(wire.OpLinkSessionEnd, k.linkSessionEnd)
	r.Handle(wire.OpLinkScrub, k.linkScrub)
	r.Handle(wire.OpLinkEvents, k.linkEvents)
	r.Handle(wire.OpLinkUnlockPrompt, k.linkUnlockPrompt)
	r.Handle(wire.OpLinkGrants, k.linkGrants)
	r.Handle(wire.OpLinkGrantRevoke, k.linkGrantRevoke)
}

// linkSessionEnd ends the grants made for one harness session and nothing
// else. A locked keeper holds none: they ended when it locked.
func (k *Keeper) linkSessionEnd(c opmux.Call) (any, error) {
	var a wire.LinkSessionEndArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if a.Session == "" {
		return nil, invalidArgs("Name the session that ended.")
	}
	if v, _ := k.current(); v != nil {
		if err := v.EndSession(a.Session); err != nil {
			return nil, storeError(err)
		}
	}
	return wire.Empty{}, nil
}

// linkNames lists what an agent may know of each item: its name, kind and
// where it may go, never a value.
func (k *Keeper) linkNames(opmux.Call) (any, error) {
	v, _ := k.current()
	if v == nil {
		return wire.KuraNamesResult{Locked: true, Items: []wire.NameEntry{}}, nil
	}
	items, err := v.Items(store.ItemFilter{})
	if err != nil {
		return nil, storeError(err)
	}
	out := wire.KuraNamesResult{Items: make([]wire.NameEntry, 0, len(items))}
	for _, item := range items {
		entry := wire.NameEntry{Name: item.Name, Kind: string(item.Kind), Set: item.Set, Hosts: []string{}, Programs: []string{}, Windows: []string{}}
		for _, b := range item.Bindings {
			switch b.Kind {
			case store.BindHost:
				entry.Hosts = append(entry.Hosts, b.Host+b.PathPrefix)
			case store.BindProgram:
				entry.Programs = append(entry.Programs, b.Program)
			case store.BindWindow:
				entry.Windows = append(entry.Windows, b.AppID)
			}
		}
		out.Items = append(out.Items, entry)
	}
	return out, nil
}

// linkSession follows the desktop: a locked screen or a suspend ends the
// session grants, and locks Kura when its options say so.
func (k *Keeper) linkSession(c opmux.Call) (any, error) {
	var a wire.LinkSessionArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	k.mu.Lock()
	options := k.options
	k.mu.Unlock()
	switch a.State {
	case wire.SessionLocked, wire.SessionSuspending:
		if v, _ := k.current(); v != nil {
			endSessions(v)
		}
		if (a.State == wire.SessionLocked && options.LockOnScreen) || (a.State == wire.SessionSuspending && options.LockOnSuspend) {
			k.lock()
		}
	case wire.SessionUnlocked:
	default:
		return nil, invalidArgs("The session state is locked, unlocked or suspending.")
	}
	return wire.Empty{}, nil
}

// linkScrub replaces every stored value found in a text with its item's
// name, through the one scrubber built for this unlock. While Kura is
// locked it holds no value to look for.
func (k *Keeper) linkScrub(c opmux.Call) (any, error) {
	var a wire.Text
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	return wire.Text{Text: k.scrubAll(a.Text)}, nil
}

func (k *Keeper) linkEvents(c opmux.Call) (any, error) {
	var a wire.EventsArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	v, _ := k.current()
	if v == nil {
		return nil, wire.NewError(wire.CodeLocked, store.ErrLocked.Error())
	}
	return events(v, a)
}

func events(v *store.Vault, a wire.EventsArgs) (any, error) {
	var before time.Time
	if a.Before > 0 {
		before = time.UnixMilli(a.Before)
	}
	list, err := v.Events(a.Limit, before)
	if err != nil {
		return nil, storeError(err)
	}
	out := wire.KuraEventsResult{Events: make([]wire.KuraEvent, len(list))}
	for i, e := range list {
		out.Events[i] = toWireEvent(e)
	}
	return out, nil
}

// linkUnlockPrompt unlocks Kura for a named caller, through the keyring
// when it can and the prompt window otherwise.
func (k *Keeper) linkUnlockPrompt(c opmux.Call) (any, error) {
	var a wire.LinkUnlockPromptArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if _, _, err := k.ensureUnlocked(c.Context(), requesterLabel(a.Requester), "", a.Reason); err != nil {
		return nil, err
	}
	return k.state(), nil
}
