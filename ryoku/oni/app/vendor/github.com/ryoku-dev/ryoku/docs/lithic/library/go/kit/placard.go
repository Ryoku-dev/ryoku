package kit

import (
	"image"
	"math"
	"sort"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

type placardEntry struct {
	id     int
	text   string
	action string
	// left is the life still to run, counted from last; it stands still
	// while the placard is held under the pointer or keyboard focus
	left    time.Duration
	last    time.Time
	held    bool
	area    gesture.Hover
	button  Click
	swell   travel
	hover   anim.Tween
	started bool
	pending bool
	// leaving runs the swell out; a leaving placard takes no input
	leaving bool
}

// Placard owns a bottom-edge stack of transient notices. A notice swells in
// from its foot and curls back into it as it goes.
type Placard struct {
	Preview State

	next    int
	entries []*placardEntry
	// leaving are the notices still curling out, drawn in their place
	leaving []*placardEntry
}

// Push adds a notice and returns its action identity.
func (p *Placard) Push(now time.Time, text, action string) int {
	p.next++
	p.entries = append(p.entries, &placardEntry{
		id: p.next, text: text, action: action, left: tokens.MotionPlacardLife, last: now,
	})
	if len(p.entries) > tokens.SizePlacardStackCount {
		p.entries = p.entries[len(p.entries)-tokens.SizePlacardStackCount:]
	}
	return p.next
}

// Dismiss removes a notice by identity; it curls out of its place.
func (p *Placard) Dismiss(id int) {
	for index, entry := range p.entries {
		if entry.id == id {
			p.entries = append(p.entries[:index], p.entries[index+1:]...)
			p.leave(entry)
			return
		}
	}
}

func (p *Placard) leave(entry *placardEntry) {
	if anim.Reduced() || !entry.started {
		return
	}
	entry.leaving, entry.started = true, false
	p.leaving = append(p.leaving, entry)
}

// age runs the entry's life up to now unless it is held, and reports whether
// any is left.
func (entry *placardEntry) age(now time.Time) bool {
	if !entry.held && now.After(entry.last) {
		entry.left -= now.Sub(entry.last)
	}
	entry.last = now
	return entry.left > 0
}

// prunePlacards keeps the entries with life left and hands the rest to gone.
func prunePlacards(entries []*placardEntry, now time.Time, gone func(*placardEntry)) []*placardEntry {
	kept := entries[:0]
	for _, entry := range entries {
		if entry.age(now) {
			kept = append(kept, entry)
		} else {
			gone(entry)
		}
	}
	return kept
}

// Layout draws up to three deferred placards and their draining life blades.
func (p *Placard) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	p.entries = prunePlacards(p.entries, gtx.Now, p.leave)
	window := gtx.Constraints.Max
	if len(p.entries) == 0 && len(p.leaving) == 0 {
		return layout.Dimensions{Size: window}
	}
	// a held placard waits for the pointer or focus to leave, which brings a frame
	running := false
	var earliest time.Time
	for _, entry := range p.entries {
		if entry.held {
			continue
		}
		expires := gtx.Now.Add(entry.left)
		if !running || expires.Before(earliest) {
			earliest = expires
		}
		running = true
	}
	if running {
		gtx.Execute(op.InvalidateCmd{At: earliest})
		if !anim.Reduced() {
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	drawn := make([]*placardEntry, 0, len(p.entries)+len(p.leaving))
	drawn = append(drawn, p.entries...)
	drawn = append(drawn, p.leaving...)
	sort.Slice(drawn, func(a, b int) bool { return drawn[a].id < drawn[b].id })

	placardContext := overlayContentContext(gtx)
	placardContext.Constraints.Min = image.Point{}
	placardContext.Constraints.Max.X = min(window.X, gtx.Dp(tokens.SizePlacardWidthMax))
	placardContext.Constraints.Max.Y = window.Y
	record := op.Record(gtx.Ops)
	children := make([]layout.FlexChild, 0, len(drawn)*2-1)
	for index, entry := range drawn {
		entry := entry
		if !entry.leaving {
			if entry.action != "" && entry.button.Clicked(gtx) {
				entry.pending = true
			}
			entry.held = entry.area.Update(gtx.Source) || gtx.Focused(&entry.button.Clickable)
		}
		if !entry.started {
			duration := tokens.MotionPlacardIn
			if entry.leaving {
				duration = tokens.MotionPlacardOut
			}
			entry.swell.snap(0)
			entry.swell.run(gtx, 1, duration)
			entry.started = true
		}
		t := entry.swell.value(gtx)
		moving := t < 1
		if index > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(tokens.SizePlacardStackGap)}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if entry.leaving {
				gtx = gtx.Disabled()
			}
			return p.layoutEntry(gtx, th, entry, t, moving)
		}))
	}
	dimensions := layout.Flex{Axis: layout.Vertical}.Layout(placardContext, children...)
	call := record.Stop()
	kept := p.leaving[:0]
	for _, entry := range p.leaving {
		if entry.swell.moving() {
			kept = append(kept, entry)
		}
	}
	clear(p.leaving[len(kept):])
	p.leaving = kept

	overlay := op.Record(gtx.Ops)
	position := image.Pt((window.X-dimensions.Size.X)/2, max(0, window.Y-dimensions.Size.Y-gtx.Dp(tokens.SizePlacardBottom)))
	offset := op.Offset(position).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	presentOverlay(gtx, overlay.Stop(), p.Preview != StateRest, window)
	return layout.Dimensions{Size: window}
}

// layoutEntry draws one placard at swell time t: while it moves its top edge
// swells up from the foot (or curls back down) and its words are clipped to
// the face.
func (p *Placard) layoutEntry(gtx layout.Context, th *theme.Theme, entry *placardEntry, t float64, moving bool) layout.Dimensions {
	height := gtx.Dp(tokens.SizePlacardHeight)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Pt(width, height)
	gtx.Constraints.Max = image.Pt(width, height)
	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(tokens.CutPlacard)
	shownFrom := 0
	rise := 0
	var step spatial.SwellStep
	if moving {
		risePx := float64(gtx.Dp(tokens.SizePlacardRise))
		if entry.leaving {
			step = spatial.SwellOut(t, risePx)
		} else {
			step = spatial.SwellIn(t, risePx, float64(gtx.Dp(tokens.SizePlacardOvershoot)))
		}
		rise = int(math.Round(step.Rise))
		h := float64(height)
		shownFrom = int(math.Round(step.Hidden*h + math.Max(0, -step.Bow)*tokens.SizePlacardSwellRatio*h/2))
	}
	offset := op.Offset(image.Pt(0, rise)).Push(gtx.Ops)
	area := clip.Rect(bounds).Push(gtx.Ops)
	if !entry.leaving {
		entry.area.Add(gtx.Ops)
	}
	if moving {
		face := spatial.Swell(float64(width), float64(height), float64(cut), step.Hidden, step.Bow*tokens.SizePlacardSwellRatio)
		fillSpatial(gtx.Ops, face, f32.Point{}, th.R.Sel)
	} else {
		Fill(gtx, th, bounds, cut, th.R.Sel)
		Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(tokens.SizeHairline)), th.R.Vein)
	}
	if shownFrom < height {
		aperture := clip.Rect(image.Rect(0, shownFrom, width, height)).Push(gtx.Ops)
		p.layoutWords(gtx, th, entry, bounds)
		aperture.Pop()
	}
	area.Pop()
	offset.Pop()
	return layout.Dimensions{Size: bounds.Max}
}

// layoutWords draws a placard's message, its action and its draining life blade
func (p *Placard) layoutWords(gtx layout.Context, th *theme.Theme, entry *placardEntry, bounds image.Rectangle) {
	width, height := bounds.Dx(), bounds.Dy()
	layout.Inset{Left: unit.Dp(tokens.SizePlacardInset), Right: unit.Dp(tokens.SizePlacardTrailingInset)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return centerY(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, rawText(th, th.T.Body, th.R.OnSel, entry.text)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if entry.action == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return entry.button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							semantic.Button.Add(gtx.Ops)
							semantic.LabelOp(entry.action).Add(gtx.Ops)
							semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
							actionHeight := gtx.Dp(tokens.SizePlacardActionHeight)
							labelContext := gtx
							labelContext.Constraints.Min = image.Point{}
							labelContext.Constraints.Max.X = max(0, labelContext.Constraints.Max.X-2*gtx.Dp(tokens.SizePlacardActionInset))
							labelContext.Constraints.Max.Y = actionHeight
							labelRecord := op.Record(gtx.Ops)
							labelDimensions := rawText(th, th.T.Label, th.R.OnSel, entry.action)(labelContext)
							labelCall := labelRecord.Stop()
							size := gtx.Constraints.Constrain(image.Pt(labelDimensions.Size.X+2*gtx.Dp(tokens.SizePlacardActionInset), actionHeight))
							actionBounds := image.Rectangle{Max: size}
							hovered := entry.button.Hovered() || p.Preview == StateHover || p.Preview == StatePressed
							hover := hoverValue(gtx, th, &entry.hover, hovered)
							if hover > 0 {
								Fill(gtx, th, actionBounds, gtx.Dp(th.Cut.Small), palette.SRGBAlpha(th.R.OnSel, th.R.Sel, tokens.AlphaHoverInk*hover))
							}
							Stroke(gtx, th, actionBounds, gtx.Dp(th.Cut.Small), max(1, gtx.Dp(tokens.SizeHairline)), th.R.OnSel)
							labelOffset := op.Offset(image.Pt((size.X-labelDimensions.Size.X)/2, (size.Y-labelDimensions.Size.Y)/2)).Push(gtx.Ops)
							labelCall.Add(gtx.Ops)
							labelOffset.Pop()
							return layout.Dimensions{Size: size}
						})
					})
				}),
			)
		})
	})
	remaining := float64(entry.left) / float64(tokens.MotionPlacardLife)
	remaining = max(0, min(1, remaining))
	bladeWidth := int(float64(width) * remaining)
	if bladeWidth <= 0 {
		return
	}
	blade := image.Rect(0, height-max(1, gtx.Dp(tokens.SizePlacardBlade)), bladeWidth, height)
	if th.Design.Profile().Round {
		// a round plane keeps the blade inside its corners
		cut := gtx.Dp(tokens.CutPlacard)
		plane := clip.Outline{Path: Shape(gtx, th, bounds, cut, cut, cut, cut)}.Op().Push(gtx.Ops)
		FillBlade(gtx, th, blade, th.R.OnSel)
		plane.Pop()
	} else {
		Blade(gtx.Ops, blade, th.R.OnSel)
	}
}

// Action returns and removes one activated notice action.
func (p *Placard) Action(gtx layout.Context) (int, bool) {
	for index, entry := range p.entries {
		clicked := entry.pending
		entry.pending = false
		if !clicked && entry.action != "" {
			clicked = entry.button.Clicked(gtx)
		}
		if clicked {
			id := entry.id
			p.entries = append(p.entries[:index], p.entries[index+1:]...)
			p.leave(entry)
			return id, true
		}
	}
	return 0, false
}
