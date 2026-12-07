package chats

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// layoutChat is an open chat: the header, the stream and the composer at the
// foot, full width, with the helper a drag shows above it.
func (p *Page) layoutChat(gtx layout.Context, e *env.Env, info protocol.SessionInfo) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	snapshot := e.Snapshot()
	attached, open := snapshot.Attached[info.ID]

	head := p.header.layout(gtx, e, p, snapshot, info)
	look.FillRect(gtx, image.Rect(0, head, size.X, head+max(1, gtx.Dp(1))), th.R.Edge)
	if !open {
		return layout.Dimensions{Size: size}
	}
	side := gtx.Dp(th.Sp.S4)
	composerGtx := gtx
	composerGtx.Constraints = layout.Constraints{Min: image.Pt(max(0, size.X-2*side), 0), Max: image.Pt(max(0, size.X-2*side), size.Y)}

	record := op.Record(gtx.Ops)
	composer := p.layoutComposer(composerGtx, e, &attached)
	composerCall := record.Stop()
	foot := size.Y - side - composer.Size.Y

	// what a drop would do, said before the drop
	helper := 0
	dragged, dragging := p.dragged()
	if dragging {
		record = op.Record(gtx.Ops)
		dims := dropHelper(gtx, th, dragged.Title, dragged.ID == info.ID)
		call := record.Stop()
		helper = dims.Size.Y + gtx.Dp(th.Sp.S2)
		offset := op.Offset(image.Pt(side, foot-helper)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
	}

	view := gtx
	view.Constraints = layout.Exact(image.Pt(size.X, max(0, foot-helper-head-gtx.Dp(th.Sp.S2))))
	p.lines.Sync(e, snapshot, &p.view, attached.Model)
	p.view.SetMemoryText(chat.MemoryText{Fact: memoryui.FactText, Plain: env.PlainMemory})
	p.view.SetFeatures(e.Feature)
	p.view.SetArtifactActions(e.Call, e.Open, e.Notify)
	p.view.SetAnswers(chat.AnswerOptions{
		SessionID: info.ID,
		Epoch:     snapshot.Epoch,
		Choices:   func(current string) ([]look.SelectOption, []string, int) { return env.Models(e).Choices(current) },
		Call:      e.Call,
		Attach:    e.Attach,
		Session:   func(id string) *chat.Model { return e.Snapshot().Attached[id].Model },
		Navigate:  func(id string) { e.Navigate(protocol.TabAgent, id) },
		Quote: func(path string) {
			p.composer.AddAttachment(path)
			p.composer.Focus()
		},
		Notify:       e.Notify,
		NotifyAction: e.NotifyAction,
		OpenFolder:   e.OpenPath,
	})
	p.view.SetThread(p.thread(e, snapshot, info))
	offset := op.Offset(image.Pt(0, head+1)).Push(gtx.Ops)
	p.view.Layout(view, th, e.Overlays, attached.Model)
	offset.Pop()
	p.handleActions(gtx, e, info, p.view.Actions())

	offset = op.Offset(image.Pt(side, foot)).Push(gtx.Ops)
	composerCall.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

// dragged is the chat a drag carries, from the list or the panel.
func (p *Page) dragged() (dragging chatDrag, ok bool) {
	if p.list.dragging != "" {
		return chatDrag{ID: p.list.dragged.ID, Title: p.list.dragged.Title}, true
	}
	if from, ok := p.panel.Dragging(); ok {
		return chatDrag{ID: from.ID, Title: from.Title}, true
	}
	return chatDrag{}, false
}

type chatDrag struct{ ID, Title string }

func dropHelper(gtx layout.Context, th *look.Theme, title string, self bool) layout.Dimensions {
	text, ink := i18n.Tf("Drop to link «%s»", title), th.R.Fg
	if self {
		text, ink = i18n.T("This is the chat you are in."), th.R.Fg2
	}
	gtx.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 6, Bottom: 6, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(look.Icon.Link, 14, th.R.Fg2)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(kit.RawText(th.Theme, th.T.Caption, ink, text)),
		)
	})
	call := record.Stop()
	kit.Fill(gtx, th.Theme, image.Rectangle{Max: dims.Size}, gtx.Dp(th.Cut.Small), th.R.Container)
	call.Add(gtx.Ops)
	return dims
}

// thread is what the view should know of the chat beyond its transcript.
func (p *Page) thread(e *env.Env, snapshot state.Snapshot, info protocol.SessionInfo) chat.Thread {
	// a chat on no harness is Oni's own Ask, or a preview session: it draws as it always did, with Compare and Share under its answers
	if info.Harness == "" {
		return chat.Thread{}
	}
	thread := chat.Thread{
		Harness: harnessName(e, info), ReadOnly: info.Mode == protocol.ApprovalsReadOnly,
		Forkable: !info.Temporary && info.Harness != "", Titles: map[string]string{},
	}
	if parent, ok := snapshot.Sessions[info.Parent]; ok {
		thread.Titles[parent.ID] = chatTitle(parent)
	}
	for _, id := range info.Children {
		child, ok := snapshot.Sessions[id]
		if !ok || child.Rel != protocol.RelChild {
			continue
		}
		word, tone := stateTag(snapshot, child)
		if word == "" {
			word = i18n.T("Done")
		}
		thread.Children = append(thread.Children, chat.ChildCard{ID: child.ID, Title: chatTitle(child), State: word, Tone: tone, Running: busy(child)})
	}
	return thread
}

// layoutComposer is the composer of the open chat (attached set) or of a new
// one: Enter sends, Shift Enter breaks the line, the pickers sit on its foot
// and Send turns into Stop while a turn runs.
func (p *Page) layoutComposer(gtx layout.Context, e *env.Env, attached *state.Attached) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	var info protocol.SessionInfo
	chatID := ""
	if attached != nil {
		info, chatID = attached.Info, attached.Info.ID
	}
	home := p.composer.FocusTag()
	harness := p.start.harnessValue(e)
	temporary := p.temporary.On
	if attached != nil {
		temporary = info.Temporary
	}
	options := chat.ComposerOptions{
		Placeholder: i18n.T("Ask anything, or tell an agent what to do"), CanAttach: true,
		Controls: p.controls.widgets(e, info, attached, harness, temporary, home),
		Links:    p.links.chips(e, snapshot, chatID),
		Mentions: func(query string) []chat.Mention { return mentions(e, snapshot, chatID, query) },
	}
	// the field itself says what a temporary chat is, where it always fits
	if temporary {
		options.Placeholder = env.TemporaryAgentHint()
		if ask := !snapshot.ChatsLive && (attached == nil && harness == askHarness || attached != nil && info.Kind == protocol.KindAsk); ask {
			options.Placeholder = env.TemporaryHint()
		}
	}
	if attached != nil {
		options.Busy, options.Queue = attached.Model.Busy() && !onlyAsked(attached.Model), info.Queue
		options.History, options.Commands = attached.Model.Prompts, commands(attached.Model)
		options.Answer = p.view.Asking(attached.Model)
		if !temporary {
			options.Placeholder = i18n.Tf("Write to %s, or type @ to link a chat", harnessName(e, info))
		}
		if len(attached.Model.Pending()) > 0 {
			options.Placeholder = i18n.T("Answer the question above, or write your own")
		}
	}
	if dropped, ok := p.drop.events(gtx); ok {
		p.links.add(e, chatID, dropped)
		p.composer.Focus()
	}
	_, dragging := p.dragged()
	options.Target = p.drop.active || dragging
	e.ComposerDesktop(&p.composer, &options)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dims := p.composer.Layout(gtx, th, options)
	p.drop.area(gtx, dims)
	if submission, ok := p.composer.Submitted(); ok {
		if attached == nil {
			p.begin(e, submission)
		} else {
			submission.Links = p.links.take(chatID)
			e.Submit(chatID, options.Busy, submission)
		}
	}
	if p.composer.StopClicked() && attached != nil {
		e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: chatID}, new(protocol.Empty), e.Report)
	}
	actions := p.composer.Actions()
	var rest []chat.Action
	for _, action := range actions {
		switch action.Kind {
		case chat.ActLink:
			p.links.add(e, chatID, action.Value)
		case chat.ActUnlink:
			p.links.remove(chatID, action.Value)
		default:
			rest = append(rest, action)
		}
	}
	if attached != nil {
		rest = env.Answered(gtx, &p.view, attached.Model, rest)
	}
	env.HandleChatActions(gtx, e, chatID, rest)
	return dims
}

// onlyAsked says the chat's turn stands still on questions for the reader
// and nothing else: the harness waits for an answer, so there is nothing to
// stop, and the composer sends what is written as that answer.
func onlyAsked(model *chat.Model) bool {
	pending := model.Pending()
	if len(pending) == 0 {
		return false
	}
	for _, request := range pending {
		if request.Kind != protocol.PermissionQuestion {
			return false
		}
	}
	return true
}

// handleActions takes what the reader did in the stream.
func (p *Page) handleActions(gtx layout.Context, e *env.Env, info protocol.SessionInfo, actions []chat.Action) {
	var common []chat.Action
	for _, action := range actions {
		switch action.Kind {
		case chat.ActFork:
			p.fork(e, info.ID, action.Seq, action.Turn)
		case chat.ActOpenChat, chat.ActOpenSession:
			e.Navigate(protocol.TabAgent, action.Value)
		case chat.ActStopChat:
			e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: action.Value}, new(protocol.Empty), e.Report)
		case chat.ActQuote:
			p.composer.Quote(action.Value)
		default:
			common = append(common, action)
		}
	}
	// answering or copying is not a reason to click the field again before the next message
	if len(common) > 0 {
		p.composer.Focus()
	}
	env.HandleChatActions(gtx, e, info.ID, common)
}
