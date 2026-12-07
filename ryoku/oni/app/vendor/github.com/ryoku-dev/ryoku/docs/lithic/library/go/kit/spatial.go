package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// The Gio side of package spatial: outlines become clip paths, and the timelines that drive
// them run on gtx.Now and ask for frames only while they move.

func f32Point(p spatial.Point, at f32.Point) f32.Point {
	return f32.Pt(float32(p.X)+at.X, float32(p.Y)+at.Y)
}

type spatialStep struct {
	op       spatial.Op
	controls [2]f32.Point
	to       f32.Point
}

// appendSpatial appends p moved by at to path; reverse runs each contour the other way, so an
// inner outline cuts a hole under the non-zero rule.
func appendSpatial(path *clip.Path, p spatial.Path, at f32.Point, reverse bool) {
	var start f32.Point
	var steps []spatialStep
	flush := func() {
		if len(steps) == 0 {
			return
		}
		if !reverse {
			path.MoveTo(start)
			for _, step := range steps {
				switch step.op {
				case spatial.OpQuad:
					path.QuadTo(step.controls[0], step.to)
				case spatial.OpCubic:
					path.CubeTo(step.controls[0], step.controls[1], step.to)
				default:
					path.LineTo(step.to)
				}
			}
			path.Close()
			steps = steps[:0]
			return
		}
		// the closing line, then every step backwards
		path.MoveTo(start)
		if last := steps[len(steps)-1].to; last != start {
			path.LineTo(last)
		}
		for index := len(steps) - 1; index >= 0; index-- {
			from := start
			if index > 0 {
				from = steps[index-1].to
			}
			step := steps[index]
			switch step.op {
			case spatial.OpQuad:
				path.QuadTo(step.controls[0], from)
			case spatial.OpCubic:
				path.CubeTo(step.controls[1], step.controls[0], from)
			default:
				path.LineTo(from)
			}
		}
		path.Close()
		steps = steps[:0]
	}
	for _, segment := range p {
		switch segment.Op {
		case spatial.OpMove:
			flush()
			start = f32Point(segment.Points[0], at)
		case spatial.OpLine:
			steps = append(steps, spatialStep{op: spatial.OpLine, to: f32Point(segment.Points[0], at)})
		case spatial.OpQuad:
			steps = append(steps, spatialStep{op: spatial.OpQuad, controls: [2]f32.Point{f32Point(segment.Points[0], at)}, to: f32Point(segment.Points[1], at)})
		case spatial.OpCubic:
			steps = append(steps, spatialStep{op: spatial.OpCubic, controls: [2]f32.Point{f32Point(segment.Points[0], at), f32Point(segment.Points[1], at)}, to: f32Point(segment.Points[2], at)})
		case spatial.OpClose:
			flush()
		}
	}
	flush()
}

func spatialPath(ops *op.Ops, p spatial.Path, at f32.Point) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	appendSpatial(&path, p, at, false)
	return path.End()
}

func fillSpatial(ops *op.Ops, p spatial.Path, at f32.Point, ink color.NRGBA) {
	if len(p) == 0 || ink.A == 0 {
		return
	}
	paint.FillShape(ops, ink, clip.Outline{Path: spatialPath(ops, p, at)}.Op())
}

// strokeSpatial fills the band between outer and inner, a hairline that meets the cut plane
// it rests as
func strokeSpatial(ops *op.Ops, outer, inner spatial.Path, at f32.Point, ink color.NRGBA) {
	if len(outer) == 0 || ink.A == 0 {
		return
	}
	var path clip.Path
	path.Begin(ops)
	appendSpatial(&path, outer, at, false)
	appendSpatial(&path, inner, at, true)
	paint.FillShape(ops, ink, clip.Outline{Path: path.End()}.Op())
}

// designCorners turns a cut of box into the corners th's design draws: the cut itself in
// Lithic, the design's radius in a round design.
func designCorners(gtx layout.Context, th *theme.Theme, box spatial.Box, cut float64) (spatial.Corners, bool) {
	rect := image.Rect(int(math.Round(box.Left)), int(math.Round(box.Top)), int(math.Round(box.Right)), int(math.Round(box.Bottom)))
	whole := int(math.Round(cut))
	radii, round := cornerRadii(gtx, th, rect, whole, whole, whole, whole)
	if !round {
		return spatial.Even(cut), false
	}
	return spatial.Corners{TL: float64(radii[0]), TR: float64(radii[1]), BR: float64(radii[2]), BL: float64(radii[3])}, true
}

// shapeOutline is the outline of box with cut bowed by bow and softened by soften, in th's
// design, ready to fill or to stroke inside by width
func shapeOutline(gtx layout.Context, th *theme.Theme, box spatial.Box, cut, bow, soften float64) (spatial.Path, spatial.Corners, bool) {
	corners, round := designCorners(gtx, th, box, cut)
	return spatial.Outline(box, corners, spatial.EvenEdges(bow), soften, round), corners, round
}

// travel is a linear progress that turns round from where it stands: a whole run takes the
// full span and a part of it the same share
type travel struct {
	from, to float64
	start    time.Time
	span     time.Duration
}

func (tr *travel) snap(value float64) {
	tr.from, tr.to, tr.start, tr.span = value, value, time.Time{}, 0
}

func (tr *travel) run(gtx layout.Context, to float64, full time.Duration) {
	from := tr.value(gtx)
	tr.from, tr.to, tr.start = from, to, gtx.Now
	tr.span = time.Duration(float64(full) * math.Abs(to-from))
	if anim.Reduced() || tr.span <= 0 {
		tr.snap(to)
	}
}

// value is the progress at gtx.Now; it asks for a frame while it moves
func (tr *travel) value(gtx layout.Context) float64 {
	if tr.span <= 0 || tr.start.IsZero() {
		return tr.to
	}
	if anim.Reduced() {
		tr.snap(tr.to)
		return tr.to
	}
	share := float64(gtx.Now.Sub(tr.start)) / float64(tr.span)
	if share >= 1 {
		tr.snap(tr.to)
		return tr.to
	}
	gtx.Execute(op.InvalidateCmd{})
	return tr.from + (tr.to-tr.from)*math.Max(share, 0)
}

// moving reports whether the last value was still on its way
func (tr *travel) moving() bool { return tr.span > 0 && !tr.start.IsZero() }

// unfold is Popover.qml's timeline: the reveal runs on the open curve over dropdownIn and on
// the close curve over dropdownOut, a part of the way in the root share of the time, and a
// reversal turns the bow over through spatial.BendAt
type unfold struct {
	fromReveal, toReveal, fromBend float64
	reveal, bend                   float64
	start                          time.Time
	span                           time.Duration
}

var (
	openEase  = spatial.Curve(tokens.MotionCurveOpen)
	closeEase = spatial.Curve(tokens.MotionCurveClose)
	morphEase = spatial.Curve(tokens.MotionCurveMorph)
)

func (u *unfold) snap(reveal float64) {
	u.fromReveal, u.toReveal, u.reveal, u.bend = reveal, reveal, reveal, 1
	u.start, u.span = time.Time{}, 0
}

func (u *unfold) turn(gtx layout.Context, open bool) {
	u.step(gtx)
	to, direction, full := 0.0, -1.0, tokens.MotionDropdownOut
	if open {
		to, direction, full = 1, 1, tokens.MotionDropdownIn
	}
	midFlight := u.reveal > 0 && u.reveal < 1
	u.fromReveal, u.toReveal = u.reveal, to
	u.fromBend = direction
	if midFlight {
		u.fromBend = u.bend
	}
	u.start = gtx.Now
	u.span = time.Duration(float64(full) * math.Sqrt(math.Abs(to-u.fromReveal)))
	if anim.Reduced() || u.span <= 0 {
		u.snap(to)
	}
}

// step advances to gtx.Now and reports whether the surface is still moving
func (u *unfold) step(gtx layout.Context) bool {
	if u.span <= 0 || u.start.IsZero() {
		return false
	}
	if anim.Reduced() {
		u.snap(u.toReveal)
		return false
	}
	p := float64(gtx.Now.Sub(u.start)) / float64(u.span)
	if p >= 1 {
		u.snap(u.toReveal)
		return false
	}
	opening := u.toReveal > u.fromReveal
	ease, direction := closeEase, -1.0
	if opening {
		ease, direction = openEase, 1
	}
	eased := ease(math.Max(p, 0))
	u.reveal = u.fromReveal + (u.toReveal-u.fromReveal)*eased
	u.bend = spatial.BendAt(eased, u.fromBend, direction)
	gtx.Execute(op.InvalidateCmd{})
	return true
}

// liquidMark is LiquidMark.qml: a selection plane that glides front first to a new key's
// place and follows the same key's place live; at rest it is exactly the cut plane.
type liquidMark struct {
	key     int
	placed  bool
	moving  bool
	from    spatial.Span
	painted spatial.Span
	start   time.Time
	span    time.Duration
}

// reset forgets the mark, so the next place it takes it takes without a glide
func (m *liquidMark) reset() { m.placed, m.moving = false, false }

// step moves the mark toward key's place, start to end along its axis in pixels; animate false
// sets it down at once.
func (m *liquidMark) step(gtx layout.Context, key int, start, end float64, animate bool) spatial.Span {
	target := spatial.Span{Start: start, End: end, Cross: 1}
	switch {
	case !m.placed || !animate || anim.Reduced() || end <= start:
		m.moving = false
	case key != m.key:
		m.from = m.painted
		m.start = gtx.Now
		scale := float64(gtx.Metric.PxPerDp)
		if scale <= 0 {
			scale = 1
		}
		m.span = spatial.GlideDuration((start-m.from.Start)/scale, tokens.MotionGlide, tokens.MotionGlideMax)
		m.moving = true
	}
	m.key, m.placed = key, true
	if m.moving {
		if t := float64(gtx.Now.Sub(m.start)) / float64(m.span); t < 1 {
			m.painted = spatial.GlideAt(m.from, target, math.Max(t, 0))
			gtx.Execute(op.InvalidateCmd{})
			return m.painted
		}
		m.moving = false
	}
	m.painted = target
	return target
}

// path is the mark's outline for its resting place: place is where it rests, the cut plane;
// while it moves the painted span runs along the axis, it narrows across it from place's start
// side and it takes the liquid look.
func (m *liquidMark) path(gtx layout.Context, th *theme.Theme, place image.Rectangle, vertical bool, cut int) clip.PathSpec {
	if !m.moving {
		return Shape(gtx, th, place, cut, cut, cut, cut)
	}
	span := m.painted
	crossLength := float64(place.Dy())
	if vertical {
		crossLength = float64(place.Dx())
	}
	shown := crossLength * span.Cross
	at := f32.Pt(float32(span.Start), float32(place.Min.Y))
	w, h := span.End-span.Start, shown
	if vertical {
		at = f32.Pt(float32(place.Min.X), float32(span.Start))
		w, h = shown, span.End-span.Start
	}
	look := spatial.LiquidLook(span.Liquid, crossLength, float64(cut), float64(gtx.Dp(tokens.SizeLiquidInset)), float64(gtx.Dp(tokens.SizeLiquidBow)))
	box := spatial.Box{Left: 0, Top: look.Inset, Right: w, Bottom: h - look.Inset}
	if vertical {
		box = spatial.Box{Left: look.Inset, Top: 0, Right: w - look.Inset, Bottom: h}
	}
	corners, round := designCorners(gtx, th, spatial.Box{Right: w, Bottom: h}, float64(cut))
	if !round {
		corners = spatial.Even(look.Cut)
	}
	return spatialPath(gtx.Ops, spatial.Outline(box, corners, spatial.EvenEdges(look.Bow), look.Soften, round), at)
}

// fill paints the mark in ink
func (m *liquidMark) fill(gtx layout.Context, th *theme.Theme, place image.Rectangle, vertical bool, cut int, ink color.NRGBA) {
	if place.Empty() || ink.A == 0 {
		return
	}
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: m.path(gtx, th, place, vertical, cut)}.Op())
}
