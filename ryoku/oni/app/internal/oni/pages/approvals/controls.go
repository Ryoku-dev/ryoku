package approvals

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/pages"
)

// sectionHead is a pane's head: the section's name ruled to its place among
// the four, as the Hub numbers the parts of a sheet, over one sentence on
// what the section is.
func sectionHead(th *theme.Theme, s section, lead string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		head := kit.SectionStyle{Title: s.title(), Ruled: true, Mark: kit.Ordinal(int(s)+1, int(sectionCount))}
		return head.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(tokens.SizeSettingsTextMeasureMax))
			return prose(gtx, th, th.T.Body, th.R.Fg2, lead)
		})
	}
}

// subhead names a group inside a pane, with the gap under it.
func subhead(th *theme.Theme, title string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dims := line(gtx, th, th.T.Title, th.R.Fg, title)
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y+gtx.Dp(th.Sp.S2))}
	}
}

// space is a blank row of the given height between two parts of a pane.
func space(height int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	}
}

// switchOnly draws a toggle's track alone and still gives it a name. The
// kit names a toggle only through the label it draws beside the track; in a
// setting row the title already says it, so the drawn label is clipped away
// and the name stays for a screen reader.
func switchOnly(gtx layout.Context, th *theme.Theme, t *kit.Toggle, name string) layout.Dimensions {
	t.Label = name
	size := image.Pt(gtx.Dp(tokens.SizeToggleWidth), gtx.Dp(tokens.SizeToggleHeight))
	// room for the focus ring, and less than the gap to the label
	margin := gtx.Dp(tokens.SizeFocusRingGap + tokens.SizeFocusRingWidth + 1)
	area := clip.Rect(image.Rect(-margin, -margin, size.X+margin, size.Y+margin)).Push(gtx.Ops)
	// the toggle is given the track's width alone, so its own area ends where the track does
	gtx.Constraints = layout.Constraints{Max: image.Pt(size.X, gtx.Constraints.Max.Y)}
	t.Layout(gtx, th)
	area.Pop()
	return layout.Dimensions{Size: size}
}

// flag is a switch bound to one of Oni's on-or-off settings. A press shows
// at once and is held while the change is on its way; a refusal puts the
// switch back and leaves its sentence.
type flag struct {
	toggle  kit.Toggle
	sending bool
	// held is the value pressed, shown until the daemon's state agrees.
	held, holding bool
	problem       string
}

// layout draws the switch for key, whose value the daemon reports as value.
func (f *flag) layout(gtx layout.Context, th *theme.Theme, env *pages.Env, name, key string, value bool) layout.Dimensions {
	if f.holding && !f.sending && value == f.held {
		f.holding = false
	}
	f.toggle.Value = value
	if f.holding {
		f.toggle.Value = f.held
	}
	control := gtx
	if f.sending {
		control = gtx.Disabled()
	}
	dims := switchOnly(control, th, &f.toggle, name)
	if f.toggle.Changed() {
		want := f.toggle.Value
		f.sending, f.holding, f.held, f.problem = true, true, want, ""
		env.Conn.SettingsPatch(key, want, func(err error) {
			f.sending = false
			if err != nil {
				f.holding, f.problem = false, problem(err)
				return
			}
			// the status topic brings the change; this asks for it in case that event was missed
			env.Conn.Refresh()
		})
	}
	return dims
}

// refusal is the sentence a failed op left, set under its control.
func refusal(th *theme.Theme, sentence string) layout.Widget {
	if sentence == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return prose(gtx, th, th.T.Detail, th.R.Jasper, sentence)
	}
}

// tonedSlab is a slab that takes a tone's mineral field as lit goes from 0
// to 1, so a state that matters is seen arriving and leaving.
func tonedSlab(gtx layout.Context, th *theme.Theme, tone palette.Tone, lit float32, body layout.Widget) layout.Dimensions {
	call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(tokens.SizeSlabInset).Layout(gtx, body)
	})
	bounds := image.Rectangle{Max: dims.Size}
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th, bounds, cut, th.R.Slab)
	if lit > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.MineralField(tone), lit))
		kit.ToneMarkInk(gtx, th, bounds, palette.WithAlpha(th.R.Stone(tone), lit))
	}
	call.Add(gtx.Ops)
	return dims
}

// lit eases a tone in and out over the field time.
func lit(gtx layout.Context, th *theme.Theme, tween *anim.Tween, on bool) float32 {
	return eased(gtx, tween, on, th.Motion.Field, th.Motion.Field)
}

// link is a value that is also the way to where it is set: its words and
// an arrow, washed under the pointer and ringed under the keyboard.
type link struct {
	click        kit.Click
	hover, focus anim.Tween
}

// layout draws the link with its words starting where the caller stands;
// the wash reaches a little past them on every side.
func (l *link) layout(gtx layout.Context, th *theme.Theme, words, says string) layout.Dimensions {
	padX, padY := gtx.Dp(th.Sp.S1), gtx.Dp(2)
	cut := gtx.Dp(th.Cut.Small)
	side, gap := gtx.Dp(14), gtx.Dp(th.Sp.S1)
	shift := op.Offset(image.Pt(-padX, -padY)).Push(gtx.Ops)
	dims := l.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(words).Add(gtx.Ops)
		semantic.DescriptionOp(says).Add(gtx.Ops)
		text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-2*padX-gap-side)
			return line(gtx, th, th.T.Detail, th.R.Fg, words)
		})
		size := image.Pt(textDims.Size.X+gap+side+2*padX, textDims.Size.Y+2*padY)
		bounds := image.Rectangle{Max: size}
		if hover := eased(gtx, &l.hover, l.click.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut); hover > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
		}
		if l.click.Pressed() {
			kit.Fill(gtx, th, bounds, cut, th.R.Press())
		}
		place(gtx, image.Pt(padX, padY), text)
		put(gtx, image.Pt(padX+textDims.Size.X+gap, (size.Y-side)/2), func(gtx layout.Context) layout.Dimensions {
			return glyph(gtx, iconGo, side, th.R.Fg2)
		})
		return layout.Dimensions{Size: size}
	})
	focus := eased(gtx, &l.focus, gtx.Focused(&l.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	kit.FocusRingAlpha(gtx, th, image.Rectangle{Max: dims.Size}, cut, focus)
	shift.Pop()
	return layout.Dimensions{Size: image.Pt(dims.Size.X-2*padX, dims.Size.Y-2*padY)}
}
