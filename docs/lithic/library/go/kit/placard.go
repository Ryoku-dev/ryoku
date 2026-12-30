package kit

import (
	"image"
	"image/color"
	"math"
	"sort"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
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
	focus   anim.Tween
	started bool
	pending bool
	// leaving runs the swell out; a leaving placard takes no input
	leaving bool
	// styled says its life was set by the style it is drawn in
	styled bool
}

// Placard owns a bottom-edge stack of transient notices. A notice swells in
// from its foot and curls back into it as it goes; in a layer style it fades in
// while it grows.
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
	spec := th.Spec()
	for _, entry := range p.entries {
		if !entry.styled {
			entry.left += spec.Motion.PlacardLife - tokens.MotionPlacardLife
			entry.styled = true
		}
	}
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
		if !anim.Reduced() && spec.Look.SnackbarLife {
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	drawn := make([]*placardEntry, 0, len(p.entries)+len(p.leaving))
	drawn = append(drawn, p.entries...)
	drawn = append(drawn, p.leaving...)
	sort.Slice(drawn, func(a, b int) bool { return drawn[a].id < drawn[b].id })

	placardContext := overlayContentContext(gtx)
	placardContext.Constraints.Min = image.Point{}
	placardContext.Constraints.Max.X = min(window.X, dp(gtx, th.Spec().Size.PlacardWidthMax))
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
			duration := th.Spec().Motion.PlacardIn
			if entry.leaving {
				duration = spec.Motion.PlacardOut
			}
			if spec.Look.Layer {
				duration = spec.Motion.SpatialFast
				if entry.leaving {
					duration = spec.Motion.EffectsFast
				}
			}
			entry.swell.snap(0)
			entry.swell.run(gtx, 1, duration)
			entry.started = true
		}
		t := entry.swell.value(gtx)
		moving := t < 1
		if entry.leaving && !moving {
			continue // gone: this frame stays on screen, for nothing asks for another
		}
		if index > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: unit.Dp(th.Spec().Size.PlacardStackGap)}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if entry.leaving {
				gtx = gtx.Disabled()
			}
			if spec.Look.Layer {
				return p.layoutSoft(gtx, th, entry, float32(t))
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
	position := image.Pt((window.X-dimensions.Size.X)/2, max(0, window.Y-dimensions.Size.Y-dp(gtx, th.Spec().Size.PlacardBottom)))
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
	height := dp(gtx, th.Spec().Size.PlacardHeight)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Pt(width, height)
	gtx.Constraints.Max = image.Pt(width, height)
	bounds := image.Rect(0, 0, width, height)
	corner := partCorner(gtx, th, th.Spec().Corner.Snackbar, bounds)
	shownFrom := 0
	rise := 0
	var step spatial.SwellStep
	if moving {
		risePx := float64(dp(gtx, th.Spec().Size.PlacardRise))
		if entry.leaving {
			step = spatial.SwellOut(t, risePx)
		} else {
			step = spatial.SwellIn(t, risePx, float64(dp(gtx, th.Spec().Size.PlacardOvershoot)))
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
		face := spatial.Swell(float64(width), float64(height), float64(corner), step.Hidden, step.Bow*tokens.SizePlacardSwellRatio)
		fillSpatial(gtx.Ops, face, f32.Point{}, th.R.Paint(th.Spec().Paint.Snackbar))
	} else {
		fillPart(gtx, th, bounds, even(corner), th.R.Paint(th.Spec().Paint.Snackbar))
		strokePart(gtx, th, bounds, even(corner), max(1, dp(gtx, th.Spec().Size.Hairline)), th.R.Paint(th.Spec().Paint.SnackbarStroke))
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

// layoutSoft draws one placard of a layer style at t of its way: it fades in while it grows,
// and fades out faster.
func (p *Placard) layoutSoft(gtx layout.Context, th *theme.Theme, entry *placardEntry, t float32) layout.Dimensions {
	spec := th.Spec()
	bounds := image.Rect(0, 0, gtx.Constraints.Max.X, dp(gtx, spec.Size.PlacardHeight))
	gtx.Constraints = layout.Exact(bounds.Max)
	shown, scale := float32(1), float32(1)
	if t < 1 {
		shown = min(1, t*float32(spec.Motion.SpatialFast)/float32(max(1, spec.Motion.EffectsFast)))
		scale = lerp32(spec.Size.OpenScaleRatio, 1, anim.Bezier(spec.Motion.CurveMark, t))
		if entry.leaving {
			shown, scale = 1-t, lerp32(1, spec.Size.OpenScaleRatio, anim.Bezier(spec.Motion.CurveTint, t))
		}
	}
	middle := f32.Pt(float32(bounds.Dx())/2, float32(bounds.Dy())/2)
	defer op.Affine(f32.Affine2D{}.Scale(middle, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	drawOverlay(gtx, th, bounds, spec.Corner.Snackbar, spec.Paint.Snackbar, spec.Paint.SnackbarStroke, spec.Shadow.Snackbar, 1)
	area := clip.Rect(bounds).Push(gtx.Ops)
	if !entry.leaving {
		entry.area.Add(gtx.Ops)
	}
	p.layoutWords(within(gtx, th, th.R.Paint(spec.Paint.Snackbar), false), th, entry, bounds)
	area.Pop()
	return layout.Dimensions{Size: bounds.Max}
}

// layoutWords draws a placard's message, its action and its draining life blade
func (p *Placard) layoutWords(gtx layout.Context, th *theme.Theme, entry *placardEntry, bounds image.Rectangle) {
	spec := th.Spec()
	width, height := bounds.Dx(), bounds.Dy()
	layout.Inset{Left: unit.Dp(th.Spec().Size.PlacardInset), Right: unit.Dp(th.Spec().Size.PlacardTrailingInset)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return centerY(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, rawText(th, th.T.Body, th.R.Paint(spec.Paint.SnackbarInk), entry.text)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if entry.action == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return entry.button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							semantic.Button.Add(gtx.Ops)
							semantic.LabelOp(entry.action).Add(gtx.Ops)
							semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
							actionInk := th.R.Paint(spec.Paint.SnackbarAction)
							actionHeight := dp(gtx, th.Spec().Size.PlacardActionHeight)
							labelContext := gtx
							labelContext.Constraints.Min = image.Point{}
							labelContext.Constraints.Max.X = max(0, labelContext.Constraints.Max.X-2*dp(gtx, th.Spec().Size.PlacardActionInset))
							labelContext.Constraints.Max.Y = actionHeight
							labelRecord := op.Record(gtx.Ops)
							labelDimensions := rawText(th, th.T.Label, actionInk, entry.action)(labelContext)
							labelCall := labelRecord.Stop()
							size := gtx.Constraints.Constrain(image.Pt(labelDimensions.Size.X+2*dp(gtx, th.Spec().Size.PlacardActionInset), actionHeight))
							actionBounds := image.Rectangle{Max: size}
							hovered := entry.button.Hovered() || p.Preview == StateHover || p.Preview == StatePressed
							hover := hoverValue(gtx, th, &entry.hover, hovered)
							corner := even(partCorner(gtx, th, spec.Corner.Button, actionBounds))
							if spec.Look.Layer {
								press := float32(0)
								if entry.button.Pressed() || p.Preview == StatePressed {
									press = 1
								}
								fill := stateFill(th, color.NRGBA{}, actionInk, hover, heldFill(th, press))
								fillPart(gtx, th, actionBounds, corner, shown(gtx, th, fill))
								ripple(gtx, th, &entry.button, actionBounds, corner, actionInk, fill, p.Preview == StatePressed)
								focusRing(gtx, th, actionBounds, corner, focusValue(gtx, th, &entry.focus, gtx.Focused(&entry.button.Clickable)))
							}
							if hover > 0 && !spec.Look.Layer {
								Fill(gtx, th, actionBounds, gtx.Dp(th.Cut.Small), palette.SRGBAlpha(actionInk, th.R.Paint(th.Spec().Paint.Snackbar), th.Spec().Alpha.HoverInk*hover))
							}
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
	if !spec.Look.SnackbarLife {
		return
	}
	remaining := float64(entry.left) / float64(spec.Motion.PlacardLife)
	remaining = max(0, min(1, remaining))
	bladeWidth := int(float64(width) * remaining)
	if bladeWidth > 0 {
		Blade(gtx.Ops, image.Rect(0, height-max(1, dp(gtx, spec.Size.PlacardBlade)), bladeWidth, height), th.R.Sel)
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
