package gate

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ryoku/oni/wire"
)

var routeID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

// maxTargets bounds one route.
const maxTargets = 32

// PutRoute saves a route: a new one of the user's, or new targets for one
// that exists. A built-in route keeps its id and whether it is local only.
func (g *Gate) PutRoute(r wire.Route) (wire.Route, error) {
	r.ID = strings.ToLower(strings.TrimSpace(r.ID))
	r.Name = strings.TrimSpace(r.Name)
	if !routeID.MatchString(r.ID) {
		return wire.Route{}, invalid(fmt.Sprintf("%q cannot be a route id: use lower-case letters, digits, dots, dashes and underscores, up to 32.", r.ID))
	}
	if len(r.Targets) > maxTargets {
		return wire.Route{}, invalid(fmt.Sprintf("A route can name at most %d models.", maxTargets))
	}
	targets := make([]string, 0, len(r.Targets))
	for _, t := range r.Targets {
		t = strings.TrimSpace(t)
		if !g.exactModel(t) {
			return wire.Route{}, invalid(fmt.Sprintf("%q is not a provider/model Oni knows.", t))
		}
		if !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	record := routeRecord{ID: r.ID, Name: r.Name, LocalOnly: r.LocalOnly, Targets: targets}
	if builtinRoute(r.ID) {
		record.LocalOnly = false
	} else if record.Name == "" {
		record.Name = r.ID
	}
	g.mu.Lock()
	if i := slices.IndexFunc(g.cfg.Routes, func(u routeRecord) bool { return u.ID == r.ID }); i >= 0 {
		g.cfg.Routes[i] = record
	} else {
		g.cfg.Routes = append(g.cfg.Routes, record)
	}
	err := g.saveLocked()
	var saved wire.Route
	for _, rt := range g.routesLocked() {
		if rt.ID == r.ID {
			saved = rt
		}
	}
	g.mu.Unlock()
	return saved, err
}

// RemoveRoute removes one of the user's own routes.
func (g *Gate) RemoveRoute(id string) error {
	if builtinRoute(id) {
		return invalid(fmt.Sprintf("The route %s is built in and cannot be removed; clear its models instead.", id))
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	i := slices.IndexFunc(g.cfg.Routes, func(u routeRecord) bool { return u.ID == id })
	if i < 0 {
		return notFound(fmt.Sprintf("Oni has no route %s.", id))
	}
	g.cfg.Routes = slices.Delete(g.cfg.Routes, i, i+1)
	return g.saveLocked()
}

// SetFavourite marks or unmarks a provider/model.
func (g *Gate) SetFavourite(id string, on bool) error {
	id = strings.TrimSpace(id)
	if on && !g.exactModel(id) {
		return invalid(fmt.Sprintf("%q is not a provider/model Oni knows.", id))
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	has := slices.Contains(g.cfg.Favourites, id)
	switch {
	case on && !has:
		g.cfg.Favourites = append(g.cfg.Favourites, id)
	case !on && has:
		g.cfg.Favourites = slices.DeleteFunc(g.cfg.Favourites, func(f string) bool { return f == id })
	default:
		return nil
	}
	return g.saveLocked()
}

func invalid(message string) *wire.Error {
	return wire.NewError(wire.CodeInvalid, message)
}

func notFound(message string) *wire.Error {
	return wire.NewError(wire.CodeNotFound, message)
}
