package activity

import (
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

// Kinds of timeline entry, as onid's logbook names them.
const (
	kindAsk     = "ask"
	kindContext = "context"
	kindAction  = "action"
	kindTool    = "tool"
	kindUse     = "use"
	kindControl = "control"
	kindModel   = "model"
	kindKura    = "kura"
)

// filter is one chip of the head: its place in a route and the kinds of
// entry it keeps. No kinds keeps everything.
type filter struct {
	id    string
	kinds []string
}

// The chips, in the order they stand. The log has one kind for every change
// made to Oni (a harness, the Gate, a rule, a setting), so the last chip is
// all of those, and Kura holds both what was asked of it and what it did.
var filters = [...]filter{
	{"", nil},
	{"asks", []string{kindAsk}},
	{"actions", []string{kindAction}},
	{"tools", []string{kindTool, kindContext}},
	{"models", []string{kindModel}},
	{"kura", []string{kindUse, kindKura}},
	{"changes", []string{kindControl}},
}

const (
	filterAll    = 0
	filterModels = 4
	filterKura   = 5
)

func filterLabels() []string {
	return []string{
		i18n.T("All"), i18n.T("Asks"), i18n.T("Actions"), i18n.T("Tools"),
		i18n.T("Model requests"), i18n.T("Kura"), i18n.T("Changes"),
	}
}

// filterOf finds the chip a route names. The overview's link to what the
// Gate did says "gate".
func filterOf(sub string) (int, bool) {
	if sub == "gate" {
		return filterModels, true
	}
	for index, f := range filters {
		if f.id == sub {
			return index, true
		}
	}
	return 0, false
}

var (
	icon       = kit.Icon(symbols.Timeline)
	iconFilled = kit.Icon(symbols.TimelineFill)

	iconAsk     = kit.Icon(symbols.Forum)
	iconContext = kit.Icon(symbols.MenuBook)
	iconAction  = kit.Icon(symbols.AutoFixHigh)
	iconTool    = kit.Icon(symbols.Terminal)
	iconUse     = kit.Icon(symbols.VpnKey)
	iconKura    = kit.Icon(symbols.Key)
	iconControl = kit.Icon(symbols.Tune)
	iconModel   = kit.Icon(symbols.Neurology)

	iconOpen   = kit.Icon(symbols.ExpandMore)
	iconCopy   = kit.Icon(symbols.ContentCopy)
	iconNew    = kit.Icon(symbols.ArrowUpward)
	iconWarn   = kit.Icon(symbols.Warning)
	iconRaw    = kit.Icon(symbols.Description)
	iconLocked = kit.Icon(symbols.Lock)
	iconGo     = kit.Icon(symbols.ArrowForward)
)

// kindIcon is the mark an entry of a kind wears on the rail.
func kindIcon(kind string) *widget.Icon {
	switch kind {
	case kindAsk:
		return iconAsk
	case kindContext:
		return iconContext
	case kindAction:
		return iconAction
	case kindTool:
		return iconTool
	case kindUse:
		return iconUse
	case kindKura:
		return iconKura
	case kindModel:
		return iconModel
	}
	return iconControl
}
