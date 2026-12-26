//go:build lithicgpu

// The pictures need a headless GPU, and gpu/headless needs gioui.org/shader, which this
// module's go.mod does not require:
//
//	cp go.mod /tmp/gpu.mod; cp go.sum /tmp/gpu.sum
//	go mod edit -modfile=/tmp/gpu.mod -require=gioui.org/shader@v1.0.9
//	EGL_PLATFORM=surfaceless go test -modfile=/tmp/gpu.mod -tags 'novulkan lithicgpu' ./kit/

package kit

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

var (
	tiledGround = color.NRGBA{R: 40, G: 60, B: 90, A: 255}
	// opaque, faint up to the last faint alpha, and the alphas in between
	tiledAlphas = []uint8{255, 1, 20, abutAlpha, abutAlpha + 1, 128, 254}
)

// tiledShot renders draw over an opaque ground; a test without a GPU skips.
func tiledShot(t *testing.T, w *headless.Window, size image.Point, draw func(ops *op.Ops)) *image.RGBA {
	t.Helper()
	var ops op.Ops
	paint.Fill(&ops, tiledGround)
	draw(&ops)
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(image.Rectangle{Max: size})
	if err := w.Screenshot(picture); err != nil {
		t.Fatal(err)
	}
	return picture
}

func tiledWindow(t *testing.T, size image.Point) *headless.Window {
	t.Helper()
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(w.Release)
	return w
}

// apart is how two pictures differ: the pixels more than 8/255 apart, and the longest
// unbroken line of them along a row or a column, which is what a seam is.
func apart(a, b *image.RGBA) (pixels, run, worst int) {
	width, height := a.Rect.Dx(), a.Rect.Dy()
	bad := make([]bool, width*height)
	for i := range bad {
		d := 0
		for k := range 4 {
			v := int(a.Pix[4*i+k]) - int(b.Pix[4*i+k])
			d = max(d, v, -v)
		}
		worst = max(worst, d)
		if d > 8 {
			bad[i], pixels = true, pixels+1
		}
	}
	for y := range height {
		n := 0
		for x := range width {
			if bad[y*width+x] {
				n++
				run = max(run, n)
			} else {
				n = 0
			}
		}
	}
	for x := range width {
		n := 0
		for y := range height {
			if bad[y*width+x] {
				n++
				run = max(run, n)
			} else {
				n = 0
			}
		}
	}
	return pixels, run, worst
}

type tiledPainter struct {
	name          string
	tiled, single func(ops *op.Ops, b image.Rectangle, ink color.NRGBA)
}

func tiledPainters() []tiledPainter {
	const cut, radius, width = 14, 24, 1
	round := designTheme(design.Material)
	context := func(ops *op.Ops) layout.Context {
		return layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	}
	ring := func(ops *op.Ops, b image.Rectangle, c corners, width int, ink color.NRGBA) {
		var path clip.Path
		path.Begin(ops)
		appendRoundRect(&path, float32(b.Min.X), float32(b.Min.Y), float32(b.Max.X), float32(b.Max.Y), c, false)
		inner := b.Inset(width)
		for i := range c {
			c[i] = max(0, c[i]-float32(width))
		}
		appendRoundRect(&path, float32(inner.Min.X), float32(inner.Min.Y), float32(inner.Max.X), float32(inner.Max.Y), c, true)
		paint.FillShape(ops, ink, clip.Outline{Path: path.End()}.Op())
	}
	cutRing := func(ops *op.Ops, b image.Rectangle, nw, ne, se, sw, width int, ink color.NRGBA) {
		strokeSpatial(ops, cutOutline(b, nw, ne, se, sw),
			cutOutline(b.Inset(width), insetCut(nw, width), insetCut(ne, width), insetCut(se, width), insetCut(sw, width)), f32.Point{}, ink)
	}
	painters := []tiledPainter{
		{
			name:  "cut fill",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) { FillCut(ops, b, cut, ink) },
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				paint.FillShape(ops, ink, clip.Outline{Path: CutPath(ops, b, cut, cut, cut, cut)}.Op())
			},
		},
		{
			name: "uneven cut fill",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				FillCutCorners(ops, b, 14, 0, 6, 0, ink)
			},
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				paint.FillShape(ops, ink, clip.Outline{Path: CutPath(ops, b, 14, 0, 6, 0)}.Op())
			},
		},
		{
			name:  "cut line",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) { StrokeCut(ops, b, cut, width, ink) },
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				cutRing(ops, b, cut, cut, cut, cut, width, ink)
			},
		},
		{
			name:  "wide cut line",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) { StrokeCutCorners(ops, b, 14, 0, 6, 0, 3, ink) },
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				cutRing(ops, b, 14, 0, 6, 0, 3, ink)
			},
		},
		{
			name: "round fill",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				fillPart(context(ops), round, b, even(min(radius, halfSide(b))), ink)
			},
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				c := even(min(radius, halfSide(b)))
				paint.FillShape(ops, ink, clip.Outline{Path: roundPath(ops, b, c)}.Op())
			},
		},
		{
			name: "round line",
			tiled: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				strokePart(context(ops), round, b, even(min(radius, halfSide(b))), 2, ink)
			},
			single: func(ops *op.Ops, b image.Rectangle, ink color.NRGBA) {
				ring(ops, b, even(min(radius, halfSide(b))), 2, ink)
			},
		},
	}
	return painters
}

// Above the size threshold and below it, square and very thin: on the pixel grid the pieces
// are the one path; off it they may double a few pixels at a join, never a line.
func TestTiledDrawsAsOnePath(t *testing.T) {
	sizes := []image.Point{
		{X: 600, Y: 400}, {X: 256, Y: 256}, {X: 255, Y: 257}, {X: 90, Y: 70},
		{X: 4000, Y: 17}, {X: 17, Y: 4000}, {X: 2000, Y: 40}, {X: 1700, Y: 39},
	}
	places := []struct {
		at    f32.Point
		scale float32
	}{
		{f32.Pt(8, 8), 1}, {f32.Pt(13, 21), 1},
		{f32.Pt(8.5, 8.5), 1}, {f32.Pt(8.25, 8.75), 1}, {f32.Pt(8.3, 8), 1},
		{f32.Pt(8, 8), 1.25}, {f32.Pt(8.6, 9.2), 1.3}, {f32.Pt(8, 8), 2},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(t *testing.T) {
			b := image.Rectangle{Max: size}
			for _, place := range places {
				canvas := image.Pt(min(8192, int(float32(size.X)*place.scale)+40), min(8192, int(float32(size.Y)*place.scale)+40))
				w := tiledWindow(t, canvas)
				onGrid := place.scale == 1 && place.at.X == float32(int(place.at.X)) && place.at.Y == float32(int(place.at.Y))
				transform := f32.AffineId().Scale(f32.Point{}, f32.Pt(place.scale, place.scale)).Offset(place.at)
				for _, p := range tiledPainters() {
					for _, alpha := range tiledAlphas {
						shot := func(draw func(*op.Ops, image.Rectangle, color.NRGBA)) *image.RGBA {
							return tiledShot(t, w, canvas, func(ops *op.Ops) {
								defer op.Affine(transform).Push(ops).Pop()
								draw(ops, b, tiledInk(alpha))
							})
						}
						pixels, run, worst := apart(shot(p.tiled), shot(p.single))
						name := fmt.Sprintf("%s alpha %d at %v x%v", p.name, alpha, place.at, place.scale)
						if onGrid && pixels > 0 {
							t.Errorf("%s: %d pixels apart, worst %d", name, pixels, worst)
						}
						// a dot where the outline crosses a join is a few pixels; a seam runs a
						// whole side of a piece, and the shortest is over 16
						if run > 8 || pixels > 48 {
							t.Errorf("%s: %d pixels apart, %d in a line, worst %d", name, pixels, run, worst)
						}
					}
				}
			}
		})
	}
}

// singleSheet is the sheet as one path an ink, as it was drawn before it was cut in rows.
func singleSheet(gtx layout.Context, key regKey) {
	ops := gtx.Ops
	cell, hair := gtx.Dp(regCell), max(1, gtx.Dp(1))
	plusArm, crossArm, margin := gtx.Dp(regPlus), gtx.Dp(regCross), gtx.Dp(regMargin)
	dotInk, plusInk, crossInk := regInks(key)
	width, height := key.size.X, key.size.Y
	var dots, pluses, crosses clip.Path
	dots.Begin(ops)
	for gy := 1; gy*cell < height; gy++ {
		for gx := 1; gx*cell < width; gx++ {
			if gx%regEvery != 0 || gy%regEvery != 0 {
				addRect(&dots, image.Rect(gx*cell, gy*cell, gx*cell+hair, gy*cell+hair))
			}
		}
	}
	fillPath(ops, dots.End(), dotInk)
	pluses.Begin(ops)
	for gy := regEvery; gy*cell < height; gy += regEvery {
		for gx := regEvery; gx*cell < width; gx += regEvery {
			x, y := gx*cell, gy*cell
			addRect(&pluses, image.Rect(x-plusArm, y, x+plusArm+hair, y+hair))
			addRect(&pluses, image.Rect(x, y-plusArm, x+hair, y+plusArm+hair))
		}
	}
	fillPath(ops, pluses.End(), plusInk)
	crosses.Begin(ops)
	for _, at := range [4]image.Point{{margin, margin}, {width - margin, margin}, {margin, height - margin}, {width - margin, height - margin}} {
		addRect(&crosses, image.Rect(at.X-crossArm, at.Y, at.X+crossArm+hair, at.Y+hair))
		addRect(&crosses, image.Rect(at.X, at.Y-crossArm, at.X+hair, at.Y+crossArm+hair))
	}
	fillPath(ops, crosses.End(), crossInk)
}

func TestRegistrationSheetIsTheOnePathSheet(t *testing.T) {
	canvas := image.Pt(1000, 700)
	w := tiledWindow(t, canvas)
	th := designTheme(design.Lithic)
	for _, scale := range []float32{1, 1.25, 1.3, 2} {
		for _, size := range []image.Point{{X: 960, Y: 660}, {X: 481, Y: 299}, {X: 120, Y: 90}, {X: 54, Y: 60}, {X: 40, Y: 36}, {X: 28, Y: 28}, {X: 28, Y: 400}} {
			for _, at := range []f32.Point{f32.Pt(0, 0), f32.Pt(13, 7), f32.Pt(10.5, 10.25)} {
				shot := func(draw func(gtx layout.Context)) *image.RGBA {
					return tiledShot(t, w, canvas, func(ops *op.Ops) {
						defer op.Affine(f32.AffineId().Offset(at)).Push(ops).Pop()
						draw(layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(size)})
					})
				}
				got := shot(func(gtx layout.Context) { RegistrationSheet(gtx, th) })
				want := shot(func(gtx layout.Context) {
					singleSheet(gtx, regKey{size: size, scale: scale, ink: th.R.Fg, ground: under(gtx, th), dark: th.R.Dark})
				})
				blank := shot(func(layout.Context) {})
				if marks, _, _ := apart(want, blank); marks == 0 {
					t.Fatalf("x%v %v at %v: the reference drew nothing to compare", scale, size, at)
				}
				for i := range got.Pix {
					if d := int(got.Pix[i]) - int(want.Pix[i]); d > 1 || d < -1 {
						t.Fatalf("x%v %v at %v: the sheets differ at byte %d by %d", scale, size, at, i, d)
					}
				}
			}
		}
	}
}

// The early return for a pointer deep inside a pane changes no picture: Layout draws what
// Along, which never returns early, draws for the same outline.
func TestEdgeLightFarFromTheLineIsNotDrawn(t *testing.T) {
	reduced := anim.Reduced()
	anim.SetReduce(true)
	defer anim.SetReduce(reduced)
	canvas := image.Pt(1100, 1100)
	w := tiledWindow(t, canvas)
	th := designTheme(design.Lithic)
	// wider than twice the light's reach, so its middle is far from the line
	bounds := image.Rect(60, 60, 1040, 1040)
	for _, scale := range []float32{1, 2} {
		for _, corner := range []float32{th.Spec().Corner.Pane, 60, 0} {
			measure := layout.Context{Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
			cut := int(partCorner(measure, th, corner, bounds) + .5)
			line := max(1, dp(measure, tokens.SizeEdgeLightLine))
			reach := th.Spec().Size.EdgeLight * scale
			edge := reach + cutReach(cut) + float32(line)
			outline := func(gtx layout.Context) func() clip.Op {
				return func() clip.Op {
					inner := insetCut(cut, line)
					var path clip.Path
					path.Begin(gtx.Ops)
					appendSpatial(&path, cutOutline(bounds, cut, cut, cut, cut), f32.Point{}, false)
					appendSpatial(&path, cutOutline(bounds.Inset(line), inner, inner, inner, inner), f32.Point{}, true)
					return clip.Outline{Path: path.End()}.Op()
				}
			}
			points := []f32.Point{f32.Pt(550, 550), f32.Pt(550, 61), f32.Pt(61, 61), f32.Pt(1039, 1039), f32.Pt(50, 550), f32.Pt(10, 10)}
			// round the depth where Layout stops drawing, from the top, the left and a corner
			for _, d := range []float32{reach - 40, reach - 8, reach - 1, edge - 1, edge, edge + 1, edge + 8} {
				points = append(points, f32.Pt(550, 60+d), f32.Pt(60+d, 550), f32.Pt(60+d, 60+d), f32.Pt(1040-d, 1040-d))
			}
			lit := 0
			blank := tiledShot(t, w, canvas, func(*op.Ops) {})
			for _, p := range points {
				got := tiledShot(t, w, canvas, func(ops *op.Ops) {
					lightAt(p, func(light *EdgeLight, gtx layout.Context) { light.Layout(gtx, th, bounds, corner) }, ops, scale)
				})
				want := tiledShot(t, w, canvas, func(ops *op.Ops) {
					lightAt(p, func(light *EdgeLight, gtx layout.Context) { light.Along(gtx, th, bounds, outline(gtx)) }, ops, scale)
				})
				if pixels, _, worst := apart(got, want); pixels > 0 || worst > 1 {
					t.Errorf("x%v corner %v pointer %v: %d pixels apart, worst %d", scale, corner, p, pixels, worst)
				}
				if pixels, _, _ := apart(got, blank); pixels > 0 {
					lit++
				}
			}
			if lit < 4 {
				t.Fatalf("x%v corner %v: only %d pointers lit anything", scale, corner, lit)
			}
		}
	}
}
