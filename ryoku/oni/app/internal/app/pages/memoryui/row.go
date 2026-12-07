package memoryui

import (
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

const (
	// a row is one line of its memory
	rowHeight unit.Dp = 36
	// the trailing columns line up from row to row
	scopeColumn unit.Dp = 132
	ageColumn   unit.Dp = 72
)

// RowView is how a row stands: whether it names its scope, whether it is the
// selected one, and what the engine can do.
type RowView struct {
	ShowScope bool
	Selected  bool
	Caps      protocol.MemoryCaps
}

// RowAct is what a row asks of the list holding it.
type RowAct uint8

const (
	RowNone RowAct = iota
	// RowSelect: the row was pressed
	RowSelect
	// RowEdit: Enter or a double press
	RowEdit
	// RowPrevious and RowNext: Up and Down moved off it
	RowPrevious
	RowNext
)

// Row is one memory as a line on the pane. It forgets, pins, keeps,
// dismisses and restores from its keys; opening it is the list's to do.
type Row struct {
	click kit.Click
	hover anim.Tween

	keep, dismiss, restore kit.Plaque
}

// Rows holds a list's rows by memory id.
type Rows struct {
	rows map[string]*Row
}

// Row is the row of a memory, made the first time it is asked for.
func (rows *Rows) Row(id string) *Row {
	if rows.rows == nil {
		rows.rows = make(map[string]*Row)
	}
	row, ok := rows.rows[id]
	if !ok {
		row = new(Row)
		rows.rows[id] = row
	}
	return row
}

// Keep lets go of the rows of every memory not in ids.
func (rows *Rows) Keep(ids []string) {
	kept := make(map[string]bool, len(ids))
	for _, id := range ids {
		kept[id] = true
	}
	for id := range rows.rows {
		if !kept[id] {
			delete(rows.rows, id)
		}
	}
}

// Focus gives the row the keyboard.
func (row *Row) Focus(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &row.click.Clickable})
}

func (row *Row) handle(gtx layout.Context, e *env.Env, memory protocol.Memory, view RowView) RowAct {
	act := RowNone
	tag := &row.click.Clickable
	for {
		event, ok := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameReturn},
			key.Filter{Focus: tag, Name: key.NameEnter},
			key.Filter{Focus: tag, Name: key.NameDeleteForward},
			key.Filter{Focus: tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: tag, Name: "P"},
			key.Filter{Focus: tag, Name: "K"},
			key.Filter{Focus: tag, Name: "D"},
		)
		if !ok {
			break
		}
		pressed, ok := event.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		switch pressed.Name {
		case key.NameUpArrow:
			act = RowPrevious
		case key.NameDownArrow:
			act = RowNext
		case key.NameReturn, key.NameEnter:
			act = RowEdit
		case key.NameDeleteForward, key.NameDeleteBackward:
			e.ForgetMemory(memory)
		case "P":
			if view.Caps.Pin && memory.Status == protocol.MemoryActive {
				Pin(e, memory, !memory.Pinned)
			}
		case "K", "D":
			if memory.Status == protocol.MemorySuggested {
				e.AnswerSuggestions([]string{memory.ID}, pressed.Name == "K")
			}
		}
	}
	for {
		click, ok := row.click.Update(gtx)
		if !ok {
			break
		}
		// a pressed row takes the keyboard, so its keys work at once
		row.Focus(gtx)
		if act == RowNone {
			act = RowSelect
		}
		if click.NumClicks >= 2 {
			act = RowEdit
		}
	}
	if row.keep.Clicked(gtx) {
		e.AnswerSuggestions([]string{memory.ID}, true)
	}
	if row.dismiss.Clicked(gtx) {
		e.AnswerSuggestions([]string{memory.ID}, false)
	}
	if row.restore.Clicked(gtx) {
		Restore(e, memory.ID, 0)
	}
	return act
}

// Pin pins or unpins a memory and says so with Undo.
func Pin(e *env.Env, memory protocol.Memory, pinned bool) {
	text := i18n.T("Unpinned.")
	if pinned {
		text = i18n.T("Pinned.")
	}
	e.ChangeMemory(protocol.MMemoryEdit, protocol.MemoryEditParams{ID: memory.ID, Pinned: &pinned}, func(change protocol.MemoryChange, err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.NotifyChange(text, change)
	})
}

// Restore brings back a replaced memory (version 0) or an earlier text.
func Restore(e *env.Env, id string, version int) {
	e.ChangeMemory(protocol.MMemoryRestore, protocol.MemoryRestoreParams{ID: id, Version: version}, func(change protocol.MemoryChange, err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.NotifyChange(i18n.T("Restored."), change)
	})
}

// OpenSource opens the conversation, task or run a memory came from.
func OpenSource(e *env.Env, source protocol.MemorySource) {
	switch {
	case source.Task != "" && e.NavigateTeams != nil:
		e.NavigateTeams(env.TeamsPlace{Tab: protocol.TabWork, Task: source.Task})
	case source.Session != "" && source.Kind == protocol.MemoryFromAgent:
		e.Navigate(protocol.TabAgent, source.Session)
	case source.Session != "":
		e.Navigate(protocol.TabAsk, source.Session)
	}
}

// OpensSource says whether a memory's source can be opened.
func OpensSource(source protocol.MemorySource) bool {
	return source.Task != "" || source.Session != ""
}

// Layout draws the row and reports what it asks of its list.
func (row *Row) Layout(gtx layout.Context, e *env.Env, memory protocol.Memory, view RowView) (layout.Dimensions, RowAct) {
	th := e.Theme
	act := row.handle(gtx, e, memory, view)
	width := gtx.Constraints.Max.X
	size := image.Pt(width, gtx.Dp(rowHeight))
	bounds := image.Rectangle{Max: size}
	focused := gtx.Focused(&row.click.Clickable)
	hover := look.Transition(gtx, &row.hover, row.click.Hovered(), th.Motion.HoverIn, th.Motion.HoverOut)
	look.RowWash(gtx, th, bounds, hover, 0, view.Selected)
	if memory.Status == protocol.MemorySuggested {
		kit.ToneMark(gtx, th.Theme, bounds, palette.Attention)
	} else if memory.Status == protocol.MemoryReplaced || memory.Status == protocol.MemoryBlocked {
		kit.ToneMarkInk(gtx, th.Theme, bounds, th.R.Vein)
	}
	plain := env.PlainMemory(memory.Text)
	area := clip.Rect(bounds).Push(gtx.Ops)
	row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(plain).Add(gtx.Ops)
		semantic.SelectedOp(view.Selected).Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	})
	area.Pop()

	ink, quiet := look.RowInk(th, view.Selected)
	pad := gtx.Dp(th.Sp.S3)
	inner := max(0, width-2*pad)
	// the trailing facts are measured first, the text takes what is left of the line
	trailGTX := gtx
	trailGTX.Constraints = layout.Constraints{Max: image.Pt(inner, size.Y)}
	record := op.Record(gtx.Ops)
	trail := row.layoutTrailing(trailGTX, e, memory, view, quiet)
	trailCall := record.Stop()
	offset := op.Offset(image.Pt(pad+inner-trail.Size.X, (size.Y-trail.Size.Y)/2)).Push(gtx.Ops)
	trailCall.Add(gtx.Ops)
	offset.Pop()
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, inner-trail.Size.X-gtx.Dp(th.Sp.S3)), size.Y)}
	look.MiddleLeft(text, pad, size.Y, func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Body, Color: ink, MaxLines: 1}.Layout(gtx, th.Theme, plain)
	})
	if focused {
		kit.FocusRingAlpha(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), 1)
	}
	return layout.Dimensions{Size: size}, act
}

// the quiet facts at the row's end in columns that line up, and the answers a state wants
func (row *Row) layoutTrailing(gtx layout.Context, e *env.Env, memory protocol.Memory, view RowView, quiet color.NRGBA) layout.Dimensions {
	th := e.Theme
	narrow := gtx.Constraints.Max.X < gtx.Dp(560)
	column := func(width unit.Dp, value string, ink color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Caption, Color: ink, MaxLines: 1}.Layout(gtx, th.Theme, value)
			})
		})
	}
	var children []layout.FlexChild
	if memory.Pinned {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, look.IconWidget(look.Icon.Pinned, 16, quiet))
		}))
	}
	if memory.Status == protocol.MemoryBlocked {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Jasper, i18n.T("Not used")))
		}))
	}
	if view.ShowScope && memory.ScopeName != "" && !narrow {
		children = append(children, column(scopeColumn, memory.ScopeName, quiet))
	}
	if !narrow || memory.Status == protocol.MemoryActive {
		children = append(children, column(ageColumn, look.Ago(gtx.Now, memory.Created), quiet))
	}
	if answers := row.answers(th, memory); answers != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, answers)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// Keep and Dismiss for a suggestion, Restore for a replaced memory; always shown, they are the row's point
func (row *Row) answers(th *look.Theme, memory protocol.Memory) layout.Widget {
	switch memory.Status {
	case protocol.MemorySuggested:
		row.keep.Kind, row.keep.Small, row.keep.Label = kit.PlaqueTonal, true, i18n.T("Keep")
		row.dismiss.Kind, row.dismiss.Small, row.dismiss.Label = kit.PlaqueQuiet, true, i18n.T("Dismiss")
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.keep.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.dismiss.Layout(gtx, th.Theme) }),
			)
		}
	case protocol.MemoryReplaced:
		row.restore.Kind, row.restore.Small, row.restore.Label = kit.PlaqueQuiet, true, i18n.T("Restore")
		return func(gtx layout.Context) layout.Dimensions { return row.restore.Layout(gtx, th.Theme) }
	}
	return nil
}

// FactText sets a memory's text in body type, wrapping by word, with the
// words the engine marked literal in mono.
func FactText(gtx layout.Context, th *look.Theme, ink color.NRGBA, text string) layout.Dimensions {
	words := Words(text)
	if len(words) == 0 {
		return layout.Dimensions{}
	}
	return look.Flow{Gap: 4, LineGap: 2}.Layout(gtx, len(words), func(gtx layout.Context, index int) layout.Dimensions {
		style := th.T.Body
		if words[index].Literal {
			style = th.T.Mono
		}
		return kit.RawText(th.Theme, style, ink, words[index].Text)(gtx)
	})
}
