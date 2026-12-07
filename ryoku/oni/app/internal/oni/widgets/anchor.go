package widgets

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// still is what a dialog that rises in place carries: a rectangle with
// nothing in it, which the kit never grows out of.
var still kit.DialogOrigin

// Anchor is a control a dialog can grow out of. Lay the control out through
// it, and when the control opens a dialog, hand the dialog to Grow. The
// dialog grows out of the control only when a pointer press on it opened the
// dialog and the control is still where that press found it; opened any
// other way it rises in place.
type Anchor struct {
	origin kit.DialogOrigin
	click  *widget.Clickable
	size   image.Point
	laid   uint64

	// used is the start of the last press a dialog was armed from, so a
	// press is spent by the one dialog it opened
	used time.Time

	armed   bool
	at      image.Point
	armSize image.Point
	window  image.Point

	// drift is the rectangle a dialog was heading for when its control
	// moved or went, easing to the centre so the card is not snapped aside
	drift struct {
		from  image.Rectangle
		start time.Time
		on    bool
	}
}

// Plaque lays out a plaque as the anchor, with the cut and the fill it is
// drawn with.
func (a *Anchor) Plaque(gtx layout.Context, th *theme.Theme, p *kit.Plaque) layout.Dimensions {
	cut := th.Cut.Mid
	if p.Small {
		cut = th.Cut.Small
	}
	return a.Layout(gtx, &p.Click.Clickable, gtx.Dp(cut), plaqueFill(th, p.Kind), func(gtx layout.Context) layout.Dimensions { return p.Layout(gtx, th) })
}

// Icon lays out an icon plaque as the anchor.
func (a *Anchor) Icon(gtx layout.Context, th *theme.Theme, p *kit.IconPlaque) layout.Dimensions {
	return a.Layout(gtx, &p.Click.Clickable, gtx.Dp(th.Cut.Small), plaqueFill(th, p.Kind), func(gtx layout.Context) layout.Dimensions { return p.Layout(gtx, th) })
}

// plaqueFill is the fill a plaque of the kind rests on; a clear plaque has none.
func plaqueFill(th *theme.Theme, kind kit.PlaqueKind) color.NRGBA {
	switch kind {
	case kit.PlaqueGold:
		return th.R.Gold
	case kit.PlaqueTonal:
		return th.R.Field
	case kit.PlaqueOn:
		return th.R.Sel
	case kit.PlaqueDanger:
		return th.R.Jasper
	}
	return color.NRGBA{}
}

// Layout lays out w as the anchor. click is the control's own click, whose
// history says where it was pressed; cut and fill are how w is drawn at rest.
func (a *Anchor) Layout(gtx layout.Context, click *widget.Clickable, cut int, fill color.NRGBA, w layout.Widget) layout.Dimensions {
	o := originsOf(gtx)
	a.click = click
	if o != nil {
		a.laid = o.frame
	}
	dimensions := a.origin.Layout(gtx, a.at, cut, fill, w)
	a.size = dimensions.Size
	a.place(o, gtx.Now)
	return dimensions
}

// arm decides, as the control opens a dialog, whether a pointer press did
// it: the press the control's click was made of, found in the control's own
// history, is the one the window saw in the same frame, and the difference
// of the two places is where the control stands in the window.
func (a *Anchor) arm(gtx layout.Context) {
	o := originsOf(gtx)
	a.armed, a.drift.on = false, false
	if o != nil && a.click != nil && !a.size.Eq(image.Point{}) {
		o.drain(gtx)
		history := a.click.History()
		if len(history) > 0 {
			last := history[len(history)-1]
			// a click is a press that was let go inside; one that was taken back, or
			// already opened a dialog, is not what opened this one
			if !last.Cancelled && !last.End.IsZero() && last.Start.After(a.used) &&
				o.last.ok && last.Start.Equal(o.last.frame) && last.Position.In(image.Rectangle{Max: a.size}) {
				a.used = last.Start
				a.armed = true
				a.at = o.last.at.Sub(last.Position)
				a.armSize, a.window = a.size, o.size
				if !slices.Contains(o.live, a) {
					o.live = append(o.live, a)
				}
			}
		}
	}
	a.place(o, gtx.Now)
}

// place sets the rectangle the dialog grows out of: the control's own while
// it stands where it stood. A control that moved is let go by lose, and a
// dialog already on its way in or out then heads for the centre of the
// window instead of a place that is no longer the control's.
func (a *Anchor) place(o *Origins, now time.Time) {
	if a.armed && a.size != a.armSize {
		a.lose(now)
	}
	a.origin.Bounds = a.rect(o, now)
}

// rect is where the dialog is heading now.
func (a *Anchor) rect(o *Origins, now time.Time) image.Rectangle {
	if a.armed {
		return image.Rectangle{Min: a.at, Max: a.at.Add(a.size)}
	}
	var rest image.Rectangle
	if o != nil {
		centre := o.size.Div(2)
		rest = image.Rectangle{Min: centre, Max: centre}
	}
	if !a.drift.on {
		return rest
	}
	progress := float64(now.Sub(a.drift.start)) / float64(tokens.MotionMorph)
	if progress >= 1 {
		a.drift.on = false
		return rest
	}
	progress = max(0, progress)
	progress = progress * progress * (3 - 2*progress)
	ease := func(from, to int) int { return from + int(float64(to-from)*progress+.5) }
	return image.Rect(
		ease(a.drift.from.Min.X, rest.Min.X), ease(a.drift.from.Min.Y, rest.Min.Y),
		ease(a.drift.from.Max.X, rest.Max.X), ease(a.drift.from.Max.Y, rest.Max.Y),
	)
}

// lose lets go of a control that is no longer where the press found it.
func (a *Anchor) lose(now time.Time) {
	if !a.armed {
		return
	}
	a.armed = false
	a.drift.from, a.drift.start, a.drift.on = image.Rectangle{Min: a.at, Max: a.at.Add(a.armSize)}, now, true
}

// Leave lets a dialog that grew out of the control close without it at once,
// for the step that takes the control away.
func (a *Anchor) Leave(gtx layout.Context) {
	a.armed, a.drift.on = false, false
	a.origin.Bounds = a.rect(originsOf(gtx), gtx.Now)
}

// Rise readies d to rise in place: for a dialog opened by a route, a key or
// anything else that did not press a control.
func Rise(d *kit.Dialog) { d.Origin = &still }

// Grow readies d to grow out of from, or to rise in place when from is nil
// or was not what opened it. Call it where d is opened, in the frame of the
// click.
func Grow(gtx layout.Context, d *kit.Dialog, from *Anchor) {
	if from == nil {
		Rise(d)
		return
	}
	d.Origin = &from.origin
	from.arm(gtx)
}
