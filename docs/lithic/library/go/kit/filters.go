package kit

import (
	"image"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

type filterChip struct {
	Click
	press anim.Tween
	hover anim.Tween
	focus anim.Tween
	check anim.Tween
}

// Filters is a row of mutually exclusive filter chips. In Lithic a chip at rest
// has no fill and the selection glides between them; in a layer style each chip
// wears its own plate.
type Filters struct {
	Labels   []string
	Counts   []int
	Selected int
	Preview  State
	chips    []filterChip
	widths   []int
	plates   []op.CallOp
	children []layout.FlexChild
	mark     liquidMark
	changed  int
	pending  bool
}

// Changed reports and clears the selected-index change latch.
func (f *Filters) Changed() (int, bool) {
	if !f.pending {
		return 0, false
	}
	changed := f.changed
	f.pending = false
	return changed, true
}

// Layout draws and operates the filter row.
func (f *Filters) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	f.ensure(len(f.Labels))
	for i := range f.chips {
		if f.chips[i].Clicked(gtx) && i != f.Selected {
			f.Selected = i
			f.changed, f.pending = i, true
		}
	}
	if len(f.Labels) == 0 {
		return layout.Dimensions{}
	}
	f.Selected = min(max(f.Selected, 0), len(f.Labels)-1)
	spec := th.Spec()
	layered := spec.Look.Layer
	gap := dp(gtx, spec.Size.FilterGap)
	previewIndex := 0
	if f.Selected == 0 && len(f.Labels) > 1 {
		previewIndex = 1
	}
	record := op.Record(gtx.Ops)
	for i, label := range f.Labels {
		i, label := i, label
		f.children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			selected := i == f.Selected
			rest, fillPaint, inkPaint := spec.Corner.Chip, spec.Paint.Chip, spec.Paint.ChipInk
			if selected {
				rest, fillPaint, inkPaint = spec.Corner.ChipOn, spec.Paint.ChipOn, spec.Paint.ChipOnInk
			}
			ink := th.R.Paint(inkPaint)
			var corner corners
			itemPreview := StateRest
			if i == previewIndex {
				itemPreview = f.Preview
			}
			dims := f.chips[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(label).Add(gtx.Ops)
				semantic.SelectedOp(i == f.Selected).Add(gtx.Ops)
				semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
				pressed := previewTransition(gtx, th, &f.chips[i].press, itemPreview, StatePressed, f.chips[i].Pressed(), th.Motion.Press, th.Motion.Press)
				sink := int(float32(dp(gtx, th.Spec().Size.ControlPressSink))*pressed + .5)
				hover := previewTransition(gtx, th, &f.chips[i].hover, itemPreview, StateHover, f.chips[i].Hovered() && (layered || !selected), th.Motion.HoverIn, th.Motion.HoverOut)
				ink := disabledInk(gtx, th, ink)
				checked := float32(0)
				if spec.Size.FilterCheck > 0 {
					checked = moveValue(gtx, th, &f.chips[i].check, selected, spec.Motion.Select, spec.Motion.Select)
				}

				contentGTX := gtx
				contentGTX.Constraints.Min = image.Point{}
				contentGTX.Constraints.Max.Y = dp(gtx, th.Spec().Size.FilterHeight)
				contentRecord := op.Record(gtx.Ops)
				content := layout.Inset{Left: unit.Dp(th.Spec().Size.FilterInset), Right: unit.Dp(th.Spec().Size.FilterInset)}.Layout(contentGTX, func(gtx layout.Context) layout.Dimensions {
					var parts [4]layout.FlexChild
					count := 0
					if checked > 0 {
						// the check joins a chosen chip where the style marks it with one
						parts[count] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							slot := dp(gtx, spec.Size.FilterCheck)
							size := image.Pt(int(float32(slot+dp(gtx, spec.Size.PlaqueGap))*checked+.5), slot)
							area := clip.Rect{Max: size}.Push(gtx.Ops)
							IconIn(th, iconMenuCheck).Layout(exactContext(gtx, image.Pt(slot, slot)), ink)
							area.Pop()
							return layout.Dimensions{Size: size}
						})
						count++
					}
					parts[count] = layout.Rigid(rawText(th, th.T.Label, ink, label))
					count++
					if i < len(f.Counts) {
						parts[count] = layout.Rigid(layout.Spacer{Width: unit.Dp(th.Spec().Size.FilterCountGap)}.Layout)
						count++
						parts[count] = layout.Rigid(rawText(th, th.T.Caption, ink, strconv.Itoa(f.Counts[i])))
						count++
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, parts[:count]...)
				})
				call := contentRecord.Stop()
				size := constrainSize(gtx, image.Pt(content.Size.X, dp(gtx, th.Spec().Size.FilterHeight)))
				bounds := image.Rectangle{Max: size}
				corner = even(morphCorner(gtx, th, rest, spec.Corner.ChipPress, pressed, bounds))
				plate := op.Record(gtx.Ops)
				if layered {
					fill := stateFill(th, rawPaint(th, fillPaint), th.R.Paint(inkPaint), hover, heldFill(th, pressed))
					fillPart(gtx, th, bounds, corner, shown(gtx, th, fill))
					if !selected && spec.Size.FilterStroke > 0 {
						strokePart(gtx, th, bounds, corner, max(1, dp(gtx, spec.Size.FilterStroke)), shown(gtx, th, th.R.Paint(spec.Paint.ChipStroke)))
					}
					ripple(gtx, th, &f.chips[i].Click, bounds, corner, th.R.Paint(inkPaint), fill, itemPreview == StatePressed)
				} else if !selected {
					fillPart(gtx, th, bounds, corner, disabledInk(gtx, th, palette.WithAlpha(th.R.Field, min(hover, 1))))
				}
				f.plates[i] = plate.Stop()
				if !layered && selected && pressed > 0 {
					fillPart(gtx, th, bounds, corner, palette.SRGBAlpha(th.R.OnSel, th.R.Sel, spec.Alpha.PressRow*pressed))
				}
				offset := op.Offset(image.Pt((size.X-content.Size.X)/2, (size.Y-content.Size.Y)/2+sink)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				offset.Pop()
				return layout.Dimensions{Size: size}
			})
			f.widths[i] = dims.Size.X
			focus := previewTransition(gtx, th, &f.chips[i].focus, itemPreview, StateFocus, gtx.Focused(&f.chips[i].Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
			focusRing(gtx, th, image.Rectangle{Max: dims.Size}, corner, focus)
			return dims
		})
	}
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gap}.Layout(gtx, f.children...)
	content := record.Stop()

	height := dp(gtx, th.Spec().Size.FilterHeight)
	plateX, targetX := 0, 0
	for i := range f.plates {
		if i == f.Selected {
			targetX = plateX
		}
		offset := op.Offset(image.Pt(plateX, (dims.Size.Y-height)/2)).Push(gtx.Ops)
		f.plates[i].Add(gtx.Ops)
		offset.Pop()
		plateX += f.widths[i] + gap
	}
	selection := image.Rect(targetX, (dims.Size.Y-height)/2, targetX+f.widths[f.Selected], (dims.Size.Y+height)/2)
	if !layered {
		f.mark.step(gtx, th, f.Selected, float64(selection.Min.X), float64(selection.Max.X), true)
		f.mark.fill(gtx, th, selection, false, even(partCorner(gtx, th, spec.Corner.ChipOn, selection)), shown(gtx, th, rawPaint(th, spec.Paint.ChipOn)))
	}

	content.Add(gtx.Ops)
	return dims
}

func (f *Filters) ensure(count int) {
	for len(f.chips) < count {
		f.chips = append(f.chips, filterChip{})
	}
	f.chips = f.chips[:count]
	if cap(f.widths) < count {
		f.widths = make([]int, count)
	} else {
		f.widths = f.widths[:count]
	}
	if cap(f.plates) < count {
		f.plates = make([]op.CallOp, count)
	} else {
		f.plates = f.plates[:count]
	}
	if cap(f.children) < count {
		f.children = make([]layout.FlexChild, count)
	} else {
		f.children = f.children[:count]
	}
}
