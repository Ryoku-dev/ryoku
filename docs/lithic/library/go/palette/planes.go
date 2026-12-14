package palette

import (
	"image/color"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

// Planes are the surfaces a window lays out in a design: Side (a rail or sidebar), Pane
// (the page) and Card (a group of rows), each with a stroke that is transparent (the zero
// colour) where the design draws none. The host lays its planes out from them; the
// library's own controls keep their fills.
type Planes struct {
	Side       color.NRGBA
	Pane       color.NRGBA
	PaneStroke color.NRGBA
	Card       color.NRGBA
	CardStroke color.NRGBA
}

// Planes is Lithic.planes over r: the paints the style names for each. The stroke's alpha is
// Qt's; a host in Gio solves it with SRGBAlpha.
func (r Roles) Planes(s design.Style) Planes {
	p := &design.For(s).Paint
	return Planes{
		Side: r.Paint(p.Side), Pane: r.Paint(p.Pane), PaneStroke: r.Paint(p.PaneStroke),
		Card: r.Paint(p.Card), CardStroke: r.Paint(p.CardStroke),
	}
}
