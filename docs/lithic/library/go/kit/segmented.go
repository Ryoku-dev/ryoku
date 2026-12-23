package kit

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// segmentedMaxOptions is the most options one segmented control offers.
const segmentedMaxOptions = 5

type segmentState struct {
	Click
	hover, press, focus, on anim.Tween
}

// Segmented is a single choice among two to five equal-width options. On a
// track the selection is a plane that moves between the options, and a label
// takes its ink where it lies; a joined group (look.segments) has no track and
// each option is a part of its own that rounds when chosen.
type Segmented struct {
	Labels   []string
	Selected int
	Preview  State
	segments []segmentState
	mark     liquidMark
	changed  int
	pending  bool
}

// Changed reports and clears the selected-index change latch.
func (s *Segmented) Changed() (int, bool) {
	if !s.pending {
		return 0, false
	}
	s.pending = false
	return s.changed, true
}

// Layout draws and operates the segmented control. Its natural width fits the
// widest label in every segment; a caller widens it through Constraints.Min.X.
func (s *Segmented) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	count := min(len(s.Labels), segmentedMaxOptions)
	s.ensure(count)
	if count == 0 {
		return layout.Dimensions{}
	}
	s.Selected = min(max(s.Selected, 0), count-1)
	for i := range count {
		if s.segments[i].Clicked(gtx) {
			s.choose(i)
		}
		for {
			event, ok := gtx.Event(
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameLeftArrow},
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameRightArrow},
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameUpArrow},
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameDownArrow},
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameHome},
				key.Filter{Focus: &s.segments[i].Clickable, Name: key.NameEnd},
			)
			if !ok {
				break
			}
			ke, ok := event.(key.Event)
			if !ok || ke.State != key.Press || !gtx.Source.Enabled() {
				continue
			}
			next := i
			switch ke.Name {
			case key.NameLeftArrow, key.NameUpArrow:
				next = max(0, i-1)
			case key.NameRightArrow, key.NameDownArrow:
				next = min(count-1, i+1)
			case key.NameHome:
				next = 0
			case key.NameEnd:
				next = count - 1
			}
			if next != i {
				s.choose(next)
				gtx.Execute(key.FocusCmd{Tag: &s.segments[next].Clickable})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	previewIndex := 0
	if s.Selected == 0 && count > 1 {
		previewIndex = 1
	}

	spec := th.Spec()
	joined := spec.Look.Segments == "joined"
	inset, gap := dp(gtx, spec.Size.SegmentInset), dp(gtx, spec.Size.SegmentGap)
	height := dp(gtx, spec.Size.SegmentHeight)
	if inRow(gtx) {
		height = dp(gtx, spec.Size.SegmentHeightRow)
	}
	widest := 0
	for _, label := range s.Labels[:count] {
		measure := gtx
		measure.Constraints.Min = image.Point{}
		record := op.Record(gtx.Ops)
		dims := Label{Style: th.T.Label, Color: th.R.Fg2, MaxLines: 1}.Layout(measure, th, label)
		record.Stop()
		widest = max(widest, dims.Size.X)
	}
	natural := count*(widest+2*dp(gtx, spec.Size.SegmentLabelInset)) + 2*inset + gap*(count-1)
	size := gtx.Constraints.Constrain(image.Pt(max(natural, gtx.Constraints.Min.X), height))
	inner := max(0, size.X-2*inset-gap*(count-1))
	faceOf := func(index int) image.Rectangle {
		left := inset + gap*index
		return image.Rect(left+inner*index/count, inset, left+inner*(index+1)/count, size.Y-inset)
	}

	track := image.Rectangle{Max: size}
	trackCorner := partCorner(gtx, th, spec.Corner.SegmentTrack, track)
	plane := under(gtx, th)
	if !joined {
		trackFill := th.R.Paint(spec.Paint.SegmentTrack)
		fillPart(gtx, th, track, even(trackCorner), shown(gtx, th, trackFill))
		strokePart(gtx, th, track, even(trackCorner), hairline(gtx, th), shown(gtx, th, th.R.Paint(spec.Paint.SegmentStroke)))
		plane = over(trackFill, plane)
	}

	place := faceOf(s.Selected)
	mark := even(partCorner(gtx, th, spec.Corner.SegmentOn, place))
	s.mark.step(gtx, th, s.Selected, float64(place.Min.X), float64(place.Max.X), true)
	if !joined {
		s.mark.fill(gtx, th, place, false, mark, shown(gtx, th, rawPaint(th, spec.Paint.SegmentOn)))
	}
	ink, onInk := th.R.Paint(spec.Paint.SegmentInk), th.R.Paint(spec.Paint.SegmentOnInk)

	for i, label := range s.Labels[:count] {
		segment, face := &s.segments[i], faceOf(i)
		selected := i == s.Selected
		itemPreview := StateRest
		if i == previewIndex {
			itemPreview = s.Preview
		}
		offset := op.Offset(image.Pt(face.Min.X, 0)).Push(gtx.Ops)
		face = face.Sub(image.Pt(face.Min.X, 0))
		corner := even(partCorner(gtx, th, spec.Corner.Segment, face))
		segment.Layout(exactContext(gtx, image.Pt(face.Dx(), size.Y)), func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(label).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
			hover := previewTransition(gtx, th, &segment.hover, itemPreview, StateHover, segment.Hovered() && !selected, th.Motion.HoverIn, th.Motion.HoverOut)
			press := previewTransition(gtx, th, &segment.press, itemPreview, StatePressed, segment.Pressed() && !selected, th.Motion.Press, th.Motion.Press)
			labelInk := ink
			if joined {
				on := curveValue(gtx, &segment.on, selected, spec.Motion.Select, spec.Motion.Select, spec.Motion.CurveMark)
				corner = joinedCorners(gtx, th, face, i == 0, i == count-1, on, press)
				rest := stateFill(th, th.R.Paint(spec.Paint.Segment), ink, hover, heldFill(th, press))
				fill := tint(rest, rawPaint(th, spec.Paint.SegmentOn), on)
				labelInk = palette.Mix(ink, onInk, on)
				fillPart(gtx, th, face, corner, shown(gtx, th, fill))
				ripple(gtx, th, &segment.Click, face, corner, ink, fill, itemPreview == StatePressed)
			} else if !selected && (hover > 0 || press > 0) {
				fill := stateFill(th, color.NRGBA{}, ink, hover, press)
				fillPart(gtx, th, face, corner, faintInk(gtx, th, color.NRGBA{R: fill.R, G: fill.G, B: fill.B, A: 255}, plane, float32(fill.A)/255))
			}
			segmentLabel(gtx, th, face, disabledInk(gtx, th, labelInk), label)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
		focus := previewTransition(gtx, th, &segment.focus, itemPreview, StateFocus, gtx.Focused(&segment.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		focusRing(gtx, th, face, corner, focus)
		offset.Pop()
	}
	if joined {
		return layout.Dimensions{Size: size}
	}
	// the labels split into two inks at the moving plane's edge
	marked := clip.Outline{Path: s.mark.path(gtx, th, place, false, mark)}.Op().Push(gtx.Ops)
	for i, label := range s.Labels[:count] {
		if ink != onInk {
			segmentLabel(gtx, th, faceOf(i), disabledInk(gtx, th, onInk), label)
		}
	}
	marked.Pop()
	return layout.Dimensions{Size: size}
}

// segmentLabel centres label in face, clear of its ends.
func segmentLabel(gtx layout.Context, th *theme.Theme, face image.Rectangle, ink color.NRGBA, label string) {
	inset := min(gtx.Dp(th.Sp.S1), face.Dx()/4)
	face.Min.X, face.Max.X = face.Min.X+inset, face.Max.X-inset
	offset := op.Offset(face.Min).Push(gtx.Ops)
	layout.Center.Layout(exactContext(gtx, face.Size()), rawText(th, th.T.Label, ink, label))
	offset.Pop()
}

// joinedCorners are one option's corners in a joined group: the group's round ends, small
// corners between the options, and a shape of its own while it is chosen or held.
func joinedCorners(gtx layout.Context, th *theme.Theme, face image.Rectangle, first, last bool, on, press float32) corners {
	corner := &th.Spec().Corner
	inner := morphCorner(gtx, th, corner.Segment, corner.SegmentPress, press, face)
	if on > 0 {
		inner = morphCorner(gtx, th, corner.Segment, corner.SegmentOn, on, face)
	}
	c, outer := even(inner), partCorner(gtx, th, corner.SegmentTrack, face)
	if first {
		c[0], c[3] = outer, outer
	}
	if last {
		c[1], c[2] = outer, outer
	}
	return c
}

func (s *Segmented) choose(index int) {
	if index == s.Selected {
		return
	}
	s.Selected = index
	s.changed, s.pending = index, true
}

func (s *Segmented) ensure(count int) {
	for len(s.segments) < count {
		s.segments = append(s.segments, segmentState{})
	}
	s.segments = s.segments[:count]
}
