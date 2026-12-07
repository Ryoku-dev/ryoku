package look

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// OniSign is Oni's sign, the kanji for oni. Ryoni wears it as its mark, and
// the Oni destination wears it for an icon.
const OniSign = "鬼"

// RyoniMark sets OniSign in type, centred in a square of size, as the Oni
// destination sets it in the sidebar.
func RyoniMark(th *Theme, size unit.Dp, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		box := image.Pt(max(0, gtx.Dp(size)), max(0, gtx.Dp(size)))
		PlaceSign(gtx, th, OniSign, image.Rectangle{Max: box}, ink)
		return layout.Dimensions{Size: box}
	}
}

// PlaceSign sets a sign in type, centred in the square an icon would take.
func PlaceSign(gtx layout.Context, th *Theme, sign string, box image.Rectangle, ink color.NRGBA) {
	if box.Dx() <= 0 || box.Dy() <= 0 {
		return
	}
	style := TextStyle{Face: th.T.Mono.Face, Size: unit.Sp(gtx.Metric.PxToSp(box.Dx()) * .9)}
	style.Line = style.Size
	record := op.Record(gtx.Ops)
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(box.Dx()*2, box.Dy()*2)}
	drawn := kit.RawText(th.Theme, style, ink, sign)(measure)
	call := record.Stop()
	offset := op.Offset(image.Pt(box.Min.X+(box.Dx()-drawn.Size.X)/2, box.Min.Y+(box.Dy()-drawn.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}
