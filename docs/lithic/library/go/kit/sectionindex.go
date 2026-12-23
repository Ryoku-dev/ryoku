package kit

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// SectionIndex tracks settings sections as a side list whose current row is a
// sel fill at expanded width, and as a picker at the top of the column when
// narrower.
type SectionIndex struct {
	Preview State

	rows    []Click
	picker  Picker
	hover   []anim.Tween
	focus   []anim.Tween
	pending []bool
	mark    liquidMark
}

func (index *SectionIndex) prepare(labels []string) {
	if len(index.rows) != len(labels) {
		rows := make([]Click, len(labels))
		copy(rows, index.rows)
		index.rows = rows
	}
	if len(index.hover) != len(labels) {
		hover := make([]anim.Tween, len(labels))
		copy(hover, index.hover)
		index.hover = hover
	}
	if len(index.focus) != len(labels) {
		focus := make([]anim.Tween, len(labels))
		copy(focus, index.focus)
		index.focus = focus
	}
	if len(index.pending) != len(labels) {
		pending := make([]bool, len(labels))
		copy(pending, index.pending)
		index.pending = pending
	}
}

// Layout draws the expanded side list, or the section picker at medium and
// compact width.
func (index *SectionIndex) Layout(gtx layout.Context, th *theme.Theme, labels []string, current int, class FrameClass) layout.Dimensions {
	index.prepare(labels)
	if class == FrameExpanded {
		for item := range labels {
			if index.rows[item].Clicked(gtx) {
				index.pending[item] = true
			}
		}
		return index.layoutRows(gtx, th, labels, current)
	}
	if item, ok := index.picker.Changed(gtx); ok && item < len(index.pending) {
		index.pending[item] = true
	}
	index.picker.Preview = index.Preview
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return index.picker.Layout(gtx, th, "", labels, current)
}

func (index *SectionIndex) layoutRows(gtx layout.Context, th *theme.Theme, labels []string, current int) layout.Dimensions {
	spec := th.Spec()
	width := min(gtx.Constraints.Max.X, dp(gtx, th.Spec().Size.SectionIndexWidth))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	if len(labels) > 0 {
		chosen := max(0, min(current, len(labels)-1))
		row, gap := dp(gtx, th.Spec().Size.SectionIndexRow), dp(gtx, th.Spec().Size.SectionIndexRowGap)
		place := image.Rect(0, chosen*(row+gap), width, chosen*(row+gap)+row)
		index.mark.step(gtx, th, chosen, float64(place.Min.Y), float64(place.Max.Y), true)
		index.mark.fill(gtx, th, place, true, even(partCorner(gtx, th, spec.Corner.Nav, place)), shownAt(gtx, th, rawPaint(th, spec.Paint.NavOn), 1))
	}
	children := make([]layout.FlexChild, 0, max(0, len(labels)*2-1))
	for item, label := range labels {
		item, label := item, label
		if item > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(th.Spec().Size.SectionIndexRowGap)}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dimensions := index.rows[item].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Constraints.Max.X, dp(gtx, th.Spec().Size.SectionIndexRow))
				bounds := image.Rectangle{Max: size}
				corner := even(partCorner(gtx, th, spec.Corner.Nav, bounds))
				selected := item == current
				ink := th.R.Paint(spec.Paint.NavInk)
				if selected {
					ink = th.R.Paint(spec.Paint.NavOnInk)
				} else {
					hovered := index.rows[item].Hovered() || index.Preview == StateHover || index.Preview == StatePressed
					hover := hoverValue(gtx, th, &index.hover[item], hovered)
					if spec.Look.Layer {
						press := float32(0)
						if index.rows[item].Pressed() || index.Preview == StatePressed {
							press = 1
						}
						fill := stateFill(th, color.NRGBA{}, ink, hover, heldFill(th, press))
						fillPart(gtx, th, bounds, corner, shown(gtx, th, fill))
						ripple(gtx, th, &index.rows[item], bounds, corner, ink, fill, index.Preview == StatePressed)
					} else if hover > 0 {
						fillPart(gtx, th, bounds, corner, palette.Mix(th.R.Stone2, th.R.Stone3, hover))
					}
				}
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(label).Add(gtx.Ops)
				semantic.SelectedOp(selected).Add(gtx.Ops)
				semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
				labelContext := gtx
				labelContext.Constraints.Min = image.Point{}
				labelContext.Constraints.Max = image.Pt(max(0, size.X-2*dp(gtx, th.Spec().Size.SectionIndexInset)), size.Y)
				style := th.T.Row
				if spec.Look.Layer {
					style = th.T.Label
				}
				record := op.Record(gtx.Ops)
				labelDimensions := Text(th, style, ink, label)(labelContext)
				call := record.Stop()
				x := dp(gtx, th.Spec().Size.SectionIndexInset)
				y := max(0, (size.Y-labelDimensions.Size.Y)/2)
				offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				offset.Pop()
				return layout.Dimensions{Size: size, Baseline: y + labelDimensions.Baseline}
			})
			focused := gtx.Focused(&index.rows[item].Clickable) || index.Preview == StateFocus
			focus := focusValue(gtx, th, &index.focus[item], focused)
			ring := image.Rectangle{Max: dimensions.Size}
			focusRing(gtx, th, ring, even(partCorner(gtx, th, spec.Corner.Nav, ring)), focus)
			return dimensions
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// Selected reports one activated section.
func (index *SectionIndex) Selected() (int, bool) {
	for item, pending := range index.pending {
		if pending {
			index.pending[item] = false
			return item, true
		}
	}
	return 0, false
}
