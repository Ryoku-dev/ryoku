package kit

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var pickerArrow = Icon(symbols.ExpandMore)

// Picker is a labelled field that opens its options as a popover menu.
type Picker struct {
	Preview State
	// PreviewKeys draws an open preview as opened from the keys, with the
	// keyboard ring on the current choice
	PreviewKeys bool
	// Viewport is the window rectangle relative to the anchor's layout origin.
	Viewport image.Rectangle

	button       Click
	popover      Popover
	menu         Menu
	items        []MenuItem
	hover, focus anim.Tween
	turn         anim.Tween
}

// Focus moves keyboard focus to the picker anchor.
func (p *Picker) Focus(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &p.button.Clickable})
}

// Open reports whether the option menu is open.
func (p *Picker) Open() bool { return p.popover.Open }

// Show opens the option menu.
func (p *Picker) Show() { p.popover.Open = true }

// Close dismisses the option menu and restores focus.
func (p *Picker) Close(gtx layout.Context) { p.popover.Close(gtx) }

// Layout draws the anchor and its option menu.
func (p *Picker) Layout(gtx layout.Context, th *theme.Theme, label string, options []string, selected int) layout.Dimensions {
	// the keys are read before the click, which would otherwise take Return
	// and Space as a press, so a key open shows the keyboard ring in the menu
	for {
		value, ok := gtx.Event(
			key.Filter{Focus: &p.button.Clickable, Name: key.NameDownArrow},
			key.Filter{Focus: &p.button.Clickable, Name: key.NameReturn},
			key.Filter{Focus: &p.button.Clickable, Name: key.NameEnter},
			key.Filter{Focus: &p.button.Clickable, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		pressed, ok := value.(key.Event)
		if !ok || pressed.State != key.Press || !gtx.Source.Enabled() {
			continue
		}
		p.menu.openedFromKeys = true
		if pressed.Name == key.NameDownArrow {
			p.popover.Open = true
		} else {
			p.popover.Open = !p.popover.Open
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if p.button.Clicked(gtx) {
		p.menu.openedFromKeys = false
		p.popover.Open = !p.popover.Open
	}
	p.popover.Opener = &p.button.Clickable
	p.popover.Preview = p.Preview
	p.popover.Viewport = p.Viewport
	value := ""
	if selected >= 0 && selected < len(options) {
		value = options[selected]
	}
	spec := th.Spec()
	anchor := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 3)
		if label != "" {
			children = append(children,
				layout.Rigid(Text(th, th.T.Detail, th.R.Paint(spec.Paint.FieldLabel), label)),
				layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
			)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var bounds image.Rectangle
			focused := gtx.Focused(&p.button.Clickable) || p.Preview == StateFocus || spec.Look.Layer && p.popover.Open
			focus := focusValue(gtx, th, &p.focus, focused)
			dimensions := p.button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				name := value
				if label != "" {
					name = label + ": " + value
				}
				semantic.LabelOp(name).Add(gtx.Ops)
				semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
				height, arrow := dp(gtx, spec.Size.PickerHeight), dp(gtx, spec.Size.PickerArrow)
				if inRow(gtx) {
					height, arrow = dp(gtx, spec.Size.PickerHeightRow), min(arrow, dp(gtx, 20))
				}
				width := max(gtx.Constraints.Min.X, dp(gtx, spec.Size.PickerWidthMin))
				width = min(width, gtx.Constraints.Max.X)
				bounds = image.Rect(0, 0, width, height)
				hovered := p.button.Hovered() || p.Preview == StateHover
				if p.Preview == StatePressed {
					hovered = true
				}
				hover := hoverValue(gtx, th, &p.hover, hovered)
				fieldBox(gtx, th, bounds, fieldState{hover: hover, focus: focus})
				gtx.Constraints = layout.Exact(bounds.Max)
				return layout.Inset{Left: unit.Dp(spec.Size.PickerInset), Right: unit.Dp(spec.Size.PickerInset)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return centerY(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, menuText(th, th.T.Body, th.R.Fg, value)),
							layout.Rigid(layout.Spacer{Width: unit.Dp(spec.Size.PickerArrowGap)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints = layout.Exact(image.Pt(arrow, arrow))
								if spec.Look.Layer {
									turned := moveValue(gtx, th, &p.turn, p.popover.Open, spec.Motion.SpatialFast, spec.Motion.SpatialFast)
									middle := f32.Pt(float32(arrow)/2, float32(arrow)/2)
									defer op.Affine(f32.Affine2D{}.Rotate(middle, math.Pi*turned)).Push(gtx.Ops).Pop()
								}
								return IconIn(th, pickerArrow).Layout(gtx, th.R.Fg2)
							}),
						)
					})
				})
			})
			// a layer style shows focus on the field's own line
			if !spec.Look.Layer {
				focusRing(gtx, th, bounds, even(partCorner(gtx, th, spec.Corner.Field, bounds)), focus)
			}
			return dimensions
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	content := func(gtx layout.Context) layout.Dimensions {
		if len(p.items) != len(options) {
			p.items = make([]MenuItem, len(options))
		}
		for index, option := range options {
			p.items[index] = MenuItem{Label: option, Checked: index == selected}
			if p.PreviewKeys && index == selected {
				p.items[index].Preview = StateFocus
			}
		}
		// the keyboard starts on the current choice
		p.menu.start = selected
		return p.menu.Layout(gtx, th, p.items)
	}
	return p.popover.LayoutIn(gtx, th, anchor, content)
}

// Changed returns the selected option index and closes the menu.
func (p *Picker) Changed(gtx layout.Context) (int, bool) {
	if selected, ok := p.menu.Clicked(gtx); ok {
		p.popover.Close(gtx)
		return selected, true
	}
	return 0, false
}
