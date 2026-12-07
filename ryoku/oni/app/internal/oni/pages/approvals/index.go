package approvals

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"

	"ryoku/oni/app/internal/oni/widgets"
)

// section is one part of the page: a line of the index and the pane it opens.
type section int

const (
	waitingSection section = iota
	rulesSection
	grantsSection
	shieldSection
	sectionCount
)

// routes are the sections' names in a route, in index order.
var routes = [sectionCount]string{"waiting", "rules", "grants", "shield"}

// sectionFor reads a route's sub; anything it does not know is the first section.
func sectionFor(sub string) section {
	for index, name := range routes {
		if name == sub {
			return section(index)
		}
	}
	return waitingSection
}

func (s section) title() string {
	switch s {
	case rulesSection:
		return i18n.T("Rules")
	case grantsSection:
		return i18n.T("Standing grants")
	case shieldSection:
		return i18n.T("Shield")
	}
	return i18n.T("Waiting now")
}

// entry is what one line of the index says beside its name: how the
// section stands, in a word or a count.
type entry struct {
	fact string
	// tone marks a section that needs the reader; Idle marks nothing.
	tone palette.Tone
}

type indexLine struct {
	click        kit.Click
	hover, focus anim.Tween
}

// index is the page's own list of its sections. In a wide pane it stands
// beside the work pane with one selection wash that travels between its
// lines; in a narrow one it is a strip of tabs over it.
type index struct {
	lines   [sectionCount]indexLine
	wash    anim.Tween
	tabs    kit.Tabs
	chosen  section
	pending bool
}

// Chosen reports and clears a section the reader picked.
func (ix *index) Chosen() (section, bool) {
	picked := ix.pending
	ix.pending = false
	return ix.chosen, picked
}

func (ix *index) choose(s section) {
	ix.chosen, ix.pending = s, true
}

// eased moves a tween to on or off with the times a kit control uses.
func eased(gtx layout.Context, tween *anim.Tween, on bool, in, out time.Duration) float32 {
	tween.Ease = anim.EaseChisel
	if on {
		tween.Duration = in
		tween.Set(gtx, 1)
	} else {
		tween.Duration = out
		tween.Set(gtx, 0)
	}
	return tween.Value(gtx)
}

// update takes the presses and the arrow keys of the lines.
func (ix *index) update(gtx layout.Context, selected section) {
	for i := range ix.lines {
		l := &ix.lines[i]
		if l.click.Clicked(gtx) && section(i) != selected {
			ix.choose(section(i))
		}
		for {
			event, ok := gtx.Event(
				key.Filter{Focus: &l.click.Clickable, Name: key.NameUpArrow},
				key.Filter{Focus: &l.click.Clickable, Name: key.NameDownArrow},
				key.Filter{Focus: &l.click.Clickable, Name: key.NameHome},
				key.Filter{Focus: &l.click.Clickable, Name: key.NameEnd},
			)
			if !ok {
				break
			}
			pressed, ok := event.(key.Event)
			if !ok || pressed.State != key.Press {
				continue
			}
			next := i
			switch pressed.Name {
			case key.NameUpArrow:
				next = max(0, i-1)
			case key.NameDownArrow:
				next = min(int(sectionCount)-1, i+1)
			case key.NameHome:
				next = 0
			case key.NameEnd:
				next = int(sectionCount) - 1
			}
			if next != i {
				ix.choose(section(next))
				gtx.Execute(key.FocusCmd{Tag: &ix.lines[next].click.Clickable})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
}

// layout draws the index as a column of lines.
func (ix *index) layout(gtx layout.Context, th *theme.Theme, entries [sectionCount]entry, selected section) layout.Dimensions {
	ix.update(gtx, selected)
	width := gtx.Constraints.Max.X
	row, gap := gtx.Dp(44), gtx.Dp(th.Sp.S1)
	cut := gtx.Dp(th.Cut.Small)
	pad := gtx.Dp(th.Sp.S3)

	ix.wash.Duration, ix.wash.Ease = th.Motion.Move, anim.EaseChisel
	ix.wash.Set(gtx, float32(int(selected)*(row+gap)))
	at := int(ix.wash.Value(gtx) + .5)
	kit.Fill(gtx, th, image.Rect(0, at, width, at+row), cut, th.R.Select())

	for i := range ix.lines {
		l := &ix.lines[i]
		s := section(i)
		e := entries[i]
		top := i * (row + gap)
		bounds := image.Rectangle{Max: image.Pt(width, row)}
		offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
		line := gtx
		line.Constraints = layout.Exact(bounds.Size())
		l.click.Layout(line, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(s.title()).Add(gtx.Ops)
			semantic.DescriptionOp(e.fact).Add(gtx.Ops)
			semantic.SelectedOp(s == selected).Add(gtx.Ops)
			semantic.EnabledOp(true).Add(gtx.Ops)
			on := s == selected
			if hover := eased(gtx, &l.hover, l.click.Hovered() && !on, th.Motion.HoverIn, th.Motion.HoverOut); hover > 0 {
				kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
			}
			if l.click.Pressed() && !on {
				kit.Fill(gtx, th, bounds, cut, th.R.Press())
			}
			name, quiet := th.R.Fg, th.R.Fg2
			if on {
				name, quiet = th.R.OnContainer, th.R.OnContainer
			}
			numeral, numeralDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.LayoutTracked(gtx, th, th.T.MonoSm, quiet, .8, kit.Pad2(i+1))
			})
			place(gtx, image.Pt(pad, (row-numeralDims.Size.Y)/2), numeral)
			fact, factDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				if e.tone == palette.Idle {
					return caps(gtx, th, quiet, e.fact)
				}
				return countChip(e).Layout(gtx, th)
			})
			place(gtx, image.Pt(width-pad-factDims.Size.X, (row-factDims.Size.Y)/2), fact)
			left := pad + numeralDims.Size.X + gtx.Dp(th.Sp.S3)
			title, titleDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, width-pad-factDims.Size.X-gtx.Dp(th.Sp.S2)-left)
				return kit.Label{Style: th.T.Label, Color: name, MaxLines: 1}.Layout(gtx, th, s.title())
			})
			place(gtx, image.Pt(left, (row-titleDims.Size.Y)/2), title)
			return layout.Dimensions{Size: bounds.Size()}
		})
		focus := eased(gtx, &l.focus, gtx.Focused(&l.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		kit.FocusRingAlpha(gtx, th, bounds, cut, focus)
		offset.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, int(sectionCount)*(row+gap)-gap)}
}

// layoutTabs draws the index as a strip of tabs, for a pane too narrow to
// keep a column beside the work.
func (ix *index) layoutTabs(gtx layout.Context, th *theme.Theme, entries [sectionCount]entry, selected section) layout.Dimensions {
	labels := make([]string, sectionCount)
	for i := range labels {
		labels[i] = section(i).title()
	}
	// the count is a chip standing in the first tab: the tab is padded with
	// spaces to leave it room, and the chip is drawn over them
	var chip op.CallOp
	var chipDims layout.Dimensions
	var chipAt int
	waiting := entries[waitingSection]
	if waiting.tone != palette.Idle {
		chip, chipDims = record(gtx, func(gtx layout.Context) layout.Dimensions { return countChip(waiting).Layout(gtx, th) })
		title := labels[waitingSection]
		_, titleDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, th.R.Fg, title) })
		_, spaceDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, th.R.Fg, "\u00a0") })
		titleWidth, spaceWidth := titleDims.Size.X, max(1, spaceDims.Size.X)
		room := chipDims.Size.X + gtx.Dp(th.Sp.S2)
		spaces := (room + spaceWidth - 1) / spaceWidth
		labels[waitingSection] = title + strings.Repeat("\u00a0", spaces)
		chipAt = gtx.Dp(unit.Dp(tokens.SizeTabsLabelExtra))/2 + titleWidth + spaces*spaceWidth - chipDims.Size.X
	}
	ix.tabs.Labels, ix.tabs.Selected = labels, int(selected)
	gtx.Constraints.Min = image.Point{}
	// the kit's rule ends with the last tab; the strip's own runs the whole width
	height := gtx.Dp(unit.Dp(tokens.SizeTabsHeight))
	rule := max(1, gtx.Dp(unit.Dp(tokens.SizeTabsBaseline)))
	fill(gtx, image.Rect(0, height-rule, gtx.Constraints.Max.X, height), th.R.Vein)
	dims := ix.tabs.Layout(gtx, th)
	if waiting.tone != palette.Idle {
		bounds := image.Rectangle{Min: image.Pt(chipAt, (dims.Size.Y-chipDims.Size.Y)/2)}
		bounds.Max = bounds.Min.Add(chipDims.Size)
		place(gtx, bounds.Min, chip)
		named(gtx, bounds, i18n.Tf("%s waiting", waiting.fact), "")
	}
	if picked, ok := ix.tabs.Changed(); ok {
		ix.choose(section(picked))
	}
	return dims
}

// countChip is the one small chip an index line or tab carries for a
// section that needs the reader: its count or its word, in the tone.
func countChip(e entry) widgets.Chip { return widgets.Chip{Text: e.fact, Tone: e.tone} }
