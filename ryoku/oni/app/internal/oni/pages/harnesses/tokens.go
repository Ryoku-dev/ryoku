package harnesses

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var iconClose = kit.Icon(symbols.Close)

// tokens is a short list of names set as small plates in a row, each with
// its own way out, and one plaque that opens a field to add another. The
// kit's list editor gives every value a full row with two buttons; for a
// folder or a variable name that is more weight than the value has.
type tokens struct {
	// AddText names the plaque that adds, EmptyText says what an empty list means.
	AddText, EmptyText string
	// Taken says what a value of the list is called when it is taken away.
	Taken func(value string) string
	// Given are values that are there whatever the reader adds: shown first,
	// on plates without a way out. GivenName says what one is called.
	Given     []string
	GivenName func(value string) string

	field          kit.TextField
	add            kit.Plaque
	accept, cancel kit.Plaque
	out            map[string]*tokenOut
	open           bool
	grow           anim.Tween
}

// tokenOut is the way out of one value.
type tokenOut struct {
	kit.Click
	hover, focus anim.Tween
}

func (t *tokens) way(value string) *tokenOut {
	if t.out == nil {
		t.out = map[string]*tokenOut{}
	}
	if t.out[value] == nil {
		t.out[value] = &tokenOut{}
	}
	return t.out[value]
}

// layout draws the values and reports the list as it should be after what
// the reader just did, when they did something. A value is checked by
// valid, which answers with why it will not do, or nothing.
func (t *tokens) layout(gtx layout.Context, th *theme.Theme, values []string, valid func(string) string) (layout.Dimensions, []string, bool) {
	var next []string
	changed := false
	for index, value := range values {
		if t.way(value).Clicked(gtx) {
			next, changed = slices.Delete(slices.Clone(values), index, index+1), true
		}
	}
	for value := range t.out {
		if !slices.Contains(values, value) {
			delete(t.out, value)
		}
	}

	if t.add.Clicked(gtx) {
		t.open = true
		t.field.SetText("")
		t.field.Focus(gtx)
	}
	typed := strings.TrimSpace(t.field.Text())
	reason := ""
	if typed != "" {
		reason = valid(typed)
		if reason == "" && (slices.Contains(values, typed) || slices.Contains(t.Given, typed)) {
			reason = i18n.T("That one is already in the list.")
		}
	}
	t.field.Error = reason
	take := t.accept.Clicked(gtx)
	for t.open {
		raw, ok := gtx.Event(
			key.Filter{Focus: &t.field.Editor, Name: key.NameReturn}, key.Filter{Focus: &t.field.Editor, Name: key.NameEnter},
			key.Filter{Focus: &t.field.Editor, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		pressed, isKey := raw.(key.Event)
		if !isKey || pressed.State != key.Press {
			continue
		}
		if pressed.Name == key.NameEscape {
			t.close(gtx)
		} else {
			take = true
		}
	}
	if t.cancel.Clicked(gtx) {
		t.close(gtx)
	}
	if take && t.open && typed != "" && reason == "" && !changed {
		next, changed = append(slices.Clone(values), typed), true
		t.close(gtx)
	}

	parts := make([]layout.Widget, 0, len(t.Given)+len(values)+1)
	for _, value := range t.Given {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return t.given(gtx, th, value) })
	}
	for _, value := range values {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return t.token(gtx, th, value) })
	}
	t.add.Kind, t.add.Small, t.add.Icon, t.add.Label = kit.PlaqueQuiet, true, iconAdd, t.AddText
	if !t.open {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return t.add.Layout(gtx, th) })
	}
	rows := []layout.Widget{beside(th.Sp.S2, parts...)}
	if len(values)+len(t.Given) == 0 && t.EmptyText != "" {
		rows = append([]layout.Widget{prose(th, th.T.Detail, th.R.Fg2, t.EmptyText), gap(th.Sp.S1)}, rows...)
	}
	// the field unfolds under the row, so the plates above keep their places
	shown := ease(gtx, &t.grow, t.open, th.Motion.Move, th.Motion.Move)
	if shown > 0 {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return t.editor(gtx, th, typed != "" && reason == "") })
			height := int(float32(dims.Size.Y) * shown)
			stack := clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops)
			call.Add(gtx.Ops)
			stack.Pop()
			return layout.Dimensions{Size: image.Pt(dims.Size.X, height)}
		})
	}
	return column(gtx, rows...), next, changed
}

// close puts the field away and hands the keyboard back to the plaque that
// opened it.
func (t *tokens) close(gtx layout.Context) {
	t.open = false
	gtx.Execute(key.FocusCmd{Tag: &t.add.Clickable})
	gtx.Execute(op.InvalidateCmd{})
}

// editor is the field with its two answers beside it.
func (t *tokens) editor(gtx layout.Context, th *theme.Theme, ready bool) layout.Dimensions {
	t.accept.Kind, t.accept.Small, t.accept.Label = kit.PlaqueTonal, true, i18n.T("Add")
	t.cancel.Kind, t.cancel.Small, t.cancel.Label = kit.PlaqueQuiet, true, i18n.T("Cancel")
	return column(gtx,
		gap(th.Sp.S2),
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(380))
			return t.field.Layout(gtx, th)
		},
		gap(th.Sp.S2),
		beside(th.Sp.S2,
			func(gtx layout.Context) layout.Dimensions {
				if !ready {
					gtx = gtx.Disabled()
				}
				return t.accept.Layout(gtx, th)
			},
			func(gtx layout.Context) layout.Dimensions { return t.cancel.Layout(gtx, th) },
		),
		gap(th.Sp.S1),
	)
}

// token is one value on its plate, with the cross that takes it away.
func (t *tokens) token(gtx layout.Context, th *theme.Theme, value string) layout.Dimensions {
	out := t.way(value)
	height := gtx.Dp(30)
	pad := gtx.Dp(10)
	side := gtx.Dp(22)
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-2*pad-side)
		return line(th, mono(th, 12), th.R.Fg, value)(gtx)
	})
	bounds := image.Rect(0, 0, pad+textDims.Size.X+gtx.Dp(6)+side+gtx.Dp(4), height)
	cut := gtx.Dp(th.Cut.Token)
	kit.Fill(gtx, th, bounds, cut, th.R.Field)
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Edge)
	place(gtx, image.Pt(pad, (height-textDims.Size.Y)/2), text)

	cross := image.Rect(bounds.Max.X-gtx.Dp(4)-side, (height-side)/2, bounds.Max.X-gtx.Dp(4), (height+side)/2)
	at(gtx, cross.Min, cross.Size(), func(gtx layout.Context) layout.Dimensions {
		return out.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(side, side)
			name := i18n.Tf("Take %s away", value)
			if t.Taken != nil {
				name = t.Taken(value)
			}
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(name).Add(gtx.Ops)
			square := image.Rectangle{Max: size}
			if hover := hoverValue(gtx, th, &out.hover, out.Hovered()); hover > 0 {
				kit.Fill(gtx, th, square, gtx.Dp(th.Cut.Token), withAlpha(th.R.Fg, .12*hover))
			}
			ink := mix(th.R.Fg2, th.R.Fg, out.hover.Value(gtx))
			inset := (side - gtx.Dp(14)) / 2
			at(gtx, image.Pt(inset, inset), image.Pt(gtx.Dp(14), gtx.Dp(14)), func(gtx layout.Context) layout.Dimensions {
				return glyph(gtx, iconClose, unit.Dp(14), ink)
			})
			kit.FocusRingAlpha(gtx, th, square, gtx.Dp(th.Cut.Token), focusValue(gtx, th, &out.focus, gtx.Focused(&out.Clickable)))
			return layout.Dimensions{Size: size}
		})
	})
	return layout.Dimensions{Size: bounds.Max}
}

// given is a value that is not the reader's to take away: the same plate
// in outline only and in the quieter ink, with no cross on it.
func (t *tokens) given(gtx layout.Context, th *theme.Theme, value string) layout.Dimensions {
	height := gtx.Dp(30)
	pad := gtx.Dp(10)
	text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-2*pad)
		return line(th, mono(th, 12), th.R.Fg2, value)(gtx)
	})
	bounds := image.Rect(0, 0, textDims.Size.X+2*pad, height)
	kit.Stroke(gtx, th, bounds, gtx.Dp(th.Cut.Token), max(1, gtx.Dp(1)), th.R.Edge)
	place(gtx, image.Pt(pad, (height-textDims.Size.Y)/2), text)
	if t.GivenName != nil {
		named(gtx, bounds, t.GivenName(value), "")
	}
	return layout.Dimensions{Size: bounds.Max}
}
