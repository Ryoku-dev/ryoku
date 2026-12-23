package kit

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Tabs is a bounded horizontal resource-kind selector.
type Tabs struct {
	Labels   []string
	Selected int
	Preview  State
	tabs     []Click
	hover    []anim.Tween
	press    []anim.Tween
	focus    []anim.Tween
	widths   []int
	blade    liquidMark
	changed  int
	pending  bool
}

// Changed reports and clears the selected-index change latch.
func (t *Tabs) Changed() (int, bool) {
	if !t.pending {
		return 0, false
	}
	changed := t.changed
	t.pending = false
	return changed, true
}

// Layout draws and operates the tabs.
func (t *Tabs) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	count := min(len(t.Labels), int(th.Spec().Size.TabsMaxCount))
	t.ensure(count)
	if count == 0 {
		return layout.Dimensions{}
	}
	t.Selected = min(max(t.Selected, 0), count-1)
	for i := range count {
		if t.tabs[i].Clicked(gtx) && i != t.Selected {
			t.Selected = i
			t.changed, t.pending = i, true
		}
		for {
			event, ok := gtx.Event(
				key.Filter{Focus: &t.tabs[i].Clickable, Name: key.NameLeftArrow},
				key.Filter{Focus: &t.tabs[i].Clickable, Name: key.NameRightArrow},
			)
			if !ok {
				break
			}
			ke, ok := event.(key.Event)
			if !ok || ke.State != key.Press || !gtx.Source.Enabled() {
				continue
			}
			next := i
			if ke.Name == key.NameLeftArrow {
				next = max(0, i-1)
			} else {
				next = min(count-1, i+1)
			}
			if next != i {
				t.Selected = next
				t.changed, t.pending = next, true
				gtx.Execute(key.FocusCmd{Tag: &t.tabs[next].Clickable})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	previewIndex := 0
	if t.Selected == 0 && count > 1 {
		previewIndex = 1
	}

	height := dp(gtx, th.Spec().Size.TabsHeight)
	total := 0
	for i, label := range t.Labels[:count] {
		measureGTX := gtx
		measureGTX.Constraints.Min = image.Point{}
		record := op.Record(gtx.Ops)
		dims := Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(measureGTX, th, label)
		record.Stop()
		t.widths[i] = dims.Size.X + dp(gtx, th.Spec().Size.TabsLabelExtra)
		total += t.widths[i]
	}
	// tabs wider than their room share it, and their labels elide
	if room := gtx.Constraints.Max.X; total > room {
		wanted, given := 0, 0
		for i, width := range t.widths {
			wanted += width
			t.widths[i] = wanted*room/total - given
			given += t.widths[i]
		}
		total = room
	}
	targetX := 0
	for i := range t.Selected {
		targetX += t.widths[i]
	}

	spec := th.Spec()
	layered := spec.Look.Layer
	baseline := max(1, dp(gtx, spec.Size.TabsBaseline))
	// the round styles' line runs under the whole pane, when the host says how wide that is
	line := total
	if layered {
		line = max(total, gtx.Constraints.Min.X)
	}
	FillCut(gtx.Ops, image.Rect(0, height-baseline, line, height), 0, shown(gtx, th, th.R.Paint(spec.Paint.TabLine)))
	blade := t.markPlace(gtx, th, targetX, height)
	t.blade.slides = true
	t.blade.step(gtx, th, t.Selected, float64(blade.Min.X), float64(blade.Max.X), true)
	drawMark := func() {
		t.blade.fill(gtx, th, blade, false, even(partCorner(gtx, th, spec.Corner.TabMark, blade)), shown(gtx, th, th.R.Paint(spec.Paint.TabMark)))
	}
	// a plane lies under the labels, a line over the plane under the pointer
	over := layered && spec.Look.TabMark != "plane"
	if !over {
		drawMark()
	}

	x := 0
	for i, label := range t.Labels[:count] {
		width := t.widths[i]
		offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		bounds := image.Rect(0, 0, width, height)
		corner := even(partCorner(gtx, th, spec.Corner.Tab, bounds))
		itemPreview := StateRest
		if i == previewIndex {
			itemPreview = t.Preview
		}
		t.tabs[i].Layout(exactContext(gtx, image.Pt(width, height)), func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(label).Add(gtx.Ops)
			semantic.SelectedOp(i == t.Selected).Add(gtx.Ops)
			semantic.EnabledOp(gtx.Source.Enabled()).Add(gtx.Ops)
			hover := previewTransition(gtx, th, &t.hover[i], itemPreview, StateHover, t.tabs[i].Hovered() && i != t.Selected, th.Motion.HoverIn, th.Motion.HoverOut)
			press := previewTransition(gtx, th, &t.press[i], itemPreview, StatePressed, t.tabs[i].Pressed(), th.Motion.Press, th.Motion.Press)
			ink := palette.Mix(th.R.Paint(spec.Paint.TabInk), th.R.Fg2, hover)
			if i == t.Selected {
				ink = th.R.Paint(spec.Paint.TabOnInk)
			}
			switch {
			case layered:
				fill := stateFill(th, color.NRGBA{}, ink, hover, heldFill(th, press))
				fillPart(gtx, th, bounds, corner, shown(gtx, th, fill))
				ripple(gtx, th, &t.tabs[i], bounds, corner, ink, fill, itemPreview == StatePressed)
			case itemPreview == StatePressed || t.tabs[i].Pressed():
				fillPart(gtx, th, bounds, corner, faintInk(gtx, th, th.R.Fg, under(gtx, th), spec.Alpha.PressRow))
			}
			return layout.Center.Layout(gtx, rawText(th, th.T.Label, disabledInk(gtx, th, ink), label))
		})
		focus := previewTransition(gtx, th, &t.focus[i], itemPreview, StateFocus, gtx.Focused(&t.tabs[i].Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		insideRing(gtx, th, bounds, corner, focus)
		offset.Pop()
		x += width
	}
	if over {
		drawMark()
	}
	return layout.Dimensions{Size: constrainSize(gtx, image.Pt(line, height))}
}

// markPlace is where the selection's mark rests: a line the width of the tab, of its label or
// a short one, or the tab's whole plane.
func (t *Tabs) markPlace(gtx layout.Context, th *theme.Theme, left, height int) image.Rectangle {
	spec, width := th.Spec(), t.widths[t.Selected]
	mark := width
	switch spec.Look.TabMark {
	case "plane":
		inset := gtx.Dp(th.Sp.S1)
		return image.Rect(left, inset, left+width, height-inset)
	case "short":
		mark = min(width, gtx.Dp(th.Sp.S4))
	case "label":
		mark = max(0, width-dp(gtx, spec.Size.TabsLabelExtra))
	}
	left += (width - mark) / 2
	return image.Rect(left, height-max(1, dp(gtx, spec.Size.TabsBlade)), left+mark, height)
}

func (t *Tabs) ensure(count int) {
	for len(t.tabs) < count {
		t.tabs = append(t.tabs, Click{})
		t.hover = append(t.hover, anim.Tween{})
		t.press = append(t.press, anim.Tween{})
		t.focus = append(t.focus, anim.Tween{})
	}
	t.tabs = t.tabs[:count]
	t.hover = t.hover[:count]
	t.press = t.press[:count]
	t.focus = t.focus[:count]
	if cap(t.widths) < count {
		t.widths = make([]int, count)
	} else {
		t.widths = t.widths[:count]
	}
}
