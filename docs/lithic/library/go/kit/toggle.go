package kit

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Toggle is a labelled binary switch.
type Toggle struct {
	Click
	Value   bool
	Label   string
	Preview State
	slide   ride
	grip    ride
	tone    anim.Tween
	hover   anim.Tween
	focus   anim.Tween
	changed bool
}

// Changed reports and clears the value-change latch.
func (t *Toggle) Changed() bool {
	changed := t.changed
	t.changed = false
	return changed
}

// Layout draws and operates the switch.
func (t *Toggle) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if t.Clicked(gtx) {
		t.Value = !t.Value
		t.changed = true
	}
	for {
		event, ok := gtx.Event(key.Filter{Focus: &t.Clickable, Name: key.NameSpace})
		if !ok {
			break
		}
		if event, ok := event.(key.Event); ok && event.State == key.Press && gtx.Source.Enabled() {
			t.Value = !t.Value
			t.changed = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	original := gtx
	gtx.Constraints.Min = image.Point{}
	spec := th.Spec()
	size, motion, ink := &spec.Size, &spec.Motion, th.R.Paint
	track := image.Rect(0, 0, dp(gtx, size.ToggleWidth), dp(gtx, size.ToggleHeight))
	// drawn after the click, whose clip would cut the halo at the track's edge
	var face op.CallOp
	dims := t.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		semantic.SelectedOp(t.Value).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		if t.Label != "" {
			semantic.LabelOp(t.Label).Add(gtx.Ops)
		}
		target := float32(0)
		if t.Value {
			target = 1
		}
		pressed := t.Preview == StatePressed || t.Pressed() && gtx.Source.Enabled()
		held := float32(0)
		if pressed {
			held = 1
		}
		position := t.slide.to(gtx, th, target, spec.Spring.Mark, motion.SwitchMove)
		grip := t.grip.to(gtx, th, held, spec.Spring.Mark, motion.SwitchMove)
		tone := transitionValue(gtx, th, &t.tone, t.Value, motion.Field, motion.Field)
		hover := previewTransition(gtx, th, &t.hover, t.Preview, StateHover, t.Hovered(), motion.HoverIn, motion.HoverOut)
		focused := t.Preview == StateFocus || gtx.Focused(&t.Clickable)
		if pressed {
			hover = 1
		}
		hot := hover
		if focused {
			hot = 1
		}

		var children [3]layout.FlexChild
		count := 0
		children[count] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			track := image.Rectangle{Max: constrainSize(gtx, track.Size())}
			fill := tint(ink(spec.Paint.SwitchOff), ink(spec.Paint.SwitchOn), tone)
			if size.ToggleHalo == 0 && fill.A > 0 {
				fill = palette.Mix(fill, th.R.Fg, spec.Alpha.HoverPlane*hover)
			}
			corner := even(partCorner(gtx, th, spec.Corner.SwitchTrack, track))
			fillPart(gtx, th, track, corner, shown(gtx, th, fill))
			if tone < 1 && size.ToggleStroke > 0 {
				strokePart(gtx, th, track, corner, max(1, dp(gtx, size.ToggleStroke)), shown(gtx, th, palette.WithAlpha(ink(spec.Paint.SwitchOffStroke), 1-tone)))
			}

			knobTone := tone
			if !spec.Round {
				knobTone = position
			}
			knobInk := palette.Mix(palette.Mix(ink(spec.Paint.SwitchOffKnob), ink(spec.Paint.SwitchOffKnobHot), hot),
				palette.Mix(ink(spec.Paint.SwitchOnKnob), ink(spec.Paint.SwitchOnKnobHot), hot), knobTone)
			if !spec.Round {
				t.cutKnob(gtx, th, track, position, shown(gtx, th, knobInk))
				return layout.Dimensions{Size: track.Size()}
			}
			// the knob rides between the two ends by its centre, so it can grow on the way
			end := float32(track.Dy()) / 2
			x := lerp32(end, float32(track.Dx())-end, position)
			if size.ToggleHalo > 0 && hot > 0 {
				halo, share := th.R.Fg, spec.Alpha.HoverFill
				if t.Value {
					halo = th.R.Sel
				}
				if pressed || focused {
					share = spec.Alpha.PressFill
				}
				fillDisc(gtx, x, end, size.ToggleHalo*pxPerDp(gtx), shownAt(gtx, th, halo, share*hot))
			}
			knob := lerp32(lerp32(size.ToggleKnob, size.ToggleKnobOn, position), size.ToggleKnobPress, grip)
			fillDisc(gtx, x, end, knob*pxPerDp(gtx), shown(gtx, th, knobInk))
			if share := min(position*2-1, 1); size.ToggleCheck > 0 && share > 0 {
				check := dp(gtx, size.ToggleCheck)
				offset := op.Offset(image.Pt(int(x+.5)-check/2, (track.Dy()-check)/2)).Push(gtx.Ops)
				IconIn(th, iconMenuCheck).Layout(exactContext(gtx, image.Pt(check, check)), palette.WithAlpha(shown(gtx, th, ink(spec.Paint.SwitchOn)), share))
				offset.Pop()
			}
			return layout.Dimensions{Size: track.Size()}
		})
		count++
		if t.Label != "" {
			children[count] = layout.Rigid(layout.Spacer{Width: unit.Dp(size.ToggleLabelGap)}.Layout)
			count++
			children[count] = layout.Rigid(rawText(th, th.T.Label, disabledInk(gtx, th, th.R.Fg), t.Label))
			count++
		}
		record := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:count]...)
		face = record.Stop()
		return dims
	})
	face.Add(gtx.Ops)
	focus := previewTransition(original, th, &t.focus, t.Preview, StateFocus, original.Focused(&t.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	ring := image.Rect(0, 0, min(dims.Size.X, track.Dx()), track.Dy()).Add(image.Pt(0, max(0, dims.Size.Y-track.Dy())/2))
	focusRing(original, th, ring, even(partCorner(gtx, th, spec.Corner.SwitchTrack, ring)), focus)
	return dims
}

// cutKnob is Lithic's knob, a small cut stone that slides between the track's insets.
func (t *Toggle) cutKnob(gtx layout.Context, th *theme.Theme, track image.Rectangle, position float32, ink color.NRGBA) {
	size := &th.Spec().Size
	side := min(dp(gtx, size.ToggleKnob), track.Dx(), track.Dy())
	left := min(dp(gtx, size.ToggleInset), max(0, track.Dx()-side))
	right := max(left, track.Dx()-dp(gtx, size.ToggleInset)-side)
	at := image.Pt(int(lerp32(float32(left), float32(right), position)+.5), (track.Dy()-side)/2)
	FillCut(gtx.Ops, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, min(dp(gtx, th.Spec().Corner.SwitchKnob), side/2), ink)
}
