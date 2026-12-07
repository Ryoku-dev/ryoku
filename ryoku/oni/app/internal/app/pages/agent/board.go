package agent

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the board starts a session: the field with its choices, and where the agent will work; the sessions themselves stand in the sidebar
type board struct {
	header    look.PaneHeader
	scroll    look.Scroller
	composer  chat.Composer
	place     placement
	more      kit.IconPlaque
	temporary env.Temporary
	starting  bool
	ready     env.AgentReady
	first     boardStart
}

func (b *board) focus(e *env.Env) {
	b.place.prime(e)
	b.composer.Focus()
}

func (b *board) layout(gtx layout.Context, e *env.Env, page *Page) layout.Dimensions {
	snapshot := e.Snapshot()
	working := groupSessions(snapshot)[groupWorking]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{Title: i18n.T("Agents"), Scrolled: b.scroll.Position.First > 0 || b.scroll.Position.Offset > 0}
			content.Actions = []look.HeaderAction{b.temporary.Action()}
			if b.temporary.On {
				content.Facts = []look.HeaderFact{env.TemporaryMark()}
			}
			if len(working) > 0 {
				content.Menu = []kit.MenuItem{{Icon: look.Icon.Stop, Label: i18n.T("Stop every agent")}}
			}
			dimensions := b.header.Layout(gtx, e.Theme, e.Overlays, content)
			if _, ok := b.header.ActionClicked(); ok {
				b.temporary.On = !b.temporary.On
				b.composer.Focus()
			}
			if _, ok := b.header.MenuClicked(); ok {
				for _, info := range working {
					stopSession(e, info.ID)
				}
			}
			return dimensions
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return b.layoutBody(gtx, e, page, snapshot) }),
	)
}

// the block stands a little above the middle while it fits, and scrolls from the top once it does not
func (b *board) layoutBody(gtx layout.Context, e *env.Env, page *Page, snapshot state.Snapshot) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	inset := gtx.Dp(look.ContentInset(e.Class))
	// as wide as a new ask, so the two places to start read alike
	width := max(0, min(size.X-2*inset, gtx.Dp(680)))
	measure := gtx
	measure.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 1<<24)}
	record := op.Record(gtx.Ops)
	block := b.layoutBlock(measure, e, page, snapshot)
	call := record.Stop()
	top := max(gtx.Dp(th.Sp.S5), (size.Y-block.Size.Y)*2/5)
	return b.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		offset := op.Offset(image.Pt((size.X-width)/2, top)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		return layout.Dimensions{Size: image.Pt(size.X, top+block.Size.Y+gtx.Dp(th.Sp.S5))}
	})
}

func (b *board) layoutBlock(gtx layout.Context, e *env.Env, page *Page, snapshot state.Snapshot) layout.Dimensions {
	th := e.Theme
	children := make([]layout.FlexChild, 0, 4)
	if !b.ready.Ready(e) {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.ready.Layout(gtx, e) }),
			layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		)
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.layoutComposer(gtx, e, page, snapshot) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.first.layoutPlaces(gtx, e, snapshot, b) }),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (b *board) layoutComposer(gtx layout.Context, e *env.Env, page *Page, snapshot state.Snapshot) layout.Dimensions {
	th := e.Theme
	b.more.Kind, b.more.Small, b.more.Icon, b.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("More options")
	if b.more.Clicked(gtx) {
		page.create.open(e, &b.place)
	}
	home := b.composer.FocusTag()
	controls := b.place.controls(e, home)
	// the rarer choices of a new session wait behind one plaque at the end of the row
	controls = append(controls, func(gtx layout.Context) layout.Dimensions { return b.more.Layout(gtx, th.Theme) })
	options := chat.ComposerOptions{
		Placeholder: i18n.T("Tell an agent what to do"), CanAttach: true, Disabled: b.starting || !b.place.model.Ready(e),
		Controls: controls,
	}
	// the field itself says what a temporary session is, where it always fits
	if b.temporary.On {
		options.Placeholder = env.TemporaryAgentHint()
	}
	e.ComposerDesktop(&b.composer, &options)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dimensions := b.composer.Layout(gtx, th, options)
	if submission, ok := b.composer.Submitted(); ok {
		b.start(e, snapshot, submission)
	}
	return dimensions
}

func (b *board) start(e *env.Env, snapshot state.Snapshot, submission chat.Submission) {
	params, ok := b.place.params(e, details{name: worktreeName(submission.Text)})
	if !ok {
		return
	}
	params.Temporary = b.temporary.On
	b.starting = true
	var info protocol.SessionInfo
	e.Call(protocol.MSessionNew, params, &info, func(err error) {
		b.starting = false
		if err != nil {
			b.composer.SetText(submission.Text)
			e.Notify(err.Error())
			return
		}
		// the next session is an ordinary one again
		b.temporary.On = false
		open(e, info.ID)
		e.Submit(info.ID, false, submission)
	})
}
