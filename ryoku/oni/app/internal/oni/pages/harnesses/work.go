package harnesses

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var iconBack = kit.Icon(symbols.ArrowBack)

// The sections of the work pane, in their order; a route names one.
var sections = []string{"connection", "model", "chats", "shield", "gate", "test", "setup", "remove"}

// workPane is the selected harness: its name and marks in words, then one
// section for each thing the reader can do with it.
type workPane struct {
	list widgets.List
	rail kit.ScrollRail
	// rise brings the pane in when another harness is shown
	rise   anim.Rise
	arrive bool
	// goTo is a section to scroll to on the next frame.
	goTo string
	// shown is the harness the per-harness marks belong to.
	shown string

	back       kit.Plaque
	marks      [3]mark
	path       signalPath
	connection connectionView
	model      modelView
	acp        acpView
	shield     shieldView
	gate       gateView
	test       testView
	setup      setupView
	remove     removeView
}

func (p *Page) layoutWork(gtx layout.Context, env *pages.Env, narrow bool) layout.Dimensions {
	th, w := env.Th, &p.work
	size := gtx.Constraints.Max
	if p.showBrowser {
		return p.layoutBrowser(gtx, env, narrow)
	}
	h, ok := p.reg.find(p.current)
	if !ok {
		return layout.Dimensions{Size: size}
	}
	if w.back.Clicked(gtx) {
		p.detail = false
	}
	if w.arrive {
		w.arrive = false
		w.rise.Start(gtx)
		w.list.Position = layout.Position{}
	}
	if w.shown != h.ID {
		// the marks and the picture of the path belong to one harness: another one starts them at rest
		w.shown, w.marks, w.path = h.ID, [3]mark{}, signalPath{}
	}

	parts := make([]layout.Widget, 0, len(sections)+4)
	parts = append(parts, gap(th.Sp.S4))
	if narrow {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			w.back.Kind, w.back.Small, w.back.Icon, w.back.Label = kit.PlaqueQuiet, true, iconBack, i18n.T("All harnesses")
			return column(gtx, func(gtx layout.Context) layout.Dimensions { return w.back.Layout(gtx, th) }, gap(th.Sp.S3))
		})
	}
	first := len(parts) + 1
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions { return p.layoutHead(gtx, env, h) },
		section(th, 1, i18n.T("Connection"), func(gtx layout.Context) layout.Dimensions { return p.layoutConnection(gtx, env, h) }),
		section(th, 2, i18n.T("Model"), func(gtx layout.Context) layout.Dimensions { return p.layoutModel(gtx, env, h) }),
		section(th, 3, i18n.T("Chats"), func(gtx layout.Context) layout.Dimensions { return p.layoutAcp(gtx, env, h) }),
		section(th, 4, i18n.T("Shield"), func(gtx layout.Context) layout.Dimensions { return p.layoutShield(gtx, env, h) }),
		section(th, 5, i18n.T("Gate"), func(gtx layout.Context) layout.Dimensions { return p.layoutGate(gtx, env, h) }),
		section(th, 6, i18n.T("Test"), func(gtx layout.Context) layout.Dimensions { return p.layoutTest(gtx, env, h) }),
		section(th, 7, i18n.T("Setup prompt"), func(gtx layout.Context) layout.Dimensions { return p.layoutSetup(gtx, env, h) }),
		section(th, 8, i18n.T("Remove"), func(gtx layout.Context) layout.Dimensions { return p.layoutRemove(gtx, env, h) }),
	)
	if w.goTo != "" {
		for index, name := range sections {
			if name == w.goTo {
				w.list.ScrollTo(first + index)
			}
		}
		w.goTo = ""
	}

	opacity, shift := w.rise.Value(gtx)
	fade := paint.PushOpacity(gtx.Ops, opacity)
	move := op.Offset(image.Pt(int(shift+.5), 0)).Push(gtx.Ops)
	// the scroll rail's lane stays clear of the content
	width := size.X - gtx.Dp(th.Sp.S4)
	w.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	widgets.Laned(gtx, &w.list, len(parts), func(gtx layout.Context, index int) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := parts[index](gtx)
		return layout.Dimensions{Size: image.Pt(size.X, dims.Size.Y)}
	})
	move.Pop()
	fade.Pop()
	w.rail.Layout(gtx, th, &w.list.List, len(parts))
	return layout.Dimensions{Size: size}
}

// section is a numbered part of the work pane under the kit's ruled head,
// the one every page's parts wear: the name, a rule, and its place among
// the parts at the far end. The rule gives the pane its structure in every
// design, so nothing here leans on a card standing out from the plane.
func section(th *theme.Theme, number int, name string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.SectionStyle{Title: name, Ruled: true, Mark: kit.Ordinal(number, len(sections))}.Layout(gtx, th, body)
	}
}

// fact is one labelled value of a section.
type fact struct {
	label string
	value layout.Widget
}

// facts sets labelled values as a datasheet: the label in small capitals
// beside its value, a hairline between rows. A row without a value is left out.
func facts(th *theme.Theme, rows ...fact) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		labelWidth := gtx.Dp(132)
		stacked := width < gtx.Dp(420)
		least, pad := gtx.Dp(40), gtx.Dp(10)
		y, drawn := 0, 0
		for _, f := range rows {
			if f.value == nil {
				continue
			}
			if drawn > 0 {
				fill(gtx, image.Rect(0, y, width, y+max(1, gtx.Dp(1))), th.R.Line())
			}
			drawn++
			label, labelDims := record(gtx, caps(th, th.R.Fg2, f.label))
			room := width - labelWidth
			if stacked {
				room = width
			}
			value, valueDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, room)
				return f.value(gtx)
			})
			if stacked {
				place(gtx, image.Pt(0, y+pad), label)
				place(gtx, image.Pt(0, y+pad+labelDims.Size.Y+gtx.Dp(6)), value)
				y += 2*pad + labelDims.Size.Y + gtx.Dp(6) + valueDims.Size.Y
				continue
			}
			height := max(least, valueDims.Size.Y+2*pad)
			// the label stands on the value's first line, however tall the value grows
			place(gtx, image.Pt(0, y+(least-labelDims.Size.Y)/2), label)
			place(gtx, image.Pt(labelWidth, y+(height-valueDims.Size.Y)/2), value)
			y += height
		}
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
}

// layoutHead is the harness by name, where it comes from, and its three
// marks spelled out: the legend of the list's icons.
func (p *Page) layoutHead(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, w := env.Th, &p.work
	width := gtx.Constraints.Max.X
	chosen := h.ID == p.reg.chosen

	uses, usesDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		if !chosen {
			return layout.Dimensions{}
		}
		return beside(th.Sp.S2,
			func(gtx layout.Context) layout.Dimensions { return seal(gtx, th, 22) },
			line(th, th.T.Label, th.R.Fg, i18n.T("Oni's asks run here")),
		)(gtx)
	})
	name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-usesDims.Size.X-gtx.Dp(th.Sp.S4))
		return line(th, th.T.Sentence, th.R.Fg, h.Name)(gtx)
	})
	place(gtx, image.Point{}, name)
	place(gtx, image.Pt(width-usesDims.Size.X, (nameDims.Size.Y-usesDims.Size.Y)/2), uses)
	y := nameDims.Size.Y + gtx.Dp(th.Sp.S1)

	origin := h.ID + "   " + i18n.Tf("driver %s", h.Driver)
	switch {
	case !h.Installed:
		origin += "   " + i18n.T("not installed")
	case h.Version != "":
		origin += "   " + i18n.Tf("version %s", h.Version)
	}
	facts, factsDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return line(th, mono(th, 12), th.R.Fg2, origin)(gtx)
	})
	place(gtx, image.Pt(0, y), facts)
	y += factsDims.Size.Y + gtx.Dp(th.Sp.S3)

	if w.path.fits(gtx, width) {
		at(gtx, image.Pt(0, y), image.Pt(width, 0), func(gtx layout.Context) layout.Dimensions {
			return w.path.layout(gtx, th, h, chosen, env.Snap.Status.Shield, env.Snap.Gate)
		})
		return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(96)+gtx.Dp(th.Sp.S4))}
	}
	// too narrow for the picture: the three marks in words
	marks := signs(h, env.Snap.Status.Shield)
	words := make([]layout.Widget, len(marks))
	for index, s := range marks {
		words[index] = func(gtx layout.Context) layout.Dimensions {
			ink := th.R.Fg
			if s.level == levelOff {
				ink = th.R.Fg2
			}
			return beside(6,
				func(gtx layout.Context) layout.Dimensions {
					return w.marks[index].layout(gtx, th, s, unit.Dp(18), th.R.Fg)
				},
				line(th, th.T.Detail, ink, s.words),
			)(gtx)
		}
	}
	legend, legendDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return beside(th.Sp.S4, words...)(gtx)
	})
	place(gtx, image.Pt(0, y), legend)
	y += legendDims.Size.Y + gtx.Dp(th.Sp.S5)
	return layout.Dimensions{Size: image.Pt(width, y)}
}
