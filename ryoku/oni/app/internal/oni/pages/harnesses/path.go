package harnesses

import (
	"image"
	"image/color"
	"path/filepath"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// signalPath is the way an ask travels, drawn for one harness: from Oni to
// the harness over its connection, the shield around the harness, and from
// the harness to the Gate over its wiring. It says in one picture what the
// list's three marks say, and it is where each of them changes: a link that
// was just made draws itself once.
type signalPath struct {
	links [2]drawnLink
	frame drawnLink
}

// drawnLink remembers how one part of the path stood, so a change of it is
// drawn from nothing once.
type drawnLink struct {
	state string
	seen  bool
	draw  anim.Tween
}

// progress is how much of the part is drawn: all of it at rest, and from
// nothing to all of it after its state changed.
func (d *drawnLink) progress(gtx layout.Context, th *theme.Theme, state string) float32 {
	d.draw.Duration, d.draw.Ease = 2*th.Motion.Move, anim.EaseChisel
	if !d.seen {
		d.seen, d.state = true, state
		d.draw.Set(gtx, 1)
	}
	if d.state != state {
		d.state = state
		d.draw = anim.Tween{Duration: 2 * th.Motion.Move, Ease: anim.EaseChisel}
		d.draw.Set(gtx, 0)
		d.draw.Set(gtx, 1)
	}
	return d.draw.Value(gtx)
}

// stroke is how one link of the path is drawn.
type stroke uint8

const (
	// strokeNone is a link that is not there: a dashed trace of where it would run.
	strokeNone stroke = iota
	// strokeHeld is a link that exists and carries nothing right now.
	strokeHeld
	// strokeLive is a link something travels over: the accent, with an arrow.
	strokeLive
	// strokeCut is a link a hand changed: amber, broken in the middle.
	strokeCut
)

// pathLine draws one link between x1 and x2 at the height of middle.
func pathLine(gtx layout.Context, th *theme.Theme, kind stroke, x1, x2, middle int, drawn float32) {
	thick := max(2, gtx.Dp(2))
	y := middle - thick/2
	solid := func(a, b int, ink color.NRGBA) { fill(gtx, image.Rect(a, y, max(a, b), y+thick), ink) }
	dashed := func(a, b int, ink color.NRGBA) {
		dash, rest := gtx.Dp(6), gtx.Dp(6)
		for x := a; x < b; x += dash + rest {
			fill(gtx, image.Rect(x, y, min(x+dash, b), y+thick), ink)
		}
	}
	reach := x1 + int(float32(x2-x1)*drawn)
	switch kind {
	case strokeLive:
		solid(x1, reach-gtx.Dp(5), th.R.Sel)
		tip, spread := float32(gtx.Dp(9)), float32(gtx.Dp(5))
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(float32(reach), float32(middle)))
		path.LineTo(f32.Pt(float32(reach)-tip, float32(middle)-spread))
		path.LineTo(f32.Pt(float32(reach)-tip, float32(middle)+spread))
		path.Close()
		paint.FillShape(gtx.Ops, th.R.Sel, clip.Outline{Path: path.End()}.Op())
	case strokeHeld:
		solid(x1, reach, th.R.Fg2)
	case strokeCut:
		amber := th.R.Stone(palette.Attention)
		half, open := (x1+x2)/2, gtx.Dp(9)
		solid(x1, min(reach, half-open), amber)
		dashed(half+open, x2, th.R.Edge)
		// two short strokes across the break: a line someone cut
		for _, shift := range []int{-gtx.Dp(3), gtx.Dp(3)} {
			var path clip.Path
			path.Begin(gtx.Ops)
			path.MoveTo(f32.Pt(float32(half+shift-gtx.Dp(3)), float32(middle+gtx.Dp(7))))
			path.LineTo(f32.Pt(float32(half+shift+gtx.Dp(3)), float32(middle-gtx.Dp(7))))
			paint.FillShape(gtx.Ops, amber, clip.Stroke{Path: path.End(), Width: float32(thick)}.Op())
		}
	default:
		dashed(x1, x2, th.R.Edge)
	}
}

// caption is a mark's icon and its state in small capitals, set over the
// part of the path it names.
func caption(th *theme.Theme, icon *widget.Icon, lv level, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ink := th.R.Fg2
		switch lv {
		case levelOn:
			ink = th.R.Fg
		case levelWarn:
			ink = th.R.Stone(palette.Attention)
		}
		return beside(6,
			func(gtx layout.Context) layout.Dimensions { return glyph(gtx, icon, 14, ink) },
			caps(th, ink, words),
		)(gtx)
	}
}

// fits reports whether the path has room in a width; under it the head
// falls back to the marks in words.
func (s *signalPath) fits(gtx layout.Context, width int) bool { return width >= gtx.Dp(590) }

// layout draws the path of h in the width it is given.
func (s *signalPath) layout(gtx layout.Context, th *theme.Theme, h wire.Harness, chosen bool, shield wire.ShieldState, gate wire.GateStatus) layout.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Dp(96)
	middle := gtx.Dp(52)
	// the parts measure themselves: nothing in the picture is stretched to the width it is given
	gtx.Constraints = layout.Constraints{Max: image.Pt(width, height)}
	plateHeight := gtx.Dp(36)
	top := middle - plateHeight/2
	marks := signs(h, shield)
	cut := gtx.Dp(th.Cut.Small)
	hair := max(1, gtx.Dp(1))

	// Oni's own sign stands where asks come from: on the accent when they come to this harness
	sealSide := unit.Dp(30)
	sealSize := gtx.Dp(sealSide)
	sealAt := image.Pt(0, middle-sealSize/2)
	if chosen {
		mark, _ := record(gtx, func(gtx layout.Context) layout.Dimensions { return seal(gtx, th, sealSide) })
		place(gtx, sealAt, mark)
	} else {
		bounds := image.Rectangle{Min: sealAt, Max: sealAt.Add(image.Pt(sealSize, sealSize))}
		kit.Fill(gtx, th, bounds, max(2, sealSize/6), th.R.Field)
		kit.Stroke(gtx, th, bounds, max(2, sealSize/6), hair, th.R.Edge)
		mark, markDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			style := theme.TextStyle{Face: th.T.Mono.Face, Size: unit.Sp(gtx.Metric.PxToSp(sealSize) * .62)}
			return widget.Label{MaxLines: 1}.Layout(gtx, th.Shaper, style.Face, style.Size, oniMark, inkOp(gtx.Ops, th.R.Fg2))
		})
		place(gtx, image.Pt(sealAt.X+(sealSize-markDims.Size.X)/2, sealAt.Y+(sealSize-markDims.Size.Y)/2), mark)
	}

	endpoint, endpointInk := i18n.T("off"), th.R.Fg2
	if gate.On {
		endpoint, endpointInk = "127.0.0.1:"+strconv.Itoa(gate.Port), th.R.Fg
	}
	gateContent, gateDims := record(gtx, beside(th.Sp.S2,
		line(th, th.T.Label, th.R.Fg, i18n.T("Gate")),
		line(th, mono(th, 11), endpointInk, endpoint),
	))
	pad := gtx.Dp(14)
	gateBounds := image.Rect(width-gateDims.Size.X-2*pad, top, width, top+plateHeight)

	nameContent, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width / 4
		return line(th, th.T.Label, th.R.Fg, h.Name)(gtx)
	})
	// the two links share what the plates leave, so the harness stands between Oni and the Gate; a link
	// is never shorter than the words set over it
	space := gtx.Dp(10)
	frameGap := gtx.Dp(6)
	nameWidth := nameDims.Size.X + 2*pad
	short := pathWords(h, shield)
	captions := [3]op.CallOp{}
	captionSizes := [3]image.Point{}
	for index := range marks {
		call, dims := record(gtx, caption(th, marks[index].icon, marks[index].level, short[index]))
		captions[index], captionSizes[index] = call, dims.Size
	}
	free := gateBounds.Min.X - sealSize - nameWidth - 4*space - 2*frameGap
	first := free / 2
	first = min(first, free-captionSizes[1].X)
	first = max(first, captionSizes[0].X)
	nameBounds := image.Rectangle{
		Min: image.Pt(sealSize+space+first+space+frameGap, top),
		Max: image.Pt(sealSize+space+first+space+frameGap+nameWidth, top+plateHeight),
	}
	// the links
	connection := strokeNone
	switch {
	case marks[0].level == levelWarn:
		connection = strokeCut
	case marks[0].level == levelOn && chosen:
		connection = strokeLive
	case marks[0].level == levelOn:
		connection = strokeHeld
	}
	wiring := strokeNone
	switch marks[1].level {
	case levelOn:
		wiring = strokeLive
	case levelWarn:
		wiring = strokeCut
	}
	aFrom, aTo := sealSize+space, nameBounds.Min.X-frameGap-space
	bFrom, bTo := nameBounds.Max.X+frameGap+space, gateBounds.Min.X-space
	pathLine(gtx, th, connection, aFrom, aTo, middle, s.links[0].progress(gtx, th, h.Connected+strconv.FormatBool(chosen)))
	pathLine(gtx, th, wiring, bFrom, bTo, middle, s.links[1].progress(gtx, th, h.WireState))

	// the harness, and the shield as a second line around it
	kit.Fill(gtx, th, nameBounds, cut, th.R.Field)
	kit.Stroke(gtx, th, nameBounds, cut, hair, th.R.Edge)
	place(gtx, image.Pt(nameBounds.Min.X+pad, top+(plateHeight-nameDims.Size.Y)/2), nameContent)
	shieldDrawn := s.frame.progress(gtx, th, strconv.Itoa(int(marks[2].level)))
	if marks[2].level != levelOff {
		ink := th.R.Fg2
		if marks[2].level == levelWarn {
			ink = th.R.Stone(palette.Attention)
		}
		around := image.Rect(nameBounds.Min.X-frameGap, nameBounds.Min.Y-frameGap, nameBounds.Max.X+frameGap, nameBounds.Max.Y+frameGap)
		kit.Stroke(gtx, th, around, cut+frameGap/2, hair, palette.WithAlpha(ink, shieldDrawn))
	}

	kit.Fill(gtx, th, gateBounds, cut, th.R.Field)
	kit.Stroke(gtx, th, gateBounds, cut, hair, th.R.Edge)
	place(gtx, image.Pt(gateBounds.Min.X+pad, top+(plateHeight-gateDims.Size.Y)/2), gateContent)

	// what each part is called: the list's three marks, in words, at the part they mean
	place(gtx, image.Pt((aFrom+aTo-captionSizes[0].X)/2, gtx.Dp(6)), captions[0])
	place(gtx, image.Pt((bFrom+bTo-captionSizes[1].X)/2, gtx.Dp(6)), captions[1])
	below := top + plateHeight + frameGap + gtx.Dp(8)
	shieldAt := (nameBounds.Min.X + nameBounds.Max.X - captionSizes[2].X) / 2
	place(gtx, image.Pt(shieldAt, below), captions[2])
	if wiring != strokeNone && h.GateFile != "" {
		file, fileDims := record(gtx, line(th, mono(th, 11), th.R.Fg2, filepath.Base(h.GateFile)))
		// under its link, and clear of the shield's words when the link is short
		fileAt := max((bFrom+bTo-fileDims.Size.X)/2, shieldAt+captionSizes[2].X+gtx.Dp(th.Sp.S3))
		place(gtx, image.Pt(fileAt, below), file)
	}
	named(gtx, image.Rect(0, 0, width, height), i18n.Tf("How an ask reaches %s and the Gate", h.Name),
		marks[0].words+". "+marks[2].words+". "+marks[1].words+".")
	return layout.Dimensions{Size: image.Pt(width, height)}
}
