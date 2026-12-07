package shell

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
)

// oniMark is the app's sign: the kanji for oni, set in type.
const oniMark = "鬼"

type railItem struct {
	kit.Click
	hover, focus anim.Tween
}

// rail is the window's navigation: the mark, then the pages in their order.
// It is the kit's rail in shape and size, with the pages' names under their
// icons and the arrow keys moving between them.
type rail struct {
	home  railItem
	items []railItem
	// slide carries the selection wash from one tile to the next
	slide anim.Tween
	shown bool

	chosen     int
	hasChosen  bool
	homeChosen bool
}

// Chosen reports one page the reader picked, by its place in the rail.
func (r *rail) Chosen() (int, bool) {
	index, ok := r.chosen, r.hasChosen
	r.hasChosen = false
	return index, ok
}

// HomeChosen reports one press on the mark.
func (r *rail) HomeChosen() bool {
	chosen := r.homeChosen
	r.homeChosen = false
	return chosen
}

func (r *rail) item(index int) *railItem {
	if index < 0 {
		return &r.home
	}
	return &r.items[index]
}

// update takes clicks and the arrow keys. The mark is place -1, so Up from
// the first page lands on it.
func (r *rail) update(gtx layout.Context) {
	if r.home.Clicked(gtx) {
		r.homeChosen = true
	}
	for index := range r.items {
		if r.items[index].Clicked(gtx) {
			r.chosen, r.hasChosen = index, true
		}
	}
	last := len(r.items) - 1
	for index := -1; index <= last; index++ {
		tag := &r.item(index).Clickable
		for {
			raw, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow},
				key.Filter{Focus: tag, Name: key.NameLeftArrow}, key.Filter{Focus: tag, Name: key.NameRightArrow},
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
			case key.NameUpArrow, key.NameLeftArrow:
				to = max(index-1, -1)
			case key.NameDownArrow, key.NameRightArrow:
				to = min(index+1, last)
			case key.NameHome:
				to = 0
			case key.NameEnd:
				to = last
			}
			gtx.Execute(key.FocusCmd{Tag: &r.item(to).Clickable})
		}
	}
}

// Layout draws the rail upright, or along the foot in a compact window.
// notch is the place of a page that waits for the reader, or -1.
func (r *rail) Layout(gtx layout.Context, th *theme.Theme, list []pages.Page, selected, notch int, class kit.FrameClass) layout.Dimensions {
	if len(r.items) != len(list) {
		r.items = make([]railItem, len(list))
	}
	r.update(gtx)
	size := gtx.Constraints.Max
	surface := clip.Rect{Max: size}.Push(gtx.Ops)
	defer surface.Pop()
	paint.Fill(gtx.Ops, th.Planes().Side)
	if class == kit.FrameCompact {
		return r.layoutBar(gtx, th, list, selected, notch)
	}

	pad := gtx.Dp(th.Sp.S1)
	tileWidth := size.X - 2*pad
	markSize := gtx.Dp(tokens.SizeBrandMark)
	markTop := gtx.Dp(tokens.SizeRailHomeTop)
	gap := gtx.Dp(th.Sp.S1)
	start := markTop + markSize + gtx.Dp(th.Sp.S4)

	// names go under the icons only when every one of them keeps its room inside the selection
	labels := true
	for _, page := range list {
		if r.measure(gtx, th, page.Title()) > tileWidth-2*gtx.Dp(railLabelInset) {
			labels = false
		}
	}
	// a step taller than the kit's tile: at its height the round designs would close the wash into a pill and crowd the name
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

	at(gtx, image.Pt((size.X-markSize)/2, markTop), image.Pt(markSize, markSize), func(gtx layout.Context) layout.Dimensions {
		return r.layoutMark(gtx, th)
	})
	for index, page := range list {
		at(gtx, image.Pt(pad, start+index*(tile+gap)), image.Pt(tileWidth, tile), func(gtx layout.Context) layout.Dimensions {
			return r.layoutTile(gtx, th, &r.items[index], page, index == selected, index == notch, labels)
		})
	}
	return layout.Dimensions{Size: size}
}

func (r *rail) layoutBar(gtx layout.Context, th *theme.Theme, list []pages.Page, selected, notch int) layout.Dimensions {
	size := gtx.Constraints.Max
	column := size.X / (len(list) + 1)
	tile := gtx.Dp(tokens.SizeRailDestinationCompact)
	y := (size.Y - tile) / 2
	if selected >= 0 && selected < len(list) {
		if !r.shown {
			r.slide = anim.Tween{}
		}
		r.slide.Duration, r.slide.Ease = th.Motion.Select, anim.EaseChisel
		r.slide.Set(gtx, float32((selected+1)*column))
		x := int(r.slide.Value(gtx) + .5)
		kit.Fill(gtx, th, image.Rect(x, y, x+column, y+tile), gtx.Dp(th.Cut.Small), th.R.Select())
	}
	r.shown = selected >= 0 && selected < len(list)
	mark := gtx.Dp(tokens.SizeBrandMarkCompact) + gtx.Dp(th.Sp.S3)
	at(gtx, image.Pt((column-mark)/2, (size.Y-mark)/2), image.Pt(mark, mark), func(gtx layout.Context) layout.Dimensions {
		return r.layoutMark(gtx, th)
	})
	for index, page := range list {
		at(gtx, image.Pt((index+1)*column, y), image.Pt(column, tile), func(gtx layout.Context) layout.Dimensions {
			return r.layoutTile(gtx, th, &r.items[index], page, index == selected, index == notch, false)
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
// text face, as the kit's own rail sets its labels. Spaced mono capitals
// ran the longest name from one edge of its tile to the other.
func railLabel(th *theme.Theme, ink color.NRGBA, title string) layout.Widget {
	style := th.T.Caption
	style.Size, style.Line = railLabelSize, railLabelSize+4
	return kit.Text(th, style, ink, title)
}

func (r *rail) measure(gtx layout.Context, th *theme.Theme, title string) int {
	_, dims := measured(gtx, railLabel(th, th.R.Fg2, title))
	return dims.Size.X
}

// layoutMark draws the oni mark in the selection square: it is the app's
// sign and the way back to the overview.
func (r *rail) layoutMark(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	cut := int(float32(size.X)*tokens.SizeBrandCutRatio + .5)
	dims := r.home.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(i18n.T("Oni")).Add(gtx.Ops)
		kit.Fill(gtx, th, bounds, cut, th.R.Sel)
		if hover := wash(gtx, th, &r.home.hover, r.home.Hovered()); hover > 0 {
			kit.Fill(gtx, th, bounds, cut, withAlpha(th.R.OnSel, .12*hover))
		}
		glyph := theme.TextStyle{Face: th.T.Mono.Face, Size: unit.Sp(gtx.Metric.PxToSp(size.X) * .56)}
		glyph.Line = glyph.Size
		macro := op.Record(gtx.Ops)
		measure := gtx
		measure.Constraints = layout.Constraints{Max: image.Pt(size.X*2, size.Y*2)}
		drawn := widget.Label{MaxLines: 1}.Layout(measure, th.Shaper, glyph.Face, glyph.Size, oniMark, colour(gtx.Ops, th.R.OnSel))
		call := macro.Stop()
		offset := op.Offset(image.Pt((size.X-drawn.Size.X)/2, (size.Y-drawn.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		return layout.Dimensions{Size: size}
	})
	kit.FocusRingAlpha(gtx, th, bounds, cut, focusValue(gtx, th, &r.home.focus, gtx.Focused(&r.home.Clickable)))
	return dims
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
			if hover := wash(gtx, th, &state.hover, state.Hovered()); hover > 0 {
				ink := th.R.Hover()
				if state.Pressed() {
					ink = th.R.Press()
				}
				kit.Fill(gtx, th, bounds, cut, withAlpha(ink, hover))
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
	kit.FocusRingAlpha(gtx, th, bounds, cut, focusValue(gtx, th, &state.focus, gtx.Focused(&state.Clickable)))
	return dims
}
