package look

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// PlaceBarHeight is the height of a place's head: its name, its tabs and
// the one control that belongs to the whole place.
const PlaceBarHeight unit.Dp = 56

// PlaceBarInset is how far a place's head, and the page under it, stand in
// from the pane's sides.
const PlaceBarInset unit.Dp = 32

// PlaceBar is the head of a place with second-level pages: the place's name,
// its pages as tabs beside it, and at the far end what belongs to the whole
// place (Oni's switch). The tabs carry their own sliding blade, so moving
// between pages is told by the blade and not by a jump.
type PlaceBar struct {
	// Cap is the width of the column the page under the head keeps; on a
	// wide pane what belongs to the whole place stands at the column's end.
	Cap     unit.Dp
	tabs    kit.Tabs
	changed int
	pending bool
	back    kit.IconPlaque
	parent  kit.Click
}

// Up reports a press on the way back to the parent: its arrow or its name.
func (bar *PlaceBar) Up(gtx layout.Context) bool {
	pressed := bar.back.Clicked(gtx)
	if bar.parent.Clicked(gtx) {
		pressed = true
	}
	return pressed
}

// Changed reports a tab the reader picked. Ask it before Layout, so the
// place moves in the same frame and the blade never steps back.
func (bar *PlaceBar) Changed() (int, bool) {
	if !bar.pending {
		return 0, false
	}
	bar.pending = false
	return bar.changed, true
}

// Layout draws the head across the width it is given. trail may be nil.
func (bar *PlaceBar) Layout(gtx layout.Context, th *Theme, title string, tabs []string, selected int, trail layout.Widget) layout.Dimensions {
	return bar.layout(gtx, th, "", title, tabs, selected, trail)
}

// LayoutCrumb draws the head of a page opened from a parent: a way back,
// the parent's name, then the page's own name and tabs.
func (bar *PlaceBar) LayoutCrumb(gtx layout.Context, th *Theme, parent, title string, tabs []string, selected int, trail layout.Widget) layout.Dimensions {
	return bar.layout(gtx, th, parent, title, tabs, selected, trail)
}

func (bar *PlaceBar) layout(gtx layout.Context, th *Theme, parent, title string, tabs []string, selected int, trail layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(PlaceBarHeight))
	gtx.Constraints = layout.Exact(size)
	inset := gtx.Dp(PlaceBarInset)
	if size.X < gtx.Dp(600) {
		inset = gtx.Dp(th.Sp.S4)
	}
	right := size.X - inset
	if bar.Cap > 0 && size.X >= gtx.Dp(600) {
		right = min(right, inset+gtx.Dp(bar.Cap))
	}
	if trail != nil {
		call, dims := measure(gtx, trail)
		right -= dims.Size.X
		at(gtx, image.Pt(right, (size.Y-dims.Size.Y)/2), call)
		right -= gtx.Dp(th.Sp.S4)
	}
	x := inset
	if parent != "" {
		bar.back.Kind, bar.back.Small, bar.back.Icon, bar.back.Description = kit.PlaqueQuiet, true, Icon.Back, parent+"  Esc"
		side := gtx.Dp(32)
		backCall, backDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return bar.back.Layout(gtx, th.Theme) })
		at(gtx, image.Pt(x-gtx.Dp(8), (size.Y-backDims.Size.Y)/2), backCall)
		x += side
		parentCall, parentDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			return bar.parent.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(parent).Add(gtx.Ops)
				ink := th.R.Fg2
				if bar.parent.Hovered() {
					ink = th.R.Fg
				}
				return kit.RawText(th.Theme, th.T.Section, ink, parent)(gtx)
			})
		})
		at(gtx, image.Pt(x, (size.Y-parentDims.Size.Y)/2), parentCall)
		x += parentDims.Size.X + gtx.Dp(th.Sp.S2)
		slashCall, slashDims := measure(gtx, kit.RawText(th.Theme, th.T.Section, th.R.Fg3, "/"))
		at(gtx, image.Pt(x, (size.Y-slashDims.Size.Y)/2), slashCall)
		x += slashDims.Size.X + gtx.Dp(th.Sp.S2)
	}
	titleCall, titleDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-x)
		return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, title)
	})
	at(gtx, image.Pt(x, (size.Y-titleDims.Size.Y)/2), titleCall)
	inset = x
	if len(tabs) > 1 {
		bar.tabs.Labels, bar.tabs.Selected = tabs, selected
		x := inset + titleDims.Size.X + gtx.Dp(th.Sp.S5)
		tabsCall, tabsDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-x)
			return bar.tabs.Layout(gtx, th.Theme)
		})
		at(gtx, image.Pt(x, (size.Y-tabsDims.Size.Y)/2+gtx.Dp(2)), tabsCall)
		if index, ok := bar.tabs.Changed(); ok {
			// the pick is taken on the next frame, so it asks for one at once
			bar.changed, bar.pending = index, true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	return layout.Dimensions{Size: size}
}

// Badge is the count beside a destination: a small filled plate in the
// accent with the number on it, the number always said in words too.
func Badge(gtx layout.Context, th *Theme, count int) layout.Dimensions {
	value := strconv.Itoa(count)
	if count > 99 {
		value = "99+"
	}
	call, dims := measure(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.OnGold, value))
	height := gtx.Dp(22)
	width := max(height, dims.Size.X+gtx.Dp(12))
	bounds := image.Rect(0, 0, width, height)
	kit.Fill(gtx, th.Theme, bounds, height/2, th.R.Gold)
	at(gtx, image.Pt((width-dims.Size.X)/2, (height-dims.Size.Y)/2), call)
	return layout.Dimensions{Size: bounds.Max}
}

// ToneInk is the mineral a state's dot is drawn in; Idle has none.
func ToneInk(th *Theme, tone palette.Tone) (color.NRGBA, bool) {
	if tone == palette.Idle {
		return color.NRGBA{}, false
	}
	return th.R.Stone(tone), true
}

// StateWord is a state said as a small square in its tone and a word: the
// word carries the meaning, the square only lets it be seen at a glance.
func StateWord(th *Theme, tone palette.Tone, style theme.TextStyle, ink color.NRGBA, word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		call, dims := measure(gtx, kit.RawText(th.Theme, style, ink, word))
		x := 0
		if dot, ok := ToneInk(th, tone); ok {
			side := gtx.Dp(8)
			FillRect(gtx, image.Rect(0, (dims.Size.Y-side)/2, side, (dims.Size.Y-side)/2+side), dot)
			x = side + gtx.Dp(th.Sp.S2)
		}
		at(gtx, image.Pt(x, 0), call)
		return layout.Dimensions{Size: image.Pt(x+dims.Size.X, dims.Size.Y), Baseline: dims.Baseline}
	}
}

// LeadTile is the leading tile of a row: a glyph on a field, or on a
// mineral field when it says a state.
func LeadTile(gtx layout.Context, th *Theme, icon *widget.Icon, sign string, tone palette.Tone, side unit.Dp) layout.Dimensions {
	px := gtx.Dp(side)
	bounds := image.Rect(0, 0, px, px)
	field, ink := th.R.Field, th.R.Fg2
	if tone != palette.Idle {
		field, ink = th.R.MineralField(tone), th.R.Stone(tone)
	}
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), field)
	glyph := int(float32(px)*.55 + .5)
	box := image.Rect((px-glyph)/2, (px-glyph)/2, (px+glyph)/2, (px+glyph)/2)
	if sign != "" {
		PlaceSign(gtx, th, sign, box, th.R.Gold)
	} else if icon != nil {
		offset := op.Offset(box.Min).Push(gtx.Ops)
		child := gtx
		child.Constraints = layout.Exact(box.Size())
		layoutIcon(child, icon, ink)
		offset.Pop()
	}
	return layout.Dimensions{Size: bounds.Max}
}

// Tag is a short state word on its mineral field, with an optional glyph;
// the word is always there, so the colour is never the only carrier.
func Tag(gtx layout.Context, th *Theme, tone palette.Tone, icon *widget.Icon, word string) layout.Dimensions {
	ink := th.R.Stone(tone)
	call, dims := measure(gtx, kit.RawText(th.Theme, th.T.Caption, ink, word))
	pad, glyph, gap := gtx.Dp(8), 0, 0
	if icon != nil {
		glyph, gap = gtx.Dp(14), gtx.Dp(4)
	}
	height := max(gtx.Dp(24), dims.Size.Y+gtx.Dp(4))
	bounds := image.Rect(0, 0, 2*pad+glyph+gap+dims.Size.X, height)
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Token), th.R.MineralField(tone))
	if icon != nil {
		PlaceIcon(gtx, icon, image.Pt(pad, (height-glyph)/2), 14, ink)
	}
	at(gtx, image.Pt(pad+glyph+gap, (height-dims.Size.Y)/2), call)
	semantic.LabelOp(word).Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

func measure(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	record := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return record.Stop(), dims
}

func at(gtx layout.Context, point image.Point, call op.CallOp) {
	offset := op.Offset(point).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}
