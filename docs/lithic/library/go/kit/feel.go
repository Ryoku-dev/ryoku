package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// sized draws content at factor of its size about the middle of size.
func sized(gtx layout.Context, size image.Point, factor float32, content func()) {
	if factor != 1 {
		middle := layout.FPt(size).Mul(.5)
		defer op.Affine(f32.AffineId().Scale(middle, f32.Pt(factor, factor))).Push(gtx.Ops).Pop()
	}
	content()
}

// iconFactor is how large a button's icon stands: it comes forward under the pointer and gives
// under a press.
func iconFactor(gtx layout.Context, th *theme.Theme, r *ride, hovered, pressed bool) float32 {
	size, target := &th.Spec().Size, float32(1)
	switch {
	case !gtx.Enabled():
	case pressed:
		target = size.IconPressRatio
	case hovered:
		target = size.IconHoverRatio
	}
	return r.to(gtx, th, target, th.Spec().Spring.Mark, th.Motion.Select)
}

// Lift is Lift.qml: a tile that lifts off its sheet under the pointer with a glow under it, and
// presses in. It holds still in a style that sets no lift.
type Lift struct {
	hover, press, zoom ride
}

// Layout draws content on the tile. glow is the picture's own colour, or transparent for none;
// a picture in content draws itself at zoom.
func (l *Lift) Layout(gtx layout.Context, th *theme.Theme, hovered, pressed bool, glow color.NRGBA, content func(gtx layout.Context, zoom float32) layout.Dimensions) layout.Dimensions {
	size, spring := &th.Spec().Size, th.Spec().Spring
	up, zoomed, held := float32(0), float32(1), float32(1)
	if hovered {
		up, zoomed = 1, size.PictureZoomRatio
	}
	if pressed {
		up, held = 0, size.CardPressRatio
	}
	up = l.hover.to(gtx, th, up, spring.Mark, th.Motion.Select)
	held = l.press.to(gtx, th, held, spring.Move, th.Motion.Press)
	zoomed = l.zoom.to(gtx, th, zoomed, spring.Move, th.Spec().Motion.PictureZoom)

	record := op.Record(gtx.Ops)
	dims := content(gtx, zoomed)
	call := record.Stop()
	if size.Lift > 0 && glow.A > 0 && up > 0 {
		w, h := float32(dims.Size.X), float32(dims.Size.Y)
		glowed := image.Rect(int(w*.03), int(h*.18), int(w*.97), int(h)+dp(gtx, 10))
		glowUnder(gtx, th, glowed, 15*pxPerDp(gtx), palette.WithAlpha(glow, .62*min(up, 1)))
	}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(0, -size.Lift*pxPerDp(gtx)*up))).Push(gtx.Ops).Pop()
	sized(gtx, dims.Size, held, func() { call.Add(gtx.Ops) })
	return dims
}

// glowUnder is a soft plane of ink: Gio has no blur, so it is a few planes that grow and thin.
func glowUnder(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, blur float32, ink color.NRGBA) {
	const layers = 10
	share := palette.WithAlpha(ink, float32(ink.A)/255/layers*1.6)
	for layer := range layers {
		plane := bounds.Inset(-int(blur * (1 - 2*float32(layer)/(layers-1))))
		if !plane.Empty() {
			fillPart(gtx, th, plane, even(min(blur, halfSide(plane))), share)
		}
	}
}

// EdgeLight is EdgeLight.qml: a cut outline lit in the accent around the pointer, brightest
// under it and gone at the style's reach. It asks for a frame only when the pointer moves.
type EdgeLight struct {
	over bool
	at   f32.Point
	on   ride
}

// Layout lights the outline of bounds, cut by corner at every corner. Draw it after the plane.
func (e *EdgeLight) Layout(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, corner float32) {
	cut, line := int(partCorner(gtx, th, corner, bounds)+.5), max(1, dp(gtx, tokens.SizeEdgeLightLine))
	e.along(gtx, th, bounds, cutReach(cut)+float32(line), func() clip.Op {
		inner := insetCut(cut, line)
		var path clip.Path
		path.Begin(gtx.Ops)
		appendSpatial(&path, cutOutline(bounds, cut, cut, cut, cut), f32.Point{}, false)
		appendSpatial(&path, cutOutline(bounds.Inset(line), inner, inner, inner, inner), f32.Point{}, true)
		return clip.Outline{Path: path.End()}.Op()
	})
}

// Along lights an outline of the app's own drawing inside bounds, for a plane that is not a
// plain cut rectangle.
func (e *EdgeLight) Along(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, outline func() clip.Op) {
	e.along(gtx, th, bounds, halfSide(bounds), outline)
}

// along is Along for an outline that runs no deeper than depth pixels inside bounds.
func (e *EdgeLight) along(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, depth float32, outline func() clip.Op) {
	spec := th.Spec()
	if spec.Size.EdgeLight <= 0 || bounds.Empty() {
		return
	}
	reach := spec.Size.EdgeLight * pxPerDp(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: e, Kinds: pointer.Enter | pointer.Move | pointer.Drag | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if ev, ok := ev.(pointer.Event); ok {
			e.over = ev.Kind != pointer.Leave && ev.Kind != pointer.Cancel
			if e.over {
				e.at = ev.Position
			}
		}
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	near := clip.Rect(bounds.Inset(-int(reach))).Push(gtx.Ops)
	event.Op(gtx.Ops, e)
	near.Pop()
	pass.Pop()

	target := float32(0)
	if e.over {
		target = 1
	}
	on := e.on.to(gtx, th, target, design.Spring{}, th.Motion.HoverIn)
	// from the middle of a large pane no light reaches the line, and its masks are not free
	inside := min(e.at.X-float32(bounds.Min.X), float32(bounds.Max.X)-e.at.X, e.at.Y-float32(bounds.Min.Y), float32(bounds.Max.Y)-e.at.Y)
	if on <= 0 || inside > reach+depth {
		return
	}
	defer outline().Push(gtx.Ops).Pop()
	// Gio has no radial fade: even discs that shrink add up to one
	const discs = 16
	ink := palette.WithAlpha(th.R.Sel, .85*min(on, 1)/discs*1.6)
	for disc := range discs {
		r := reach * float32(discs-disc) / discs
		area := image.Rect(int(e.at.X-r), int(e.at.Y-r), int(e.at.X+r), int(e.at.Y+r))
		paint.FillShape(gtx.Ops, ink, clip.Ellipse(area).Op(gtx.Ops))
	}
}
