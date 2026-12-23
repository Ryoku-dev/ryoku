package kit

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// RailDestination describes Fleet, Activity, or Settings without app-specific types.
type RailDestination struct {
	Label string
	Icon  *widget.Icon
	Notch bool
}

type railItemState struct {
	Click
	hover, focus, notch anim.Tween
	feel                ride
}

// Rail owns Home, the destinations, and the sole gold New plaque.
// Destinations before FootIndex stack from the top, with New after the first
// one; destinations from FootIndex on stay in reading order as one group
// anchored to the foot. A zero FootIndex means the last destination alone.
// Brand, when set, draws the host's mark inside Home's selection square in
// place of the octagon.
type Rail struct {
	Preview   State
	NewOpen   bool
	HideNew   bool
	FootIndex int
	Brand     BrandMarkFunc

	home      railItemState
	newPlaque NewPlaque
	items     []railItemState
	// a mark per axis; the one not drawn is reset, so the selection takes its
	// place without a glide after a frame without it
	selection, compactSelection liquidMark
	homePending                 bool
	newPending                  bool
	pending                     []bool
	heights                     []int
	wrapped                     []bool
	measure                     op.Ops
}

func (r *Rail) prepare(destinations []RailDestination) {
	if len(r.items) != len(destinations) {
		items := make([]railItemState, len(destinations))
		copy(items, r.items)
		r.items = items
	}
	if len(r.pending) != len(destinations) {
		pending := make([]bool, len(destinations))
		copy(pending, r.pending)
		r.pending = pending
	}
}

func (r *Rail) poll(gtx layout.Context) {
	if r.home.Clicked(gtx) {
		r.homePending = true
		r.NewOpen = false
	}
	if r.newPlaque.Clicked(gtx) {
		r.newPending = true
		r.NewOpen = !r.NewOpen
	}
	for index := range r.items {
		if r.items[index].Clicked(gtx) {
			r.pending[index] = true
			r.NewOpen = false
		}
	}
}

// Layout draws a vertical rail or the compact five-column bottom rail.
func (r *Rail) Layout(gtx layout.Context, th *theme.Theme, destinations []RailDestination, selected int, class FrameClass) layout.Dimensions {
	r.prepare(destinations)
	r.poll(gtx)
	if class == FrameCompact {
		return r.layoutBottom(gtx, th, destinations, selected)
	}
	return r.layoutVertical(gtx, th, destinations, selected, class)
}

func (r *Rail) layoutVertical(gtx layout.Context, th *theme.Theme, destinations []RailDestination, selected int, class FrameClass) layout.Dimensions {
	width, height := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	surface := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	gtx = fillSide(gtx, th)
	tile := dp(gtx, th.Spec().Size.RailDestinationExpanded)
	start := dp(gtx, th.Spec().Size.RailStartExpanded)
	homeSize := dp(gtx, th.Spec().Size.RailHomeExpanded)
	if class == FrameMedium {
		tile = dp(gtx, th.Spec().Size.RailDestinationMedium)
		start = dp(gtx, th.Spec().Size.RailStartMedium)
		homeSize = dp(gtx, th.Spec().Size.RailHomeMedium)
	}
	labels := class == FrameExpanded
	tileWidth := tile
	r.sizeTiles(len(destinations), tile)
	room := 0
	if labels {
		pad := gtx.Dp(th.Sp.S1)
		widest := 0
		for _, destination := range destinations {
			widest = max(widest, r.labelWidth(gtx, th, destination.Label))
		}
		tileWidth = railTileWidth(widest, tile, width, pad)
		room = tileWidth - 2*pad
		r.wrapLabels(gtx, th, destinations, room, tile)
	}
	gap := dp(gtx, th.Spec().Size.RailTileGap)
	positions := railPositions(r.heights, r.FootIndex, !r.HideNew, start, tile, gap, height-dp(gtx, th.Spec().Size.RailItemBottomInset))
	x := (width - tileWidth) / 2
	shown := selected >= 0 && selected < len(positions)
	r.compactSelection.reset()
	if shown {
		lines := 0
		if labels {
			lines = 1
			if r.wrapped[selected] {
				lines = 2
			}
		}
		place := railMark(gtx, th, image.Pt(tileWidth, r.heights[selected]), lines).Add(image.Pt(x, positions[selected]))
		r.selection.step(gtx, th, selected, float64(place.Min.Y), float64(place.Max.Y), true)
		r.selection.fill(gtx, th, place, true, railCorners(gtx, th, place), th.R.Paint(th.Spec().Paint.RailOn))
	} else {
		r.selection.reset()
	}
	layoutAt(gtx, image.Pt((width-homeSize)/2, dp(gtx, th.Spec().Size.RailHomeTop)), image.Pt(homeSize, homeSize), func(gtx layout.Context) layout.Dimensions {
		return r.layoutHome(gtx, th, false)
	})
	for index, destination := range destinations {
		index, destination := index, destination
		layoutAt(gtx, image.Pt(x, positions[index]), image.Pt(tileWidth, r.heights[index]), func(gtx layout.Context) layout.Dimensions {
			wrap := 0
			if r.wrapped[index] {
				wrap = room
			}
			return r.layoutDestination(gtx, th, &r.items[index], destination, index == selected, labels, wrap)
		})
	}
	if !r.HideNew {
		newY := start + tile + gap
		if len(r.heights) > 0 {
			newY = start + r.heights[0] + gap
		}
		newCompact := class != FrameExpanded
		newWidth, newHeight := dp(gtx, th.Spec().Size.NewPlaqueWidth), dp(gtx, th.Spec().Size.NewPlaqueHeight)
		if newCompact {
			newWidth, newHeight = dp(gtx, th.Spec().Size.NewPlaqueWidthCompact), dp(gtx, th.Spec().Size.NewPlaqueHeightCompact)
		}
		layoutAt(gtx, image.Pt((width-newWidth)/2, newY+(tile-newHeight)/2), image.Pt(newWidth, newHeight), func(gtx layout.Context) layout.Dimensions {
			r.newPlaque.Preview = r.Preview
			return r.newPlaque.Layout(gtx, th, newCompact, r.NewOpen)
		})
	}
	r.poll(gtx)
	surface.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// railTileWidth is the shared expanded tile width: the widest label plus pad
// on each side, never narrower than floor nor wider than the rail less pad on
// each side. A label wider than the result less its pads wraps.
func railTileWidth(widest, floor, railWidth, pad int) int {
	ceiling := max(floor, railWidth-2*pad)
	return min(max(widest+2*pad, floor), ceiling)
}

func (r *Rail) sizeTiles(count, tile int) {
	if cap(r.heights) < count {
		r.heights = make([]int, count)
		r.wrapped = make([]bool, count)
	}
	r.heights = r.heights[:count]
	r.wrapped = r.wrapped[:count]
	for index := range r.heights {
		r.heights[index], r.wrapped[index] = tile, false
	}
}

func (r *Rail) labelWidth(gtx layout.Context, th *theme.Theme, label string) int {
	r.measure.Reset()
	measure := gtx
	measure.Ops = &r.measure
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	return Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(measure, th, label).Size.X
}

// wrapLabels marks labels that need a second line inside room and grows
// their tiles by one caption line.
func (r *Rail) wrapLabels(gtx layout.Context, th *theme.Theme, destinations []RailDestination, room, tile int) {
	line := gtx.Sp(th.T.Caption.Line)
	for index, destination := range destinations {
		if r.labelWidth(gtx, th, destination.Label) > room {
			r.wrapped[index] = true
			r.heights[index] = tile + line
		}
	}
}

// railPositions places destinations of the given heights in a rail whose
// foot edge is foot: those before footIndex from start, leaving a slot of
// newHeight after the first one for New, and the rest as one reading-order
// group ending at foot.
func railPositions(heights []int, footIndex int, newSlot bool, start, newHeight, gap, foot int) []int {
	count := len(heights)
	if footIndex <= 0 || footIndex > count {
		footIndex = count - 1
	}
	positions := make([]int, count)
	y := start
	for index := range footIndex {
		positions[index] = y
		y += heights[index] + gap
		if index == 0 && newSlot {
			y += newHeight + gap
		}
	}
	y = foot
	for index := count - 1; index >= max(footIndex, 0); index-- {
		y -= heights[index]
		positions[index] = y
		y -= gap
	}
	return positions
}

func (r *Rail) layoutBottom(gtx layout.Context, th *theme.Theme, destinations []RailDestination, selected int) layout.Dimensions {
	width, height := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	surface := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	gtx = fillSide(gtx, th)
	newSlot := 1
	if r.HideNew {
		newSlot = 0
	}
	// home, each destination and New share equal columns; three destinations give the token's five
	columnWidth := width / (1 + len(destinations) + newSlot)
	tileHeight := dp(gtx, th.Spec().Size.RailDestinationCompact)
	if th.Spec().Size.RailMarkHeight > 0 {
		// a pill and the label under it are taller than the compact tile
		tileHeight = height
	}
	y := (height - tileHeight) / 2
	position := func(index int) int {
		if index == 0 {
			return columnWidth
		}
		return (index + 1 + newSlot) * columnWidth
	}
	shown := selected >= 0 && selected < len(destinations)
	r.selection.reset()
	if shown {
		place := railMark(gtx, th, image.Pt(columnWidth, tileHeight), 1).Add(image.Pt(position(selected), y))
		r.compactSelection.step(gtx, th, selected, float64(place.Min.X), float64(place.Max.X), true)
		r.compactSelection.fill(gtx, th, place, false, railCorners(gtx, th, place), th.R.Paint(th.Spec().Paint.RailOn))
	} else {
		r.compactSelection.reset()
	}
	layoutAt(gtx, image.Pt(0, y), image.Pt(columnWidth, tileHeight), func(gtx layout.Context) layout.Dimensions {
		return r.layoutHome(gtx, th, true)
	})
	for index, destination := range destinations {
		index, destination := index, destination
		layoutAt(gtx, image.Pt(position(index), y), image.Pt(columnWidth, tileHeight), func(gtx layout.Context) layout.Dimensions {
			return r.layoutDestination(gtx, th, &r.items[index], destination, index == selected, true, 0)
		})
	}
	if !r.HideNew {
		layoutAt(gtx, image.Pt(2*columnWidth, y), image.Pt(columnWidth, tileHeight), func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				r.newPlaque.Preview = r.Preview
				return r.newPlaque.Layout(gtx, th, true, r.NewOpen)
			})
		})
	}
	r.poll(gtx)
	surface.Pop()
	return layout.Dimensions{Size: image.Pt(width, height)}
}

func (r *Rail) layoutHome(gtx layout.Context, th *theme.Theme, label bool) layout.Dimensions {
	plane := image.Rectangle{Max: gtx.Constraints.Max}
	gap := th.Spec().Size.RailItemLabelGap
	if label {
		plane = railMark(gtx, th, plane.Max, 1)
		if size := &th.Spec().Size; size.RailMarkHeight > 0 {
			// the mark is smaller than an icon, and Home's label stands in line with the rest
			gap += (size.RailMarkHeight-size.RailDestinationIcon)/2 + size.RailDestinationIcon - size.BrandMarkCompact
		}
	}
	dimensions := r.home.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp("Home").Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		hovered := r.home.Hovered() || r.Preview == StateHover || r.Preview == StatePressed
		hover := hoverValue(gtx, th, &r.home.hover, hovered)
		r.drawHover(gtx, th, &r.home, plane, th.R.Paint(th.Spec().Paint.NavInk), hover)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			markSize := unit.Dp(th.Spec().Size.BrandMark)
			if label {
				markSize = unit.Dp(th.Spec().Size.BrandMarkCompact)
			}
			mark := layout.Rigid(BrandMarkWith(th, markSize, r.Brand))
			if !label {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, mark)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				mark,
				layout.Rigid(layout.Spacer{Height: unit.Dp(gap)}.Layout),
				layout.Rigid(Text(th, th.T.Caption, th.R.Paint(th.Spec().Paint.NavInk), "Home")),
			)
		})
	})
	focused := gtx.Focused(&r.home.Clickable) || r.Preview == StateFocus
	focus := focusValue(gtx, th, &r.home.focus, focused)
	focusRing(gtx, th, plane, railCorners(gtx, th, plane), focus)
	return dimensions
}

// layoutDestination draws one tile; a positive wrap is the width a label
// wraps to on two centred lines.
func (r *Rail) layoutDestination(gtx layout.Context, th *theme.Theme, state *railItemState, destination RailDestination, selected, labels bool, wrap int) layout.Dimensions {
	spec := th.Spec()
	lines := 0
	if labels {
		lines = 1
		if wrap > 0 {
			lines = 2
		}
	}
	// the plane under the pointer is the mark's own, round the icon alone where the style says so
	tile := image.Rectangle{Max: gtx.Constraints.Max}
	plane := railMark(gtx, th, tile.Max, lines)
	iconSize := dp(gtx, spec.Size.RailDestinationIcon)
	gap := dp(gtx, spec.Size.RailItemLabelGap)
	if plane != tile {
		gap += (plane.Dy() - iconSize) / 2
	}
	dimensions := state.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(destination.Label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		hovered := state.Hovered() || r.Preview == StateHover || r.Preview == StatePressed
		hover := hoverValue(gtx, th, &state.hover, hovered && !selected)
		ink, labelInk := th.R.Paint(spec.Paint.NavInk), th.R.Paint(spec.Paint.NavInk)
		if selected {
			ink, labelInk = th.R.Paint(spec.Paint.RailOnInk), th.R.Paint(spec.Paint.RailOnLabel)
		}
		r.drawHover(gtx, th, state, plane, ink, hover)
		notch := transitionValue(gtx, th, &state.notch, destination.Notch, th.Motion.Notch, th.Motion.Notch)
		if !spec.Look.Layer {
			toneMark(gtx, th, tile, gtx.Dp(th.Cut.Notch), th.R.Amber, notch)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			iconWidget := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
				if destination.Icon != nil {
					factor := iconFactor(gtx, th, &state.feel, hovered, state.Pressed() || r.Preview == StatePressed)
					sized(gtx, gtx.Constraints.Max, factor, func() { IconIn(th, destination.Icon).Layout(gtx, ink) })
				}
				if spec.Look.Layer {
					badgeMark(gtx, th, image.Rectangle{Max: gtx.Constraints.Max}, iconSize, th.R.Amber, notch)
				}
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			if !labels {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, iconWidget)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				iconWidget,
				layout.Rigid(func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(0, gap)} }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if wrap <= 0 {
						return Text(th, th.T.Caption, labelInk, destination.Label)(gtx)
					}
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = wrap, wrap
					return Label{Style: th.T.Caption, Color: labelInk, MaxLines: 2, Align: text.Middle}.Layout(gtx, th, destination.Label)
				}),
			)
		})
	})
	focused := gtx.Focused(&state.Clickable) || r.Preview == StateFocus
	focus := focusValue(gtx, th, &state.focus, focused)
	focusRing(gtx, th, plane, railCorners(gtx, th, plane), focus)
	return dimensions
}

// fillSide paints the rail's plane and lays the rest out on it.
func fillSide(gtx layout.Context, th *theme.Theme) layout.Context {
	if !th.Spec().Look.Layer {
		paint.Fill(gtx.Ops, th.R.Stone1)
		return gtx
	}
	side := th.R.Paint(th.Spec().Paint.Side)
	paint.Fill(gtx.Ops, side)
	return within(gtx, th, side, false)
}

func railCorners(gtx layout.Context, th *theme.Theme, place image.Rectangle) corners {
	return even(partCorner(gtx, th, th.Spec().Corner.RailItem, place))
}

// railMark is the selection's place in a tile: the whole tile, or in a style with a mark of
// its own size a pill round the icon, with the label under it.
func railMark(gtx layout.Context, th *theme.Theme, tile image.Point, lines int) image.Rectangle {
	size := &th.Spec().Size
	if size.RailMarkWidth <= 0 {
		return image.Rectangle{Max: tile}
	}
	mark, icon := image.Pt(dp(gtx, size.RailMarkWidth), dp(gtx, size.RailMarkHeight)), dp(gtx, size.RailDestinationIcon)
	half := (mark.Y - icon) / 2
	stack := icon
	if lines > 0 {
		stack += dp(gtx, size.RailItemLabelGap) + half + lines*gtx.Sp(th.T.Caption.Line)
	}
	return image.Rectangle{Max: mark}.Add(image.Pt((tile.X-mark.X)/2, (tile.Y-stack)/2-half))
}

// drawHover is a rail item's plane under the pointer.
func (r *Rail) drawHover(gtx layout.Context, th *theme.Theme, state *railItemState, plane image.Rectangle, ink color.NRGBA, hover float32) {
	corner := railCorners(gtx, th, plane)
	if !th.Spec().Look.Layer {
		if hover > 0 {
			fillPart(gtx, th, plane, corner, palette.Mix(th.R.Stone1, th.R.Stone3, hover))
		}
		return
	}
	press := float32(0)
	if state.Pressed() || r.Preview == StatePressed {
		press = 1
	}
	fill := stateFill(th, color.NRGBA{}, ink, hover, heldFill(th, press))
	fillPart(gtx, th, plane, corner, shown(gtx, th, fill))
	ripple(gtx, th, &state.Click, plane, corner, ink, fill, r.Preview == StatePressed)
}

// HomeClicked reports a Home activation.
func (r *Rail) HomeClicked() bool {
	clicked := r.homePending
	r.homePending = false
	return clicked
}

// NewClicked reports a New activation.
func (r *Rail) NewClicked() bool {
	clicked := r.newPending
	r.newPending = false
	return clicked
}

// Selected returns one destination activation.
func (r *Rail) Selected() (int, bool) {
	for index, pending := range r.pending {
		if pending {
			r.pending[index] = false
			return index, true
		}
	}
	return 0, false
}

func layoutAt(gtx layout.Context, at, size image.Point, widget layout.Widget) layout.Dimensions {
	size.X = max(0, size.X)
	size.Y = max(0, size.Y)
	offset := op.Offset(at).Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	child := gtx
	child.Constraints = layout.Exact(size)
	widget(child)
	area.Pop()
	offset.Pop()
	return layout.Dimensions{Size: size}
}
