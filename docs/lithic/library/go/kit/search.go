package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

var (
	iconSearchControl = Icon(symbols.Search)
	iconClearSearch   = Icon(symbols.Close)
)

// Search is a single-line search editor with hint and clear action.
type Search struct {
	widget.Editor
	Placeholder string
	Hint        string
	Preview     State
	clear       IconPlaque
	focus       anim.Tween
	hover       anim.Tween
	hovered     bool
	hoverTag    int
}

// Focus moves keyboard focus to the search editor.
func (s *Search) Focus(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &s.Editor})
}

// Layout draws and operates the search field.
func (s *Search) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	s.SingleLine = true
	// an empty search leaves Escape to whatever holds it
	for s.Len() > 0 {
		event, ok := gtx.Event(key.Filter{Focus: &s.Editor, Name: key.NameEscape})
		if !ok {
			break
		}
		if event, ok := event.(key.Event); ok && event.State == key.Press {
			s.SetText("")
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if s.clear.Clicked(gtx) {
		s.SetText("")
		s.Focus(gtx)
	}

	width := gtx.Constraints.Max.X
	if width <= 0 {
		width = dp(gtx, th.Spec().Size.SearchWidth)
	}
	height := dp(gtx, th.Spec().Size.SearchHeight)
	size := gtx.Constraints.Constrain(image.Pt(width, height))
	bounds := image.Rectangle{Max: size}
	focus := previewTransition(gtx, th, &s.focus, s.Preview, StateFocus, gtx.Focused(&s.Editor), th.Motion.FocusIn, th.Motion.FocusOut)
	for {
		event, ok := gtx.Event(pointer.Filter{Target: &s.hoverTag, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if event, ok := event.(pointer.Event); ok {
			s.hovered = event.Kind == pointer.Enter
		}
	}
	hover := float32(0)
	if th.Spec().Look.Layer {
		hover = previewTransition(gtx, th, &s.hover, s.Preview, StateHover, s.hovered && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
	}
	fieldBox(gtx, th, bounds, fieldState{search: true, hover: hover, focus: focus})
	area := clip.Rect(bounds).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.hoverTag)
	area.Pop()

	iconSize := dp(gtx, th.Spec().Size.SearchIcon)
	offset := op.Offset(image.Pt(dp(gtx, th.Spec().Size.SearchIconInset), (size.Y-iconSize)/2)).Push(gtx.Ops)
	IconIn(th, iconSearchControl).Layout(exactContext(gtx, image.Pt(iconSize, iconSize)), disabledInk(gtx, th, quietInk(th)))
	offset.Pop()

	right := dp(gtx, th.Spec().Size.TextFieldInset)
	if s.Len() > 0 {
		buttonSize := dp(gtx, min(th.Spec().Size.SearchClear, th.Spec().Size.IconPlaqueSmall))
		right = buttonSize + dp(gtx, th.Spec().Size.SearchClearInset+tokens.SpaceS1)
		s.clear.Small = true
		s.clear.Kind = PlaqueQuiet
		s.clear.Icon = iconClearSearch
		s.clear.Description = word("Clear search")
		offset = op.Offset(image.Pt(size.X-buttonSize-dp(gtx, th.Spec().Size.SearchClearInset), (size.Y-buttonSize)/2)).Push(gtx.Ops)
		s.clear.Layout(exactContext(gtx, image.Pt(buttonSize, buttonSize)), th)
		offset.Pop()
	} else if s.Hint != "" && !gtx.Focused(&s.Editor) {
		measureGTX := gtx
		measureGTX.Constraints.Min = image.Point{}
		record := op.Record(gtx.Ops)
		hintDims := rawText(th, th.T.MonoSm, disabledInk(measureGTX, th, quietInk(th)), s.Hint)(measureGTX)
		call := record.Stop()
		// a hint that would reach the glyph is left out
		if taken := hintDims.Size.X + dp(gtx, th.Spec().Size.PlaqueInset); size.X-taken >= dp(gtx, th.Spec().Size.SearchLeading) {
			right = taken
			offset = op.Offset(image.Pt(size.X-right+gtx.Dp(th.Sp.S1), (size.Y-hintDims.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
		}
	}

	innerWidth := max(0, size.X-dp(gtx, th.Spec().Size.SearchLeading)-right)
	editorHeight := max(0, size.Y-2*gtx.Dp(th.Sp.S2))
	editorGTX := exactContext(gtx, image.Pt(innerWidth, editorHeight))
	offset = op.Offset(image.Pt(dp(gtx, th.Spec().Size.SearchLeading), (size.Y-editorHeight)/2)).Push(gtx.Ops)
	semantic.Editor.Add(gtx.Ops)
	semantic.LabelOp(word("Search")).Add(gtx.Ops)
	layoutTextEditor(editorGTX, th, &s.Editor, th.T.Body, s.Placeholder)
	offset.Pop()
	return layout.Dimensions{Size: size}
}
