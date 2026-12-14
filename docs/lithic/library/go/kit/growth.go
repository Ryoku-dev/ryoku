package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

// growth is how a layer style opens what hangs on an anchor: it fades in while it grows from
// the corner that meets the anchor, and goes out faster than it came.
type growth struct {
	scale, fade anim.Tween
}

func (g *growth) turn(gtx layout.Context, spec *design.Spec, open bool) {
	motion, to := &spec.Motion, float32(0)
	g.fade.Duration, g.fade.Curve = motion.MenuOut, motion.CurveTint
	g.scale.Duration, g.scale.Curve = motion.MenuOut, motion.CurveTint
	if open {
		to = 1
		g.scale.Duration, g.scale.Curve = motion.MenuIn, motion.CurveMark
	}
	// the first run starts closed
	if open && g.fade.Value(gtx) == 0 {
		g.fade.Set(gtx, 0)
		g.scale.Set(gtx, 0)
	}
	g.fade.Set(gtx, to)
	g.scale.Set(gtx, to)
}

func (g *growth) snap(gtx layout.Context) {
	g.fade.Duration, g.scale.Duration = 0, 0
	g.fade.Set(gtx, 1)
	g.scale.Set(gtx, 1)
}

// step reports whether it is still on its way
func (g *growth) step(gtx layout.Context) bool {
	moving := g.fade.Moving(gtx) || g.scale.Moving(gtx)
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
	return moving
}

func (g *growth) draw(gtx layout.Context, spec *design.Spec, size image.Point, above bool, content op.CallOp) {
	from := f32.Point{}
	if above {
		from.Y = float32(size.Y)
	}
	scale := lerp32(spec.Size.OpenScaleRatio, 1, g.scale.Value(gtx))
	if anim.Reduced() {
		scale = 1
	}
	defer op.Affine(f32.Affine2D{}.Scale(from, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, min(max(g.fade.Value(gtx), 0), 1)).Pop()
	content.Add(gtx.Ops)
}
