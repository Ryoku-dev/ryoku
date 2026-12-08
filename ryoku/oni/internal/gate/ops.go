package gate

import (
	"errors"
	"fmt"

	"ryoku/oni/internal/gate/savers"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Deps are what the Gate's ops need from the control role.
type Deps struct {
	// SetGateSetting changes oni.gate in shell.json; nil fields stay. The
	// shell owns the Gate's ports, so the switch and the port live there.
	SetGateSetting func(on *bool, port *int) error
	// OnWiringChange is called when routes or favourites change, so the
	// harnesses wired to the Gate can be told.
	OnWiringChange func()
}

func (d Deps) wiringChanged() {
	if d.OnWiringChange != nil {
		d.OnWiringChange()
	}
}

// Register hangs every gate.* op and saved.get on r.
func Register(r opmux.Registrar, g *Gate, deps Deps) {
	r.Handle(wire.OpGateStatus, func(opmux.Call) (any, error) {
		return g.Status(), nil
	})
	r.Handle(wire.OpGateSet, func(c opmux.Call) (any, error) {
		var args wire.GateSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.Set(args, deps)
	})
	r.Handle(wire.OpGateProviders, func(c opmux.Call) (any, error) {
		return wire.GateProvidersResult{Providers: g.Providers(c.Context())}, nil
	})
	r.Handle(wire.OpGateLogins, func(opmux.Call) (any, error) {
		return g.Logins(), nil
	})
	r.Handle(wire.OpGateProviderPut, func(c opmux.Call) (any, error) {
		var args wire.GateProviderPutArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.PutProvider(c.Context(), args.Provider)
	})
	r.Handle(wire.OpGateProviderRemove, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, g.RemoveProvider(args.ID)
	})
	r.Handle(wire.OpGateModels, func(c opmux.Call) (any, error) {
		var args wire.GateModelsArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.Models(c.Context(), args)
	})
	r.Handle(wire.OpGateModelFavourite, func(c opmux.Call) (any, error) {
		var args wire.GateModelFavouriteArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := g.SetFavourite(args.ID, args.On); err != nil {
			return nil, err
		}
		deps.wiringChanged()
		return wire.Empty{}, nil
	})
	r.Handle(wire.OpGateModelSet, func(c opmux.Call) (any, error) {
		var args wire.GateModelSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.SetModel(c.Context(), args)
	})
	r.Handle(wire.OpGateModelTestTools, func(c opmux.Call) (any, error) {
		var args wire.GateModelTestToolsArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.TestTools(c.Context(), args.ID)
	})
	r.Handle(wire.OpGateDecider, func(opmux.Call) (any, error) {
		return g.Decider(), nil
	})
	r.Handle(wire.OpGateDeciderSet, func(c opmux.Call) (any, error) {
		var args wire.GateDeciderSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.SetDecider(args.Settings)
	})
	r.Handle(wire.OpGateDeciderTest, func(c opmux.Call) (any, error) {
		var args wire.GateDeciderTestArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.TestDecider(c.Context(), args.Text)
	})
	r.Handle(wire.OpGateLocalPut, func(c opmux.Call) (any, error) {
		var args wire.GateLocalPutArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.PutLocalServer(c.Context(), args.Server)
	})
	r.Handle(wire.OpGateLocalRemove, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := g.RemoveLocalServer(args.ID); err != nil {
			return nil, err
		}
		deps.wiringChanged()
		return wire.Empty{}, nil
	})
	r.Handle(wire.OpGateLocalDeciderStart, func(c opmux.Call) (any, error) {
		return g.StartLocalDecider(c.Context())
	})
	r.Handle(wire.OpGateLocalDeciderStop, func(opmux.Call) (any, error) {
		return g.StopLocalDecider(), nil
	})
	r.Handle(wire.OpGateLocalDeciderDownload, func(c opmux.Call) (any, error) {
		var args wire.GateLocalDownloadArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.DownloadDecider(c.Context(), args.Preset, func(done, total int64) {
			_ = c.Event(wire.EventDownload, wire.GateDownload{Done: done, Total: total})
		})
	})
	r.Handle(wire.OpGateRoutes, func(opmux.Call) (any, error) {
		g.mu.Lock()
		defer g.mu.Unlock()
		return wire.GateRoutesResult{Routes: g.routesLocked()}, nil
	})
	r.Handle(wire.OpGateRoutePut, func(c opmux.Call) (any, error) {
		var args wire.GateRoutePutArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		saved, err := g.PutRoute(args.Route)
		if err != nil {
			return nil, err
		}
		deps.wiringChanged()
		return saved, nil
	})
	r.Handle(wire.OpGateRouteRemove, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := g.RemoveRoute(args.ID); err != nil {
			return nil, err
		}
		deps.wiringChanged()
		return wire.Empty{}, nil
	})
	r.Handle(wire.OpGateClients, func(opmux.Call) (any, error) {
		return wire.GateClientsResult{Clients: g.Clients()}, nil
	})
	r.Handle(wire.OpGateClientCreate, func(c opmux.Call) (any, error) {
		var args wire.GateClientCreateArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.CreateClient(args)
	})
	r.Handle(wire.OpGateClientPut, func(c opmux.Call) (any, error) {
		var args wire.GateClientPutArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.PutClient(args.Client)
	})
	r.Handle(wire.OpGateClientRevoke, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Empty{}, g.RevokeClient(args.ID)
	})
	r.Handle(wire.OpGateUsage, func(c opmux.Call) (any, error) {
		var args wire.GateUsageArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.Usage(args)
	})
	r.Handle(wire.OpGateRequests, func(c opmux.Call) (any, error) {
		var args wire.GateRequestsArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.Requests(args)
	})
	r.Handle(wire.OpGateTest, func(c opmux.Call) (any, error) {
		var args wire.GateTestArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return g.Test(c.Context(), args.Model, func(text string) {
			_ = c.Event(wire.EventDelta, wire.Text{Text: text})
		})
	})
	r.Handle(wire.OpSavedGet, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		text, err := g.SavedText(c.Requester(), args.ID)
		if err != nil {
			return nil, err
		}
		return wire.Text{Text: text}, nil
	})
}

// Set changes the Gate's switch, port, savers or stickiness. The switch
// and the port go to shell.json through deps; the rest to gate.json.
func (g *Gate) Set(args wire.GateSetArgs, deps Deps) (wire.GateStatus, error) {
	if args.Port != nil && (*args.Port < 1024 || *args.Port > 65535) {
		return wire.GateStatus{}, invalid(fmt.Sprintf("The port %d is not one the Gate can use: choose one from 1024 to 65535.", *args.Port))
	}
	if args.Savers != nil && !saverLevel(*args.Savers) {
		return wire.GateStatus{}, invalid(fmt.Sprintf("%q is not a level for the token savers: use off, safe or strong.", *args.Savers))
	}
	if args.StickyMinutes != nil && (*args.StickyMinutes < 0 || *args.StickyMinutes > maxSticky) {
		return wire.GateStatus{}, invalid(fmt.Sprintf("A conversation can keep its model for 0 to %d minutes.", maxSticky))
	}
	if args.On != nil || args.Port != nil {
		if deps.SetGateSetting == nil {
			return wire.GateStatus{}, wire.NewError(wire.CodeUnavailable, "The Gate's switch cannot be changed from here.")
		}
		if err := deps.SetGateSetting(args.On, args.Port); err != nil {
			return wire.GateStatus{}, err
		}
	}
	g.mu.Lock()
	if args.Port != nil {
		g.cfg.Port = *args.Port
	}
	if args.On != nil {
		g.on = *args.On
	}
	if args.Savers != nil {
		g.cfg.Savers = *args.Savers
	}
	if args.StickyMinutes != nil {
		g.cfg.StickyMinutes = *args.StickyMinutes
	}
	err := g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.GateStatus{}, err
	}
	g.notifyStatus()
	return g.Status(), nil
}

// SavedText is a cut tool result, looked for only among the texts of the
// clients the requester may read: those of its session's harness, or with
// no session, those of clients bound to no harness. Another client's id is
// not found.
func (g *Gate) SavedText(who wire.Requester, id string) (string, error) {
	for _, owner := range g.savedOwners(who) {
		store, err := g.saved.For(owner)
		if err != nil {
			continue
		}
		text, err := store.Get(id)
		switch {
		case err == nil:
			return text, nil
		case errors.Is(err, savers.ErrInvalidID):
			return "", invalid(err.Error())
		case !errors.Is(err, savers.ErrNotFound):
			return "", err
		}
	}
	if !savedID(id) {
		return "", invalid(savers.ErrInvalidID.Error())
	}
	return "", notFound(savers.ErrNotFound.Error())
}

// savedOwners are the clients whose saved texts a requester may read.
func (g *Gate) savedOwners(who wire.Requester) []string {
	harness := ""
	if who.Session != "" {
		if who.Harness == "" {
			return nil
		}
		harness = who.Harness
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	var owners []string
	for _, c := range g.cfg.Clients {
		if c.Harness == harness {
			owners = append(owners, c.ID)
		}
	}
	if harness != "" {
		for _, s := range g.sessions {
			if s.harness == harness {
				owners = append(owners, s.id)
			}
		}
	}
	return owners
}

// savedID says id has the shape of a saved text's id, so a malformed one
// is refused as such even when the requester may read no texts at all.
func savedID(id string) bool {
	if len(id) < 16 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
