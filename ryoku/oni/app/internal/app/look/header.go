package look

import (
	"gioui.org/io/semantic"
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"ryoku-i18n"
)

type FactKind uint8

const (
	FactText FactKind = iota
	FactLink
	FactToken
	// a trait in amber, for what will be destroyed: Lithic's Disposable rule
	FactMark
)

type HeaderFact struct {
	Text  string
	Kind  FactKind
	Crumb bool
}

type HeaderAction struct {
	Icon        *widget.Icon
	Label       string
	Description string
	Trail       layout.Widget
	// the view this action is showing now
	On, Gold, Busy bool
	Disabled       bool
}

// PaneHeaderContent is what a pane's header says: its title, at most one
// sentence of state under it, and the pane's actions at the far end.
type PaneHeaderContent struct {
	Title string
	// one sentence of state in fg2 under the title
	State     string
	Facts     []HeaderFact
	Claim     string
	ClaimTone palette.Tone
	Actions   []HeaderAction
	Menu      []kit.MenuItem
	// a conversation names what is open in title, a page or board in section
	Conversation bool
	// draws the vein that says content passed under the header
	Scrolled bool
}

func (content PaneHeaderContent) titleStyle(th *Theme) TextStyle {
	if content.Conversation {
		return th.T.Title
	}
	return th.T.Section
}

type headerAction struct {
	icon   kit.IconPlaque
	plaque kit.Plaque
	label  kit.Click
	hover  anim.Tween
}

type PaneHeader struct {
	Preview kit.State
	// Cap is the width of the column the page under the header keeps, when
	// it keeps one: on a wide pane the header's actions end where the column
	// ends, not at the pane's far edge.
	Cap unit.Dp

	actions  []headerAction
	links    []kit.Click
	overflow kit.IconPlaque
	menu     kit.Menu
	vein     anim.Tween

	action int
	link   int
	item   int
}

func (header *PaneHeader) ActionClicked() (int, bool) { return take(&header.action) }

func (header *PaneHeader) LinkClicked() (int, bool) { return take(&header.link) }

func (header *PaneHeader) MenuClicked() (int, bool) { return take(&header.item) }

// one-based latch so the zero value means nothing happened
func take(latch *int) (int, bool) {
	value := *latch
	*latch = 0
	return value - 1, value > 0
}

func (header *PaneHeader) Layout(
	gtx layout.Context,
	th *Theme,
	overlays *Overlays,
	content PaneHeaderContent,
) layout.Dimensions {
	header.update(gtx, content)
	height := gtx.Dp(PaneHeaderHeight)
	if content.State != "" {
		height = max(height, 2*gtx.Dp(13)+gtx.Sp(content.titleStyle(th).Line)+gtx.Dp(2)+gtx.Sp(th.T.Detail.Line))
	}
	size := image.Pt(gtx.Constraints.Max.X, min(height, gtx.Constraints.Max.Y))
	gtx.Constraints = layout.Exact(size)
	// flex aligns to its tallest child, not to its own height, so the row is measured free and centred here
	// a wide header stands in as far as the place's head above it, so the two read as one edge
	side := gtx.Dp(21)
	if size.X >= gtx.Dp(600) {
		side = gtx.Dp(PlaceBarInset)
	}
	row := gtx
	right := size.X - side
	if header.Cap > 0 && size.X >= gtx.Dp(600) {
		right = min(right, side+gtx.Dp(header.Cap))
	}
	row.Constraints = layout.Constraints{Max: image.Pt(max(0, right-side), size.Y)}
	MiddleLeft(row, side, size.Y, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return header.layoutIdentity(gtx, th, content) }),
			layout.Rigid(layout.Spacer{Width: 13}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return header.layoutActions(gtx, th, overlays, content) }),
		)
	})
	header.layoutVein(gtx, th, content.Scrolled)
	return layout.Dimensions{Size: size}
}

func (header *PaneHeader) update(gtx layout.Context, content PaneHeaderContent) {
	for len(header.actions) < len(content.Actions) {
		header.actions = append(header.actions, headerAction{})
	}
	for len(header.links) < len(content.Facts) {
		header.links = append(header.links, kit.Click{})
	}
	for index, action := range content.Actions {
		state := &header.actions[index]
		clicked := state.icon.Clicked(gtx)
		if state.plaque.Clicked(gtx) {
			clicked = true
		}
		if state.label.Clicked(gtx) {
			clicked = true
		}
		if clicked && !action.Disabled && !action.Busy {
			header.action = index + 1
		}
	}
	for index, fact := range content.Facts {
		if header.links[index].Clicked(gtx) && fact.Kind == FactLink {
			header.link = index + 1
		}
	}
}

// facts that don't fit are clipped whole, never squeezed
func (header *PaneHeader) layoutIdentity(gtx layout.Context, th *Theme, content PaneHeaderContent) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(content.Facts) > 0 || content.Claim != "" {
				gtx.Constraints.Max.X = gtx.Constraints.Max.X * 3 / 5
			}
			gtx.Constraints.Min.X = 0
			return kit.Text(th.Theme, content.titleStyle(th), th.R.Fg, content.Title)(gtx)
		}),
	}
	// the claim goes before the facts, facts are what a narrow header can lose
	if content.Claim != "" {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: 13}.Layout),
			layout.Rigid(kit.Claim(th.Theme, content.ClaimTone, content.Claim)),
		)
	}
	if len(content.Facts) > 0 {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: 13}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return header.layoutFacts(gtx, th, content) }),
		)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	defer area.Pop()
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if content.State == "" {
		return line(gtx)
	}
	gtx.Constraints.Min.Y = 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		layout.Rigid(layout.Spacer{Height: 2}.Layout),
		layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, content.State)),
	)
}

func (header *PaneHeader) layoutFacts(gtx layout.Context, th *Theme, content PaneHeaderContent) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(content.Facts)*2)
	for index, fact := range content.Facts {
		if index > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if fact.Crumb {
					return layout.Inset{Left: 2, Right: 2}.Layout(gtx, IconWidget(Icon.ChevronRight, 14, th.R.Fg3))
				}
				return layout.Spacer{Width: th.Sp.S3}.Layout(gtx)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return header.layoutFact(gtx, th, index, fact)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (header *PaneHeader) layoutFact(gtx layout.Context, th *Theme, index int, fact HeaderFact) layout.Dimensions {
	switch fact.Kind {
	case FactToken:
		return TokenChip(th, fact.Text)(gtx)
	case FactMark:
		return kit.Marks(th.Theme, []kit.Mark{{Text: fact.Text, Attention: true}})(gtx)
	case FactLink:
		return Link(gtx, th, &header.links[index], fact.Text)
	default:
		return kit.Text(th.Theme, th.T.Caption, th.R.Fg3, fact.Text)(gtx)
	}
}

func (header *PaneHeader) layoutActions(gtx layout.Context, th *Theme, overlays *Overlays, content PaneHeaderContent) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(content.Actions)*2+2)
	for index, action := range content.Actions {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: 4}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return header.layoutAction(gtx, th, overlays, &header.actions[index], action)
		}))
	}
	if len(content.Menu) > 0 {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: 4}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return header.layoutOverflow(gtx, th, overlays, content)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (header *PaneHeader) layoutAction(
	gtx layout.Context,
	th *Theme,
	overlays *Overlays,
	state *headerAction,
	action HeaderAction,
) layout.Dimensions {
	if action.Disabled || action.Busy {
		gtx = gtx.Disabled()
	}
	body := func(gtx layout.Context) layout.Dimensions {
		if action.Label == "" && action.Trail == nil {
			state.icon.Icon, state.icon.Description = action.Icon, action.Description
			state.icon.Small, state.icon.Preview = true, header.Preview
			state.icon.Kind = kit.PlaqueQuiet
			if action.On {
				state.icon.Kind = kit.PlaqueOn
			} else if action.Gold {
				state.icon.Kind = kit.PlaqueGold
			}
			if action.Busy {
				return Working{Active: true, Size: 16}.Layout(gtx, th.Theme)
			}
			return state.icon.Layout(gtx, th.Theme)
		}
		if action.Trail == nil {
			state.plaque.Icon, state.plaque.Label = action.Icon, action.Label
			state.plaque.Small, state.plaque.Busy, state.plaque.Preview = true, action.Busy, header.Preview
			state.plaque.Kind = kit.PlaqueTonal
			if action.On {
				state.plaque.Kind = kit.PlaqueOn
			} else if action.Gold {
				state.plaque.Kind = kit.PlaqueGold
			}
			return state.plaque.Layout(gtx, th.Theme)
		}
		return header.layoutLabelled(gtx, th, state, action)
	}
	return body(gtx)
}

// the attached status needs one hit target with the label, unlike a plain plaque
func (header *PaneHeader) layoutLabelled(gtx layout.Context, th *Theme, state *headerAction, action HeaderAction) layout.Dimensions {
	height := gtx.Dp(32)
	cut := gtx.Dp(th.Cut.Small)
	return state.label.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		name := action.Description
		if name == "" {
			name = action.Label
		}
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
		hovered := state.label.Hovered() || header.Preview == kit.StateHover
		hover := transition(gtx, &state.hover, hovered && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
		// a secondary verb is tonal: the fill shows the cut, a hairline alone reads as a ring
		ink, fill := th.R.Fg, palette.Mix(th.R.Field, th.R.Fg, tokens.AlphaHoverPlane*hover)
		if action.On {
			ink, fill = th.R.OnSel, palette.Mix(th.R.Sel, th.R.Fg, tokens.AlphaHoverPlane*hover)
		} else if action.Gold {
			ink, fill = th.R.OnGold, palette.Mix(th.R.Gold, th.R.Fg, tokens.AlphaHoverPlane*hover)
		}
		if !gtx.Source.Enabled() {
			ink, fill = palette.WithAlpha(ink, tokens.AlphaDisabled), palette.WithAlpha(fill, tokens.AlphaDisabled)
		}
		record := op.Record(gtx.Ops)
		content := gtx
		content.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, height)}
		dimensions := layout.Inset{Left: 10, Right: 10}.Layout(content, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 5)
			if action.Icon != nil {
				children = append(children, layout.Rigid(IconWidget(action.Icon, 17, ink)), layout.Rigid(layout.Spacer{Width: 6}.Layout))
			}
			if action.Label != "" {
				children = append(children, layout.Rigid(kit.RawText(th.Theme, th.T.Label, ink, action.Label)))
			}
			if action.Trail != nil {
				if action.Label != "" {
					children = append(children, layout.Rigid(layout.Spacer{Width: 8}.Layout))
				}
				children = append(children, layout.Rigid(action.Trail))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
		call := record.Stop()
		bounds := image.Rect(0, 0, dimensions.Size.X, height)
		kit.Fill(gtx, th.Theme, bounds, cut, fill)
		offset := op.Offset(image.Pt(0, (height-dimensions.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		return layout.Dimensions{Size: bounds.Max}
	})
}

func (header *PaneHeader) layoutOverflow(gtx layout.Context, th *Theme, overlays *Overlays, content PaneHeaderContent) layout.Dimensions {
	header.overflow.Icon, header.overflow.Description = Icon.More, i18n.T("More")
	header.overflow.Small, header.overflow.Kind, header.overflow.Preview = true, kit.PlaqueQuiet, header.Preview
	tag := &header.overflow.Clickable
	if header.overflow.Clicked(gtx) && overlays != nil {
		if overlays.IsOpen(tag) {
			overlays.Close(tag)
		} else {
			items := content.Menu
			size := gtx.Dp(32)
			overlays.Open(tag, overlays.AnchorOf(tag, image.Pt(size, size)), Placement{Align: End}, func(gtx layout.Context) layout.Dimensions {
				dimensions := header.menu.Layout(gtx, th.Theme, items)
				if item, ok := header.menu.Clicked(gtx); ok {
					header.item = item + 1
					overlays.Close(tag)
				}
				return dimensions
			})
		}
	}
	if overlays != nil && overlays.IsOpen(tag) {
		header.overflow.Kind = kit.PlaqueOn
	}
	return header.overflow.Layout(gtx, th.Theme)
}

func (header *PaneHeader) layoutVein(gtx layout.Context, th *Theme, scrolled bool) {
	alpha := transition(gtx, &header.vein, scrolled, th.Motion.HoverIn, th.Motion.HoverOut)
	if alpha <= 0 {
		return
	}
	line := max(1, gtx.Dp(1))
	bounds := image.Rect(0, gtx.Constraints.Max.Y-line, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Vein, alpha), clip.Rect(bounds).Op())
}
