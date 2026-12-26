package kit

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
)

func tiledInk(alpha uint8) color.NRGBA { return color.NRGBA{R: 250, G: 240, B: 225, A: alpha} }

// lightAt is a settled edge light with the pointer at p, drawn by draw.
func lightAt(p f32.Point, draw func(light *EdgeLight, gtx layout.Context), ops *op.Ops, scale float32) {
	var router input.Router
	var light EdgeLight
	now := time.Unix(100, 0)
	frame := func(target *op.Ops) {
		draw(&light, layout.Context{Ops: target, Source: router.Source(), Now: now, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}})
		router.Frame(target)
		now = now.Add(time.Second)
	}
	var scratch op.Ops
	frame(&scratch)
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
	for range 3 {
		scratch.Reset()
		frame(&scratch)
	}
	frame(ops)
}

// Deep inside a pane the light is not drawn at all; near its line it is.
func TestEdgeLightDrawsOnlyWithinReach(t *testing.T) {
	reduced := anim.Reduced()
	anim.SetReduce(true)
	defer anim.SetReduce(reduced)
	th := designTheme(design.Lithic)
	bounds := image.Rect(0, 0, 1600, 1000)
	drawn := func(p f32.Point) bool {
		var ops op.Ops
		lightAt(p, func(light *EdgeLight, gtx layout.Context) { light.Layout(gtx, th, bounds, th.Spec().Corner.Pane) }, &ops, 1)
		return largestMask(&ops, bounds) > 0
	}
	for _, p := range []f32.Point{f32.Pt(800, 500), f32.Pt(230, 500), f32.Pt(800, 770)} {
		if drawn(p) {
			t.Errorf("pointer %v, far from the line: the light is drawn", p)
		}
	}
	for _, p := range []f32.Point{f32.Pt(800, 1), f32.Pt(150, 500), f32.Pt(800, 850), f32.Pt(1599, 999), f32.Pt(-50, 500)} {
		if !drawn(p) {
			t.Errorf("pointer %v, within reach of the line: nothing is drawn", p)
		}
	}
}

// Each large part must be drawn without a mask of its own size. The measure reads the ops,
// so it holds where there is no GPU.
func TestLargePartsRecordNoPanelSizedMask(t *testing.T) {
	reduced := anim.Reduced()
	anim.SetReduce(true)
	defer anim.SetReduce(reduced)
	lithic, material := designTheme(design.Lithic), designTheme(design.Material)
	bounds := image.Rect(20, 30, 1620, 1030)
	viewport := image.Rectangle{Max: image.Pt(1700, 1100)}
	measure := func(draw func(gtx layout.Context)) int {
		var ops op.Ops
		draw(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Constraints: layout.Exact(bounds.Max)})
		return largestMask(&ops, viewport)
	}
	opaque, faint := tiledInk(255), tiledInk(20)
	if got := measure(func(gtx layout.Context) {
		paint.FillShape(gtx.Ops, opaque, clip.Outline{Path: CutPath(gtx.Ops, bounds, 14, 14, 14, 14)}.Op())
	}); got < bounds.Dx()*bounds.Dy() {
		t.Fatalf("the measure missed a panel-sized path: %d px", got)
	}
	cases := map[string]func(gtx layout.Context){
		"RegistrationSheet": func(gtx layout.Context) { RegistrationSheet(gtx, lithic) },
		"EdgeLight, pointer in the middle": func(gtx layout.Context) {
			lightAt(f32.Pt(800, 500), func(light *EdgeLight, at layout.Context) {
				light.Layout(at, lithic, bounds, lithic.Spec().Corner.Pane)
			}, gtx.Ops, 1.25)
		},
	}
	for name, ink := range map[string]color.NRGBA{"opaque": opaque, "faint": faint} {
		cases["FillCut "+name] = func(gtx layout.Context) { FillCut(gtx.Ops, bounds, 14, ink) }
		cases["StrokeCut "+name] = func(gtx layout.Context) { StrokeCut(gtx.Ops, bounds, 14, 1, ink) }
		cases["FillCorners lithic "+name] = func(gtx layout.Context) { FillCorners(gtx, lithic, bounds, 14, 14, 8, 8, ink) }
		cases["FillCorners material "+name] = func(gtx layout.Context) { FillCorners(gtx, material, bounds, 14, 14, 8, 8, ink) }
		cases["StrokeCorners material "+name] = func(gtx layout.Context) { StrokeCorners(gtx, material, bounds, 14, 14, 8, 8, 1, ink) }
		cases["FillPart "+name] = func(gtx layout.Context) { FillPart(gtx, material, bounds, 24, ink) }
		cases["StrokePart "+name] = func(gtx layout.Context) { StrokePart(gtx, material, bounds, 24, ink) }
		cases["FillPart square "+name] = func(gtx layout.Context) { FillPart(gtx, material, bounds, 0, ink) }
	}
	// any ink splits a line
	cases["StrokeCut mid alpha"] = func(gtx layout.Context) { StrokeCut(gtx.Ops, bounds, 14, 1, tiledInk(128)) }
	cases["StrokePart mid alpha"] = func(gtx layout.Context) { StrokePart(gtx, material, bounds, 24, tiledInk(128)) }
	for name, draw := range cases {
		if got := measure(draw); got >= 1<<16 {
			t.Errorf("%s records a mask of %d px", name, got)
		}
	}
}

// largestMask is the area of the largest path mask Gio's renderer would make for ops: a path's
// mask covers what is painted under it, inside every clip above. It reads the op stream of
// gioui.org 0.10.3.
func largestMask(ops *op.Ops, viewport image.Rectangle) int {
	w := maskWalk{viewport: viewport, saved: map[uint32]f32.Affine2D{}, now: f32.AffineId()}
	data := reflect.ValueOf(&ops.Internal).Elem()
	w.walk(data, 0, 0, len(data.FieldByName("data").Bytes()))
	largest := 0
	for _, mask := range w.masks {
		largest = max(largest, mask.Dx()*mask.Dy())
	}
	return largest
}

type maskClip struct {
	within image.Rectangle
	path   int // index into masks, -1 for a rectangle
}

type maskWalk struct {
	viewport image.Rectangle
	now      f32.Affine2D
	stack    []f32.Affine2D
	saved    map[uint32]f32.Affine2D
	clips    []maskClip
	masks    []image.Rectangle
	path     bool
}

// sizes and refs of internal/ops, from TypeMacro (200) on
var maskOps = [...]struct{ size, refs int }{
	{9, 0}, {17, 1}, {1, 0}, {26, 0}, {1, 0}, {5, 0}, {1, 0}, {2, 2}, {1, 0}, {5, 0},
	{25, 0}, {1, 0}, {1, 0}, {1, 1}, {2, 1}, {5, 0}, {5, 0}, {1, 0}, {19, 0}, {1, 0},
	{2, 0}, {9, 0}, {5, 0}, {1, 1}, {1, 1}, {2, 0}, {2, 0}, {2, 0}, {2, 0},
}

func (w *maskWalk) walk(ops reflect.Value, pc, ref, end int) {
	data := ops.FieldByName("data").Bytes()
	refs := ops.FieldByName("refs")
	le := binary.LittleEndian
	for pc < end {
		kind := int(data[pc]) - 200
		d := data[pc:]
		switch kind {
		case 0: // macro: skip its definition
			if to := int(le.Uint32(d[1:])); to != 0 {
				pc, ref = to, int(le.Uint32(d[5:]))
				continue
			}
			return
		case 1: // call
			field := refs.Index(ref)
			other := reflect.ValueOf(reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Interface()).Elem()
			w.walk(other, int(le.Uint32(d[1:])), int(le.Uint32(d[5:])), int(le.Uint32(d[9:])))
		case 3: // transform
			v := func(i int) float32 { return math.Float32frombits(le.Uint32(d[2+4*i:])) }
			if d[1] != 0 {
				w.stack = append(w.stack, w.now)
			}
			w.now = w.now.Mul(f32.NewAffine2D(v(0), v(1), v(2), v(3), v(4), v(5)))
		case 4:
			w.now, w.stack = w.stack[len(w.stack)-1], w.stack[:len(w.stack)-1]
		case 8: // paint
			area := w.viewport
			if n := len(w.clips); n > 0 {
				area = w.clips[n-1].within
			}
			for _, c := range w.clips {
				if c.path >= 0 && !area.Empty() {
					w.masks[c.path] = w.masks[c.path].Union(area)
				}
			}
		case 15: // save
			w.saved[le.Uint32(d[1:])] = w.now
		case 16: // load
			w.now = w.saved[le.Uint32(d[1:])]
		case 17: // a path's segments fill the rest of its macro
			return
		case 18: // clip
			at := func(i int) float32 { return float32(int32(le.Uint32(d[1+4*i:]))) }
			a, b := w.now.Transform(f32.Pt(at(0), at(1))), w.now.Transform(f32.Pt(at(2), at(3)))
			within := image.Rect(int(math.Floor(float64(a.X))), int(math.Floor(float64(a.Y))), int(math.Ceil(float64(b.X))), int(math.Ceil(float64(b.Y))))
			above := w.viewport
			if n := len(w.clips); n > 0 {
				above = w.clips[n-1].within
			}
			c := maskClip{within: within.Intersect(above), path: -1}
			if w.path {
				c.path, w.path = len(w.masks), false
				w.masks = append(w.masks, image.Rectangle{})
			}
			w.clips = append(w.clips, c)
		case 19:
			w.clips = w.clips[:len(w.clips)-1]
		case 21:
			w.path = true
		}
		pc, ref = pc+maskOps[kind].size, ref+maskOps[kind].refs
	}
}
