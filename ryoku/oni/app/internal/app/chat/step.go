package chat

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// A harness chat draws its steps as cards: a finished one is one quiet line
// that opens, the running one stands open with the last lines it printed,
// its time, a progress blade and a Stop of its own.

type toolTime struct {
	start, end time.Time
}

func (state *modelState) timeTool(tool protocol.ToolData, at time.Time) {
	if state.toolTimes == nil || at.IsZero() {
		return
	}
	times := state.toolTimes[tool.Call]
	if times == nil {
		times = &toolTime{start: at}
		state.toolTimes[tool.Call] = times
	}
	if tool.Status == protocol.ToolDone || tool.Status == protocol.ToolFailed {
		times.end = at
	}
}

// stepTook is how long a call ran, or has run so far at now.
func stepTook(model *modelState, tools []*protocol.ToolData, now time.Time) (time.Duration, bool) {
	var first, last time.Time
	for _, tool := range tools {
		times := model.toolTimes[tool.Call]
		if times == nil {
			continue
		}
		if first.IsZero() || times.start.Before(first) {
			first = times.start
		}
		end := times.end
		if toolRunning(tool) || end.IsZero() {
			end = now
		}
		if end.After(last) {
			last = end
		}
	}
	if first.IsZero() || last.Before(first) {
		return 0, false
	}
	return last.Sub(first), true
}

// stepTime says a step's time the way the mock does: "0.9 s", "12 s", "2 min 4 s".
func stepTime(took time.Duration) string {
	switch {
	case took < 10*time.Second:
		tenths := int(took / (100 * time.Millisecond))
		return i18n.Tf("%d.%d s", tenths/10, tenths%10)
	case took < time.Minute:
		return i18n.Tf("%d s", int(took.Seconds()))
	default:
		seconds := int(took.Seconds())
		return i18n.Tf("%d min %d s", seconds/60, seconds%60)
	}
}

// stepTail is the last lines a running step printed, at most count.
func stepTail(model *modelState, tool *protocol.ToolData, count int) string {
	if tool == nil {
		return ""
	}
	output := tool.Output
	if terminal := model.terminals[tool.Terminal]; terminal != nil && terminal.text != "" {
		output = terminal.text
	}
	lines := strings.Split(strings.TrimRight(output, "\n "), "\n")
	kept := make([]string, 0, count)
	for index := len(lines) - 1; index >= 0 && len(kept) < count; index-- {
		if line := strings.TrimRight(lines[index], " \t\r"); strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	for left, right := 0, len(kept)-1; left < right; left, right = left+1, right-1 {
		kept[left], kept[right] = kept[right], kept[left]
	}
	return strings.Join(kept, "\n")
}

const stepHead unit.Dp = 40

// layoutStep draws one step card: tools are the calls the line stands for,
// tail the call whose output shows while it runs.
func (state *viewState) layoutStep(
	gtx layout.Context,
	th *look.Theme,
	model *modelState,
	visual *workVisual,
	line workLine,
	tools []*protocol.ToolData,
	tail *protocol.ToolData,
	key string,
	detail layout.Widget,
) layout.Dimensions {
	width := gtx.Constraints.Max.X
	running := line.running
	if visual.click.Clicked(gtx) && line.expandable && !running {
		visual.open = !visual.open
	}
	took, timed := stepTook(model, tools, gtx.Now)
	if running && timed && state.working {
		// the time counts on while it runs, once a second
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second - took%time.Second)})
	}
	inset := gtx.Dp(th.Sp.S3)
	head := gtx.Dp(stepHead)

	record := op.Record(gtx.Ops)
	// the head: state icon, what it is, its time, then Stop while it runs or the chevron once it can open
	headCall := func() layout.Dimensions {
		row := gtx
		row.Constraints = layout.Exact(image.Pt(width, head))
		return layout.Inset{Left: unit.Dp(float32(inset) / gtx.Metric.PxPerDp), Right: th.Sp.S2}.Layout(row, func(gtx layout.Context) layout.Dimensions {
			icon, ink := look.Icon.Check, th.R.Fg2
			switch {
			case line.failed:
				icon, ink = look.Icon.Error, th.R.Jasper
			case running:
				icon, ink = line.icon, th.R.Fg2
			}
			children := []layout.FlexChild{
				layout.Rigid(look.IconWidget(icon, 18, ink)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					label := line.label
					if line.literal != "" && running {
						label += "  " + line.literal
					}
					return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, label)
				}),
			}
			if timed {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, stepTime(took)))
				}))
			}
			if line.failed {
				children = append(children, layout.Rigid(kit.Claim(th.Theme, palette.Failed, i18n.T("Failed"))))
			}
			switch {
			case running:
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims, clicked := state.icon(gtx, th, key+":stop", look.Icon.Stop, i18n.T("Stop this step"))
					if clicked {
						// a harness runs a step inside its turn, so stopping the step stops the turn there
						state.act(Action{Kind: ActCancel})
					}
					return dims
				}))
			case line.expandable:
				glyph := look.Icon.ExpandMore
				if visual.open {
					glyph = look.Icon.ExpandLess
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return visual.morph.Layout(gtx, th, glyph, th.R.Fg3, 18)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	headCall()
	height := head

	if running {
		if text := stepTail(model, tail, 2); text != "" {
			offset := op.Offset(image.Pt(inset+gtx.Dp(30), height-gtx.Dp(6))).Push(gtx.Ops)
			body := gtx
			body.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*inset-gtx.Dp(30)), gtx.Constraints.Max.Y)}
			dims := kit.Label{Style: th.T.MonoSm, Color: th.R.Fg2, MaxLines: 2}.Layout(body, th.Theme, text)
			offset.Pop()
			height += dims.Size.Y
		}
		// the blade is the only thing that moves while a step runs, and nothing moves once it ends
		height += gtx.Dp(th.Sp.S3)
		blade := gtx.Dp(128)
		travel := float32(0)
		if state.working {
			travel = look.WorkingPhase(gtx, 1600*time.Millisecond)
		}
		left := width - inset - blade - int(float32(gtx.Dp(48))*(1-travel))
		kit.FillBlade(gtx, th.Theme, image.Rect(max(inset, left), height-gtx.Dp(3), max(inset, left)+blade, height), th.R.Gold)
		height += gtx.Dp(th.Sp.S2)
	}

	// an open step unfolds under its head on a spring; a closed one costs no frame
	visual.spring.Omega = 22
	target := float32(0)
	if visual.open && !running && line.expandable {
		target = 1
	}
	visual.spring.Set(target)
	reveal := visual.spring.Value(gtx)
	if reveal > 0.001 && detail != nil {
		macro := op.Record(gtx.Ops)
		body := gtx
		body.Constraints = layout.Constraints{Max: image.Pt(max(0, width-2*inset), gtx.Constraints.Max.Y)}
		dims := layout.Inset{Bottom: th.Sp.S3}.Layout(body, detail)
		call := macro.Stop()
		shown := int(float32(dims.Size.Y)*reveal + .5)
		area := clip.Rect(image.Rect(0, height, width, height+shown)).Push(gtx.Ops)
		offset := op.Offset(image.Pt(inset, height)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		area.Pop()
		height += shown
	}
	content := record.Stop()

	bounds := image.Rect(0, 0, width, height)
	cut := gtx.Dp(th.Cut.Mid)
	if running {
		kit.SlabSurface(gtx, th.Theme, bounds, cut, th.Planes().Card)
		kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), th.R.Fg3)
	} else {
		kit.SlabOutline(gtx, th.Theme, bounds, cut)
	}
	if line.expandable && !running {
		area := clip.Rect(image.Rect(0, 0, width, head)).Push(gtx.Ops)
		visual.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(line.label).Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(width, head)}
		})
		hover := float32(0)
		if visual.click.Hovered() {
			hover = 1
		}
		look.RowWash(gtx, th, image.Rect(0, 0, width, head), hover, 0, false)
		area.Pop()
	}
	content.Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

// a tool as its step card
func (state *viewState) layoutToolStep(gtx layout.Context, th *look.Theme, model *modelState, tool *protocol.ToolData, key string) layout.Dimensions {
	visual := state.workVisual(key)
	line := workLine{
		icon: workIcon(tool.Kind), label: workLabel(tool), literal: workLiteral(tool),
		running: toolRunning(tool), failed: tool.Status == protocol.ToolFailed, expandable: hasDetail(model, tool),
	}
	return state.layoutStep(gtx, th, model, visual, line, []*protocol.ToolData{tool}, tool, key, func(gtx layout.Context) layout.Dimensions {
		return state.layoutToolDetail(gtx, th, model, tool, visual, key)
	})
}

// finished calls that stood together fold into one card that counts them and opens on their lines
func (state *viewState) layoutGroupStep(gtx layout.Context, th *look.Theme, model *modelState, tools []*protocol.ToolData, key string) layout.Dimensions {
	visual := state.workVisual(key + ":group")
	label, summary := groupSummary(tools)
	if summary != "" {
		label += ", " + summary
	}
	line := workLine{icon: look.Icon.Steps, label: label, failed: anyFailed(tools), expandable: true}
	return state.layoutStep(gtx, th, model, visual, line, tools, nil, key, func(gtx layout.Context) layout.Dimensions {
		// the calls inside a card are its lines, never cards of their own
		state.nest++
		defer func() { state.nest-- }()
		return state.layoutToolLines(gtx, th, model, tools, key)
	})
}
