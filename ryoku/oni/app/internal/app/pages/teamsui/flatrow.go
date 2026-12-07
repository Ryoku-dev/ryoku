package teamsui

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
)

// rows lie 36 high, 48 with their second line, and stand 2 apart
const (
	rowHeight unit.Dp = 36
	rowTall   unit.Dp = 48
	rowGap    unit.Dp = 2
)

// RowContent is what a flat row says: its state's notch when it has one, the
// title, a second line only when it adds something, and one trailing claim or
// fact.
type RowContent struct {
	Title, Facts string
	// Idle draws no notch
	Tone  palette.Tone
	Trail layout.Widget
}

// FlatRow is a row that lies on the pane and opens what it names, washed
// under the pointer, deeper under a press, ringed while the keyboard holds it.
type FlatRow struct {
	Click        kit.Click
	hover, press anim.Tween
}

// FlatRows keeps a row's state by the id of what it names.
type FlatRows map[string]*FlatRow

// Row is the row for id, made on first use.
func (rows *FlatRows) Row(id string) *FlatRow {
	if *rows == nil {
		*rows = make(FlatRows)
	}
	row := (*rows)[id]
	if row == nil {
		row = new(FlatRow)
		(*rows)[id] = row
	}
	return row
}

// Clicked reports a click or Enter on the row.
func (r *FlatRow) Clicked(gtx layout.Context) bool { return r.Click.Clicked(gtx) }

// Layout draws the row across the width it is given; selected wears the
// selection wash, as the open item of a list does.
func (r *FlatRow) Layout(gtx layout.Context, th *look.Theme, content RowContent, selected bool) layout.Dimensions {
	height := rowHeight
	if content.Facts != "" {
		height = rowTall
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	hovered := r.Click.Hovered()
	focused := gtx.Focused(&r.Click.Clickable)
	lit := look.Transition(gtx, &r.hover, hovered, th.Motion.HoverIn, th.Motion.HoverOut)
	pressed := look.Transition(gtx, &r.press, r.Click.Pressed(), th.Motion.Press, th.Motion.Press)
	gtx.Constraints = layout.Exact(size)
	return r.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(content.Title).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bounds := image.Rectangle{Max: size}
		look.RowWash(gtx, th, bounds, lit, pressed, selected)
		if focused && !selected {
			kit.Stroke(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), max(1, gtx.Dp(1)), th.R.Fg2)
		}
		if content.Tone != palette.Idle {
			kit.ToneMark(gtx, th.Theme, bounds, content.Tone)
		}
		title, facts := th.R.Fg2, th.R.Fg3
		if hovered || focused {
			title = th.R.Fg
		}
		if selected {
			title, facts = look.RowInk(th, true)
		}
		side := gtx.Dp(th.Sp.S3)
		trailing := 0
		if content.Trail != nil {
			record := op.Record(gtx.Ops)
			claim := gtx
			claim.Constraints = layout.Constraints{Max: image.Pt(size.X/2, size.Y)}
			dimensions := content.Trail(claim)
			call := record.Stop()
			trailing = dimensions.Size.X + gtx.Dp(th.Sp.S3)
			offset := op.Offset(image.Pt(size.X-side-dimensions.Size.X, (size.Y-dimensions.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
		}
		text := gtx
		text.Constraints = layout.Exact(image.Pt(max(0, size.X-2*side-trailing), size.Y))
		offset := op.Offset(image.Pt(side, 0)).Push(gtx.Ops)
		if content.Facts == "" {
			layout.W.Layout(text, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, content.Title)
			})
		} else {
			layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceSides}.Layout(text,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Body, Color: title, MaxLines: 1}.Layout(gtx, th.Theme, content.Title)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Detail, Color: facts, MaxLines: 1}.Layout(gtx, th.Theme, content.Facts)
				}),
			)
		}
		offset.Pop()
		return layout.Dimensions{Size: size}
	})
}

// Rows stands rows one under the other, 2 apart.
func Rows(rows ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(rows))
		for index, row := range rows {
			if index > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Height: rowGap}.Layout))
			}
			children = append(children, layout.Rigid(row))
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// Fact is a quiet trailing fact for a row: a time, a count, a next run.
func Fact(th *look.Theme, value string) layout.Widget {
	return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, value)
}

// StateTrail is a row's state: the Working flakes while an agent is at work,
// else the word in its mineral; the tone is the row's notch, which only a
// state that wants the user draws.
func StateTrail(th *look.Theme, word string, tone palette.Tone, working bool) (layout.Widget, palette.Tone) {
	if word == "" {
		return nil, palette.Idle
	}
	if working {
		return Claim(th, word, tone, true), palette.Idle
	}
	ink := th.R.Fg3
	if tone != palette.Idle {
		ink = th.R.Stone(tone)
	}
	notch := palette.Idle
	if tone == palette.Attention || tone == palette.Failed {
		notch = tone
	}
	return kit.Text(th.Theme, th.T.Label, ink, word), notch
}
