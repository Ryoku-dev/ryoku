package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

const overlayExtent = 1 << 20

const overlayHostValue = "lithic.kit.overlay-host"

var activePopover *Popover

// Popover places deferred content beside an anchor and owns its click-away catcher.
type Popover struct {
	Open    bool
	Opener  any
	Preview State
	// Viewport is the available window rectangle in anchor-local coordinates.
	// When empty, Layout uses its local constraints, without assuming room above.
	Viewport image.Rectangle

	contentRect image.Rectangle
	focusTag    int
	outsideTag  int
	blockerTag  int
	wasOpen     bool
	visible     bool
	fold        unfold
	grow        growth
	spec        *design.Spec
	focusState  overlayFocus
	last        lastLook
	parent      *Popover
}

// Close dismisses the popover and restores keyboard focus to its opener.
func (p *Popover) Close(gtx layout.Context) {
	p.Open = false
	if activePopover == p {
		activePopover = nil
		if p.parent != nil && p.parent.Open {
			activePopover = p.parent
		}
	}
	p.restoreFocus(gtx)
}

// popoverWithin reports whether child opened inside ancestor's content.
func popoverWithin(child, ancestor *Popover) bool {
	for current := child.parent; current != nil; current = current.parent {
		if current == ancestor {
			return true
		}
	}
	return false
}

func (p *Popover) restoreFocus(gtx layout.Context) {
	if p.Opener != nil {
		gtx.Execute(key.FocusCmd{Tag: p.Opener})
	}
}

func overlayContentContext(gtx layout.Context) layout.Context {
	values := make(map[string]any, len(gtx.Values)+1)
	for key, value := range gtx.Values {
		values[key] = value
	}
	values[overlayHostValue] = true
	gtx.Values = values
	return gtx
}

func deferOverlay(gtx layout.Context, call op.CallOp) {
	if hosted, _ := gtx.Values[overlayHostValue].(bool); hosted {
		call.Add(gtx.Ops)
		return
	}
	op.Defer(gtx.Ops, call)
}

func presentOverlay(gtx layout.Context, call op.CallOp, preview bool, bounds image.Point) {
	if preview {
		area := clip.Rect{Max: bounds}.Push(gtx.Ops)
		call.Add(gtx.Ops)
		area.Pop()
		return
	}
	deferOverlay(gtx, call)
}

// placePopover chooses a side without moving content over its opener.
// Content is measured against the larger side before placement.
func placePopover(viewport, anchor image.Rectangle, content image.Point, gap, margin int) image.Point {
	below, above := popoverRoom(viewport, anchor, gap, margin)
	content.Y = min(content.Y, max(below, above))
	x := clampCoordinate(anchor.Min.X, viewport.Min.X+margin, viewport.Max.X-margin-content.X)
	y := max(anchor.Max.Y+gap, viewport.Min.Y+margin)
	if content.Y > below && (content.Y <= above || above > below) {
		y = min(anchor.Min.Y-gap, viewport.Max.Y-margin) - content.Y
	}
	return image.Pt(x, y)
}

func popoverRoom(viewport, anchor image.Rectangle, gap, margin int) (below, above int) {
	below = max(0, viewport.Max.Y-margin-max(anchor.Max.Y+gap, viewport.Min.Y+margin))
	above = max(0, min(anchor.Min.Y-gap, viewport.Max.Y-margin)-viewport.Min.Y-margin)
	return
}

func clampCoordinate(value, low, high int) int {
	if high < low {
		return low
	}
	return max(low, min(value, high))
}

// dismiss closes the popover from inside it, restoring the opener's focus and
// starting the exit.
func (p *Popover) dismiss(gtx layout.Context) {
	p.Close(gtx)
	p.wasOpen = false
	p.turn(gtx, false)
}

// turn starts the way in or out that the style asks for
func (p *Popover) turn(gtx layout.Context, open bool) {
	if p.spec.Look.Open == "grow" {
		p.grow.turn(gtx, p.spec, open)
		return
	}
	p.fold.turn(gtx, &p.spec.Motion, open)
}

// overlayFocus is how an open overlay and its content share keyboard focus:
// the overlay says whether it holds focus itself, and the content says
// whether one of its parts does and which part can take focus first. An
// overlay inside another's content links to it through parent, so focus in
// the inner one counts as within the outer one too.
type overlayFocus struct {
	idle   bool
	within bool
	first  event.Tag
	parent *overlayFocus
	owner  *Popover
}

const overlayFocusValue = "lithic.kit.overlay-focus"

func overlayFocusOf(gtx layout.Context) *overlayFocus {
	state, _ := gtx.Values[overlayFocusValue].(*overlayFocus)
	return state
}

// noteOverlayFocus tells the enclosing overlays about tag: the nearest one
// remembers the first enabled part, and every one up the chain learns when
// it holds focus.
func noteOverlayFocus(gtx layout.Context, tag event.Tag) {
	state := overlayFocusOf(gtx)
	if state == nil {
		return
	}
	if state.first == nil && gtx.Source.Enabled() {
		state.first = tag
	}
	if !gtx.Focused(tag) {
		return
	}
	for ; state != nil; state = state.parent {
		state.within = true
	}
}

// NoteFocus tells the enclosing Popover or Dialog about a host's own control
// that takes keyboard focus, as kit fields and clickables tell it of
// themselves: focus on tag counts as inside the overlay, and a dialog that
// opens with nothing focused may move focus there first. Call it with the
// control's focus tag while laying the control out.
func NoteFocus(gtx layout.Context, tag event.Tag) { noteOverlayFocus(gtx, tag) }

func enclosingPopover(state *overlayFocus) *Popover {
	for ; state != nil; state = state.parent {
		if state.owner != nil {
			return state.owner
		}
	}
	return nil
}

// Layout draws anchor in flow and content in the deferred overlay layer.
func (p *Popover) Layout(gtx layout.Context, anchor, content layout.Widget) layout.Dimensions {
	return p.layout(gtx, design.For(design.Lithic), anchor, content)
}

// LayoutIn is Layout opening and closing as th's style does: it unfolds from its
// anchor's edge, or fades in while it grows from there (look.open).
func (p *Popover) LayoutIn(gtx layout.Context, th *theme.Theme, anchor, content layout.Widget) layout.Dimensions {
	return p.layout(gtx, th.Spec(), anchor, content)
}

func (p *Popover) layout(gtx layout.Context, spec *design.Spec, anchor, content layout.Widget) layout.Dimensions {
	p.spec = spec
	anchorContext := gtx
	anchorContext.Constraints.Min.Y = 0
	anchorDimensions := anchor(anchorContext)
	opening := p.Open && (!p.wasOpen || !p.visible)
	closing := !p.Open && p.wasOpen

	outer := overlayFocusOf(gtx)
	p.parent = enclosingPopover(outer)
	if p.Preview == StateRest && p.Open {
		switch {
		case activePopover == nil, activePopover == p, popoverWithin(p, activePopover):
			activePopover = p
		case popoverWithin(activePopover, p):
			// a popover open inside this one stays the active one
		default:
			activePopover.Close(gtx)
			activePopover = p
		}
	}
	if opening {
		p.visible = true
		p.turn(gtx, true)
	}
	if closing {
		p.turn(gtx, false)
		p.restoreFocus(gtx)
		if activePopover == p {
			activePopover = nil
		}
	}
	p.wasOpen = p.Open
	if !p.visible {
		p.contentRect = image.Rectangle{}
		return anchorDimensions
	}

	if p.Open {
		focusArea := clip.Rect(image.Rectangle{Max: anchorDimensions.Size}).Push(gtx.Ops)
		event.Op(gtx.Ops, &p.focusTag)
		focusArea.Pop()
		p.focusState = overlayFocus{idle: opening || gtx.Focused(&p.focusTag), parent: outer, owner: p}
		if opening {
			gtx.Execute(key.FocusCmd{Tag: &p.focusTag})
		}
		if outer != nil && gtx.Focused(&p.focusTag) {
			for state := outer; state != nil; state = state.parent {
				state.within = true
			}
		}
		for {
			value, ok := gtx.Event(pointer.Filter{Target: &p.outsideTag, Kinds: pointer.Press})
			if !ok {
				break
			}
			press, ok := value.(pointer.Event)
			if ok && !press.Position.Round().In(p.contentRect) {
				p.dismiss(gtx)
			}
		}
	} else {
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &p.blockerTag, Kinds: pointer.Press | pointer.Release}); !ok {
				break
			}
		}
	}

	if p.Preview != StateRest && p.Open {
		p.fold.snap(1)
		p.grow.snap(gtx)
	}
	grows := spec.Look.Open == "grow"
	moving := false
	if grows {
		moving = p.grow.step(gtx)
	} else {
		moving = p.fold.step(gtx)
	}
	if !p.Open && !moving {
		p.visible = false
		p.contentRect = image.Rectangle{}
		return anchorDimensions
	}

	window := gtx.Constraints.Max
	viewport := p.Viewport
	if viewport.Empty() || p.Preview != StateRest {
		viewport = image.Rectangle{Max: window}
	}
	anchorRect := image.Rectangle{Max: anchorDimensions.Size}
	gap, margin := dp(gtx, spec.Size.PopoverAnchorGap), dp(gtx, tokens.SizePopoverAnchorGap)
	below, above := popoverRoom(viewport, anchorRect, gap, margin)
	contentContext := overlayContentContext(gtx)
	if p.Open {
		contentContext.Values[overlayFocusValue] = &p.focusState
	} else {
		contentContext = contentContext.Disabled()
	}
	contentContext.Constraints.Min = image.Point{}
	contentContext.Constraints.Max = image.Pt(max(0, viewport.Dx()-2*margin), max(below, above))
	var contentDimensions layout.Dimensions
	var contentCall op.CallOp
	if spec.Look.Layer {
		contentDimensions, contentCall = p.last.layout(contentContext, p.Open, content)
	} else {
		contentRecord := op.Record(gtx.Ops)
		contentDimensions = content(contentContext)
		contentCall = contentRecord.Stop()
	}
	if p.Open {
		// Escape is read after the content, so a focused part that uses it
		// (a Search with text, an inner popover) takes it first
		escape := key.Filter{Name: key.NameEscape}
		if p.Preview != StateRest {
			escape.Focus = &p.focusTag
		}
		for {
			value, ok := gtx.Event(escape)
			if !ok {
				break
			}
			if keyEvent, ok := value.(key.Event); ok && keyEvent.State == key.Press {
				p.dismiss(gtx)
			}
		}
		if p.Open && !opening && !p.focusState.within && !gtx.Focused(&p.focusTag) {
			// focus left the popover and its content, so bring it back
			gtx.Execute(key.FocusCmd{Tag: &p.focusTag})
		}
	}

	position := placePopover(viewport, anchorRect, contentDimensions.Size, gap, margin)
	p.contentRect = image.Rectangle{Min: position, Max: position.Add(contentDimensions.Size)}
	edge := spatial.EdgeTop
	if position.Y >= anchorRect.Max.Y {
		edge = spatial.EdgeBottom
	}

	overlay := op.Record(gtx.Ops)
	catcherBounds := image.Rect(-overlayExtent, -overlayExtent, overlayExtent, overlayExtent)
	if p.Preview != StateRest {
		catcherBounds = image.Rectangle{Max: window}
	}
	catcher := clip.Rect(catcherBounds).Push(gtx.Ops)
	if p.Open {
		event.Op(gtx.Ops, &p.outsideTag)
	} else {
		event.Op(gtx.Ops, &p.blockerTag)
	}
	catcher.Pop()
	offset := op.Offset(position).Push(gtx.Ops)
	switch {
	case moving && grows:
		p.grow.draw(gtx, spec, contentDimensions.Size, edge == spatial.EdgeTop, contentCall)
	case moving:
		// content shows at full contrast, clipped to the face, never faded or slid
		size := contentDimensions.Size
		face := spatial.Dropdown(float64(size.X), float64(size.Y), p.fold.reveal, p.fold.bend,
			float64(min(dp(gtx, spec.Corner.Menu), size.X/2, size.Y/2)), float64(dp(gtx, spec.Size.DropdownCrest)), edge)
		area := clip.Outline{Path: spatialPath(gtx.Ops, face, f32.Point{})}.Op().Push(gtx.Ops)
		contentCall.Add(gtx.Ops)
		area.Pop()
	default:
		contentCall.Add(gtx.Ops)
	}
	if spec.Look.Layer && !p.Open {
		blockInput(gtx, contentDimensions.Size, &p.blockerTag)
	}
	offset.Pop()
	presentOverlay(gtx, overlay.Stop(), p.Preview != StateRest, window)
	return anchorDimensions
}
