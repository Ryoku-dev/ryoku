package learning

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

const (
	rowTall  unit.Dp = 48
	rowShort unit.Dp = 36
)

// what a row says: its name, one line under it, a quiet fact at its end and the menu its acts stand in
type rowSpec struct {
	Title, Detail string
	// a quiet fact at the row's end, aligned with its neighbours'
	Trail string
	// the detail in jasper, for a row that failed
	Failed bool
	// the row is open: its wash stays while what it opened shows under it
	Open bool
	Menu []kit.MenuItem
}

// what the row was asked: Enter or a press is its first act, the menu or Delete the others
type rowEvent struct {
	activated, deleted bool
	picked             int
}

// one learned thing lying flat on the pane: its acts stand behind a menu, reached by the pointer and by the keyboard
type itemRow struct {
	click kit.Click
	more  kit.IconPlaque
	menu  kit.Menu
	hover anim.Tween
	// the menu opens on the next layout; a pick waits there as its index plus one
	openMenu bool
	pending  int
}

func (row *itemRow) handle(gtx layout.Context) rowEvent {
	event := rowEvent{picked: -1}
	tag := &row.click.Clickable
	for {
		got, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameDeleteForward},
			key.Filter{Focus: tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: tag, Name: key.NameF10, Required: key.ModShift},
		)
		if !ok {
			break
		}
		pressed, ok := got.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		if pressed.Name == key.NameF10 {
			row.openMenu = true
			continue
		}
		event.deleted = true
	}
	if row.click.Clicked(gtx) {
		gtx.Execute(key.FocusCmd{Tag: tag})
		event.activated = true
	}
	return event
}

func (row *itemRow) layout(gtx layout.Context, e *env.Env, spec rowSpec) (layout.Dimensions, rowEvent) {
	th := e.Theme
	event := row.handle(gtx)
	fromPointer := row.more.Clicked(gtx)
	width := gtx.Constraints.Max.X
	height := gtx.Dp(rowShort)
	if spec.Detail != "" {
		height = gtx.Dp(rowTall)
	}
	pad := gtx.Dp(th.Sp.S3)
	side := gtx.Dp(tokens.SizeIconPlaqueSmall)
	if (fromPointer || row.openMenu) && len(spec.Menu) > 0 {
		row.openMenu = false
		anchor := e.Overlays.AnchorOf(&row.more.Click.Clickable, image.Pt(side, side))
		// from the keys the menu hangs where the plaque stands on the row the pointer last pressed
		if !fromPointer {
			if origin := e.Overlays.AnchorOf(&row.click.Clickable, image.Pt(width, height)); origin != (image.Rectangle{}) {
				at := origin.Min.Add(image.Pt(width-pad/2-side, (height-side)/2))
				anchor = image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
			}
		}
		items := spec.Menu
		e.Overlays.Open(&row.menu, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
			dimensions := row.menu.Layout(gtx, th.Theme, items)
			if picked, ok := row.menu.Clicked(gtx); ok {
				e.Overlays.Close(&row.menu)
				row.pending = picked + 1
			}
			return dimensions
		})
	}
	if row.pending > 0 {
		event.picked, row.pending = row.pending-1, 0
	}

	size := image.Pt(width, height)
	bounds := image.Rectangle{Max: size}
	focused := gtx.Focused(&row.click.Clickable)
	hover := look.Transition(gtx, &row.hover, row.click.Hovered() || row.more.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut)
	look.RowWash(gtx, th, bounds, hover, 0, spec.Open)
	area := clip.Rect(bounds).Push(gtx.Ops)
	row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(spec.Title).Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	})
	area.Pop()

	ink, quiet := look.RowInk(th, spec.Open)
	detailInk := quiet
	if spec.Failed {
		detailInk = th.R.Jasper
	}
	trailing := 0
	if len(spec.Menu) > 0 {
		trailing = side + gtx.Dp(th.Sp.S1)
	}
	content := gtx
	content.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*pad-trailing), height)}
	look.MiddleLeft(content, pad, height, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(oneLine(th, th.T.Row, ink, spec.Title))}
				if spec.Detail != "" {
					children = append(children, layout.Rigid(layout.Spacer{Height: 2}.Layout), layout.Rigid(oneLine(th, th.T.Detail, detailInk, spec.Detail)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if spec.Trail == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: th.Sp.S4}.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, quiet, spec.Trail))
			}),
		)
	})
	if len(spec.Menu) > 0 {
		row.more.Kind, row.more.Small, row.more.Icon = kit.PlaqueQuiet, true, look.Icon.More
		row.more.Description = i18n.Tf("More for %s", spec.Title)
		offset := op.Offset(image.Pt(width-pad/2-side, (height-side)/2)).Push(gtx.Ops)
		row.more.Layout(gtx, th.Theme)
		offset.Pop()
	}
	if focused {
		kit.FocusRingAlpha(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), 1)
	}
	return layout.Dimensions{Size: size}, event
}

func oneLine(th *look.Theme, style look.TextStyle, ink color.NRGBA, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th.Theme, value)
	}
}
