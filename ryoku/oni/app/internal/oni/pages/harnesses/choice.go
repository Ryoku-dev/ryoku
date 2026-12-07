package harnesses

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// choice is one pick among a handful of words, set as small plaques that
// wrap. It stands in where the kit's segmented control cannot: more than
// five options, or none chosen yet.
type choice struct {
	plaques []kit.Plaque
	picked  int
	pending bool
}

// changed reports one pick and clears it.
func (c *choice) changed() (int, bool) {
	picked, pending := c.picked, c.pending
	c.pending = false
	return picked, pending
}

// layout draws the options; selected is the one chosen, or -1 for none.
func (c *choice) layout(gtx layout.Context, th *theme.Theme, labels []string, selected int) layout.Dimensions {
	if len(c.plaques) != len(labels) {
		c.plaques = make([]kit.Plaque, len(labels))
	}
	parts := make([]layout.Widget, len(labels))
	for index, label := range labels {
		plaque := &c.plaques[index]
		if plaque.Clicked(gtx) {
			c.picked, c.pending = index, true
		}
		plaque.Small, plaque.Label, plaque.Kind = true, label, kit.PlaqueTonal
		if index == selected {
			plaque.Kind = kit.PlaqueOn
		}
		parts[index] = func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, th) }
	}
	return beside(6, parts...)(gtx)
}
