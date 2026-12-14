package kit

import (
	"sync"

	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// roundedIcons pairs an icon from Icon with the Rounded drawing of its symbol.
var roundedIcons sync.Map

// Icon decodes IconVG data, such as a symbols value, or panics when data is invalid.
func Icon(data []byte) *widget.Icon {
	icon, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	if rounded := symbols.Rounded(data); rounded != nil {
		if drawing, err := widget.NewIcon(rounded); err == nil {
			roundedIcons.Store(icon, drawing)
		}
	}
	return icon
}

// IconIn returns the drawing of icon the current style asks for. An app that lays an icon
// out itself calls this first; the kit's own parts already do. An icon of the app's own,
// which has one drawing, comes back unchanged.
func IconIn(th *theme.Theme, icon *widget.Icon) *widget.Icon {
	if th.Spec().Look.Icons != "Material Symbols Rounded" {
		return icon
	}
	if rounded, ok := roundedIcons.Load(icon); ok {
		return rounded.(*widget.Icon)
	}
	return icon
}

var (
	iconHome     = Icon(symbols.Home)
	iconSearch   = Icon(symbols.Search)
	iconSettings = Icon(symbols.Settings)
	iconClose    = Icon(symbols.Close)
)

// IconByName returns the foundation gallery icon with name, or nil.
func IconByName(name string) *widget.Icon {
	switch name {
	case "home":
		return iconHome
	case "search":
		return iconSearch
	case "settings":
		return iconSettings
	case "close":
		return iconClose
	default:
		return nil
	}
}
