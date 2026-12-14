package kit

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var (
	iconVisibility    = Icon(symbols.Visibility)
	iconVisibilityOff = Icon(symbols.VisibilityOff)
)

// TextField is a labelled single-line editor with help and error text.
type TextField struct {
	widget.Editor
	Label       string
	Placeholder string
	Help        string
	Error       string
	Secret      bool
	Mono        bool
	Preview     State
	reveal      IconPlaque
	revealed    bool
	focus       anim.Tween
}

// Focus moves keyboard focus to the editor.
func (f *TextField) Focus(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &f.Editor})
}

// Revealed reports whether a secret value is currently visible.
func (f *TextField) Revealed() bool { return f.revealed }

// Layout draws and operates the field.
func (f *TextField) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if f.reveal.Clicked(gtx) {
		f.revealed = !f.revealed
		f.Focus(gtx)
	}
	f.SingleLine = true
	f.Mask = 0
	if f.Secret && !f.revealed {
		f.Mask = '•'
	}
	style := th.T.Body
	if f.Mono {
		style = th.T.Mono
	}

	spec := th.Spec()
	focus := previewTransition(gtx, th, &f.focus, f.Preview, StateFocus, gtx.Focused(&f.Editor), th.Motion.FocusIn, th.Motion.FocusOut)
	var children [5]layout.FlexChild
	count := 0
	if f.Label != "" {
		ink := th.R.Paint(spec.Paint.FieldLabel)
		if spec.Look.Layer {
			ink = palette.Mix(ink, th.R.Paint(spec.Paint.FieldLabelFocus), focus)
			if f.Error != "" {
				ink = th.R.Jasper
			}
		}
		children[count] = layout.Rigid(Text(th, th.T.Detail, ink, f.Label))
		count++
		children[count] = layout.Rigid(layout.Spacer{Height: unit.Dp(spec.Size.TextFieldLabelGap)}.Layout)
		count++
	}
	children[count] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		if width <= 0 {
			width = dp(gtx, spec.Size.TextFieldDefaultWidth)
		}
		height, inset := dp(gtx, spec.Size.TextFieldHeight), dp(gtx, spec.Size.TextFieldInset)
		if inRow(gtx) {
			height, inset = dp(gtx, spec.Size.TextFieldHeightRow), dp(gtx, spec.Size.TextFieldInsetRow)
		}
		size := gtx.Constraints.Constrain(image.Pt(width, height))
		bounds := image.Rectangle{Max: size}
		hover := float32(0)
		if f.Preview == StateHover && spec.Look.Layer {
			hover = 1
		}
		fieldBox(gtx, th, bounds, fieldState{hover: hover, focus: focus, invalid: f.Error != ""})

		innerWidth := max(0, size.X-2*inset)
		if f.Secret {
			innerWidth = max(0, innerWidth-dp(gtx, spec.Size.TextFieldSecretAction+spec.Size.TextFieldSecretInset))
		}
		// a short field keeps the whole line, or the tails of its letters are cut off
		editorHeight := min(size.Y, max(size.Y-2*gtx.Dp(th.Sp.S2), gtx.Sp(style.Line)))
		editorGTX := exactContext(gtx, image.Pt(innerWidth, editorHeight))
		offset := op.Offset(image.Pt(inset, (size.Y-editorHeight)/2)).Push(gtx.Ops)
		// a semantic node takes the current clip, so bound it to the editor or it spans whatever holds the field
		area := clip.Rect(image.Rectangle{Max: image.Pt(innerWidth, editorHeight)}).Push(gtx.Ops)
		semantic.Editor.Add(gtx.Ops)
		if f.Label != "" {
			semantic.LabelOp(f.Label).Add(gtx.Ops)
		}
		message := f.Help
		if f.Error != "" {
			message = f.Error
		}
		if message != "" {
			semantic.DescriptionOp(message).Add(gtx.Ops)
		}
		layoutTextEditor(editorGTX, th, &f.Editor, style, f.Placeholder)
		area.Pop()
		offset.Pop()

		if f.Secret {
			icon, description := iconVisibility, "Show value"
			if f.revealed {
				icon, description = iconVisibilityOff, "Hide value"
			}
			f.reveal.Small = true
			f.reveal.Kind = PlaqueQuiet
			f.reveal.Icon = icon
			f.reveal.Description = description
			buttonSize := dp(gtx, min(spec.Size.TextFieldSecretAction, spec.Size.IconPlaqueSmall))
			offset = op.Offset(image.Pt(size.X-buttonSize-dp(gtx, spec.Size.TextFieldSecretInset), (size.Y-buttonSize)/2)).Push(gtx.Ops)
			f.reveal.Layout(exactContext(gtx, image.Pt(buttonSize, buttonSize)), th)
			offset.Pop()
		}
		return layout.Dimensions{Size: size}
	})
	count++

	message, messageColor := f.Help, quietInk(th)
	if f.Error != "" {
		message, messageColor = f.Error, th.R.Jasper
	}
	if message != "" {
		children[count] = layout.Rigid(layout.Spacer{Height: unit.Dp(spec.Size.TextFieldHelpGap)}.Layout)
		count++
		children[count] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			inset := unit.Dp(spec.Size.TextFieldHelpInset)
			return layout.Inset{Left: inset, Right: inset}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return Label{Style: th.T.Caption, Color: messageColor}.Layout(gtx, th, message)
			})
		})
		count++
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, children[:count]...)
}

func layoutTextEditor(gtx layout.Context, th *theme.Theme, editor *widget.Editor, style theme.TextStyle, placeholder string) layout.Dimensions {
	size := gtx.Constraints.Constrain(gtx.Constraints.Max)
	lineGTX := gtx
	lineGTX.Constraints.Min = image.Pt(size.X, 0)
	lineGTX.Constraints.Max = size

	record := op.Record(gtx.Ops)
	textCall := textMaterial(gtx.Ops, disabledInk(gtx, th, th.R.Fg))
	selectionCall := textMaterial(gtx.Ops, disabledInk(gtx, th, th.R.Sel))
	editor.LineHeight = 0
	noteOverlayFocus(gtx, editor)
	editorDims := editor.Layout(lineGTX, th.Shaper, style.Face, style.Size, textCall, selectionCall)
	call := record.Stop()
	y := max(0, (size.Y-editorDims.Size.Y)/2)
	offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	if editor.Len() == 0 {
		hintGTX := gtx
		hintGTX.Constraints.Min = image.Point{}
		hintGTX.Constraints.Max = size
		record = op.Record(gtx.Ops)
		hintDims := rawText(th, style, disabledInk(gtx, th, quietInk(th)), placeholder)(hintGTX)
		call = record.Stop()
		hintY := max(0, (size.Y-hintDims.Size.Y)/2)
		offset = op.Offset(image.Pt(0, hintY)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
	}
	return layout.Dimensions{Size: size, Baseline: size.Y - y - editorDims.Size.Y + editorDims.Baseline}
}
