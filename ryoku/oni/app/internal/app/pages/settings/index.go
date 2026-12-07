package settings

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/desktop"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// the index's measures, as the Settings mockup sets them
const (
	indexWidth unit.Dp = 740
	rowHeight  unit.Dp = 56
	indexFind  unit.Dp = 300
)

type indexRow struct {
	click kit.Click
	hover anim.Tween
	focus anim.Tween
	// Appearance leads straight to Ryoku Settings › Style beside its row
	style kit.IconPlaque
}

// layoutIndex is the page Settings opens on: its name, a search that finds
// a row whatever group holds it, and the rows in their groups, each saying
// how it stands.
func (p *Page) layoutIndex(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	all := Rows()
	if len(p.rows) != len(all) {
		p.rows = make([]indexRow, len(all))
	}
	query := p.find.Text()
	shown := make([]int, 0, len(all))
	for index, row := range all {
		if row.matches(query) {
			shown = append(shown, index)
		}
	}
	p.find.Submit = true
	p.find.Placeholder, p.find.Hint = i18n.T("Find a setting"), ""
	for {
		event, ok := p.find.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, submitted := event.(widget.SubmitEvent); submitted && len(shown) > 0 {
			p.find.SetText("")
			p.open(e, all[shown[0]].ID)
		}
	}
	for index, row := range all {
		if p.rows[index].click.Clicked(gtx) {
			p.open(e, row.ID)
		}
		if p.rows[index].style.Clicked(gtx) {
			openStyle(e)
		}
	}

	size := gtx.Constraints.Max
	side := gtx.Dp(th.Sp.S5)
	width := min(gtx.Dp(indexWidth), max(0, size.X-2*side))
	left := (size.X - width) / 2
	return p.indexList.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		full := gtx.Constraints.Max.X
		offset := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
		column := gtx
		column.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
		dims := p.layoutIndexColumn(column, e, all, shown)
		offset.Pop()
		return layout.Dimensions{Size: image.Pt(full, dims.Size.Y)}
	})
}

func (p *Page) open(e *env.Env, id string) {
	if e.OpenSettings != nil {
		e.OpenSettings(id)
	}
}

func (p *Page) layoutIndexColumn(gtx layout.Context, e *env.Env, all []Row, shown []int) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	y := gtx.Dp(14)
	title := look.Place(gtx, image.Rect(0, y, width, y+gtx.Dp(40)), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, kit.RawText(th.Theme, th.T.Section, th.R.Fg, i18n.T("Settings")))
	})
	findWidth := min(gtx.Dp(indexFind), width/2)
	look.Place(gtx, image.Rect(width-findWidth, y+gtx.Dp(2), width, y+gtx.Dp(38)), func(gtx layout.Context) layout.Dimensions {
		return p.find.Layout(gtx, th.Theme)
	})
	y += max(title.Size.Y, gtx.Dp(40)) + gtx.Dp(10)
	if len(shown) == 0 {
		y += gtx.Dp(th.Sp.S4)
		dims := look.Place(gtx, image.Rect(0, y, width, y+gtx.Dp(60)), look.Paragraph(th, th.T.Body, th.R.Fg2,
			i18n.T("Nothing in Settings goes by that name. Try a shorter word.")))
		return layout.Dimensions{Size: image.Pt(width, y+dims.Size.Y+gtx.Dp(th.Sp.S5))}
	}
	for group := range groupCount {
		var rows []int
		for _, index := range shown {
			if all[index].Group == group {
				rows = append(rows, index)
			}
		}
		if len(rows) == 0 {
			continue
		}
		caps := look.Place(gtx, image.Rect(gtx.Dp(4), y, width, y+gtx.Dp(20)), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return kit.LayoutSpacedCaps(gtx, th.Theme, th.T.Group, th.R.Fg3, 1.3, GroupTitle(group))
		})
		y += max(caps.Size.Y, gtx.Dp(16)) + gtx.Dp(6)
		row := gtx.Dp(rowHeight)
		card := image.Rect(0, y, width, y+len(rows)*row)
		planes := th.Planes()
		cut := gtx.Dp(th.Cut.Mid)
		kit.Fill(gtx, th.Theme, card, cut, planes.Card)
		if planes.CardStroke.A > 0 {
			kit.Stroke(gtx, th.Theme, card, cut, max(1, gtx.Dp(1)), planes.CardStroke)
		}
		for at, index := range rows {
			bounds := image.Rect(0, y+at*row, width, y+(at+1)*row)
			p.layoutIndexRow(gtx, e, &p.rows[index], all[index], bounds, at == len(rows)-1)
		}
		y = card.Max.Y + gtx.Dp(14)
	}
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(th.Sp.S4))}
}

func (p *Page) layoutIndexRow(gtx layout.Context, e *env.Env, state *indexRow, row Row, bounds image.Rectangle, last bool) {
	th := e.Theme
	word, tone := p.rowState(e, row.ID)
	external := row.ID == "appearance"
	look.Place(gtx, bounds, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		original := gtx
		state.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(row.Label).Add(gtx.Ops)
			if word != "" {
				semantic.DescriptionOp(word).Add(gtx.Ops)
			}
			hover := look.Transition(gtx, &state.hover, state.click.Hovered() && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
			if hover > 0 || state.click.Pressed() {
				ink := th.R.Hover()
				if state.click.Pressed() {
					ink = th.R.Press()
				}
				kit.Fill(gtx, th.Theme, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Mid), palette.WithAlpha(ink, max(hover, .5)))
			}
			return layout.Dimensions{Size: size}
		})
		focus := look.Transition(original, &state.focus, original.Focused(&state.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Mid), focus)

		tile := gtx.Dp(36)
		look.Place(gtx, image.Rect(gtx.Dp(16), (size.Y-tile)/2, gtx.Dp(16)+tile, (size.Y+tile)/2), func(gtx layout.Context) layout.Dimensions {
			return look.LeadTile(gtx, th, row.Icon, "", palette.Idle, 36)
		})

		// the trailing end: the state, then where the row leads
		right := size.X - gtx.Dp(16)
		glyph := gtx.Dp(20)
		if external {
			state.style.Kind, state.style.Small, state.style.Icon = kit.PlaqueQuiet, true, look.Icon.OpenInNew
			state.style.Description = i18n.T("Open Ryoku Settings › Style")
			plaque := gtx.Dp(32)
			look.Place(gtx, image.Rect(right-plaque+gtx.Dp(6), (size.Y-plaque)/2, right+gtx.Dp(6), (size.Y+plaque)/2), func(gtx layout.Context) layout.Dimensions {
				return state.style.Layout(gtx, th.Theme)
			})
			right -= plaque
		} else {
			look.PlaceIcon(gtx, look.Icon.ChevronRight, image.Pt(right-glyph, (size.Y-glyph)/2), 20, th.R.Fg3)
			right -= glyph + gtx.Dp(10)
		}
		if word != "" {
			call, dims := measured(gtx, look.StateWord(th, tone, th.T.Detail, th.R.Fg, word))
			right -= dims.Size.X
			placed(gtx, image.Pt(right, (size.Y-dims.Size.Y)/2), call)
			right -= gtx.Dp(th.Sp.S4)
		}
		textLeft := gtx.Dp(64)
		nameCall, nameDims := measured(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-textLeft)
			return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, row.Label)
		})
		hintCall, hintDims := measured(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, right-textLeft)
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, row.Hint)
		})
		top := (size.Y - nameDims.Size.Y - hintDims.Size.Y) / 2
		placed(gtx, image.Pt(textLeft, top), nameCall)
		placed(gtx, image.Pt(textLeft, top+nameDims.Size.Y), hintCall)
		if !last {
			look.FillRect(gtx, image.Rect(textLeft, size.Y-1, size.X-gtx.Dp(16), size.Y), palette.WithAlpha(th.R.Vein, .7))
		}
		return layout.Dimensions{Size: size}
	})
}

// rowState is how a row stands: the window says it for Oni's rows, this
// page for its own.
func (p *Page) rowState(e *env.Env, id string) (string, palette.Tone) {
	snapshot := e.Snapshot()
	switch id {
	case "memory":
		memory := snapshot.Memory
		switch {
		case memory == nil || memory.Engine == protocol.MemoryNone:
			return i18n.T("Off"), palette.Idle
		case memory.EngineState == protocol.EngineUnreachable:
			return i18n.T("Not reachable"), palette.Attention
		}
		return i18n.Tf("On, %d notes", memory.Counts.All), palette.Alive
	case "learning":
		on := LearningOn(snapshot.Settings.Features)
		if on == 0 {
			return i18n.T("Off"), palette.Idle
		}
		return i18n.Tf("%d of 4 on", on), palette.Alive
	case "knowledge":
		if len(snapshot.Indexes) == 0 {
			return i18n.T("Nothing added"), palette.Idle
		}
		return i18n.Tf("%d sources", len(snapshot.Indexes)), palette.Idle
	case "appearance":
		return i18n.T("Set in Ryoku Settings"), palette.Idle
	case "about":
		return Version(), palette.Idle
	}
	if p.State != nil {
		return p.State(id)
	}
	return "", palette.Idle
}

// openStyle leads to Ryoku Settings › Style, where the look of every Ryoku app is set.
func openStyle(e *env.Env) {
	if e.Desktop.Launch == nil {
		return
	}
	request := desktop.LaunchRequest{Name: "ryoku-shell", Args: []string{"hub", "open", "style"}, Front: image.Pt(1100, 820)}
	e.Desktop.Launch(request, func(err error) {
		if err != nil {
			e.Notify(i18n.T("Could not open Ryoku Settings"))
		}
	})
}

func measured(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	record := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return record.Stop(), dims
}

func placed(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}

var _ = clip.Rect{}
