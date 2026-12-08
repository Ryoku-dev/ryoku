package gate

import (
	"fmt"
	"net/http"
	"strings"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
)

// Mapping values and keys.
const (
	mapNative   = "native"
	mapRoute    = "route:"
	mapDefault  = "*"
	mapFallback = "fallback"
	routePrefix = "oni/"
)

// claudeClasses are the mapping keys that match a Claude model name by
// substring, so one entry covers every version of a family.
var claudeClasses = []string{"opus", "sonnet", "haiku"}

// nativeProvider is the provider a harness's native model names belong to,
// by the protocol the harness speaks: the label a pass-through is booked
// under, and the id of the provider the person may add to reach that host
// with a key of their own when the request does not pass through.
var nativeProvider = map[proto.Kind]string{
	proto.Anthropic: "anthropic",
	proto.Responses: "openai",
	proto.Chat:      "openai",
}

// resolution is what a client's model name resolved to.
type resolution struct {
	// native keeps the name with the harness's own provider; plan is then
	// the strict plan for that provider when the request cannot pass
	// through.
	native bool
	plan   route.Plan
	// fallback is the client's mapping entry for a pass-through request
	// its native host refused for load, empty for none.
	fallback string
}

// resolve turns a model name into a plan: oni/<route> is that route,
// <provider>/<model> that model alone, and any other name goes through the
// client's mapping.
func (g *Gate) resolve(c client, kind proto.Kind, name string) (resolution, *proto.Problem) {
	name = strings.TrimSpace(name)
	res := resolution{fallback: c.mapping[mapFallback]}
	if id, ok := strings.CutPrefix(name, routePrefix); ok {
		plan, p := g.planForRoute(id)
		res.plan = plan
		return res, p
	}
	if g.exactModel(name) {
		res.plan = route.Plan{Candidates: []string{name}, Strict: true}
		return res, nil
	}
	value, ok := mappingFor(c.mapping, name)
	if !ok {
		return res, &proto.Problem{Status: http.StatusNotFound, Code: proto.CodeNotFound, Message: fmt.Sprintf("Oni does not know the model %s. Name oni/auto or a model from the Oni model list, or map %s for this client in Oni.", name, name)}
	}
	plan, native, p := g.planForValue(kind, name, value)
	res.plan, res.native = plan, native
	return res, p
}

// planForValue is the plan of a mapping value for the model name it
// matched.
func (g *Gate) planForValue(kind proto.Kind, name, value string) (route.Plan, bool, *proto.Problem) {
	switch {
	case value == mapNative:
		return route.Plan{Candidates: []string{nativeProvider[kind] + "/" + name}, Strict: true}, true, nil
	case strings.HasPrefix(value, mapRoute):
		plan, p := g.planForRoute(strings.TrimPrefix(value, mapRoute))
		plan.Requested = name
		return plan, false, p
	case strings.HasPrefix(value, routePrefix):
		plan, p := g.planForRoute(strings.TrimPrefix(value, routePrefix))
		plan.Requested = name
		return plan, false, p
	}
	return route.Plan{Candidates: []string{value}, Strict: true}, false, nil
}

func (g *Gate) planForRoute(id string) (route.Plan, *proto.Problem) {
	g.mu.Lock()
	plan, ok := g.routePlanLocked(id)
	g.mu.Unlock()
	if !ok {
		return route.Plan{}, &proto.Problem{Status: http.StatusNotFound, Code: proto.CodeNotFound, Message: fmt.Sprintf("Oni has no route %s. Choose one of the routes in Oni.", id)}
	}
	return plan, nil
}

// exactModel says name is <provider>/<model> for a provider Oni knows.
func (g *Gate) exactModel(name string) bool {
	provider, model, ok := strings.Cut(name, "/")
	if !ok || provider == "" || model == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.localIndexLocked(provider) >= 0 || g.loginIndexLocked(provider) >= 0 {
		return true
	}
	_, known := g.tbl.Find(provider)
	return known
}

func (g *Gate) table() *catalog.Table {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tbl
}

// mappingFor finds a client's mapping for a model name: the exact name
// first, then a Claude family named in it, then the default.
func mappingFor(mapping map[string]string, name string) (string, bool) {
	if value, ok := mapping[name]; ok && name != mapFallback && name != mapDefault {
		return value, true
	}
	lower := strings.ToLower(name)
	for _, class := range claudeClasses {
		if value, ok := mapping[class]; ok && strings.Contains(lower, class) {
			return value, true
		}
	}
	value, ok := mapping[mapDefault]
	return value, ok
}
