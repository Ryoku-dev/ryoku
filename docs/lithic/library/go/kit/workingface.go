package kit

import (
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

const (
	// below this size the loading shapes cannot be told apart, and a ring stands in
	workingShapesFrom = 38
	ringLoop          = 6 * time.Second
	shapeMorph        = 426 * time.Millisecond
	shapeStep         = 650 * time.Millisecond
	shapeTurn         = 4666 * time.Millisecond
	// the shape is 38 inside a 48 box
	shapeScale = 38. / 48
)

// loopAt is how far now is through a loop of this length, 0 to 1.
func loopAt(now time.Time, length time.Duration) float32 {
	return float32(now.UnixNano()%int64(length)) / float32(length)
}

// workingRing turns four times in six seconds while its arc opens and closes; still, it is
// three quarters of a circle.
func workingRing(gtx layout.Context, th *theme.Theme, pixels float32, ink color.NRGBA, turning bool) {
	scale := pxPerDp(gtx)
	stroke := max(1.5*scale, min(th.Spec().Size.WorkingStroke*scale, pixels/8))
	turn, arc := float32(0), float32(.75)
	if turning {
		phase := loopAt(gtx.Now, ringLoop)
		turn = phase * 4
		half := phase * 2
		if half <= 1 {
			arc = .1 + .77*anim.EaseChisel(half)
		} else {
			arc = .87 - .77*anim.EaseChisel(half-1)
		}
	}
	sweep := float64(arc) * 2 * math.Pi
	radius := (pixels - stroke) / 2
	centre := f32.Pt(pixels/2, pixels/2)
	point := func(angle float64, r float32) f32.Point {
		angle += float64(turn)*2*math.Pi - math.Pi/2
		return centre.Add(f32.Pt(r*float32(math.Cos(angle)), r*float32(math.Sin(angle))))
	}
	// the band is one outline with round ends, so its ends never show through a clear ink
	const steps = 64
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(point(0, radius+stroke/2))
	for i := 1; i <= steps; i++ {
		path.LineTo(point(sweep*float64(i)/steps, radius+stroke/2))
	}
	ringCap(&path, point(sweep, radius), stroke/2, sweep+float64(turn)*2*math.Pi-math.Pi/2)
	for i := steps; i >= 0; i-- {
		path.LineTo(point(sweep*float64(i)/steps, radius-stroke/2))
	}
	ringCap(&path, point(0, radius), stroke/2, float64(turn)*2*math.Pi+math.Pi/2)
	path.Close()
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: path.End()}.Op())
}

// ringCap runs the path half round an end of the band, from this angle.
func ringCap(path *clip.Path, centre f32.Point, r float32, from float64) {
	for i := 1; i <= 8; i++ {
		angle := from + math.Pi*float64(i)/8
		path.LineTo(centre.Add(f32.Pt(r*float32(math.Cos(angle)), r*float32(math.Sin(angle)))))
	}
}

// workingShapes passes through Material's loading shapes, each reached a little past itself,
// while the whole turns.
func workingShapes(gtx layout.Context, th *theme.Theme, pixels float32, ink color.NRGBA, turning bool) {
	step, mixed, turn := 0, float32(0), float32(0)
	if turning {
		now := gtx.Now.UnixNano()
		step = int(now / int64(shapeStep) % int64(len(design.LoadingMorphs)*4))
		into := time.Duration(now % int64(shapeStep))
		mixed = anim.Bezier(th.Spec().Motion.CurveMark, min(float32(into)/float32(shapeMorph), 1))
		turn = loopAt(gtx.Now, shapeTurn)
	}
	sin, cos := math.Sincos((float64(turn) + (float64(step)+float64(mixed))/4) * 2 * math.Pi)
	size := pixels * shapeScale
	pairs := design.LoadingMorphs[step%len(design.LoadingMorphs)]
	at := func(pair [2][8]float32, i int) f32.Point {
		x := (pair[0][i] + (pair[1][i]-pair[0][i])*mixed - .5) * size
		y := (pair[0][i+1] + (pair[1][i+1]-pair[0][i+1])*mixed - .5) * size
		return f32.Pt(pixels/2+x*float32(cos)-y*float32(sin), pixels/2+x*float32(sin)+y*float32(cos))
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(at(pairs[0], 0))
	for _, pair := range pairs {
		path.CubeTo(at(pair, 2), at(pair, 4), at(pair, 6))
	}
	path.Close()
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: path.End()}.Op())
}
