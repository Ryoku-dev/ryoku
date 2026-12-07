package widgets

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Empty says that a place holds nothing and what to do about it. It stands
// in a band of its own height rather than taking the whole pane, so it can
// sit under a page's facts.
type Empty struct {
	Icon  *widget.Icon
	Title string
	Body  string
	// Action is the one thing to do next, if there is one.
	Action *kit.Plaque
	// Height is the band's height; zero means 264, which holds two lines and an action.
	Height unit.Dp
	// Fill makes the band as tall as the room it is given, so the state
	// stands in the middle of an otherwise bare pane instead of at its top.
	// Use it only where the height is bounded: a scrolling list has none.
	Fill bool
}

// Layout centres the empty state in its band.
func (e Empty) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	height := gtx.Dp(e.Height)
	switch {
	case e.Fill:
		height = gtx.Constraints.Max.Y
	case e.Height == 0:
		height = gtx.Dp(264)
	}
	size := image.Pt(gtx.Constraints.Max.X, min(height, gtx.Constraints.Max.Y))
	gtx.Constraints = layout.Exact(size)
	inner := kit.Empty{Icon: e.Icon, Title: e.Title, Body: e.Body}
	if e.Action != nil {
		inner.Actions = []*kit.Plaque{e.Action}
	}
	inner.Layout(gtx, th)
	return layout.Dimensions{Size: size}
}
