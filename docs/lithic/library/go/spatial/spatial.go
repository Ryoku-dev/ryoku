// Package spatial is the QML library's spatial.js in Go: the outlines and timelines of Lithic's spatial motion.
package spatial

import (
	"math"
	"time"
)

// numbers from examples/sheets/overlay-motion and control-motion, so every stack draws one outline
const (
	// a cut's shoulders, as shares of the cut along the edge and into the face at rest; in
	// flight they soften to shoulderShare
	restEdge      = 0.27
	restFace      = 0.19
	shoulderShare = 0.32
	tangentShare  = 0.54
	roundHandle   = 0.5523
)

func clamp(value, low, high float64) float64 { return math.Max(low, math.Min(high, value)) }

func mix(a, b, t float64) float64 { return a + (b-a)*t }

// Bezier returns CSS cubic-bezier(x1, y1, x2, y2) as an easing of 0..1.
func Bezier(x1, y1, x2, y2 float64) func(float64) float64 {
	cx := 3 * x1
	bx := 3*(x2-x1) - cx
	ax := 1 - cx - bx
	cy := 3 * y1
	by := 3*(y2-y1) - cy
	ay := 1 - cy - by
	sampleX := func(t float64) float64 { return ((ax*t+bx)*t + cx) * t }
	sampleY := func(t float64) float64 { return ((ay*t+by)*t + cy) * t }
	slopeX := func(t float64) float64 { return (3*ax*t+2*bx)*t + cx }
	return func(x float64) float64 {
		if x <= 0 {
			return 0
		}
		if x >= 1 {
			return 1
		}
		t := x
		for range 8 {
			err := sampleX(t) - x
			if math.Abs(err) < 1e-7 {
				return sampleY(t)
			}
			slope := slopeX(t)
			if math.Abs(slope) < 1e-6 {
				break
			}
			t -= err / slope
		}
		low, high := 0.0, 1.0
		t = x
		for range 40 {
			value := sampleX(t)
			if math.Abs(value-x) < 1e-7 {
				break
			}
			if value < x {
				low = t
			} else {
				high = t
			}
			t = (low + high) / 2
		}
		return sampleY(t)
	}
}

// Curve returns a token curve (tokens.MotionCurve*) as an easing.
func Curve(points [4]float32) func(float64) float64 {
	return Bezier(float64(points[0]), float64(points[1]), float64(points[2]), float64(points[3]))
}

var (
	chisel    = Bezier(0.2, 0, 0, 1)
	easeInOut = Bezier(0.42, 0, 0.58, 1)
	closing   = Bezier(0.55, 0.02, 0.72, 0.55)
)

// Point is a point of an outline.
type Point struct{ X, Y float64 }

// Op is what a Segment draws.
type Op uint8

// The segment kinds: Move and Line take one point, Quad a control and its end, Cubic two
// controls and its end.
const (
	OpMove Op = iota
	OpLine
	OpQuad
	OpCubic
	OpClose
)

// Segment is one step of a Path.
type Segment struct {
	Op     Op
	Points [3]Point
}

// Path is a closed outline, SVG path data as segments.
type Path []Segment

// Points returns every coordinate the path names, controls included, in order.
func (p Path) Points() []Point {
	var points []Point
	for _, segment := range p {
		switch segment.Op {
		case OpMove, OpLine:
			points = append(points, segment.Points[0])
		case OpQuad:
			points = append(points, segment.Points[0], segment.Points[1])
		case OpCubic:
			points = append(points, segment.Points[:]...)
		}
	}
	return points
}

// Curved reports whether the path has a curve in it.
func (p Path) Curved() bool {
	for _, segment := range p {
		if segment.Op == OpQuad || segment.Op == OpCubic {
			return true
		}
	}
	return false
}

// builder writes a path; `mapping` turns the frame a shape is worked out in into the drawn one
type builder struct {
	path    Path
	mapping func(x, y float64) (float64, float64)
}

func (b *builder) point(x, y float64) Point {
	if b.mapping != nil {
		x, y = b.mapping(x, y)
	}
	return Point{x, y}
}

func (b *builder) move(x, y float64) *builder {
	b.path = append(b.path, Segment{Op: OpMove, Points: [3]Point{b.point(x, y)}})
	return b
}

func (b *builder) line(x, y float64) *builder {
	b.path = append(b.path, Segment{Op: OpLine, Points: [3]Point{b.point(x, y)}})
	return b
}

func (b *builder) quad(cx, cy, x, y float64) *builder {
	b.path = append(b.path, Segment{Op: OpQuad, Points: [3]Point{b.point(cx, cy), b.point(x, y)}})
	return b
}

func (b *builder) cubic(ax, ay, bx, by, x, y float64) *builder {
	b.path = append(b.path, Segment{Op: OpCubic, Points: [3]Point{b.point(ax, ay), b.point(bx, by), b.point(x, y)}})
	return b
}

func (b *builder) close() Path {
	b.path = append(b.path, Segment{Op: OpClose})
	return b.path
}

// Box is a rectangle by its edges.
type Box struct{ Left, Top, Right, Bottom float64 }

// Width returns the box's width.
func (b Box) Width() float64 { return b.Right - b.Left }

// Height returns the box's height.
func (b Box) Height() float64 { return b.Bottom - b.Top }

// Corners are a cut or a radius per corner.
type Corners struct{ TL, TR, BR, BL float64 }

// Even returns the same value on every corner.
func Even(value float64) Corners { return Corners{value, value, value, value} }

// Edges are a bow per edge.
type Edges struct{ Top, Right, Bottom, Left float64 }

// EvenEdges returns the same bow on every edge.
func EvenEdges(value float64) Edges { return Edges{value, value, value, value} }

// Outline is the cut box with its edges bowed out by bows (in when negative); soften 0..1
// blends the cut ends into the arc. round takes the corners as radii.
func Outline(box Box, cuts Corners, bows Edges, soften float64, round bool) Path {
	left, top, right, bottom := box.Left, box.Top, box.Right, box.Bottom
	limit := math.Max(0, math.Min(right-left, bottom-top)/2)
	c := Corners{clamp(cuts.TL, 0, limit), clamp(cuts.TR, 0, limit), clamp(cuts.BR, 0, limit), clamp(cuts.BL, 0, limit)}
	// an edge bows only along its straight run, so a pill's ends never grow a nub
	runShare := func(run float64) float64 { return clamp(run/12, 0, 1) }
	b := Edges{
		Top:    bows.Top * runShare(right-c.TR-left-c.TL),
		Right:  bows.Right * runShare(bottom-c.BR-top-c.TR),
		Bottom: bows.Bottom * runShare(right-c.BR-left-c.BL),
		Left:   bows.Left * runShare(bottom-c.BL-top-c.TL),
	}
	mx, my := (left+right)/2, (top+bottom)/2
	p := &builder{}
	x0, x1 := left+c.TL, right-c.TR
	y0, y1 := top+c.TR, bottom-c.BR
	xb1, xb0 := right-c.BR, left+c.BL
	yl1, yl0 := bottom-c.BL, top+c.TL
	if round {
		k := roundHandle
		return p.move(x0, top).
			cubic(mix(x0, mx, 1-tangentShare), top, mx-(mx-x0)*tangentShare, top-b.Top, mx, top-b.Top).
			cubic(mx+(x1-mx)*tangentShare, top-b.Top, mix(x1, mx, 1-tangentShare), top, x1, top).
			cubic(x1+c.TR*k, top, right, y0-c.TR*k, right, y0).
			cubic(right, mix(y0, my, 1-tangentShare), right+b.Right, my-(my-y0)*tangentShare, right+b.Right, my).
			cubic(right+b.Right, my+(y1-my)*tangentShare, right, mix(y1, my, 1-tangentShare), right, y1).
			cubic(right, y1+c.BR*k, xb1+c.BR*k, bottom, xb1, bottom).
			cubic(mix(xb1, mx, 1-tangentShare), bottom, mx+(xb1-mx)*tangentShare, bottom+b.Bottom, mx, bottom+b.Bottom).
			cubic(mx-(mx-xb0)*tangentShare, bottom+b.Bottom, mix(xb0, mx, 1-tangentShare), bottom, xb0, bottom).
			cubic(xb0-c.BL*k, bottom, left, yl1+c.BL*k, left, yl1).
			cubic(left, mix(yl1, my, 1-tangentShare), left-b.Left, my+(yl1-my)*tangentShare, left-b.Left, my).
			cubic(left-b.Left, my-(my-yl0)*tangentShare, left, mix(yl0, my, 1-tangentShare), left, yl0).
			cubic(left, yl0-c.TL*k, x0-c.TL*k, top, x0, top).
			close()
	}
	flight := clamp(soften, 0, 1)
	// e runs along the edges, f into the face; two shoulders share a short edge
	face := mix(restFace, shoulderShare, flight)
	edge := func(cut, across, down float64) float64 {
		return math.Max(0, math.Min(cut*mix(restEdge, shoulderShare, flight), math.Min(across, down)/2))
	}
	e := Corners{edge(c.TL, x1-x0, yl1-yl0), edge(c.TR, x1-x0, y1-y0), edge(c.BR, xb1-xb0, y1-y0), edge(c.BL, xb1-xb0, yl1-yl0)}
	f := Corners{c.TL * face, c.TR * face, c.BR * face, c.BL * face}
	// a shoulder's handle never reaches past the middle of its edge
	along := func(from, step, toward float64) float64 {
		if step >= 0 {
			return math.Min(from+step, toward)
		}
		return math.Max(from+step, toward)
	}
	return p.move(x0+e.TL, top).
		cubic(along(x0, 3*e.TL, mx), top, mx-(mx-x0)*tangentShare, top-b.Top, mx, top-b.Top).
		cubic(mx+(x1-mx)*tangentShare, top-b.Top, along(x1, -3*e.TR, mx), top, x1-e.TR, top).
		quad(x1, top, x1+f.TR, top+f.TR).
		line(right-f.TR, y0-f.TR).
		quad(right, y0, right, y0+e.TR).
		cubic(right, along(y0, 3*e.TR, my), right+b.Right, my-(my-y0)*tangentShare, right+b.Right, my).
		cubic(right+b.Right, my+(y1-my)*tangentShare, right, along(y1, -3*e.BR, my), right, y1-e.BR).
		quad(right, y1, right-f.BR, y1+f.BR).
		line(xb1+f.BR, bottom-f.BR).
		quad(xb1, bottom, xb1-e.BR, bottom).
		cubic(along(xb1, -3*e.BR, mx), bottom, mx+(xb1-mx)*tangentShare, bottom+b.Bottom, mx, bottom+b.Bottom).
		cubic(mx-(mx-xb0)*tangentShare, bottom+b.Bottom, along(xb0, 3*e.BL, mx), bottom, xb0+e.BL, bottom).
		quad(xb0, bottom, xb0-f.BL, bottom-f.BL).
		line(left+f.BL, yl1+f.BL).
		quad(left, yl1, left, yl1-e.BL).
		cubic(left, along(yl1, -3*e.BL, my), left-b.Left, my+(yl1-my)*tangentShare, left-b.Left, my).
		cubic(left-b.Left, my-(my-yl0)*tangentShare, left, along(yl0, 3*e.TL, my), left, yl0+e.TL).
		quad(left, yl0, left+f.TL, yl0-f.TL).
		line(x0-f.TL, top+f.TL).
		quad(x0, top, x0+e.TL, top).
		close()
}

// Cut is the cut box at rest: Outline with nothing bowed, in lines and one curve a turn. A cut
// may be as long as the shorter side, for a shape cut on some of its corners only.
func Cut(box Box, cuts Corners) Path {
	limit := math.Max(0, math.Min(box.Width(), box.Height()))
	p := &builder{}
	// the corners clockwise from the north west: where each stands, and the way in and out
	type corner struct{ x, y, inX, inY, outX, outY, cut, before, after float64 }
	tl, tr, br, bl := clamp(cuts.TL, 0, limit), clamp(cuts.TR, 0, limit), clamp(cuts.BR, 0, limit), clamp(cuts.BL, 0, limit)
	top, right, bottom, left := box.Width()-tl-tr, box.Height()-tr-br, box.Width()-br-bl, box.Height()-bl-tl
	for index, c := range [4]corner{
		{box.Left, box.Top, 0, -1, 1, 0, tl, left, top},
		{box.Right, box.Top, 1, 0, 0, 1, tr, top, right},
		{box.Right, box.Bottom, 0, 1, -1, 0, br, right, bottom},
		{box.Left, box.Bottom, -1, 0, 0, -1, bl, bottom, left},
	} {
		// a and b are the cut's two ends, e and f the shoulders along the edge and into the face
		ax, ay, bx, by := c.x-c.inX*c.cut, c.y-c.inY*c.cut, c.x+c.outX*c.cut, c.y+c.outY*c.cut
		e := math.Max(0, math.Min(c.cut*restEdge, math.Min(c.before, c.after)/2))
		f := c.cut * restFace
		start := p.line
		if index == 0 {
			start = p.move
		}
		start(ax-c.inX*e, ay-c.inY*e)
		if c.cut <= 0 {
			continue
		}
		dx, dy := c.inX+c.outX, c.inY+c.outY
		p.quad(ax, ay, ax+dx*f, ay+dy*f).line(bx-dx*f, by-dy*f).quad(bx, by, bx+c.outX*e, by+c.outY*e)
	}
	return p.close()
}

// Inset shrinks box by width and shortens each cut so a stroke's band stays even around the
// chamfer, as a cut plane's stroke does.
func Inset(box Box, cuts Corners, width float64, round bool) (Box, Corners) {
	shrink := width * (2 - math.Sqrt2)
	if round {
		shrink = width
	}
	return Box{box.Left + width, box.Top + width, box.Right - width, box.Bottom - width},
		Corners{math.Max(0, cuts.TL-shrink), math.Max(0, cuts.TR-shrink), math.Max(0, cuts.BR-shrink), math.Max(0, cuts.BL-shrink)}
}

// Face is a plane's box and cut.
type Face struct {
	Box
	Cut float64
}

// Morphed is the anchored morph's silhouette at one moment.
type Morphed struct {
	Box
	Cut, Bow, Soften float64
}

// Morph is the face between the opener (m 0) and the card (m 1) at eased progress m: edges
// bow most at mid-flight and the shoulders soften.
func Morph(from, to Face, m, bow float64) Morphed {
	soften := 4 * m * (1 - m)
	return Morphed{
		Box: Box{
			Left:   mix(from.Left, to.Left, m),
			Top:    mix(from.Top, to.Top, m),
			Right:  mix(from.Right, to.Right, m),
			Bottom: mix(from.Bottom, to.Bottom, m),
		},
		Cut:    mix(from.Cut, to.Cut, m) * (1 - 0.6*soften),
		Bow:    bow * soften,
		Soften: soften,
	}
}

// Revealed is how much of a card's part starting at start shows at eased progress m.
func Revealed(m, start float64) float64 { return clamp((m-start)/0.2, 0, 1) }

// OpenerShown is how much of the opener's own picture is left at eased progress m.
func OpenerShown(m float64) float64 { return 1 - clamp(m*4.75, 0, 1) }

// BendAt is the bow's sign at eased progress of a move toward direction: a reversal keeps its
// bow for a moment before it curls the other way.
func BendAt(eased, fromBend, direction float64) float64 {
	if fromBend == direction || eased >= 0.24 {
		return direction
	}
	return mix(fromBend, direction, eased/0.24)
}

func bowOf(reveal, bend float64) float64 { return 4 * reveal * (1 - reveal) * bend }

// Side is the side a drawer docks to.
type Side uint8

// The sides a drawer docks to.
const (
	SideRight Side = iota
	SideLeft
)

// Drawer is a docked drawer w by h at reveal r and bend b; the seam stays straight.
func Drawer(w, h, r, b, cut, crest float64, side Side) Path {
	bow := bowOf(r, b)
	c := math.Min(cut, 0.5*math.Min(w, h)*r)
	lip := w * (1 - r)
	run := lip + c
	// the closing arc runs into the cut; at rest these are the outline's own shoulders
	curl := math.Max(0, -bow)
	e, f := c*mix(restEdge, 0.72, curl), c*mix(restFace, 0.72, curl)
	turn, face := c*restEdge, c*restFace
	crestX := clamp(lip-crest*bow, 0, w-0.24*w*r)
	near := c + e
	far := h - near
	tangent := h/2 - 0.52*(h/2-near)
	p := &builder{}
	if side == SideLeft {
		p.mapping = func(x, y float64) (float64, float64) { return w - x, y }
	}
	return p.move(run+turn, 0).line(w, 0).line(w, h).line(run+turn, h).
		quad(run, h, run-face, h-face).
		line(lip+f, h-c+f).
		quad(lip, h-c, lip, far).
		cubic(lip, h-tangent, crestX, h-tangent, crestX, h/2).
		cubic(crestX, tangent, lip, tangent, lip, near).
		quad(lip, c, lip+f, c-f).
		line(run-face, face).
		quad(run, 0, run+turn, 0).
		close()
}

// DrawerShown is how wide the drawer's content shows at reveal r and bend b.
func DrawerShown(w, r, b, crest float64) float64 {
	bow := bowOf(r, b)
	lip := w * (1 - r)
	return w - math.Max(lip, clamp(lip-crest*bow, 0, w))
}

// Edge is the free edge of a dropdown, the side of its trigger it unfolds toward.
type Edge uint8

// The free edges.
const (
	EdgeBottom Edge = iota
	EdgeTop
	EdgeRight
	EdgeLeft
)

// Dropdown is a surface w by h unfolding from its trigger edge at reveal r and bend b; the
// edge at the trigger stays still.
func Dropdown(w, h, r, b, cut, crest float64, edge Edge) Path {
	vertical := edge == EdgeBottom || edge == EdgeTop
	span, length := h, w
	if vertical {
		span, length = w, h
	}
	bow := bowOf(r, b)
	c := cut * r
	side := 0.19 * span * (1 - r) * (1 - r)
	across := span - side
	reach := length * r
	crestAt := clamp(reach+crest*bow, reach*0.24, length)
	curl := math.Max(0, -bow)
	e, f := c*mix(restEdge, 0.72, curl), c*mix(restFace, 0.72, curl)
	turn, face := c*restEdge, c*restFace
	near := side + c + e
	far := span - near
	tangent := span/2 - 0.52*(span/2-near)
	p := &builder{}
	switch edge {
	case EdgeTop:
		p.mapping = func(x, y float64) (float64, float64) { return x, h - y }
	case EdgeRight:
		p.mapping = func(x, y float64) (float64, float64) { return y, x }
	case EdgeLeft:
		p.mapping = func(x, y float64) (float64, float64) { return w - y, x }
	}
	return p.move(side+c+turn, 0).line(across-c-turn, 0).quad(across-c, 0, across-c+face, face).
		line(across-face, c-face).quad(across, c, across, c+turn).
		line(across, math.Max(c+turn, reach-c-turn)).quad(across, reach-c, across-face, reach-c+face).
		line(across-c+f, reach-f).
		quad(across-c, reach, far, reach).
		cubic(span-tangent, reach, span-tangent, crestAt, span/2, crestAt).
		cubic(tangent, crestAt, tangent, reach, near, reach).
		quad(side+c, reach, side+c-f, reach-f).
		line(side+face, reach-c+face).quad(side, reach-c, side, math.Max(c+turn, reach-c-turn)).
		line(side, c+turn).quad(side, c, side+face, c-face).
		line(side+c-face, face).quad(side+c, 0, side+c+turn, 0).
		close()
}

// DropdownShown is how far along its length the dropdown's content shows.
func DropdownShown(length, r, b, crest float64) float64 {
	reach := length * r
	return math.Max(0, math.Min(reach, clamp(reach+crest*bowOf(r, b), reach*0.24, length)))
}

// Swell is a placard w by h whose top edge stands hidden (0..1) of the height up from the
// foot, bowed by bow, a share of the height.
func Swell(w, h, cut, hidden, bow float64) Path {
	c := clamp(cut, 0, math.Min(w, h)/2)
	y := clamp(hidden, 0, 1) * h
	p := &builder{}
	e, f := c*restEdge, c*restFace
	// the top turns come in with the last of the rise
	k := 1 - y/math.Max(c, 0.001)
	te, tf := e*k, f*k
	if y >= c {
		p.move(0, y).quad(w/2, y-bow*h, w, y)
	} else {
		p.move(c-y+te, y).quad(w/2, y-bow*h, w-(c-y)-te, y).
			quad(w-(c-y), y, w-(c-y)+tf, y+tf).line(w-tf, c-tf).quad(w, c, w, c+te)
	}
	p.line(w, h-c-e).quad(w, h-c, w-f, h-c+f).line(w-c+f, h-f).quad(w-c, h, w-c-e, h).
		line(c+e, h).quad(c, h, c-f, h-f).line(f, h-c+f).quad(0, h-c, 0, h-c-e)
	if y < c {
		p.line(0, c+te).quad(0, c, tf, c-tf).line(c-y-tf, y+tf).quad(c-y, y, c-y+te, y)
	}
	return p.close()
}

// SwellStep is a placard's swell at one moment: how much is still hidden, the bow as a share
// of the swell ratio, and how far below its place it stands.
type SwellStep struct{ Hidden, Bow, Rise float64 }

// SwellIn is the placard's entrance at linear time t, on the keyframes 0, .45, .72 and 1.
func SwellIn(t, rise, overshoot float64) SwellStep {
	shown, bow, lift := 1.0, 0.0, 0.0
	if t < 0.72 {
		shown = chisel(t / 0.72)
		lift = mix(rise, -overshoot, chisel(t/0.72))
	} else {
		lift = mix(-overshoot, 0, chisel((t-0.72)/0.28))
	}
	if t < 0.45 {
		bow = chisel(t / 0.45)
	} else {
		bow = 1 - chisel((t-0.45)/0.55)
	}
	return SwellStep{Hidden: 1 - shown, Bow: bow, Rise: lift}
}

// SwellOut is the placard's exit at linear time t: it curls in while it sinks to its foot.
func SwellOut(t, rise float64) SwellStep {
	eased := closing(t)
	return SwellStep{Hidden: eased, Bow: -4 * eased * (1 - eased), Rise: rise * eased}
}

// Span is a selection plane along its axis: where it starts and ends, the share of its cross
// length it keeps, and how liquid it looks.
type Span struct{ Start, End, Cross, Liquid float64 }

type glideFrame struct {
	offset, a, b, cross, liquid float64
	ease                        func(float64) float64
}

var glideEases = [4]func(float64) float64{
	Bezier(0.24, 0, 0.3, 1), Bezier(0.36, 0.03, 0.33, 1), Bezier(0.15, 0.72, 0.34, 1), Bezier(0.22, 0, 0.36, 1),
}

// glideFrames is the glide's keyframes; `from` is what is painted now, `to` is read live so a
// place that moves is still met
func glideFrames(from, to Span) []glideFrame {
	distance := to.Start - from.Start
	travel := math.Abs(distance)
	if travel < 1 {
		return []glideFrame{
			{offset: 0, a: from.Start, b: from.End, cross: from.Cross, liquid: from.Liquid},
			{offset: 1, a: to.Start, b: to.End, cross: 1, liquid: 0},
		}
	}
	sign := -1.0
	lead, tail, landing, trailing := from.Start, from.End, to.Start, to.End
	if distance > 0 {
		sign = 1
		lead, tail, landing, trailing = from.End, from.Start, to.End, to.Start
	}
	return []glideFrame{
		{offset: 0, a: lead, b: tail, cross: from.Cross, liquid: from.Liquid, ease: glideEases[0]},
		{offset: 0.28, a: lead + (landing-lead)*math.Min(0.82, 48/travel), b: tail + 2*sign, cross: 0.95, liquid: 1, ease: glideEases[1]},
		{offset: 0.62, a: landing, b: trailing - sign*math.Min(24, travel*0.45), cross: 0.97, liquid: 0.68, ease: glideEases[2]},
		{offset: 0.84, a: landing, b: trailing + sign*5, cross: 1, liquid: 0.22, ease: glideEases[3]},
		{offset: 1, a: landing, b: trailing, cross: 1, liquid: 0},
	}
}

// GlideAt is a selection gliding from what is painted (from) to its place (to, of which Start
// and End are read) at linear time t: the front pulls loose and lands first, the tail catches
// up and compresses once.
func GlideAt(from, to Span, t float64) Span {
	frames := glideFrames(from, to)
	at := clamp(t, 0, 1)
	i := 0
	for i < len(frames)-2 && at > frames[i+1].offset {
		i++
	}
	a, b := frames[i], frames[i+1]
	local := (at - a.offset) / (b.offset - a.offset)
	e := local
	if a.ease != nil {
		e = a.ease(local)
	}
	first, second := mix(a.a, b.a, e), mix(a.b, b.b, e)
	return Span{
		Start:  math.Min(first, second),
		End:    math.Max(first, second),
		Cross:  mix(a.cross, b.cross, e),
		Liquid: mix(a.liquid, b.liquid, e),
	}
}

// GlideDuration is how long a glide over distance takes: base, plus .7 ms a unit, up to longest.
func GlideDuration(distance float64, base, longest time.Duration) time.Duration {
	return min(longest, base+time.Duration(math.Abs(distance)*0.7*float64(time.Millisecond)))
}

// Look is how a moving selection draws: drawn in by Inset across its axis, its cut, its bow
// and its softened shoulders.
type Look struct{ Inset, Cut, Bow, Soften float64 }

// LiquidLook is a selection's look at liquid 0..1; at 0 it is the plain mark.
func LiquidLook(liquid, crossLength, cut, inset, bow float64) Look {
	amount := clamp(liquid, 0, 1)
	return Look{
		Inset:  math.Min(inset, crossLength*0.12) * amount,
		Cut:    cut * (1 - 0.5*amount),
		Bow:    bow * amount,
		Soften: amount,
	}
}

// Wake is a slider band w by h, track thick, whose crest stands at wakeX (0..1) with energy
// (0..1), swelling behind the way the value went (direction 1 or -1).
func Wake(w, h, track, wakeX, energy float64, direction int, reach, swell float64, round bool) Path {
	mid, half := h/2, track/2
	top, bottom := mid-half, mid+half
	end := math.Max(0, math.Min(half-1, w/2))
	if round {
		end = math.Max(0, math.Min(half, w/2))
	}
	p := (&builder{}).move(end, top)
	swelling := energy > 0
	var crestX, from, to, a, b float64
	up, down := top, bottom
	if swelling {
		pad := math.Min(10, w/4)
		crestX = clamp(pad+wakeX*(w-2*pad), 0, w)
		behind := math.Min(reach, w*0.38)
		ahead := behind * 0.42
		back, forth := ahead, behind
		if direction > 0 {
			back, forth = behind, ahead
		}
		from = math.Max(0, crestX-back)
		to = math.Min(w, crestX+forth)
		a = (from + crestX) / 2
		b = (to + crestX) / 2
		up = top - swell*energy
		down = bottom + swell*energy
		p.line(math.Max(end, from), top).
			cubic(math.Max(end, a), top, crestX, up, crestX, up).
			cubic(crestX, up, b, top, math.Min(w-end, to), top)
	}
	p.line(w-end, top)
	if round {
		p.cubic(w-end+roundHandle*end, top, w, mid-roundHandle*end, w, mid).
			cubic(w, mid+roundHandle*end, w-end+roundHandle*end, bottom, w-end, bottom)
	} else {
		p.line(w, mid-1).line(w, mid+1).line(w-end, bottom)
	}
	if swelling {
		p.line(math.Min(w-end, to), bottom).
			cubic(b, bottom, crestX, down, crestX, down).
			cubic(crestX, down, a, bottom, math.Max(end, from), bottom)
	}
	p.line(end, bottom)
	if round {
		p.cubic(end-roundHandle*end, bottom, 0, mid+roundHandle*end, 0, mid).
			cubic(0, mid-roundHandle*end, end-roundHandle*end, top, end, top)
	} else {
		p.line(0, mid+1).line(0, mid-1)
	}
	return p.close()
}

// WakeState is the wake's crest (0..1) and its energy.
type WakeState struct {
	X, Energy float64
	Resting   bool
}

// WakeStep moves the crest toward target and lets the energy die away over dt; it is time
// based, so the wake settles alike at any refresh rate.
func WakeStep(state WakeState, target float64, dt, follow, settle time.Duration) WakeState {
	crest := state.X + (target-state.X)*(1-math.Exp(-float64(dt)/float64(follow)))
	energy := state.Energy * math.Exp(-float64(dt)/float64(settle))
	resting := energy < 0.008 && math.Abs(crest-target) < 0.001
	if resting {
		return WakeState{X: target, Energy: 0, Resting: true}
	}
	return WakeState{X: crest, Energy: energy}
}

// Blade is a progress blade width by height whose front shoulders pull in by flex 0..1; a
// round design gets half circles and no flex.
func Blade(width, height, flex float64, round bool) Path {
	mid := height / 2
	if round {
		r := math.Max(0, math.Min(mid, width/2))
		return (&builder{}).move(r, 0).line(width-r, 0).
			cubic(width-r+roundHandle*r, 0, width, mid-roundHandle*r, width, mid).
			cubic(width, mid+roundHandle*r, width-r+roundHandle*r, height, width-r, height).
			line(r, height).
			cubic(r-roundHandle*r, height, 0, mid+roundHandle*r, 0, mid).
			cubic(0, mid-roundHandle*r, r-roundHandle*r, 0, r, 0).
			close()
	}
	endHalf := height * 0.1
	depth := mid - endHalf
	cut := math.Max(0, math.Min(depth, width/2))
	shoulder := width - cut
	waist := math.Max(cut, shoulder-1.5*height*flex)
	sag := 0.25 * height * flex
	return (&builder{}).move(0, mid-endHalf).line(cut, 0).line(waist, 0).
		quad(shoulder, sag, shoulder, 0).
		line(width, mid-endHalf).line(width, mid+endHalf).line(shoulder, height).
		quad(shoulder, height-sag, waist, height).
		line(cut, height).line(0, mid+endHalf).
		close()
}

// BladeAt is the blade moving from one value to another at linear time t: it eases out, so it
// never passes the value, and its shoulders flex once.
func BladeAt(from, to, t float64) (value, flex float64) {
	at := clamp(t, 0, 1)
	return mix(from, to, 1-math.Pow(1-at, 3)), math.Sin(math.Pi * at)
}

type sealFrame struct {
	offset, turn float64
	points       [16]float64
}

type lobeFrame struct{ offset, turn, sx, sy float64 }

// shares of the box, from the study's keyframes
var sealFrames = [4]sealFrame{
	{0, 0, [16]float64{0.2, 0, 0.8, 0, 1, 0.2, 1, 0.8, 0.8, 1, 0.2, 1, 0, 0.8, 0, 0.2}},
	{0.34, 45, [16]float64{0.42, 0.03, 0.78, 0.07, 0.95, 0.42, 0.97, 0.78, 0.58, 0.97, 0.22, 0.93, 0.05, 0.58, 0.03, 0.22}},
	{0.68, 135, [16]float64{0.12, 0.09, 0.69, 0, 1, 0.27, 0.91, 0.6, 0.86, 0.91, 0.31, 1, 0, 0.73, 0.09, 0.4}},
	{1, 180, [16]float64{0.2, 0, 0.8, 0, 1, 0.2, 1, 0.8, 0.8, 1, 0.2, 1, 0, 0.8, 0, 0.2}},
}

var lobeFrames = [4]lobeFrame{
	{0, 0, 1, 1},
	{0.36, 80, 0.8, 1.45},
	{0.7, 135, 1.3, 0.88},
	{1, 180, 1, 1},
}

func framed(offsets []float64, t float64, ease func(float64) float64) (int, float64) {
	at := clamp(t, 0, 1)
	i := 0
	for i < len(offsets)-2 && at > offsets[i+1] {
		i++
	}
	return i, ease((at - offsets[i]) / (offsets[i+1] - offsets[i]))
}

// Seal is the waiting seal at phase t of one loop, size wide: Turn (degrees) turns the whole
// box about its centre, Outline is the chamfered seal and Lobe the shape wrapping inside it.
type Seal struct {
	Turn    float64
	Outline Path
	Lobe    Path
}

// SealAt is the turning seal at phase t (0..1, one loop) for a box size wide.
func SealAt(t, size float64) Seal {
	i, e := framed([]float64{sealFrames[0].offset, sealFrames[1].offset, sealFrames[2].offset, sealFrames[3].offset}, t, chisel)
	a, b := sealFrames[i], sealFrames[i+1]
	corners := make([]Point, 0, 8)
	for k := 0; k < 16; k += 2 {
		corners = append(corners, Point{mix(a.points[k], b.points[k], e) * size, mix(a.points[k+1], b.points[k+1], e) * size})
	}
	j, le := framed([]float64{lobeFrames[0].offset, lobeFrames[1].offset, lobeFrames[2].offset, lobeFrames[3].offset}, t, easeInOut)
	la, lb := lobeFrames[j], lobeFrames[j+1]
	turn := mix(la.turn, lb.turn, le) * math.Pi / 180
	sx, sy := mix(la.sx, lb.sx, le), mix(la.sy, lb.sy, le)
	centre, rx, ry := size/2, 0.6*size*sx, 0.38*size*sy
	lobe := make([]Point, 0, 40)
	for k := range 40 {
		angle := float64(k) / 40 * 2 * math.Pi
		ex, ey := math.Cos(angle)*rx, math.Sin(angle)*ry
		lobe = append(lobe, Point{centre + ex*math.Cos(turn) - ey*math.Sin(turn), centre + ex*math.Sin(turn) + ey*math.Cos(turn)})
	}
	return Seal{Turn: mix(a.turn, b.turn, e), Outline: polygon(corners), Lobe: polygon(clipped(corners, lobe))}
}

// StillSeal is the seal for reduced motion and for work that has ended.
func StillSeal(size float64) Seal {
	inside := size * 0.225
	small := size - 2*inside
	points := sealFrames[0].points
	corners := make([]Point, 0, 8)
	inner := make([]Point, 0, 8)
	for k := 0; k < 16; k += 2 {
		corners = append(corners, Point{points[k] * size, points[k+1] * size})
		inner = append(inner, Point{inside + points[k]*small, inside + points[k+1]*small})
	}
	return Seal{Outline: polygon(corners), Lobe: polygon(inner)}
}

func polygon(points []Point) Path {
	if len(points) < 3 {
		return nil
	}
	p := (&builder{}).move(points[0].X, points[0].Y)
	for _, point := range points[1:] {
		p.line(point.X, point.Y)
	}
	return p.close()
}

// clipped is Sutherland-Hodgman: the subject may be concave, the clip must be convex
func clipped(subject, convex []Point) []Point {
	output := subject
	area := signedArea(convex)
	for i := 0; i < len(convex) && len(output) > 0; i++ {
		a, b := convex[i], convex[(i+1)%len(convex)]
		inside := func(q Point) bool {
			return ((b.X-a.X)*(q.Y-a.Y)-(b.Y-a.Y)*(q.X-a.X))*area >= 0
		}
		cross := func(p, q Point) Point {
			dx, dy := q.X-p.X, q.Y-p.Y
			ex, ey := b.X-a.X, b.Y-a.Y
			denominator := dx*ey - dy*ex
			s := 0.0
			if denominator != 0 {
				s = ((a.X-p.X)*ey - (a.Y-p.Y)*ex) / denominator
			}
			return Point{p.X + dx*s, p.Y + dy*s}
		}
		input := output
		output = nil
		for j := range input {
			current, previous := input[j], input[(j+len(input)-1)%len(input)]
			if inside(current) {
				if !inside(previous) {
					output = append(output, cross(previous, current))
				}
				output = append(output, current)
			} else if inside(previous) {
				output = append(output, cross(previous, current))
			}
		}
	}
	return output
}

func signedArea(points []Point) float64 {
	sum := 0.0
	for i := range points {
		a, b := points[i], points[(i+1)%len(points)]
		sum += a.X*b.Y - b.X*a.Y
	}
	return sum / 2
}
