package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/widgets"
)

var (
	iconOff   = kit.Icon(symbols.Bedtime)
	iconReach = kit.Icon(symbols.HourglassEmpty)
)

// layoutOff is the stage while Oni is switched off: a state with one thing
// to do, not a fault.
func (s *uiShell) layoutOff(gtx layout.Context, th *theme.Theme, busy bool) layout.Dimensions {
	s.turnOn.Kind, s.turnOn.Label, s.turnOn.Busy = kit.PlaqueGold, i18n.T("Turn Oni on"), busy
	return kit.Empty{
		Icon: iconOff, Title: i18n.T("Oni is off"),
		Body:    i18n.T("Nothing of Oni runs while it is off: no daemon, no Gate and no Kura. Turn it on to use them."),
		Actions: []*kit.Plaque{&s.turnOn},
	}.Layout(gtx, th)
}

// layoutReaching is the stage before the daemon first answered.
func layoutReaching(gtx layout.Context, th *theme.Theme, snap conn.Snapshot) layout.Dimensions {
	body := i18n.T("Asking the Ryoku shell to start it.")
	if snap.Phase == conn.Lost {
		body = snap.Problem
	}
	return kit.Empty{Icon: iconReach, Title: i18n.T("Reaching Oni"), Body: body}.Layout(gtx, th)
}

// layoutBanner is the calm line over a page whose data may be stale. A
// sentence that does not fit one line takes a second, and the plate grows
// with it, so nothing is cut.
func layoutBanner(gtx layout.Context, th *theme.Theme, text string) layout.Dimensions {
	side, width := widgets.Column(gtx, gtx.Constraints.Max.X, 0)
	pad := gtx.Dp(th.Sp.S4)
	label, dims := measured(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-2*pad)
		return kit.Label{Style: th.T.Detail, Color: th.R.Fg}.Layout(gtx, th, text)
	})
	height := max(gtx.Dp(40), dims.Size.Y+2*gtx.Dp(th.Sp.S3))
	bounds := image.Rect(side, 0, side+width, height)
	kit.Fill(gtx, th, bounds, gtx.Dp(th.Cut.Small), th.R.MineralField(palette.Attention))
	kit.ToneMark(gtx, th, bounds, palette.Attention)
	offset := op.Offset(image.Pt(side+pad, (height-dims.Size.Y)/2)).Push(gtx.Ops)
	label.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height+gtx.Dp(th.Sp.S2))}
}
