package kura

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// seal is the one motion of locking and unlocking: the lock pane is cut
// along a seam, and its two halves part to show what Kura holds, or close
// over it again.
type seal struct {
	travel anim.Tween
}

// progress is 0 while sealed and 1 while open, moving between them once
// when open changes.
func (s *seal) progress(gtx layout.Context, th *theme.Theme, open bool) float32 {
	s.travel.Duration, s.travel.Ease = 2*th.Motion.Move, anim.EaseChisel
	target := float32(0)
	if open {
		target = 1
	}
	s.travel.Set(gtx, target)
	return s.travel.Value(gtx)
}

// seam is where the lock pane is cut: a level line across the pane, along
// which its halves part.
type seam struct {
	size image.Point
	// y is the seam's height.
	y int
}

func seamOf(gtx layout.Context, size image.Point) seam {
	// high enough that the passphrase field under it stays on a short pane
	y := min(max(size.Y*44/100, gtx.Dp(204)), max(0, size.Y-gtx.Dp(190)))
	return seam{size: size, y: y}
}

func (m seam) points() [2]f32.Point {
	y := float32(m.y)
	return [2]f32.Point{f32.Pt(0, y), f32.Pt(float32(m.size.X), y)}
}

// line is the seam as an open path.
func (m seam) line(ops *op.Ops) clip.PathSpec {
	points := m.points()
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(points[0])
	for _, point := range points[1:] {
		path.LineTo(point)
	}
	return path.End()
}

// half is the pane above the seam, or below it.
func (m seam) half(ops *op.Ops, upper bool) clip.PathSpec {
	points := m.points()
	edge := float32(m.size.Y)
	if upper {
		edge = 0
	}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(f32.Pt(0, edge))
	for _, point := range points {
		path.LineTo(point)
	}
	path.LineTo(f32.Pt(float32(m.size.X), edge))
	path.Close()
	return path.End()
}

// rest draws the seam as a plain hairline inside the page's content margin
// while Kura is locked, as every other rule of the page is drawn: the
// design's own look comes from the kit, not from a motif drawn here.
func (m seam) rest(gtx layout.Context, ink color.NRGBA, margin int) {
	fill(gtx, image.Rect(margin, m.y, m.size.X-margin, m.y+max(1, gtx.Dp(1))), ink)
}

// part draws the lock pane cut in two over what it covers. The seam lights
// first, then the halves leave upward and downward; shut is the whole lock
// pane on its own plane.
func (s *seal) part(gtx layout.Context, th *theme.Theme, m seam, progress float32, shut op.CallOp) {
	lit := min(progress/.3, 1)
	apart := max(0, (progress-.15)/.85)
	ink := palette.Mix(th.R.Vein, th.R.Sel, lit)
	width := float32(max(1, gtx.Dp(1))) * (1 + lit)
	for _, upper := range []bool{true, false} {
		// each half leaves by its own height, so both are gone at the same moment
		shift := -int(apart * float32(m.y+gtx.Dp(2)))
		if !upper {
			shift = int(apart * float32(m.size.Y-m.y+gtx.Dp(2)))
		}
		offset := op.Offset(image.Pt(0, shift)).Push(gtx.Ops)
		area := clip.Outline{Path: m.half(gtx.Ops, upper)}.Op().Push(gtx.Ops)
		// a half carries the pane's own plane, so it covers what it closes over
		paint.ColorOp{Color: th.R.Ground}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		paint.ColorOp{Color: th.Planes().Pane}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		shut.Add(gtx.Ops)
		area.Pop()
		paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: m.line(gtx.Ops), Width: width}.Op())
		offset.Pop()
	}
}
