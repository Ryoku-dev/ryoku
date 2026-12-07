package env

import (
	"slices"

	"gioui.org/layout"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// HarnessPick is the plain list a new chat picks its harness from: every
// harness Oni knows, the selected one first. A harness whose ACP program is
// missing is listed with what to install and cannot be picked.
type HarnessPick struct {
	control look.Select
	picked  string
}

// HarnessOptions are the rows of the list, and the ids behind them.
func HarnessOptions(harnesses []wire.Harness, selected string) ([]look.SelectOption, []string) {
	ordered := slices.Clone(harnesses)
	slices.SortStableFunc(ordered, func(a, b wire.Harness) int {
		switch {
		case a.ID == selected && b.ID != selected:
			return -1
		case b.ID == selected && a.ID != selected:
			return 1
		}
		return 0
	})
	options := make([]look.SelectOption, 0, len(ordered))
	ids := make([]string, 0, len(ordered))
	for _, h := range ordered {
		option := look.SelectOption{Label: h.Name}
		if option.Label == "" {
			option.Label = h.ID
		}
		switch {
		case !h.AcpReady:
			option.Disabled = true
			option.Detail = h.AcpNote
			if option.Detail == "" {
				option.Detail = i18n.T("Cannot hold a chat")
			}
		case h.ID == selected:
			option.Detail = i18n.T("Selected in Oni")
		}
		options, ids = append(options, option), append(ids, h.ID)
	}
	return options, ids
}

// Pickable reports whether id names a harness a chat can run on.
func Pickable(harnesses []wire.Harness, id string) bool {
	for _, h := range harnesses {
		if h.ID == id {
			return h.AcpReady
		}
	}
	return false
}

// Value is the harness the next chat runs on: the one picked here while it
// can still hold a chat, else the one selected in Oni.
func (h *HarnessPick) Value(e *Env) string {
	chats := e.Client.Chats()
	if chats == nil {
		return ""
	}
	harnesses, selected := chats.Harnesses()
	if h.picked != "" && Pickable(harnesses, h.picked) {
		return h.picked
	}
	return selected
}

// Layout draws the list; a missing adapter's row refuses the pick.
func (h *HarnessPick) Layout(gtx layout.Context, e *Env, home any) layout.Dimensions {
	chats := e.Client.Chats()
	if chats == nil {
		return layout.Dimensions{}
	}
	harnesses, selected := chats.Harnesses()
	options, ids := HarnessOptions(harnesses, selected)
	current := h.Value(e)
	h.control.Form, h.control.Label, h.control.Return = look.SelectQuiet, i18n.T("Harness"), home
	dimensions := h.control.LayoutOptions(gtx, e.Theme, e.Overlays, options, max(0, slices.Index(ids, current)))
	if index, changed := h.control.Changed(); changed && index >= 0 && index < len(ids) && !options[index].Disabled {
		h.picked = ids[index]
	}
	return dimensions
}

// ChatModelChoices are the models a chat can pick: an open chat's from its
// harness's own model option, a new chat's from the harness's model list.
// The first row keeps the harness's own choice.
func ChatModelChoices(e *Env, harness string, model *chat.Model, current string) ([]look.SelectOption, []string, int) {
	options := []look.SelectOption{{Label: i18n.T("Harness default"), Detail: i18n.T("The model the harness picks")}}
	ids := []string{""}
	if model != nil {
		choice := model.ModelChoice()
		for _, c := range choice.Options {
			options, ids = append(options, look.SelectOption{Label: c.Name, Detail: look.Clauses(c.ID, c.Description)}), append(ids, c.ID)
		}
		if current == "" {
			current = choice.Current
		}
	} else if chats := e.Client.Chats(); chats != nil && harness != "" {
		list := chats.Models(harness)
		switch {
		case list.Loading:
			options = append(options, look.SelectOption{Label: i18n.T("Reading the harness's models"), Disabled: true})
			ids = append(ids, "")
		case list.Err != nil:
			options = append(options, look.SelectOption{Label: i18n.T("No model list"), Detail: list.Err.Error(), Disabled: true})
			ids = append(ids, "")
		}
		for _, m := range list.Result.Models {
			name := m.Name
			if name == "" {
				name = m.ID
			}
			options, ids = append(options, look.SelectOption{Label: name, Detail: look.Clauses(m.ID, m.Note)}), append(ids, m.ID)
		}
	}
	// the model in use is listed even before the harness names its others
	if current != "" && !slices.Contains(ids, current) {
		options, ids = append(options, look.SelectOption{Label: current}), append(ids, current)
	}
	return options, ids, slices.Index(ids, current)
}
