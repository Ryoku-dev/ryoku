package overview

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// gateOff stands where the chart would while the Gate is off: what the
// chart would show, the switch that starts it, and the plot's empty frame
// beside it.
type gateOff struct {
	power kit.Toggle
	// sending is true from the press until the Gate followed or refused.
	sending bool
	problem string
}

// update follows the switch.
func (g *gateOff) update(gtx layout.Context, env *pages.Env) {
	if !g.power.Changed() || g.sending {
		return
	}
	on := true
	g.sending, g.problem = true, ""
	env.Conn.GateSet(wire.GateSetArgs{On: &on}, func(err error) {
		g.sending = false
		if err != nil {
			g.problem = i18n.T("The Gate could not be switched on.")
			if wire.CodeOf(err) != "" {
				g.problem = err.Error()
			}
		}
	})
}

func (g *gateOff) layout(gtx layout.Context, th *theme.Theme, wide bool, frame func(layout.Context, bool) layout.Dimensions) layout.Dimensions {
	return layoutRest(gtx, th, wide, frame, func(gtx layout.Context) layout.Dimensions {
		words := gtx.Constraints.Max.X
		y := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Proof, Color: th.R.Fg, MaxLines: 4}.Layout(gtx, th,
				i18n.T("The Gate is off. Switch it on and this chart counts every token your harnesses send through it, hour by hour."))
		}).Size.Y + gtx.Dp(th.Sp.S4)

		// the switch shows where it is going while the request is on its way
		g.power.Label, g.power.Value = i18n.T("Gate"), g.sending
		control := gtx
		if g.sending {
			control = gtx.Disabled()
		}
		switchDims := put(control, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions { return g.power.Layout(gtx, th) })
		if g.sending {
			put(gtx, image.Pt(switchDims.Size.X+gtx.Dp(th.Sp.S3), y+(switchDims.Size.Y-gtx.Dp(16))/2), func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
			})
		}
		y += switchDims.Size.Y
		if g.problem != "" {
			y += gtx.Dp(th.Sp.S2)
			y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 3}.Layout(gtx, th, g.problem)
			}).Size.Y
		}
		return layout.Dimensions{Size: image.Pt(words, y)}
	})
}

// quiet stands where the chart would for a range nothing went through:
// one sentence, the way on while the Gate has no provider, and the plot's
// empty frame. A chart of nothing with six zeros beside it says the same
// with more ink.
type quiet struct {
	setup kit.Plaque
}

func (q *quiet) update(gtx layout.Context, env *pages.Env) {
	if q.setup.Clicked(gtx) {
		env.Navigate(pages.Models, "")
	}
}

// harnessUndone is whether Oni still has no harness to answer: none chosen,
// or the chosen one is not connected. It is the first step of a new setup.
func harnessUndone(snap conn.Snapshot) bool {
	h := snap.Status.Harness
	return h.ID == "" || !h.Connected
}

func (q *quiet) layout(gtx layout.Context, th *theme.Theme, span int, providers int, harnessFirst, wide bool, frame func(layout.Context, bool) layout.Dimensions) layout.Dimensions {
	said := [...]string{
		i18n.T("No request went through the Gate in the last 24 hours."),
		i18n.T("No request went through the Gate in the last 7 days."),
		i18n.T("No request went through the Gate in the last 30 days."),
	}[span]
	return layoutRest(gtx, th, wide, frame, func(gtx layout.Context) layout.Dimensions {
		words := gtx.Constraints.Max.X
		y := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Proof, Color: th.R.Fg, MaxLines: 3}.Layout(gtx, th, said)
		}).Size.Y
		if providers > 0 {
			return layout.Dimensions{Size: image.Pt(words, y)}
		}
		y += gtx.Dp(th.Sp.S2)
		more := i18n.T("The Gate has no provider yet. Add one and point a harness at the Gate, and this chart counts every token they send.")
		if harnessFirst {
			// the harness is the step above, on Oni's plaque: this is the one after it
			more = i18n.T("Then add a provider for the harness to use, and this chart counts every token they send.")
		}
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 4}.Layout(gtx, th, more)
		}).Size.Y + gtx.Dp(th.Sp.S3)
		// the first step undone stands out; a step that comes after it is quiet
		q.setup.Kind, q.setup.Small, q.setup.Icon, q.setup.Label = kit.PlaqueTonal, true, iconGo, i18n.T("Add a provider")
		if harnessFirst {
			q.setup.Kind = kit.PlaqueQuiet
		}
		y += put(gtx, image.Pt(-flush(gtx, q.setup.Kind), y), func(gtx layout.Context) layout.Dimensions { return q.setup.Layout(gtx, th) }).Size.Y
		return layout.Dimensions{Size: image.Pt(words, y)}
	})
}

// layoutRest sets words beside the plot's empty frame, or above it in a
// pane too narrow for both, so the board shows the same chart at every width.
func layoutRest(gtx layout.Context, th *theme.Theme, wide bool, frame func(layout.Context, bool) layout.Dimensions, words layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	column := width
	if wide {
		column = width * 2 / 5
	}
	said := put(gtx, image.Point{}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(column, gtx.Constraints.Max.Y)}
		return words(gtx)
	})
	if !wide {
		at := said.Size.Y + gtx.Dp(th.Sp.S4)
		drawn := put(gtx, image.Pt(0, at), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
			return frame(gtx, false)
		})
		return layout.Dimensions{Size: image.Pt(width, at+drawn.Size.Y)}
	}
	left := column + gtx.Dp(th.Sp.S5)
	drawn := put(gtx, image.Pt(left, 0), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(width-left, gtx.Constraints.Max.Y)}
		return frame(gtx, true)
	})
	return layout.Dimensions{Size: image.Pt(width, max(said.Size.Y, drawn.Size.Y))}
}
