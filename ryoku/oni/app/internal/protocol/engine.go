package protocol

import (
	"strings"
	"unicode/utf8"
)

// IsRoute reports whether model is one of the routes the model router always
// accepts: RouteAuto, RouteFast or RouteSmart.
func IsRoute(model string) bool {
	return model == RouteAuto || model == RouteFast || model == RouteSmart
}

// ValidModel reports whether model names something the model router can route: a
// route, or provider/model with both parts present. It is the one rule for
// every model setting (Ask, Agents, light work).
func ValidModel(model string) bool {
	if IsRoute(model) {
		return true
	}
	provider, name, ok := strings.Cut(model, "/")
	return ok && provider != "" && name != ""
}

// Limits on the options a model setting names.
const (
	EngineOptionsMax     = 8
	EngineOptionIDMax    = 64
	EngineOptionValueMax = 200
)

// ValidEngineOptions reports whether options fit the limits: at most
// EngineOptionsMax entries, each id and value present and within its length.
func ValidEngineOptions(options map[string]string) bool {
	if len(options) > EngineOptionsMax {
		return false
	}
	for id, value := range options {
		if id == "" || value == "" || utf8.RuneCountInString(id) > EngineOptionIDMax || utf8.RuneCountInString(value) > EngineOptionValueMax {
			return false
		}
	}
	return true
}
