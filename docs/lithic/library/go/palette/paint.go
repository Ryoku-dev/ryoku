package palette

import (
	"image/color"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

// Paint is Lithic.paint: the colour a Spec's paint names on these roles, transparent for
// "none". Lithic's container is solved for Gio's blend (Select). A named alpha is Qt's, blended
// in sRGB; in Gio go through SRGBAlpha or theme.Paint.
func (r Roles) Paint(paint string) color.NRGBA {
	role, alpha := design.Paint(paint, r.Dark)
	return WithAlpha(r.role(role), alpha)
}

func (r Roles) role(name string) color.NRGBA {
	switch name {
	case "ground":
		return r.Ground
	case "stone1":
		return r.Stone1
	case "stone2":
		return r.Stone2
	case "stone3":
		return r.Stone3
	case "stone4":
		return r.Stone4
	case "slab":
		return r.Slab
	case "field":
		return r.Field
	case "vein":
		return r.Vein
	case "edge":
		return r.Edge
	case "fg":
		return r.Fg
	case "fg2":
		return r.Fg2
	case "fg3":
		return r.Fg3
	case "sel":
		return r.Sel
	case "onSel":
		return r.OnSel
	case "onSel2":
		return r.OnSel2
	case "gold":
		return r.Gold
	case "onGold":
		return r.OnGold
	case "goldInk":
		return r.GoldInk
	case "jade":
		return r.Jade
	case "lapis":
		return r.Lapis
	case "amber":
		return r.Amber
	case "jasper":
		return r.Jasper
	case "scrim":
		return r.Scrim
	case "container":
		return r.Select()
	case "containerInk":
		return r.OnContainer
	case "secondary":
		return r.Secondary
	case "secondaryInk":
		return r.SecondaryInk
	case "accentContainer":
		if r.AccentContainer == r.Container {
			return r.Select()
		}
		return r.AccentContainer
	case "accentContainerInk":
		return r.AccentContainerInk
	case "primaryContainer":
		return r.PrimaryContainer
	case "inverse":
		return r.Inverse
	case "inverseInk":
		return r.InverseInk
	case "inverseAccent":
		return r.InverseAccent
	case "white":
		return r.White
	}
	return color.NRGBA{}
}
