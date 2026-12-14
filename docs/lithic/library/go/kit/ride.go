package kit

import (
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// ride is Spring.qml: a value that goes to its target on the style's spring, keeping its speed
// when the target changes, or over a duration on the mark curve where the style has no spring.
type ride struct {
	spring anim.Spring
	tween  anim.Tween
}

func (r *ride) to(gtx layout.Context, th *theme.Theme, target float32, spring design.Spring, duration time.Duration) float32 {
	r.spring.Damping, r.spring.Stiffness, r.spring.Rest = spring.Damping, spring.Stiffness, .002
	r.tween.Curve, r.tween.Duration = th.Spec().Motion.CurveMark, duration
	// both follow the target, so a live change of style carries on from it
	r.spring.Set(target)
	r.tween.Set(gtx, target)
	if spring.Stiffness > 0 {
		return r.spring.Value(gtx)
	}
	r.spring.Snap(target)
	return r.tween.Value(gtx)
}
