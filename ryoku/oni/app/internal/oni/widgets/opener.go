package widgets

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Opener is a plaque that opens a dialog, one the dialog can grow out of. It
// is a kit.Plaque in every other way: its fields, its click and its look are
// the kit's.
type Opener struct {
	kit.Plaque
	anchor Anchor
}

// Layout draws the plaque as the dialog's origin.
func (o *Opener) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return o.anchor.Plaque(gtx, th, &o.Plaque)
}

// Anchor is what a dialog grows out of; hand it to Grow or to a Confirm.
func (o *Opener) Anchor() *Anchor { return &o.anchor }

// IconOpener is an icon plaque that opens a dialog, one the dialog can grow
// out of.
type IconOpener struct {
	kit.IconPlaque
	anchor Anchor
}

// Layout draws the icon plaque as the dialog's origin.
func (o *IconOpener) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return o.anchor.Icon(gtx, th, &o.IconPlaque)
}

// Anchor is what a dialog grows out of; hand it to Grow or to a Confirm.
func (o *IconOpener) Anchor() *Anchor { return &o.anchor }
