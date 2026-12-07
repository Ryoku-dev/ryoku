package memory

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/protocol"
)

// the side panel beside the list: the memory picked, its editor, a new
// memory, or What Ask sees. It docks or rises as the window allows.
type panel struct {
	sheet memoryui.Sheet
	// What Ask sees, or else the memory or the new one being written
	card bool
	add  bool
	// the panel opens on the next frame, for a new memory asked for from outside the page
	pending bool
	// the memory open here, as the list last had it
	memory protocol.Memory
	editor memoryui.Editor

	rebuilt *protocol.MemoryCard
	rebuild kit.Plaque
	closer  kit.Plaque

	source                 kit.Click
	edit, pin, forget      kit.Plaque
	keep, dismiss, restore kit.Plaque
	scroll                 look.Scroller
}

func (p *Page) HasPanel(*env.Env) bool { return p.panel.sheet.IsOpen() }

func (pn *panel) showCard(e *env.Env) {
	pn.card, pn.add, pn.rebuilt = true, false, nil
	pn.editor.Close()
	pn.sheet.Open(e)
}

func (pn *panel) showMemory(e *env.Env, memory protocol.Memory) {
	if pn.memory.ID != memory.ID {
		pn.editor.Close()
	}
	pn.card, pn.add, pn.memory = false, false, memory
	pn.sheet.Open(e)
}

func (pn *panel) close(e *env.Env) {
	pn.card, pn.add = false, false
	pn.memory = protocol.Memory{}
	pn.editor.Close()
	pn.sheet.Close(e)
}

// the open memory follows the list: changed there, it changes here; gone from it, the panel closes
func (pn *panel) follow(e *env.Env, memories []protocol.Memory, loaded bool) {
	if !pn.sheet.IsOpen() || pn.card {
		return
	}
	if pn.add {
		// a new memory saved or given up closes what was opened for it
		if !pn.editor.IsOpen() {
			pn.close(e)
		}
		return
	}
	if !loaded || pn.memory.ID == "" {
		return
	}
	for _, memory := range memories {
		if memory.ID == pn.memory.ID {
			pn.memory = memory
			return
		}
	}
	// the list a filter shows may leave it out, the editor still holds it
	if !pn.editor.IsOpen() {
		pn.close(e)
	}
}

func (p *Page) Panel(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	pn := &p.panel
	if pn.closer.Clicked(gtx) {
		pn.close(e)
	}
	pn.closer.Kind, pn.closer.Small, pn.closer.Label = kit.PlaqueQuiet, true, i18n.T("Close")
	closer := func(name string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, name, func(gtx layout.Context) layout.Dimensions { return pn.closer.Layout(gtx, th.Theme) })
		}
	}
	if pn.card {
		return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return pn.layoutCard(gtx, e, closer) })
	}
	status := memoryStatus(e)
	body := func(gtx layout.Context) layout.Dimensions {
		if pn.editor.IsOpen() {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(pn.head(th, closer(i18n.T("Close memory")))),
				layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return pn.editor.Layout(gtx, e, status.Scopes, status.Caps)
				}),
			)
		}
		return pn.layoutMemory(gtx, e, status, closer(i18n.T("Close memory")))
	}
	return pn.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.UniformInset(th.Sp.S5).Layout(gtx, body)
	})
}

// the panel's title line with its Close at the far end
func (pn *panel) head(th *look.Theme, closer layout.Widget) layout.Widget {
	title := i18n.T("Memory")
	if pn.add {
		title = i18n.T("New memory")
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.RawText(th.Theme, th.T.Title, th.R.Fg, title)),
			layout.Rigid(closer),
		)
	}
}

// What Ask sees: the card Ask is given, made from the list
func (pn *panel) layoutCard(gtx layout.Context, e *env.Env, closer func(string) layout.Widget) layout.Dimensions {
	th := e.Theme
	if pn.rebuild.Clicked(gtx) && !pn.rebuild.Busy {
		pn.rebuild.Busy = true
		e.MemoryCard(true, func(card protocol.MemoryCard, err error) {
			pn.rebuild.Busy = false
			if err != nil {
				e.Report(err)
				return
			}
			pn.rebuilt = &card
		})
	}
	card := memoryStatus(e).Card
	if pn.rebuilt != nil {
		card = *pn.rebuilt
	}
	proof := i18n.Tf("Built from %d memories about you, %s %s.", card.From, memoryui.Day(gtx.Now, card.Built), card.Built.Local().Format("15:04"))
	text := card.Text
	if text == "" {
		proof, text = "", i18n.T("Nothing is put into Ask's prompt yet. Memories about you build it.")
	}
	pn.rebuild.Kind, pn.rebuild.Small, pn.rebuild.Label = kit.PlaqueTonal, true, i18n.T("Rebuild")
	return memoryui.SheetBody(gtx, th, i18n.T("What Ask sees"), proof, text, i18n.T("Change the memories to change it."),
		func(gtx layout.Context) layout.Dimensions { return pn.rebuild.Layout(gtx, th.Theme) },
		closer(i18n.T("Close What Ask sees")),
	)
}

// the memory picked: its whole text, where it applies and came from, and its acts
func (pn *panel) layoutMemory(gtx layout.Context, e *env.Env, status protocol.MemoryStatus, closer layout.Widget) layout.Dimensions {
	th := e.Theme
	memory := pn.memory
	if pn.edit.Clicked(gtx) {
		pn.editor.Open(e, memory)
	}
	if pn.pin.Clicked(gtx) {
		memoryui.Pin(e, memory, !memory.Pinned)
	}
	if pn.forget.Clicked(gtx) {
		e.ForgetMemory(memory)
		pn.close(e)
	}
	if pn.keep.Clicked(gtx) {
		e.AnswerSuggestions([]string{memory.ID}, true)
	}
	if pn.dismiss.Clicked(gtx) {
		e.AnswerSuggestions([]string{memory.ID}, false)
		pn.close(e)
	}
	if pn.restore.Clicked(gtx) {
		memoryui.Restore(e, memory.ID, 0)
	}
	if pn.source.Clicked(gtx) {
		memoryui.OpenSource(e, memory.Source)
	}
	source := memoryui.SourceOf(gtx.Now, memory)
	learned := func(gtx layout.Context) layout.Dimensions {
		if source.Title == "" || !memoryui.OpensSource(memory.Source) {
			return look.Paragraph(th, th.T.Detail, th.R.Fg, source.String())(gtx)
		}
		return look.Link(gtx, th, &pn.source, source.String())
	}
	facts := []look.FactRow{
		{Label: i18n.T("Applies to"), Value: scopeName(status.Scopes, memory.Scope)},
		{Label: i18n.T("Learned"), Widget: learned},
	}
	if memory.Status == protocol.MemoryActive {
		facts = append(facts, look.FactRow{Label: i18n.T("Used"), Value: memoryui.Used(gtx.Now, memory)})
	}
	if claim, proof := memoryui.StateWords(gtx.Now, memory, e.Snapshot().Teams); claim != "" {
		facts = append(facts, look.FactRow{Label: claim, Value: proof})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(pn.head(th, closer)),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return memoryui.FactText(gtx, th, th.R.Fg, memory.Text) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Facts(gtx, th, facts) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return pn.layoutActs(gtx, th, memory, status.Caps) }),
	)
}

// what can be done to the memory in its state; the panel's one gold is the answer it waits for
func (pn *panel) layoutActs(gtx layout.Context, th *look.Theme, memory protocol.Memory, caps protocol.MemoryCaps) layout.Dimensions {
	var acts []*kit.Plaque
	plaque := func(button *kit.Plaque, kind kit.PlaqueKind, label string) *kit.Plaque {
		button.Kind, button.Small, button.Label = kind, true, label
		return button
	}
	switch memory.Status {
	case protocol.MemorySuggested:
		acts = append(acts, plaque(&pn.keep, kit.PlaqueGold, i18n.T("Keep")), plaque(&pn.dismiss, kit.PlaqueQuiet, i18n.T("Dismiss")))
	case protocol.MemoryReplaced:
		acts = append(acts, plaque(&pn.restore, kit.PlaqueTonal, i18n.T("Restore")))
	case protocol.MemoryActive:
		acts = append(acts, plaque(&pn.edit, kit.PlaqueTonal, i18n.T("Edit")))
		if caps.Pin {
			label := i18n.T("Pin")
			if memory.Pinned {
				label = i18n.T("Unpin")
			}
			acts = append(acts, plaque(&pn.pin, kit.PlaqueQuiet, label))
		}
	}
	forget := plaque(&pn.forget, kit.PlaqueDangerLine, i18n.T("Forget"))
	return look.Flow{Gap: th.Sp.S2, LineGap: th.Sp.S2}.Layout(gtx, len(acts)+1, func(gtx layout.Context, index int) layout.Dimensions {
		if index == len(acts) {
			return layout.Inset{Left: unit.Dp(th.Sp.S3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return forget.Layout(gtx, th.Theme) })
		}
		return acts[index].Layout(gtx, th.Theme)
	})
}
