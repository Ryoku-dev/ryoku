package ask

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/memoryui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

const homeColumn = 680

// an ask that was just made isn't lost, the session list arrives after the answer that made it
func (p *Page) lost(known bool) bool {
	if known {
		p.starting = false
		return false
	}
	return p.selected != "" && !p.starting
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	snapshot := e.Snapshot()
	info, known := snapshot.Sessions[p.selected]
	if p.lost(known) {
		p.selected = ""
		e.Navigate(protocol.TabAsk, "")
	}
	attached, open := snapshot.Attached[p.selected]
	if p.temporary.Pressed(gtx) {
		p.pressTemporary(e)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutHeader(gtx, e, info, known) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return p.layoutBody(gtx, e, attached, open) }),
	)
}

func (p *Page) layoutHeader(gtx layout.Context, e *env.Env, info protocol.SessionInfo, known bool) layout.Dimensions {
	content := look.PaneHeaderContent{Title: i18n.T("New ask"), Scrolled: known && p.view.Scrolled()}
	switch {
	case known && info.Temporary:
		content.Title, content.Conversation = sessionTitle(info), true
		content.Facts = []look.HeaderFact{env.TemporaryMark()}
		content.Actions = []look.HeaderAction{{Icon: look.Icon.Close, Description: i18n.T("Close this conversation")}}
		content.Menu = []kit.MenuItem{{Icon: look.Icon.Check, Label: i18n.T("Keep this conversation")}}
	case known:
		content.Title, content.Conversation = sessionTitle(info), true
		if origin := originLabel(info.Origin); origin != "" {
			content.Facts = []look.HeaderFact{{Text: origin}}
		}
		if info.Memory == protocol.MemoryNone {
			content.Facts = append(content.Facts, look.HeaderFact{Text: i18n.T("No memory")})
		}
		if info.Harness == "" {
			content.Actions = []look.HeaderAction{{Icon: look.Icon.Agents, Description: i18n.T("Move to agent")}}
		}
		content.Menu = []kit.MenuItem{
			{Icon: look.Icon.Rename, Label: i18n.T("Rename")},
			{Divider: true},
			{Icon: look.Icon.Delete, Label: i18n.T("Delete"), Danger: true},
		}
	default:
		if p.temporary.On {
			content.Facts = []look.HeaderFact{env.TemporaryMark()}
		}
		content.Actions = []look.HeaderAction{p.temporary.Action()}
	}
	dimensions := p.header.Layout(gtx, e.Theme, e.Overlays, content)
	if _, ok := p.header.ActionClicked(); ok {
		switch {
		case known && info.Temporary:
			e.Navigate(protocol.TabAsk, "")
		case known:
			p.handoff.open(e, info.ID, "")
		default:
			p.pressTemporary(e)
		}
	}
	if item, ok := p.header.MenuClicked(); ok && known {
		switch {
		case info.Temporary:
			p.keep.open(info)
		case item == 0:
			p.rename.open(info)
		case item == 2:
			p.remove.open(e, info.ID)
		}
	}
	return dimensions
}

// the switch stands on a new conversation; from an open one it starts a new temporary one
func (p *Page) pressTemporary(e *env.Env) {
	p.composer.Focus()
	if p.selected == "" && !p.starting {
		p.temporary.On = !p.temporary.On
		return
	}
	p.temporary.On = true
	e.Navigate(protocol.TabAsk, "")
}

func (p *Page) layoutBody(gtx layout.Context, e *env.Env, attached state.Attached, open bool) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	inset := gtx.Dp(look.ContentInset(e.Class))
	column := min(size.X-2*inset, gtx.Dp(look.ReadingColumnWidth))
	home := min(size.X-2*inset, gtx.Dp(homeColumn))
	travel := look.Transition(gtx, &p.travel, p.selected != "" || p.starting, th.Motion.Select, th.Motion.Select)

	width := home + int(float32(column-home)*travel+.5)
	record := op.Record(gtx.Ops)
	composer := p.layoutComposer(gtx, e, attached, open, width)
	composerCall := record.Stop()
	var tail layout.Dimensions
	var tailCall op.CallOp
	if travel < 1 {
		faded := gtx
		if travel > 0 {
			faded = gtx.Disabled()
		}
		record = op.Record(gtx.Ops)
		tail = p.layoutTail(faded, e, width)
		tailCall = record.Stop()
	}

	// a new ask is the field and what to try under it, standing a little above the middle; the first question takes the field to the foot
	foot := size.Y - gtx.Dp(th.Sp.S4) - composer.Size.Y
	block := composer.Size.Y + gtx.Dp(th.Sp.S3) + tail.Size.Y
	centre := min(max(0, (size.Y-block)*2/5), max(0, foot))
	y := centre + int(float32(foot-centre)*travel+.5)
	x := (size.X - width) / 2

	if open {
		p.layoutTranscript(gtx, e, attached, image.Pt(size.X, max(0, y-gtx.Dp(8))), travel)
	}
	if travel < 1 {
		opacity := paint.PushOpacity(gtx.Ops, 1-travel)
		offset := op.Offset(image.Pt(x, y+composer.Size.Y+gtx.Dp(th.Sp.S3))).Push(gtx.Ops)
		tailCall.Add(gtx.Ops)
		offset.Pop()
		opacity.Pop()
	}
	offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	composerCall.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

func (p *Page) layoutTranscript(gtx layout.Context, e *env.Env, attached state.Attached, size image.Point, travel float32) {
	opacity := paint.PushOpacity(gtx.Ops, travel)
	defer opacity.Pop()
	view := gtx
	view.Constraints = layout.Exact(size)
	snapshot := e.Snapshot()
	p.lines.Sync(e, snapshot, &p.view, attached.Model)
	p.view.SetMemoryText(chat.MemoryText{Fact: memoryui.FactText, Plain: env.PlainMemory})
	p.view.SetFeatures(e.Feature)
	p.view.SetArtifactActions(e.Call, e.Open, e.Notify)
	p.view.SetAnswers(chat.AnswerOptions{
		SessionID: p.selected,
		Epoch:     snapshot.Epoch,
		Choices:   func(current string) ([]look.SelectOption, []string, int) { return env.Models(e).Choices(current) },
		Call:      e.Call,
		Attach:    e.Attach,
		Session:   func(id string) *chat.Model { return snapshot.Attached[id].Model },
		Navigate:  func(id string) { e.Navigate(protocol.TabAsk, id) },
		Quote: func(path string) {
			p.composer.AddAttachment(path)
			p.composer.Focus()
		},
		Notify:       e.Notify,
		NotifyAction: e.NotifyAction,
		OpenFolder:   e.OpenPath,
	})
	p.rise.Layout(view, e.Theme, p.selected, 8, func(gtx layout.Context) layout.Dimensions {
		return p.view.Layout(gtx, e.Theme, e.Overlays, attached.Model)
	})
	p.handleActions(gtx, e, p.view.Actions())
}

// what to try, or once the first-run card in their place, and a line only when nothing can answer
func (p *Page) layoutTail(gtx layout.Context, e *env.Env, width int) layout.Dimensions {
	th := e.Theme
	gtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
	texts := suggestionTexts()
	model := p.draftRoute
	if model == "" {
		model = e.Snapshot().Settings.Ask.Model
	}
	trouble, troubled := p.ready.trouble(e, model)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if firstRunShown(e.Snapshot()) {
				return p.first.layout(gtx, e)
			}
			return look.Flow{Gap: th.Sp.S2, LineGap: th.Sp.S2}.Layout(gtx, len(texts), func(gtx layout.Context, index int) layout.Dimensions {
				plaque := &p.suggestions[index]
				plaque.Kind, plaque.Small, plaque.Label = kit.PlaqueQuiet, true, texts[index]
				if plaque.Clicked(gtx) {
					p.composer.SetText(texts[index])
					p.composer.Focus()
				}
				return plaque.Layout(gtx, th.Theme)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !troubled {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.ready.layout(gtx, e, trouble)
			})
		}),
	)
}

func suggestionTexts() [4]string {
	return [4]string{
		i18n.T("What is using my disk?"),
		i18n.T("Why did the last update fail?"),
		i18n.T("Which apps start at login?"),
		i18n.T("How do I change the bar style?"),
	}
}

func (p *Page) layoutComposer(gtx layout.Context, e *env.Env, attached state.Attached, open bool, width int) layout.Dimensions {
	options := chat.ComposerOptions{Placeholder: i18n.T("Ask anything about this machine"), CanAttach: true}
	e.ComposerDesktop(&p.composer, &options)
	p.composer.AskTools(&options, chat.AskToolsOptions{
		Feature:  e.Feature,
		Call:     e.Call,
		Notify:   e.Notify,
		Language: i18n.Lang(),
		Overlays: e.Overlays,
		Analyze: func() {
			e.ChooseFiles(i18n.T("Analyze a file"), func(paths []string) {
				if !e.Feature("analyze") {
					return
				}
				for _, path := range paths {
					p.composer.AddAttachment(path)
				}
				p.composer.ReplaceDraft(i18n.T("What is in this file? Give the key numbers and anything odd."), i18n.T("File question ready, Ctrl+Z to undo"))
				p.composer.Focus()
			}, func() {
				if !e.Feature("analyze") {
					return
				}
				p.composer.ReplaceDraft(i18n.T("What is in this file? Give the key numbers and anything odd."), i18n.T("File question ready, Ctrl+Z to undo"))
				p.composer.ShowAttachField()
			})
		},
	})
	// with no conversation open the choice is what the next one starts with
	settings := e.Snapshot().Settings.Ask
	current, may := p.draftRoute, settings.Approvals
	remembers, temporary, locked := p.memory.draft, p.temporary.On, false
	if open {
		info := attached.Info
		options.Placeholder = i18n.T("Ask a follow-up")
		options.Busy, options.Queue = attached.Model.Busy(), info.Queue
		options.History = attached.Model.Prompts
		options.Answer = p.view.Asking(attached.Model)
		current, may = info.Model, info.Mode
		remembers, temporary, locked = info.Memory, info.Temporary, len(attached.Model.Prompts()) > 0
	}
	// the field itself says what a temporary conversation is, where it always fits
	if temporary {
		options.Placeholder = env.TemporaryHint()
	}
	// nothing picked is what the daemon falls back to: the model Settings names
	if current == "" {
		current = settings.Model
	}
	// while Oni answers a conversation is a chat on a harness: its models are the harness's
	chatting := e.Snapshot().ChatsLive && (!open || attached.Info.Harness != "")
	var routes []look.SelectOption
	var ids []string
	var selected int
	if chatting {
		var transcript *chat.Model
		harness, picked := p.harness.Value(e), p.draftChat
		if open {
			transcript, harness, picked = attached.Model, attached.Info.Harness, attached.Info.Model
		}
		routes, ids, selected = env.ChatModelChoices(e, harness, transcript, picked)
		if chats := e.Client.Chats(); chats != nil && !chats.History() && !temporary {
			options.Placeholder = i18n.T("Oni keeps no chat transcripts now, so this chat is gone when Oni stops")
		}
	} else {
		routes, ids, selected = env.Models(e).Choices(current)
	}
	p.route.Form, p.route.Label, p.route.Return, p.route.Searched = look.SelectQuiet, i18n.T("Model"), p.composer.FocusTag(), true
	model := func(gtx layout.Context) layout.Dimensions {
		dimensions := p.route.LayoutOptions(gtx, e.Theme, e.Overlays, routes, selected)
		if p.route.Opened(e.Overlays) && !chatting {
			p.limits.Show(e, gtx.Now)
		}
		return dimensions
	}
	options.Controls = nil
	if chatting && !open {
		options.Controls = append(options.Controls, func(gtx layout.Context) layout.Dimensions {
			return p.harness.Layout(gtx, e, p.composer.FocusTag())
		})
	}
	options.Controls = append(options.Controls, model)
	options.Controls = append(options.Controls, func(gtx layout.Context) layout.Dimensions {
		return p.approvals.Layout(gtx, e, env.AskApprovals, p.selected, may, p.composer.FocusTag())
	})
	if memoryOn(e.Snapshot()) && !chatting {
		options.Controls = append(options.Controls, func(gtx layout.Context) layout.Dimensions {
			return p.memory.layout(gtx, e, remembers, temporary, locked, p.composer.FocusTag())
		})
	}
	if value, changed := p.memory.Changed(); changed {
		p.memory.set(e, p.selected, value)
	}
	if value, changed := p.approvals.Changed(); changed {
		if open {
			e.Call(protocol.MSessionSetMode, protocol.SetModeParams{ID: p.selected, Mode: value}, new(protocol.Empty), func(err error) {
				if err != nil {
					e.Notify(err.Error())
				}
			})
		}
		e.SetApprovals(env.AskApprovals, value)
	}
	if index, changed := p.route.Changed(); changed && index >= 0 && index < len(ids) && !routes[index].Disabled {
		switch {
		case open:
			params := protocol.SetModelParams{ID: p.selected, Model: ids[index]}
			e.Call(protocol.MSessionSetModel, params, new(protocol.Empty), e.Report)
		case chatting:
			p.draftChat = ids[index]
		default:
			p.draftRoute = ids[index]
		}
	}
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	dimensions := p.composer.Layout(gtx, e.Theme, options)
	if submission, submitted := p.composer.Submitted(); submitted {
		switch {
		case p.selected != "":
			e.Submit(p.selected, options.Busy, submission)
		case !p.starting:
			p.start(e, submission)
		}
	}
	if p.composer.StopClicked() && p.selected != "" {
		e.Call(protocol.MSessionCancel, protocol.SessionRef{ID: p.selected}, new(protocol.Empty), nil)
	}
	actions := p.composer.Actions()
	if open {
		actions = env.Answered(gtx, &p.view, attached.Model, actions)
	}
	env.HandleChatActions(gtx, e, p.selected, actions)
	return dimensions
}

func (p *Page) handleActions(gtx layout.Context, e *env.Env, actions []chat.Action) {
	var common []chat.Action
	for _, action := range actions {
		switch action.Kind {
		case chat.ActHandoff:
			p.handoff.open(e, p.selected, action.Value)
		case chat.ActQuote:
			p.composer.Quote(action.Value)
		default:
			common = append(common, action)
		}
	}
	// copying or retrying is not a reason to click the field again before the next question
	if len(common) > 0 {
		p.composer.Focus()
	}
	env.HandleChatActions(gtx, e, p.selected, common)
}

func originLabel(origin string) string {
	switch origin {
	case protocol.OriginBar:
		return i18n.T("From the bar")
	case protocol.OriginCLI:
		return i18n.T("From the command line")
	case protocol.OriginTerminal:
		return i18n.T("From a terminal")
	case protocol.OriginFix:
		return i18n.T("From Fix")
	case protocol.OriginImport:
		return i18n.T("Imported")
	default:
		return ""
	}
}
