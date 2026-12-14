package palette

import (
	"image/color"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// own is Lithic.qml's _ownRoles: Ryoku's own colours as Material roles, for the styles that
// wear those, with what this machine's edition changes in them laid over.
func own(p Palette, look Look) Palette {
	key := "light"
	if p.Dark {
		key = "dark"
	}
	if look.Contrast == High {
		key += "High"
	}
	roles := make(map[string]color.NRGBA)
	lay := func(table map[string]string) {
		for role, value := range colorTable(table) {
			roles[role] = value
		}
	}
	lay(design.Colours[key])
	if accent, ok := p.Roles[tokens.PaletteAccents["gold"]]; ok && p.Source == "signature" {
		for id := range tokens.Edition {
			if value, _ := edition(id); value == accent {
				lay(design.EditionColours[id+" "+key])
			}
		}
	}
	return Palette{Roles: roles, Dark: p.Dark, Source: "signature"}
}

func colorTable(table map[string]string) map[string]color.NRGBA {
	roles := make(map[string]color.NRGBA, len(table))
	for key, value := range table {
		if parsed, ok := parseColor(value); ok {
			roles[key] = parsed
		}
	}
	return roles
}
