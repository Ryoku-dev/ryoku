package chats

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

// askHarness is the harness picker's Ask entry: a quick question about this
// machine, which works in a scratch folder of Oni's and not in one of yours.
const askHarness = "\x00ask"

// newChat is the place with no chat open: "What should we work on?", the
// sentence that binds the chat before it begins, "Ask [harness] to work in
// [folder]", the composer and three quick starts.
type newChat struct {
	harness look.Select
	folder  look.Select
	// picked here, or empty for Oni's selected harness and the last folder
	pickedHarness, pickedFolder string
	quick                       [3]kit.Plaque
	starting                    bool
	// the switch that makes the next chat temporary, on the head's far side
	tempSwitch kit.IconPlaque
	// the line that says nothing can answer, with the step that fixes it
	ready readiness
}

type harnessChoice struct {
	options []look.SelectOption
	ids     []string
}

// harnesses are the picker's rows: every harness that can hold a chat, the
// one Oni selected first, then Ask.
func (n *newChat) harnesses(e *env.Env) harnessChoice {
	var out harnessChoice
	if chats := e.Client.Chats(); chats != nil && e.Snapshot().ChatsLive {
		harnesses, selected := chats.Harnesses()
		out.options, out.ids = env.HarnessOptions(harnesses, selected)
	} else {
		out.options = append(out.options, look.SelectOption{Label: i18n.T("Agent"), Detail: i18n.T("Works in a folder of yours")})
		out.ids = append(out.ids, "")
	}
	out.options = append(out.options, look.SelectOption{Label: i18n.T("Ask"), Detail: i18n.T("A quick question about this machine, on the quick-ask model")})
	out.ids = append(out.ids, askHarness)
	return out
}

// harnessValue is the harness the next chat runs on.
func (n *newChat) harnessValue(e *env.Env) string {
	choice := n.harnesses(e)
	if n.pickedHarness != "" && slices.Contains(choice.ids, n.pickedHarness) {
		index := slices.Index(choice.ids, n.pickedHarness)
		if !choice.options[index].Disabled {
			return n.pickedHarness
		}
	}
	for index, id := range choice.ids {
		if !choice.options[index].Disabled {
			return id
		}
	}
	return askHarness
}

type folderChoice struct {
	options []look.SelectOption
	paths   []string
}

// folders are where a chat can work: the folder of the last chat, each
// project, the home folder, and any folder chosen with the system's chooser.
func (n *newChat) folders(e *env.Env) folderChoice {
	snapshot := e.Snapshot()
	var out folderChoice
	add := func(path, detail string) {
		if path == "" || slices.Contains(out.paths, path) {
			return
		}
		out.options = append(out.options, look.SelectOption{Label: shortPath(path), Detail: detail})
		out.paths = append(out.paths, path)
	}
	if n.pickedFolder != "" {
		add(n.pickedFolder, i18n.T("Chosen"))
	}
	add(lastFolder(snapshot.Order, snapshot.Sessions), i18n.T("Where your last chat worked"))
	for _, project := range snapshot.Projects {
		add(project.Root, project.Name)
	}
	add(paths.Home(), i18n.T("Your home folder"))
	out.options = append(out.options, look.SelectOption{Label: i18n.T("Choose a folder…")})
	out.paths = append(out.paths, "")
	return out
}

// lastFolder is the folder the newest chat that worked in one of yours used.
func lastFolder(order []string, sessions map[string]protocol.SessionInfo) string {
	for _, id := range order {
		info := sessions[id]
		if info.Kind == protocol.KindAgent && info.Cwd != "" && listed(info) {
			return info.Cwd
		}
	}
	return ""
}

func (n *newChat) folderValue(e *env.Env) string {
	if n.pickedFolder != "" {
		return n.pickedFolder
	}
	choice := n.folders(e)
	if len(choice.paths) > 1 {
		return choice.paths[0]
	}
	return paths.Home()
}

func (n *newChat) layout(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	pad := gtx.Dp(th.Sp.S5)
	look.Place(gtx, image.Rect(pad, 0, size.X-pad, gtx.Dp(look.PlaceBarHeight)), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Title, th.R.Fg, i18n.T("New chat"))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !p.temporary.On {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: th.Sp.S3}.Layout(gtx, env.TemporaryMarkWidget(th.Theme))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				action := p.temporary.Action()
				n.tempSwitch.Kind, n.tempSwitch.Small, n.tempSwitch.Icon, n.tempSwitch.Description = kit.PlaqueQuiet, true, action.Icon, action.Description
				if action.On {
					n.tempSwitch.Kind = kit.PlaqueOn
				}
				if n.tempSwitch.Clicked(gtx) {
					p.pressTemporary(e)
				}
				return n.tempSwitch.Layout(gtx, th.Theme)
			}),
		)
	})
	width := min(size.X-2*pad, gtx.Dp(560))
	record := op.Record(gtx.Ops)
	child := gtx
	child.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
	block := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(child,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Section, Color: th.R.Fg, Align: text.Middle}.Layout(gtx, th.Theme, i18n.T("What should we work on?"))
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S5}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return n.layoutSentence(gtx, e, p) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := n.ready.layout(gtx, e)
			if dims.Size.Y > 0 {
				dims.Size.Y += gtx.Dp(th.Sp.S4)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutComposer(gtx, e, nil) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// the first-run card stands in place of the quick starts until memory is answered
			if firstRunShown(e.Snapshot()) {
				return p.first.layout(gtx, e)
			}
			return n.layoutQuick(gtx, e, p)
		}),
	)
	call := record.Stop()
	// a little above the middle, where the eye starts
	top := max(gtx.Dp(look.PlaceBarHeight), (size.Y-block.Size.Y)*2/5)
	offset := op.Offset(image.Pt((size.X-width)/2, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

// "Ask [harness] to work in [folder]": the binding said as what it means
func (n *newChat) layoutSentence(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	th := e.Theme
	home := p.composer.FocusTag()
	harnesses := n.harnesses(e)
	current := n.harnessValue(e)
	n.harness.Form, n.harness.Label, n.harness.Return, n.harness.Icon = look.SelectChip, i18n.T("Harness"), home, look.Icon.Terminal
	words := func(value string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, kit.RawText(th.Theme, th.T.Body, th.R.Fg2, value))
		})
	}
	children := []layout.FlexChild{
		words(i18n.T("Ask")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := n.harness.LayoutOptions(gtx, e.Theme, e.Overlays, harnesses.options, max(0, slices.Index(harnesses.ids, current)))
			if index, changed := n.harness.Changed(); changed && index >= 0 && index < len(harnesses.ids) && !harnesses.options[index].Disabled {
				n.pickedHarness = harnesses.ids[index]
				p.composer.Focus()
			}
			return dims
		}),
	}
	if current == askHarness {
		children = append(children, words(i18n.T("about this machine")))
	} else {
		folders := n.folders(e)
		folder := n.folderValue(e)
		n.folder.Form, n.folder.Label, n.folder.Return, n.folder.Icon = look.SelectChip, i18n.T("Folder"), home, look.Icon.Folder
		children = append(children, words(i18n.T("to work in")), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := n.folder.LayoutOptions(gtx, e.Theme, e.Overlays, folders.options, max(0, slices.Index(folders.paths, folder)))
			if index, changed := n.folder.Changed(); changed && index >= 0 && index < len(folders.paths) {
				if chosen := folders.paths[index]; chosen != "" {
					n.pickedFolder = chosen
					p.composer.Focus()
				} else {
					e.ChooseFolder(i18n.T("Where should the chat work?"), folder, func(path string) {
						n.pickedFolder = path
						p.composer.Focus()
					}, func() { e.Notify(i18n.T("No folder chooser answers; pick one of the folders listed.")) })
				}
			}
			return dims
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// three ways in: two questions about this machine, one change to plan
func (n *newChat) layoutQuick(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	th := e.Theme
	starts := [3]struct{ label, text, harness string }{
		{i18n.T("What is using my disk?"), i18n.T("What is using my disk?"), askHarness},
		{i18n.T("Why did the last update fail?"), i18n.T("Why did the last update fail?"), askHarness},
		{i18n.T("Plan a change"), i18n.T("Plan this change before you make it: "), ""},
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return look.Flow{Gap: th.Sp.S2, LineGap: th.Sp.S2}.Layout(gtx, len(starts), func(gtx layout.Context, index int) layout.Dimensions {
			start, plaque := starts[index], &n.quick[index]
			plaque.Kind, plaque.Small, plaque.Label = kit.PlaqueLine, true, start.label
			if plaque.Clicked(gtx) {
				if start.harness != "" {
					n.pickedHarness = start.harness
				}
				p.composer.SetText(start.text)
				p.composer.Focus()
			}
			return plaque.Layout(gtx, th.Theme)
		})
	})
}

// begin starts the chat the sentence describes with the first message, which
// it sends once the chat exists; the links typed for it go with it.
func (p *Page) begin(e *env.Env, submission chat.Submission) {
	n := &p.start
	if n.starting {
		return
	}
	n.starting = true
	harness := n.harnessValue(e)
	params := protocol.SessionNewParams{Kind: protocol.KindAgent, Harness: harness, Cwd: n.folderValue(e), Origin: protocol.OriginApp,
		Model: p.controls.draftModel, Mode: p.controls.mode(e), Temporary: p.temporary.On}
	if harness == askHarness {
		params.Kind, params.Harness, params.Cwd = protocol.KindAsk, "", ""
		if !e.Snapshot().ChatsLive {
			// the preview's Ask answers on the quick-ask model Settings names, and keeps memory
			params.Model = e.Snapshot().Settings.Ask.Model
			params.Memory = memoryValue(p.controls.memory.draft, params.Temporary)
		}
	}
	submission.Links = p.links.take("")
	// the next new chat is an ordinary one again
	p.temporary.On = false
	var info protocol.SessionInfo
	e.Call(protocol.MSessionNew, params, &info, func(err error) {
		n.starting = false
		if err != nil {
			p.temporary.On = params.Temporary
			p.composer.SetText(submission.Text)
			for _, id := range submission.Links {
				p.links.add(e, "", id)
			}
			e.Notify(err.Error())
			return
		}
		p.controls.draftModel, p.controls.draftMode, p.controls.memory.draft = "", "", ""
		p.selected, p.opening = info.ID, info.ID
		e.Attach(info.ID, func(error) {})
		e.Navigate(protocol.TabAgent, info.ID)
		e.Submit(info.ID, false, submission)
	})
}
