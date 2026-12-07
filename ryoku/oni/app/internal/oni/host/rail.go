package host

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
)

// railWidth is the rail's width in dp: the kit's medium rail.
const railWidth = tokens.SizeRailMedium

type railItem struct {
	kit.Click
	hover, focus anim.Tween
}

// rail is the area's own list of its pages, shown in the pane when the
// window's sidebar has no room to list them: Oni's rail, its pages' names
// under their icons and the arrow keys moving between them.
type rail struct {
	items []railItem
	// slide carries the selection wash from one tile to the next
	slide anim.Tween
	shown bool

	chosen    int
	hasChosen bool
}

// Chosen reports one page the reader picked, by its place in the rail.
func (r *rail) Chosen() (int, bool) {
	index, ok := r.chosen, r.hasChosen
	r.hasChosen = false
	return index, ok
}

// update takes clicks and the arrow keys.
func (r *rail) update(gtx layout.Context) {
	for index := range r.items {
		if r.items[index].Clicked(gtx) {
			r.chosen, r.hasChosen = index, true
		}
	}
	last := len(r.items) - 1
	for index := range r.items {
		tag := &r.items[index].Clickable
		for {
			raw, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameHome}, key.Filter{Focus: tag, Name: key.NameEnd},
			)
			if !ok {
				break
			}
			pressed, isKey := raw.(key.Event)
			if !isKey || pressed.State != key.Press {
				continue
			}
			to := index
			switch pressed.Name {
			case key.NameUpArrow:
				to = max(index-1, 0)
			case key.NameDownArrow:
				to = min(index+1, last)
			case key.NameHome:
				to = 0
			case key.NameEnd:
				to = last
			}
			gtx.Execute(key.FocusCmd{Tag: &r.items[to].Clickable})
		}
	}
}

// Layout draws the rail down the pane's edge. notch is the place of a page
// that waits for the reader, or -1.
func (r *rail) Layout(gtx layout.Context, th *theme.Theme, list []pages.Page, selected, notch int) layout.Dimensions {
	if len(r.items) != len(list) {
		r.items = make([]railItem, len(list))
	}
	r.update(gtx)
	size := gtx.Constraints.Max
	pad := gtx.Dp(th.Sp.S1)
	tileWidth := size.X - 2*pad
	gap := gtx.Dp(th.Sp.S1)
	start := gtx.Dp(th.Sp.S3)

	// names go under the icons only when every one of them keeps its room inside the selection
	labels := true
	for _, page := range list {
		if r.measure(gtx, th, page.Title()) > tileWidth-2*gtx.Dp(railLabelInset) {
			labels = false
		}
	}
	tile := gtx.Dp(tokens.SizeRailDestinationMedium) + gtx.Dp(th.Sp.S1)
	if !labels {
		tile = gtx.Dp(tokens.SizeRailDestinationCompact)
	}
	if selected >= 0 && selected < len(list) {
		if !r.shown {
			r.slide = anim.Tween{}
		}
		r.slide.Duration, r.slide.Ease = th.Motion.Select, anim.EaseChisel
		r.slide.Set(gtx, float32(start+selected*(tile+gap)))
		y := int(r.slide.Value(gtx) + .5)
		kit.Fill(gtx, th, image.Rect(pad, y, pad+tileWidth, y+tile), gtx.Dp(th.Cut.Mid), th.R.Select())
	}
	r.shown = selected >= 0 && selected < len(list)
	for index, page := range list {
		at(gtx, image.Pt(pad, start+index*(tile+gap)), image.Pt(tileWidth, tile), func(gtx layout.Context) layout.Dimensions {
			return r.layoutTile(gtx, th, &r.items[index], page, index == selected, index == notch, labels)
		})
	}
	return layout.Dimensions{Size: size}
}

// railLabelSize is the size a page's name is set in under its icon, in sp.
const railLabelSize unit.Sp = 10

// railLabelInset is the room in dp a name keeps clear of the selection on
// each side; when the longest name cannot keep it, the names are left out
// and the icons stand alone.
const railLabelInset unit.Dp = 5

// railLabel is a page's name as the rail sets it: sentence case in the
// text face, as the kit's own rail sets its labels.
func railLabel(th *theme.Theme, ink color.NRGBA, title string) layout.Widget {
	style := th.T.Caption
	style.Size, style.Line = railLabelSize, railLabelSize+4
	return kit.Text(th, style, ink, title)
}

func (r *rail) measure(gtx layout.Context, th *theme.Theme, title string) int {
	_, dims := measured(gtx, railLabel(th, th.R.Fg2, title))
	return dims.Size.X
}

func (r *rail) layoutTile(gtx layout.Context, th *theme.Theme, state *railItem, page pages.Page, selected, notch, labels bool) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := gtx.Dp(th.Cut.Mid)
	dims := state.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(page.Title()).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		if !selected {
			if hover := ease(gtx, &state.hover, state.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut); hover > 0 {
				ink := th.R.Hover()
				if state.Pressed() {
					ink = th.R.Press()
				}
				kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(ink, min(hover, 1)))
			}
		}
		if notch {
			kit.ToneMarkInk(gtx, th, bounds, th.R.Amber)
		}
		ink, icon := th.R.Fg2, page.Icon()
		if selected {
			ink = th.R.OnContainer
			if filled, ok := page.(pages.Filled); ok {
				icon = filled.IconFilled()
			}
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			glyph := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(tokens.SizeRailDestinationIcon)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return icon.Layout(gtx, ink)
			})
			if !labels {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, glyph)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				glyph,
				layout.Rigid(layout.Spacer{Height: unit.Dp(tokens.SizeRailItemLabelGap)}.Layout),
				layout.Rigid(railLabel(th, ink, page.Title())),
			)
		})
	})
	focused := gtx.Focused(&state.Clickable)
	kit.FocusRingAlpha(gtx, th, bounds, cut, ease(gtx, &state.focus, focused, th.Motion.FocusIn, th.Motion.FocusOut))
	return dims
}

// ease moves a wash toward on over the kit's durations.
func ease(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	on = on && gtx.Source.Enabled()
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

// at lays a widget out at a point with an exact size.
func at(gtx layout.Context, point, size image.Point, w layout.Widget) layout.Dimensions {
	size.X, size.Y = max(0, size.X), max(0, size.Y)
	gtx.Constraints = layout.Exact(size)
	offset := op.Offset(point).Push(gtx.Ops)
	dims := w(gtx)
	offset.Pop()
	return dims
}
