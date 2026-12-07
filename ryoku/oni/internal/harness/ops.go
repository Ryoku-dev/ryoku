package harness

import (
	"context"
	"slices"
	"strings"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register hangs the harness ops on r.
func Register(r opmux.Registrar, deps Deps) {
	r.Handle(wire.OpHarnessList, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		out, err := Harnesses()
		return out, AsWire(err)
	})
	r.Handle(wire.OpHarnessRegister, func(c opmux.Call) (any, error) {
		var args wire.HarnessRegisterArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		rec, err := Add(Record(args.Record))
		if err != nil {
			return nil, AsWire(err)
		}
		return harnessResult(rec.ID)
	})
	r.Handle(wire.OpHarnessUpdate, func(c opmux.Call) (any, error) {
		var args wire.HarnessUpdateArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if _, err := Update(args); err != nil {
			return nil, AsWire(err)
		}
		return harnessResult(args.ID)
	})
	r.Handle(wire.OpHarnessUnregister, idOp(func(id string) (any, error) {
		return wire.Empty{}, Unregister(id, deps)
	}))
	r.Handle(wire.OpHarnessSelect, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if err := Select(c.Context(), id, deps); err != nil {
			return nil, AsWire(err)
		}
		return harnessResult(id)
	})
	r.Handle(wire.OpHarnessConnect, idOp(func(id string) (any, error) {
		if err := Connect(id, deps); err != nil {
			return nil, err
		}
		return Status(id)
	}))
	r.Handle(wire.OpHarnessDisconnect, idOp(func(id string) (any, error) {
		if err := Disconnect(id, deps); err != nil {
			return nil, err
		}
		return Status(id)
	}))
	r.Handle(wire.OpHarnessRefresh, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		list, err := Refresh(strings.TrimSpace(args.ID), deps)
		if err != nil {
			return nil, AsWire(err)
		}
		return wire.HarnessRefreshResult{Harnesses: list}, nil
	})
	r.Handle(wire.OpHarnessModels, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		out, err := models(c.Context(), strings.TrimSpace(args.ID), deps)
		return out, AsWire(err)
	})
	r.Handle(wire.OpHarnessModelSet, func(c opmux.Call) (any, error) {
		var args wire.HarnessModelSetArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		if err := SetSelection(args.ID, Selection{Model: args.Model, Provider: args.Provider, Thinking: args.Thinking}); err != nil {
			return nil, AsWire(err)
		}
		return harnessResult(args.ID)
	})
	r.Handle(wire.OpHarnessSetupPrompt, func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		return wire.Text{Text: SetupPrompt(strings.TrimSpace(args.ID))}, nil
	})
	r.Handle(wire.OpHarnessSkill, func(opmux.Call) (any, error) {
		return wire.Text{Text: Skill}, nil
	})
}

// idOp decodes the id of a request and gives the result its wire error.
func idOp(fn func(id string) (any, error)) opmux.Handler {
	return func(c opmux.Call) (any, error) {
		var args wire.IDArgs
		if err := c.Decode(&args); err != nil {
			return nil, err
		}
		out, err := fn(strings.TrimSpace(args.ID))
		if err != nil {
			return nil, AsWire(err)
		}
		return out, nil
	}
}

func harnessResult(id string) (any, error) {
	h, err := Status(id)
	if err != nil {
		return nil, AsWire(err)
	}
	return h, nil
}

// models lists what a harness offers, the selected one by default, with
// the chosen model and its provider when that harness is selected.
func models(ctx context.Context, id string, deps Deps) (wire.HarnessModelsResult, error) {
	var rec Record
	var err error
	if id == "" {
		rec, err = Selected()
	} else {
		rec, err = Lookup(id)
	}
	if err != nil {
		return wire.HarnessModelsResult{}, err
	}
	out, err := offered(ctx, rec, deps)
	if err != nil {
		return wire.HarnessModelsResult{}, err
	}
	if sel, err := Selected(); err == nil && sel.ID == rec.ID {
		chosen := ModelSettings()
		out.Selected, out.Provider = chosen.Model, chosen.Provider
		if i := slices.IndexFunc(out.Models, func(m wire.ModelOption) bool { return m.ID == chosen.Model }); i >= 0 && out.Provider == "" {
			out.Provider = out.Models[i].Provider
		}
	}
	return out, nil
}

// offered is what rec offers. A wired harness that lists no Gate models of
// its own gets the Gate's.
func offered(ctx context.Context, rec Record, deps Deps) (wire.HarnessModelsResult, error) {
	list, err := DriverFor(rec).Models(ctx, rec)
	if err != nil {
		return wire.HarnessModelsResult{}, err
	}
	out := wire.HarnessModelsResult{Models: list.Models, Source: list.Source, Thinking: list.Thinking}
	if g, on := deps.gate(); on && rec.Wired && !slices.ContainsFunc(out.Models, func(m wire.ModelOption) bool { return m.Provider == "oni" }) {
		for _, m := range gateModels(g) {
			out.Models = append(out.Models, wire.ModelOption{ID: m, Name: modelName(m), Provider: "oni", Note: "Gate"})
		}
	}
	if out.Models == nil {
		out.Models = []wire.ModelOption{}
	}
	return out, nil
}
