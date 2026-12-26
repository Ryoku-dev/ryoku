package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Gio gives every path a mask as big as its bounding box each frame, so a hairline round a
// panel costs a panel of mask. A large part is drawn as its four corners and plain rects.

const (
	// a smaller part's one mask costs less than the extra draws
	splitArea = 1 << 16
	// under a scale or a fraction of a pixel two abutting pieces both anti-alias their join and
	// fall short by up to alpha²/4: opaque fills overlap a pixel, faint ones abut unseen
	abutAlpha = 32
)

// splitFill draws shape, the fill of bounds whose corners turn within curve pixels, in pieces.
// It reports false when the fill has to stay one path.
func splitFill(ops *op.Ops, bounds image.Rectangle, curve float32, ink color.NRGBA, shape clip.Op) bool {
	side, ok := cornerSide(bounds, curve)
	if !ok || (ink.A > abutAlpha && ink.A < 255) {
		return false
	}
	over := overlap(ink)
	cornerPieces(ops, bounds, side+over, ink, shape)
	b := bounds
	plainRect(ops, image.Rect(b.Min.X+side, b.Min.Y, b.Max.X-side, b.Min.Y+side), ink)
	plainRect(ops, image.Rect(b.Min.X, b.Min.Y+side-over, b.Max.X, b.Max.Y-side+over), ink)
	plainRect(ops, image.Rect(b.Min.X+side, b.Max.Y-side, b.Max.X-side, b.Max.Y), ink)
	return true
}

// splitStroke is splitFill for ring, a stroke width wide wholly inside bounds. A join of two
// pieces is a dot on a line, never a seam, so any ink splits.
func splitStroke(ops *op.Ops, bounds image.Rectangle, curve float32, width int, ink color.NRGBA, ring clip.Op) bool {
	side, ok := cornerSide(bounds, curve+float32(width))
	if !ok {
		return false
	}
	cornerPieces(ops, bounds, side+overlap(ink), ink, ring)
	b := bounds
	plainRect(ops, image.Rect(b.Min.X+side, b.Min.Y, b.Max.X-side, b.Min.Y+width), ink)
	plainRect(ops, image.Rect(b.Min.X+side, b.Max.Y-width, b.Max.X-side, b.Max.Y), ink)
	plainRect(ops, image.Rect(b.Min.X, b.Min.Y+side, b.Min.X+width, b.Max.Y-side), ink)
	plainRect(ops, image.Rect(b.Max.X-width, b.Min.Y+side, b.Max.X, b.Max.Y-side), ink)
	return true
}

// cornerSide is the side of the square that holds a corner turning within curve pixels, and
// whether bounds is worth drawing in pieces that size.
func cornerSide(bounds image.Rectangle, curve float32) (int, bool) {
	side := int(math.Ceil(float64(curve))) + 1
	large := int64(bounds.Dx())*int64(bounds.Dy()) >= splitArea
	return side, large && min(bounds.Dx(), bounds.Dy()) >= 2*side+2
}

// overlap is how far a piece reaches into the next, so an opaque join is no seam. Off the pixel
// grid (a fraction of a pixel, a scale, a turn) the outline's pixels at a join paint twice: a few
// dots, up to 57/255, kept because without the overlap the whole join shows.
func overlap(ink color.NRGBA) int {
	if ink.A == 255 {
		return 1
	}
	return 0
}

// cornerPieces paints shape within the four squares at the corners of bounds. Each square
// ends a pixel outside bounds: an edge it shared with the shape would anti-alias twice.
func cornerPieces(ops *op.Ops, bounds image.Rectangle, side int, ink color.NRGBA, shape clip.Op) {
	near, far := bounds.Min.Add(image.Pt(side, side)), bounds.Max.Sub(image.Pt(side, side))
	out := bounds.Inset(-1)
	for _, tile := range [4]image.Rectangle{
		{Min: out.Min, Max: near},
		{Min: image.Pt(far.X, out.Min.Y), Max: image.Pt(out.Max.X, near.Y)},
		{Min: image.Pt(out.Min.X, far.Y), Max: image.Pt(near.X, out.Max.Y)},
		{Min: far, Max: out.Max},
	} {
		area := clip.Rect(tile).Push(ops)
		paint.FillShape(ops, ink, shape)
		area.Pop()
	}
}

// plainRect fills a rectangle without a mask.
func plainRect(ops *op.Ops, bounds image.Rectangle, ink color.NRGBA) {
	if !bounds.Empty() {
		paint.FillShape(ops, ink, clip.Rect(bounds).Op())
	}
}
