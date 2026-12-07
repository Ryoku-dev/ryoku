package harness

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// registryMu serialises every read-modify-write of oni.harnesses in this
// process, so two requests that change the list cannot lose each other's
// change. settings.Patch keeps other writers of shell.json out.
var registryMu sync.Mutex

// List returns the registry as stored, or the built-in defaults when the
// desktop settings have no harness list. Reading never writes.
func List() ([]Record, error) {
	oni, err := settings.Read()
	if err != nil {
		return nil, err
	}
	return decodeRegistry(oni.Harnesses)
}

func decodeRegistry(raw json.RawMessage) ([]Record, error) {
	if raw == nil {
		return Defaults(), nil
	}
	var rows []Record
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, errors.New("the harness list in the desktop settings cannot be read; fix or remove oni.harnesses")
	}
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		r = r.normalized()
		if r.ID == "" || r.Command == "" {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// Lookup returns the registered harness with id.
func Lookup(id string) (Record, error) {
	list, err := List()
	if err != nil {
		return Record{}, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return Record{}, &notFoundError{id}
}

// Selected returns the harness chosen for asks and named actions.
func Selected() (Record, error) {
	oni, err := settings.Read()
	if err != nil {
		return Record{}, err
	}
	id := strings.TrimSpace(oni.Harness)
	if id == "" {
		return Record{}, unavailablef("Choose a connected harness in Oni settings.")
	}
	list, err := decodeRegistry(oni.Harnesses)
	if err != nil {
		return Record{}, err
	}
	for _, r := range list {
		if r.ID == id {
			return r, nil
		}
	}
	return Record{}, unavailablef("The selected Oni harness is not registered; choose a connected harness in Oni settings.")
}

// ModelSettings is the model, provider and thinking level chosen for asks.
func ModelSettings() Selection {
	oni, err := settings.Read()
	if err != nil {
		return Selection{}
	}
	return Selection{Model: strings.TrimSpace(oni.Model), Provider: strings.TrimSpace(oni.Provider), Thinking: strings.TrimSpace(oni.Thinking)}
}

// mutate changes the whole list under registryMu and stores it.
func mutate(change func([]Record) ([]Record, error)) error {
	registryMu.Lock()
	defer registryMu.Unlock()
	list, err := List()
	if err != nil {
		return err
	}
	next, err := change(slices.Clone(list))
	if err != nil {
		return err
	}
	return settings.Patch("harnesses", next)
}

// Add registers a record, or replaces the one with the same id. Whether a
// harness is wired is Oni's to know, so a replacement keeps that state.
func Add(rec Record) (Record, error) {
	rec = rec.normalized()
	if err := rec.validate(); err != nil {
		return Record{}, err
	}
	err := mutate(func(list []Record) ([]Record, error) {
		rec.Wired = false
		for i := range list {
			if list[i].ID == rec.ID {
				rec.Wired = list[i].Wired
				list[i] = rec
				return list, nil
			}
		}
		return append(list, rec), nil
	})
	return rec, err
}

// Update changes the Shield switch, state folders or environment names of a
// harness; nil fields stay as they are.
func Update(args wire.HarnessUpdateArgs) (Record, error) {
	var out Record
	err := mutate(func(list []Record) ([]Record, error) {
		i := slices.IndexFunc(list, func(r Record) bool { return r.ID == args.ID })
		if i < 0 {
			return nil, &notFoundError{args.ID}
		}
		r := list[i]
		if args.Shield != nil {
			v := *args.Shield
			r.Shield = &v
		}
		if args.StateDirs != nil {
			r.StateDirs = slices.Clone(*args.StateDirs)
		}
		if args.Env != nil {
			r.Env = slices.Clone(*args.Env)
		}
		if err := r.validate(); err != nil {
			return nil, err
		}
		list[i] = r
		out = r
		return list, nil
	})
	return out, err
}

// unregister removes a record; the caller undoes its integration first.
func unregister(id string) error {
	return mutate(func(list []Record) ([]Record, error) {
		next := slices.DeleteFunc(list, func(r Record) bool { return r.ID == id })
		if len(next) == len(list) {
			return nil, &notFoundError{id}
		}
		return next, nil
	})
}

// setWired records whether Oni's Gate wiring is in the harness's config.
func setWired(id string, wired bool) error {
	return mutate(func(list []Record) ([]Record, error) {
		i := slices.IndexFunc(list, func(r Record) bool { return r.ID == id })
		if i < 0 {
			return nil, &notFoundError{id}
		}
		if list[i].Wired == wired {
			return nil, errUnchanged
		}
		list[i].Wired = wired
		return list, nil
	})
}

// errUnchanged stops mutate before a write that would change nothing.
var errUnchanged = errors.New("unchanged")

func markWired(id string, wired bool) error {
	if err := setWired(id, wired); err != nil && !errors.Is(err, errUnchanged) {
		return err
	}
	return nil
}

// Select makes id the harness asks run on. The chosen model stays only when
// the new harness offers it; otherwise model, provider and thinking are
// cleared, which means the harness's own default. A harness whose models
// cannot be listed offers none, so the choice is cleared too.
func Select(ctx context.Context, id string, deps Deps) error {
	rec, err := Lookup(id)
	if err != nil {
		return err
	}
	chosen := ModelSettings()
	keep := chosen.Model == ""
	if !keep {
		if list, err := offered(ctx, rec, deps); err == nil {
			keep = slices.ContainsFunc(list.Models, func(m wire.ModelOption) bool {
				return m.ID == chosen.Model || m.ID == qualifiedModel(chosen)
			})
		}
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, err := Lookup(id); err != nil {
		return err
	}
	if err := settings.Patch("harness", id); err != nil {
		return err
	}
	if keep {
		return nil
	}
	for _, key := range []string{"model", "provider", "thinking"} {
		if err := settings.Patch(key, ""); err != nil {
			return err
		}
	}
	return nil
}

// SetSelection chooses the harness and the model, provider and thinking
// level asks use; model names belong to one harness, so they move together.
func SetSelection(id string, sel Selection) error {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, err := Lookup(id); err != nil {
		return err
	}
	for key, value := range map[string]string{"model": sel.Model, "provider": sel.Provider, "thinking": sel.Thinking, "harness": id} {
		if err := settings.Patch(key, strings.TrimSpace(value)); err != nil {
			return err
		}
	}
	return nil
}
