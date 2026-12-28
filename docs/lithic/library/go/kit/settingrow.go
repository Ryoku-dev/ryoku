package kit

import (
	"image"
	"image/color"

	"gioui.org/gesture"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var iconRestart = Icon(symbols.RestartAlt)

// SettingRow is one setting in a settings slab. Short controls sit beside
// wrapping text; Stacked groups and lists fill the width below it.
type SettingRow struct {
	Title       string
	Detail      string
	Changed     bool
	NoReset     bool
	Unavailable string
	Highlight   float32
	Activatable bool
	First       bool
	// Last marks the foot of a group, whose corners a style of drawn rows opens.
	Last       bool
	Stacked    bool
	TopAligned bool
	Reset      Click
	Row        Click
	Preview    State

	reset               IconPlaque
	hoverArea           gesture.Hover
	hovered             bool
	hover, press, focus anim.Tween
	resetShow           anim.Tween
}

// Hovered reports whether the pointer is over the row.
func (r *SettingRow) Hovered() bool { return r.hovered }

// Layout draws the row with control in its control slot. Read Reset.Clicked
// for a reset request and Row.Clicked for an activation.
func (r *SettingRow) Layout(gtx layout.Context, th *theme.Theme, control layout.Widget) layout.Dimensions {
	r.hovered = r.hoverArea.Update(gtx.Source)
	full := gtx.Constraints.Max.X
	spec := th.Spec()
	gap := 0
	if !r.First {
		gap = dp(gtx, spec.Size.SettingsRowGap)
	}
	// side is the room a row with a plane of its own keeps at its sides, foot over and under;
	// in a slab it runs over the slab's inset instead, and its words keep in line
	ruled, slab := spec.Look.Rows == "ruled", slabOf(gtx)
	textGap, side, foot, bleed := gtx.Dp(th.Sp.S4), 0, 0, 0
	if !ruled {
		textGap, foot = dp(gtx, spec.Size.RowControlGap), dp(gtx, spec.Size.RowPadding)
		switch {
		case slab == nil:
			side = dp(gtx, spec.Size.RowInset)
		case slab.toned:
			slab.count++
			bleed = gtx.Dp(th.Sp.S2)
		default:
			slab.count++
			bleed = dp(gtx, spec.Size.SlabInset)
		}
	}
	width := max(0, full-2*side)
	resetGap := gtx.Dp(th.Sp.S2)
	resetSize := dp(gtx, th.Spec().Size.IconPlaqueSmall)
	reserve := 0
	if r.Changed && !r.NoReset {
		reserve = resetSize + resetGap
	}

	controlGTX := gtx
	if !ruled {
		plane := color.NRGBA{}
		if slab == nil || !slab.toned {
			plane = th.R.Paint(spec.Paint.RowPlane)
		}
		controlGTX = within(gtx, th, plane, true)
	}
	if r.Unavailable != "" {
		controlGTX = controlGTX.Disabled()
	}
	controlWidth := max(0, min(dp(gtx, th.Spec().Size.SettingsControlMax), width-textGap-reserve))
	controlMin := image.Point{}
	if r.Stacked {
		controlWidth = width
		controlMin.X = width
	}
	controlGTX.Constraints = layout.Constraints{Min: controlMin, Max: image.Pt(controlWidth, gtx.Constraints.Max.Y)}
	controlRecord := op.Record(gtx.Ops)
	controlDims := layout.Dimensions{}
	if control != nil {
		controlDims = control(controlGTX)
	}
	controlCall := controlRecord.Stop()

	textWidth := max(0, width-controlDims.Size.X-textGap-reserve)
	if r.Stacked {
		textWidth = width
	}
	textRecord := op.Record(gtx.Ops)
	textDims := r.layoutText(gtx, th, textWidth)
	textCall := textRecord.Stop()

	minimum := dp(gtx, spec.Size.FactsRowHeight)
	if !ruled {
		minimum = dp(gtx, spec.Size.RowHeight)
		if !r.Stacked {
			minimum = max(minimum, textDims.Size.Y+2*foot, controlDims.Size.Y+2*gtx.Dp(th.Sp.S2))
		}
	}
	positions := r.positions(width, textDims.Size.Y, controlDims.Size, minimum, resetSize, resetGap, gtx.Dp(th.Sp.S3)).padded(r, side, foot, minimum)
	height := positions.height
	box := image.Rect(0, gap, full, gap+height)
	plate := image.Rect(box.Min.X-bleed, box.Min.Y, box.Max.X+bleed, box.Max.Y)
	if ruled {
		plate = image.Rect(box.Min.X-gtx.Dp(th.Sp.S2), box.Min.Y-gtx.Dp(th.Sp.S1), box.Max.X+gtx.Dp(th.Sp.S2), box.Max.Y+gtx.Dp(th.Sp.S1))
		if gap > 0 {
			y := gap / 2
			FillCut(gtx.Ops, image.Rect(0, y, width, y+hairline(gtx, th)), 0, th.R.Vein)
		}
	}

	area := clip.Rect(image.Rect(plate.Min.X, plate.Min.Y-hairline(gtx, th), plate.Max.X, plate.Max.Y)).Push(gtx.Ops)
	r.hoverArea.Add(gtx.Ops)

	hovered := r.hovered || r.Preview == StateHover
	hover := previewTransition(gtx, th, &r.hover, r.Preview, StateHover, (r.Activatable || r.Stacked) && r.hovered, th.Motion.HoverIn, th.Motion.HoverOut)
	press := previewTransition(gtx, th, &r.press, r.Preview, StatePressed, r.Activatable && r.Row.Pressed(), th.Motion.Press, th.Motion.Press)
	if (!r.Activatable && !r.Stacked) || r.Unavailable != "" {
		hover = 0
	}
	if !r.Activatable || r.Unavailable != "" {
		press = 0
	}
	highlight := min(max(r.Highlight, 0), 1)
	rowCorners := even(partCorner(gtx, th, spec.Corner.Row, plate))
	ring := focusValue(gtx, th, &r.focus, (r.Activatable || r.Stacked) && r.focused(gtx))
	if ruled {
		rowCorners = cutCorners(gtx, th, plate, gtx.Dp(th.Cut.Small), gtx.Dp(th.Cut.Small), gtx.Dp(th.Cut.Small), gtx.Dp(th.Cut.Small))
		plane := max(spec.Alpha.HoverPlane*hover, spec.Alpha.HoverPlane*highlight, spec.Alpha.PressRow*press)
		fillPart(gtx, th, plate, rowCorners, palette.SRGBAlpha(th.R.Fg, under(gtx, th), plane))
	} else {
		row := rowPlane{first: r.First, last: r.Last, bare: slab != nil && slab.toned, press: press, focus: ring, wide: max(press, ring)}
		// a row that takes no press keeps its plane still
		if r.Activatable {
			row.hover, row.click, row.held = hover, &r.Row, r.Preview == StatePressed
		}
		row.draw(gtx, th, plate)
		fillPart(gtx, th, plate, rowCorners, shownAt(gtx, th, th.R.Sel, .16*highlight))
	}

	rowFocused := false
	if r.Activatable {
		rowGTX := gtx
		if r.Unavailable != "" {
			rowGTX = rowGTX.Disabled()
		}
		rowGTX.Constraints = layout.Exact(plate.Size())
		offset := op.Offset(plate.Min).Push(gtx.Ops)
		r.Row.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(r.Title).Add(gtx.Ops)
			if detail := r.detailText(); detail != "" {
				semantic.DescriptionOp(detail).Add(gtx.Ops)
			}
			semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
		offset.Pop()
		rowFocused = gtx.Focused(&r.Row.Clickable)
	}

	offset := op.Offset(image.Pt(positions.text.X, gap+positions.text.Y)).Push(gtx.Ops)
	textCall.Add(gtx.Ops)
	offset.Pop()

	if r.Changed && !r.NoReset {
		focusWithin := rowFocused || gtx.Focused(&r.Reset.Clickable) || r.Preview == StateFocus
		show := previewTransition(gtx, th, &r.resetShow, r.Preview, StateHover, hovered || focusWithin, th.Motion.HoverIn, th.Motion.HoverOut)
		if focusWithin {
			show = 1
		}
		r.reset.Kind = PlaqueQuiet
		r.reset.Small = true
		r.reset.Icon = iconRestart
		r.reset.Description = wordf("Reset %s", r.Title)
		offset := op.Offset(image.Pt(positions.reset.X, gap+positions.reset.Y)).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, show)
		r.reset.layoutWith(exactContext(gtx, image.Pt(resetSize, resetSize)), th, &r.Reset)
		fade.Pop()
		offset.Pop()
	}

	offset = op.Offset(image.Pt(positions.control.X, gap+positions.control.Y)).Push(gtx.Ops)
	controlCall.Add(gtx.Ops)
	offset.Pop()
	area.Pop()

	if ruled {
		focusRing(gtx, th, plate, rowCorners, ring)
	} else {
		insideRing(gtx, th, plate, rowCorners, ring)
	}
	return layout.Dimensions{Size: image.Pt(full, gap+height)}
}

func (r *SettingRow) focused(gtx layout.Context) bool {
	return r.Preview == StateFocus || (r.Activatable && gtx.Focused(&r.Row.Clickable)) || (!r.NoReset && gtx.Focused(&r.Reset.Clickable))
}

type settingRowPositions struct {
	height               int
	text, control, reset image.Point
}

func (r *SettingRow) positions(width, textHeight int, control image.Point, minimum, resetSize, resetGap, stackGap int) settingRowPositions {
	p := settingRowPositions{height: max(minimum, textHeight, control.Y, resetSize)}
	p.control.X = width - control.X
	p.reset.X = p.control.X - resetGap - resetSize
	if r.Stacked {
		copyHeight := textHeight
		if r.Changed && !r.NoReset {
			copyHeight = max(copyHeight, resetSize)
		}
		p.height = max(minimum, copyHeight+stackGap+control.Y)
		p.control = image.Pt(0, copyHeight+stackGap)
		p.reset.X = width - resetSize
	} else if !r.TopAligned {
		p.text.Y = (p.height - textHeight) / 2
		p.control.Y = (p.height - control.Y) / 2
		p.reset.Y = (p.height - resetSize) / 2
	}
	return p
}

// padded moves what the row holds inside its plane: side from the edges, and foot over and
// under what does not stand centred.
func (p settingRowPositions) padded(r *SettingRow, side, foot, minimum int) settingRowPositions {
	for _, at := range []*image.Point{&p.text, &p.control, &p.reset} {
		at.X += side
		if r.Stacked || r.TopAligned {
			at.Y += foot
		}
	}
	if r.Stacked {
		p.height = max(minimum, p.height+2*foot)
	}
	return p
}

func (r *SettingRow) detailText() string {
	if r.Unavailable != "" {
		return r.Unavailable
	}
	return r.Detail
}

func (r *SettingRow) layoutText(gtx layout.Context, th *theme.Theme, width int) layout.Dimensions {
	gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
	titleGTX := gtx
	if r.Stacked && r.Changed && !r.NoReset {
		titleGTX.Constraints.Max.X = max(0, width-dp(gtx, th.Spec().Size.IconPlaqueSmall)-gtx.Dp(th.Sp.S2))
	}
	if titleGTX.Constraints.Max.Y > 1<<16 {
		record := op.Record(gtx.Ops)
		measured := r.layoutTitle(titleGTX, th, titleGTX.Constraints.Max.X)
		_ = record.Stop()
		titleGTX.Constraints.Max.Y = min(titleGTX.Constraints.Max.Y, measured.Size.Y)
	}
	titleDims := r.layoutTitle(titleGTX, th, titleGTX.Constraints.Max.X)
	if r.Stacked && r.Changed && !r.NoReset {
		titleDims.Size.Y = max(titleDims.Size.Y, dp(gtx, th.Spec().Size.IconPlaqueSmall))
	}
	detail, ink := r.Detail, th.R.Fg2
	if r.Unavailable != "" {
		detail, ink = r.Unavailable, th.R.Fg3
	}
	if detail == "" {
		return titleDims
	}
	y := titleDims.Size.Y + dp(gtx, th.Spec().Size.SettingsDetailGap)
	offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	detailGTX := gtx
	detailGTX.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
	detailDims := Label{Style: th.T.Detail, Color: ink}.Layout(detailGTX, th, detail)
	offset.Pop()
	return layout.Dimensions{Size: image.Pt(max(titleDims.Size.X, detailDims.Size.X), y+detailDims.Size.Y)}
}

func (r *SettingRow) layoutTitle(gtx layout.Context, th *theme.Theme, width int) layout.Dimensions {
	if !r.Changed {
		return Label{Style: th.T.Row, Color: th.R.Fg}.Layout(gtx, th, r.Title)
	}
	markRecord := op.Record(gtx.Ops)
	markGTX := gtx
	markGTX.Constraints.Min = image.Point{}
	markDims := Label{Style: th.T.Detail, Color: th.R.Fg3, MaxLines: 1}.Layout(markGTX, th, word("Changed"))
	markCall := markRecord.Stop()
	space := gtx.Dp(th.Sp.S3)

	title := Label{Style: th.T.Row, Color: th.R.Fg}
	if th.Spec().Look.Layer {
		record := op.Record(gtx.Ops)
		dims := title.Layout(gtx, th, r.Title)
		call := record.Stop()
		// a title that leaves the tag no room on its line has it on the next one
		if dims.Size.X+space+markDims.Size.X > width {
			call.Add(gtx.Ops)
			offset := op.Offset(image.Pt(0, dims.Size.Y)).Push(gtx.Ops)
			markCall.Add(gtx.Ops)
			offset.Pop()
			return layout.Dimensions{Size: image.Pt(max(dims.Size.X, markDims.Size.X), dims.Size.Y+markDims.Size.Y)}
		}
	}

	titleGTX := gtx
	titleGTX.Constraints.Max.X = max(0, width-markDims.Size.X-space)
	titleDims := title.Layout(titleGTX, th, r.Title)

	baseline := titleDims.Size.Y - titleDims.Baseline
	markY := baseline - (markDims.Size.Y - markDims.Baseline)
	offset := op.Offset(image.Pt(titleDims.Size.X+space, markY)).Push(gtx.Ops)
	markCall.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{
		Size:     image.Pt(titleDims.Size.X+space+markDims.Size.X, max(titleDims.Size.Y, markY+markDims.Size.Y)),
		Baseline: titleDims.Baseline,
	}
}
