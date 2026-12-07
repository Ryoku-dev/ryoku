package host

import (
	"image"
	"strconv"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/widgets"
)

// header is the strip over every page of the area: where the reader is, how
// Oni stands in one line, and the master switch. The window's own top bar
// carries the window's controls.
type header struct {
	power kit.Toggle
}

// headerHeight is the strip's height in dp.
const headerHeight = 56

// stateLineMinPane is the pane width in dp under which the state line is
// left out: there it only repeats what the pages say and crowds the title.
const stateLineMinPane = 720

// fact is one pair of the state line.
type fact struct{ label, value string }

// stateLine is Oni in three words: who answers, where the Gate listens and
// whether Kura is open.
func stateLine(snap conn.Snapshot) []fact {
	if snap.Phase != conn.Ready {
		return nil
	}
	harness := i18n.T("none")
	if snap.Status.Harness.ID != "" {
		harness = snap.Status.Harness.ID
	}
	gate := i18n.T("off")
	if snap.Gate.On {
		gate = ":" + strconv.Itoa(snap.Gate.Port)
	}
	kura := i18n.T("unlocked")
	switch {
	case !snap.Kura.Exists:
		kura = i18n.T("not set up")
	case snap.Kura.Locked:
		kura = i18n.T("locked")
	}
	return []fact{{i18n.T("Harness"), harness}, {i18n.T("Gate"), gate}, {i18n.T("Kura"), kura}}
}

// Layout draws the strip. on is where the master switch stands; busy holds
// it while a change is on its way; state is false on a page that says the
// state line's three facts itself.
func (h *header) Layout(gtx layout.Context, th *theme.Theme, title string, snap conn.Snapshot, on, busy, state bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	side, width := widgets.Column(gtx, size.X, 0)
	gtx.Constraints = layout.Exact(size)
	right := side + width

	h.power.Label, h.power.Value = i18n.T("Oni"), on
	switchGtx := gtx
	if busy {
		switchGtx = gtx.Disabled()
	}
	powerCall, powerDims := measured(switchGtx, func(gtx layout.Context) layout.Dimensions { return h.power.Layout(gtx, th) })
	right -= powerDims.Size.X
	place(gtx, image.Pt(right, (size.Y-powerDims.Size.Y)/2), powerCall)

	titleCall, titleDims := measured(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-side-gtx.Dp(th.Sp.S4))
		return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, title)
	})
	place(gtx, image.Pt(side, (size.Y-titleDims.Size.Y)/2), titleCall)

	// the state line gives way first when the pane is narrow
	left := side + titleDims.Size.X + gtx.Dp(th.Sp.S5)
	stateCall, stateDims := measured(gtx, func(gtx layout.Context) layout.Dimensions {
		if !state {
			return layout.Dimensions{}
		}
		return layoutState(gtx, th, stateLine(snap))
	})
	stateStart := right - gtx.Dp(th.Sp.S4) - stateDims.Size.X
	if stateDims.Size.X > 0 && stateStart >= left {
		place(gtx, image.Pt(stateStart, (size.Y-stateDims.Size.Y)/2), stateCall)
	}
	return layout.Dimensions{Size: size}
}

// Toggled reports one change of the master switch and where it now stands.
func (h *header) Toggled() (bool, bool) { return h.power.Value, h.power.Changed() }

// layoutState sets the pairs on one line, a small square between them, as
// the Hub's masthead sets its facts. A label and its value stand on one
// baseline: the two line boxes differ in height, so each is placed by its
// own baseline and not by its centre.
func layoutState(gtx layout.Context, th *theme.Theme, facts []fact) layout.Dimensions {
	if len(facts) == 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	gap, dot := gtx.Dp(th.Sp.S3), gtx.Dp(3)
	height := gtx.Sp(th.T.MonoSm.Line)
	x := 0
	for index, f := range facts {
		label, labelDims := measured(gtx, kit.SpacedCaps(th, th.T.MonoSm, th.R.Fg2, 1.2, f.label))
		value, valueDims := measured(gtx, kit.Text(th, th.T.MonoSm, th.R.Fg, f.value))
		base := max(ascent(labelDims), ascent(valueDims))
		height = max(height, base+max(labelDims.Size.Y-ascent(labelDims), valueDims.Size.Y-ascent(valueDims)))
		if index > 0 {
			x += gap
			mid := base - int(float32(gtx.Sp(th.T.MonoSm.Size))*.36+.5)
			box := image.Rect(x, mid-dot/2, x+dot, mid-dot/2+dot)
			kit.Fill(gtx, th, box, 0, th.R.Fg3)
			x += dot + gap
		}
		place(gtx, image.Pt(x, base-ascent(labelDims)), label)
		x += labelDims.Size.X + gtx.Dp(6)
		place(gtx, image.Pt(x, base-ascent(valueDims)), value)
		area := clip.Rect(image.Rect(x-labelDims.Size.X-gtx.Dp(6), 0, x+valueDims.Size.X, height)).Push(gtx.Ops)
		semantic.LabelOp(f.label).Add(gtx.Ops)
		semantic.DescriptionOp(f.value).Add(gtx.Ops)
		area.Pop()
		x += valueDims.Size.X
	}
	return layout.Dimensions{Size: image.Pt(x, height)}
}

func measured(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

func place(gtx layout.Context, point image.Point, call op.CallOp) {
	offset := op.Offset(point).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

// ascent is how far a line's baseline stands below its top: Gio reports the
// baseline as the distance up from the bottom.
func ascent(dims layout.Dimensions) int { return dims.Size.Y - dims.Baseline }
