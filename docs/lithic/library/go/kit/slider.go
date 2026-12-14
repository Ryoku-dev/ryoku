package kit

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Slider selects one value in a bounded range. Lithic draws one band with the
// sel ink up to the value and a wake that swells behind it while the user moves
// it; the layer styles draw their own handle. A value the host sets lands still.
type Slider struct {
	Click
	Value   float32
	Min     float32
	Max     float32
	Step    float32
	Label   string
	Preview State
	// Plane is the plane the slider lies on; on a field plane the band keeps
	// an edge hairline, so the range still shows. Zero means the work pane.
	Plane color.NRGBA

	drag    widget.Float
	hover   anim.Tween
	held    anim.Tween
	focus   anim.Tween
	changed bool
	wake    spatial.WakeState
	// direction is the way the user last moved the value
	direction int
	lastWake  time.Time
}

// Changed reports and clears the value-change latch.
func (s *Slider) Changed() bool {
	changed := s.changed
	s.changed = false
	return changed
}

// stir raises the wake for a move the user made from one position to another
func (s *Slider) stir(from, to float32) {
	delta := float64(to - from)
	if delta == 0 || anim.Reduced() {
		return
	}
	if s.wake.Energy <= 0 {
		s.wake.X = float64(from)
	}
	s.direction = 1
	if delta < 0 {
		s.direction = -1
	}
	s.wake.Energy = min(1, s.wake.Energy+math.Abs(delta)*5)
}

// settle advances the wake to gtx.Now, frame-time based, and asks for frames
// only while it has energy
func (s *Slider) settle(gtx layout.Context, th *theme.Theme, position float32) {
	if th.Spec().Look.Slider != "wake" {
		s.wake.Energy = 0
	}
	if s.wake.Energy <= 0 {
		s.lastWake = time.Time{}
		return
	}
	if anim.Reduced() {
		s.wake, s.lastWake = spatial.WakeState{X: float64(position)}, time.Time{}
		return
	}
	if !s.lastWake.IsZero() {
		dt := min(gtx.Now.Sub(s.lastWake), 32*time.Millisecond)
		if dt > 0 {
			s.wake = spatial.WakeStep(s.wake, float64(position), dt, th.Spec().Motion.WakeFollow, th.Spec().Motion.WakeSettle)
		}
	}
	if s.wake.Energy <= 0 {
		s.lastWake = time.Time{}
		return
	}
	s.lastWake = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
}

// Layout draws and operates the slider.
func (s *Slider) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	minimum, maximum := s.Min, s.Max
	if maximum < minimum {
		minimum, maximum = maximum, minimum
	}
	if maximum == minimum {
		maximum = minimum + 1
	}
	value := min(max(s.Value, minimum), maximum)
	s.Value = value
	normalized := (value - minimum) / (maximum - minimum)
	s.drag.Value = normalized
	if s.drag.Update(gtx) {
		next := minimum + (maximum-minimum)*s.drag.Value
		if next != s.Value {
			s.stir(normalized, s.drag.Value)
			s.Value = next
			s.changed = true
		}
	}
	if s.Clicked(gtx) {
		gtx.Execute(key.FocusCmd{Tag: &s.Clickable})
	}
	step := s.Step
	if step <= 0 {
		step = (maximum - minimum) * th.Spec().Size.SliderKeyboardStep
	}
	for {
		event, ok := gtx.Event(
			key.Filter{Focus: &s.Clickable, Name: key.NameLeftArrow},
			key.Filter{Focus: &s.Clickable, Name: key.NameRightArrow},
			key.Filter{Focus: &s.Clickable, Name: key.NameHome},
			key.Filter{Focus: &s.Clickable, Name: key.NameEnd},
		)
		if !ok {
			break
		}
		ke, ok := event.(key.Event)
		if !ok || ke.State != key.Press || !gtx.Source.Enabled() {
			continue
		}
		next := s.Value
		switch ke.Name {
		case key.NameLeftArrow:
			next -= step
		case key.NameRightArrow:
			next += step
		case key.NameHome:
			next = minimum
		case key.NameEnd:
			next = maximum
		}
		next = min(max(next, minimum), maximum)
		if next != s.Value {
			s.stir((s.Value-minimum)/(maximum-minimum), (next-minimum)/(maximum-minimum))
			s.Value = next
			s.changed = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	position := (s.Value - minimum) / (maximum - minimum)
	s.settle(gtx, th, position)

	width := gtx.Constraints.Max.X
	if width <= 0 {
		width = dp(gtx, th.Spec().Size.SliderWidth)
	}
	height := dp(gtx, th.Spec().Size.SliderHeight)
	size := gtx.Constraints.Constrain(image.Pt(width, height))
	original := gtx
	dims := s.Click.Layout(exactContext(gtx, size), func(gtx layout.Context) layout.Dimensions {
		semantic.Editor.Add(gtx.Ops)
		if s.Label != "" {
			semantic.LabelOp(s.Label).Add(gtx.Ops)
		}
		semantic.DescriptionOp(strconv.FormatFloat(float64(s.Value), 'g', -1, 32)).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)

		hover := previewTransition(gtx, th, &s.hover, s.Preview, StateHover, s.Hovered() || s.drag.Dragging(), th.Motion.HoverIn, th.Motion.HoverOut)
		if look := th.Spec().Look.Slider; look != "wake" {
			active := s.Pressed() || s.drag.Dragging() || s.Preview == StatePressed ||
				look == "bar" && (s.Preview == StateFocus || gtx.Focused(&s.Clickable))
			fast := th.Spec().Motion.SpatialFast
			held := moveValue(gtx, th, &s.held, active && gtx.Source.Enabled(), fast, fast)
			if look == "bar" {
				s.barFace(gtx, th, size, position, held)
			} else {
				s.knobFace(gtx, th, size, position, hover, held)
			}
			return s.drag.Layout(exactContext(gtx, size), layout.Horizontal, unit.Dp(th.Spec().Size.SliderHandleWidth))
		}
		round := th.Spec().Round
		band := float64(max(1, dp(gtx, th.Spec().Size.SliderTrack)))
		reach, swell := float64(dp(gtx, th.Spec().Size.WakeReach)), float64(dp(gtx, th.Spec().Size.WakeSwell))
		bandPath := func(length, thickness float64) spatial.Path {
			return spatial.Wake(length, float64(size.Y), thickness, s.wake.X, s.wake.Energy, s.direction, reach, swell, round)
		}
		outer := bandPath(float64(size.X), band)
		if s.Plane == th.R.Field && s.Plane.A != 0 {
			hairline := max(1, dp(gtx, th.Spec().Size.Hairline))
			fillSpatial(gtx.Ops, outer, f32.Point{}, disabledInk(gtx, th, th.R.Edge))
			inner := bandPath(float64(size.X-2*hairline), max(0, band-2*float64(hairline)))
			fillSpatial(gtx.Ops, inner, f32.Pt(float32(hairline), 0), disabledInk(gtx, th, th.R.Field))
		} else {
			fillSpatial(gtx.Ops, outer, f32.Point{}, disabledInk(gtx, th, th.R.Field))
		}
		if done := int(math.Round(float64(size.X) * float64(position))); done > 0 {
			ink := th.R.Sel
			if hover > 0 {
				ink = palette.Mix(ink, th.R.Fg, th.Spec().Alpha.HoverFill*min(hover, 1))
			}
			area := clip.Rect{Max: image.Pt(done, size.Y)}.Push(gtx.Ops)
			fillSpatial(gtx.Ops, outer, f32.Point{}, disabledInk(gtx, th, ink))
			area.Pop()
		}
		return s.drag.Layout(exactContext(gtx, size), layout.Horizontal, unit.Dp(th.Spec().Size.SliderHandleWidth))
	})
	focus := previewTransition(original, th, &s.focus, s.Preview, StateFocus, original.Focused(&s.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	ring, corner := image.Rectangle{Max: dims.Size}, th.Spec().Corner.Slider
	if th.Spec().Look.Slider != "wake" {
		ring, corner = handleBox(original, th, dims.Size, position), th.Spec().Corner.SwitchKnob
	}
	focusRing(original, th, ring, even(partCorner(original, th, corner, ring)), focus)
	return dims
}
