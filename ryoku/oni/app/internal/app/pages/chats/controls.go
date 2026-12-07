package chats

import (
	"slices"

	"gioui.org/layout"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// composerControls are the composer's pickers: the model and the mode. They
// change turn to turn, so they stand in the composer; harness and folder are
// the chat's and stand locked in its header.
type composerControls struct {
	model     look.Select
	approvals env.Approvals
	// what a question for this machine does with memory
	memory memoryChoice
	// a new chat's picks, held until it starts
	draftModel, draftMode string
}

// widgets are the pickers for the open chat (attached set) or a new chat on
// harness, temporary or not.
func (c *composerControls) widgets(e *env.Env, info protocol.SessionInfo, attached *state.Attached, harness string, temporary bool, home any) []layout.Widget {
	open := attached != nil
	var options []look.SelectOption
	var ids []string
	selected := 0
	onid := info.Harness != "" || (!open && e.Snapshot().ChatsLive)
	switch {
	case onid && open:
		options, ids, selected = env.ChatModelChoices(e, info.Harness, attached.Model, info.Model)
	case onid:
		options, ids, selected = env.ChatModelChoices(e, harness, nil, c.draftModel)
	case open:
		options, ids, selected = env.Models(e).Choices(info.Model)
	default:
		options, ids, selected = env.Models(e).Choices(c.draftModel)
	}
	c.model.Form, c.model.Label, c.model.Return, c.model.Searched = look.SelectQuiet, i18n.T("Model"), home, true
	scope, mode := info.ID, info.Mode
	if !open {
		scope, mode = "", c.mode(e)
	}
	widgets := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			dims := c.model.LayoutOptions(gtx, e.Theme, e.Overlays, options, max(0, selected))
			if index, changed := c.model.Changed(); changed && index >= 0 && index < len(ids) && !options[index].Disabled {
				if open {
					e.Call(protocol.MSessionSetModel, protocol.SetModelParams{ID: info.ID, Model: ids[index]}, new(protocol.Empty), e.Report)
				} else {
					c.draftModel = ids[index]
				}
			}
			return dims
		},
		func(gtx layout.Context) layout.Dimensions {
			dims := c.approvals.Layout(gtx, e, env.AskApprovals, scope, mode, home)
			if value, changed := c.approvals.Changed(); changed {
				if open {
					e.Call(protocol.MSessionSetMode, protocol.SetModeParams{ID: info.ID, Mode: value}, new(protocol.Empty), e.Report)
				} else {
					c.draftMode = value
				}
			}
			return dims
		},
	}
	// Oni's own Ask on the preview's router keeps memory, which a chat on a harness does not
	snapshot := e.Snapshot()
	asks := !snapshot.ChatsLive && memoryOn(snapshot) && (open && info.Kind == protocol.KindAsk || !open && harness == askHarness)
	if asks {
		remembers, locked := c.memory.draft, false
		if open {
			remembers, locked = info.Memory, len(attached.Model.Prompts()) > 0
		}
		widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
			dims := c.memory.layout(gtx, e, remembers, temporary, locked, home)
			if value, changed := c.memory.take(); changed {
				c.memory.set(e, scope, value)
			}
			return dims
		})
	}
	return widgets
}

// mode is the mode a new chat starts in: the one picked, else the setting.
func (c *composerControls) mode(e *env.Env) string {
	if c.draftMode != "" {
		return c.draftMode
	}
	if value := e.Snapshot().Settings.Agent.Approvals; protocol.KnownApprovals(value) {
		return value
	}
	return protocol.ApprovalsAsk
}

// commands are the slash commands a chat offers, as the composer lists them.
func commands(model *chat.Model) func() []protocol.Command {
	return func() []protocol.Command {
		list := slices.Clone(model.Commands())
		slices.SortStableFunc(list, func(a, b protocol.Command) int {
			switch {
			case a.Name < b.Name:
				return -1
			case a.Name > b.Name:
				return 1
			}
			return 0
		})
		return list
	}
}
