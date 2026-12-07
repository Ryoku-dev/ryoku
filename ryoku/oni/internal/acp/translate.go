package acp

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// Bounds on what one event carries from a tool call; the agent's own
// transcript keeps the whole.
const (
	maxInput  = 2 << 10
	maxOutput = 16 << 10
	maxDiff   = 64 << 10
)

// Event is one chat event a session update becomes: a wire.ChatEv* kind
// and the matching wire.Chat*Data value.
type Event struct {
	Kind string
	Data any
}

// Translator turns one session's updates into chat events. It is not safe
// for concurrent use; a chat feeds it from the agent's read loop.
type Translator struct {
	// Replaying drops the history an agent replays while session/load runs:
	// Oni already holds those events.
	Replaying bool

	turn    int
	minted  int
	message map[string]string
	options []ConfigOption
	// inputs are each tool call's input, so the echo of its command can be
	// left out of output that arrives in later updates.
	inputs map[string]string
}

// StartTurn begins turn n: text that comes without a message id starts a
// new message.
func (t *Translator) StartTurn(n int) {
	t.turn = n
	clear(t.message)
	clear(t.inputs)
}

// Options are the session's config options as last reported.
func (t *Translator) Options() []ConfigOption { return t.options }

// SetOptions records options the client learned from a response and
// returns the events that describe them.
func (t *Translator) SetOptions(opts []ConfigOption) []Event {
	if opts == nil {
		return nil
	}
	t.options = opts
	return ConfigEvents(opts)
}

// update is every field of every session update Oni reads.
type update struct {
	SessionUpdate string          `json:"sessionUpdate"`
	Content       json.RawMessage `json:"content"`
	MessageID     string          `json:"messageId"`

	ToolCallID string          `json:"toolCallId"`
	Title      *string         `json:"title"`
	Kind       *string         `json:"kind"`
	Status     *string         `json:"status"`
	RawInput   json.RawMessage `json:"rawInput"`
	RawOutput  json.RawMessage `json:"rawOutput"`
	Locations  []Location      `json:"locations"`

	Entries           []wire.ChatPlanEntry `json:"entries"`
	AvailableCommands []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Input       *struct {
			Hint string `json:"hint"`
		} `json:"input"`
	} `json:"availableCommands"`
	ConfigOptions []ConfigOption `json:"configOptions"`
	CurrentModeID string         `json:"currentModeId"`
	Text          string         `json:"text"`
}

// Update translates one session update. Unknown updates and those Oni does
// not show become nothing.
func (t *Translator) Update(raw json.RawMessage) []Event {
	var u update
	if json.Unmarshal(raw, &u) != nil {
		return nil
	}
	switch u.SessionUpdate {
	case "agent_message_chunk", "agent_thought_chunk":
		if t.Replaying {
			return nil
		}
		kind := wire.ChatEvText
		if u.SessionUpdate == "agent_thought_chunk" {
			kind = wire.ChatEvThought
		}
		text := blockText(u.Content)
		if text == "" {
			return nil
		}
		return []Event{{kind, wire.ChatTextData{Message: t.messageID(kind, u.MessageID), Delta: text}}}
	case "user_message_chunk":
		// onid writes the person's turns itself; an agent sends these only
		// while it replays a session.
		return nil
	case "tool_call", "tool_call_update":
		if t.Replaying || u.ToolCallID == "" {
			return nil
		}
		clear(t.message)
		if t.inputs == nil {
			t.inputs = map[string]string{}
		}
		if len(u.RawInput) > 0 {
			t.inputs[u.ToolCallID] = InputText(u.RawInput)
		}
		return []Event{{wire.ChatEvTool, toolData(u, t.inputs[u.ToolCallID])}}
	case "plan":
		if t.Replaying {
			return nil
		}
		clear(t.message)
		entries := u.Entries
		if entries == nil {
			entries = []wire.ChatPlanEntry{}
		}
		return []Event{{wire.ChatEvPlan, wire.ChatPlanData{Entries: entries}}}
	case "available_commands_update":
		cmds := make([]wire.ChatCommand, 0, len(u.AvailableCommands))
		for _, c := range u.AvailableCommands {
			cmd := wire.ChatCommand{Name: c.Name, Description: c.Description}
			if c.Input != nil {
				cmd.Hint = c.Input.Hint
			}
			cmds = append(cmds, cmd)
		}
		return []Event{{wire.ChatEvCommands, wire.ChatCommandsData{Commands: cmds}}}
	case "config_option_update":
		return t.SetOptions(u.ConfigOptions)
	case "current_mode_update":
		for i, o := range t.options {
			if o.Category == CategoryMode {
				t.options[i].CurrentValue = u.CurrentModeID
				return ConfigEvents(t.options)
			}
		}
		return nil
	case "session_info_update":
		if u.Title != nil && strings.TrimSpace(*u.Title) != "" {
			return []Event{{wire.ChatEvTitle, wire.ChatTitleData{Title: strings.TrimSpace(*u.Title)}}}
		}
		return nil
	case "notice":
		if text := strings.TrimSpace(firstNonEmpty(u.Text, blockText(u.Content))); text != "" {
			return []Event{{wire.ChatEvNotice, wire.ChatNoticeData{Text: text}}}
		}
	}
	return nil
}

// messageID is the agent's id for a message, or one Oni makes for text
// that came without one: a new one per turn and after any other update.
func (t *Translator) messageID(kind, given string) string {
	if t.message == nil {
		t.message = map[string]string{}
	}
	if given != "" {
		t.message[kind] = given
		return given
	}
	if id := t.message[kind]; id != "" {
		return id
	}
	t.minted++
	id := fmt.Sprintf("%s-%d-%d", kind, t.turn, t.minted)
	t.message[kind] = id
	return id
}

// ConfigEvents describe options as a model event (the model category) and
// an options event (everything else, the harness's own modes included).
func ConfigEvents(opts []ConfigOption) []Event {
	var out []Event
	rest := []wire.ChatSessionOption{}
	for _, o := range opts {
		choices := make([]wire.ChatChoice, 0, len(o.Options))
		for _, v := range o.Options {
			choices = append(choices, wire.ChatChoice{ID: v.Value, Name: v.Name, Description: v.Description})
		}
		if o.Type == "boolean" {
			choices = []wire.ChatChoice{{ID: "true", Name: "On"}, {ID: "false", Name: "Off"}}
		}
		if o.Category == CategoryModel {
			out = append(out, Event{wire.ChatEvModel, wire.ChatChoiceData{Current: o.Current(), Options: choices}})
			continue
		}
		rest = append(rest, wire.ChatSessionOption{ID: o.ID, Name: o.Name, Category: o.Category, Current: o.Current(), Choices: choices})
	}
	return append(out, Event{wire.ChatEvOptions, wire.ChatOptionsData{Options: rest}})
}

// toolData is the fields a tool update carries.
func toolData(u update, input string) wire.ChatToolData {
	d := wire.ChatToolData{Call: u.ToolCallID}
	if u.Title != nil {
		d.Title = *u.Title
	}
	if u.Kind != nil {
		d.Kind = ToolKind(*u.Kind)
	}
	if u.Status != nil {
		d.Status = toolStatus(*u.Status)
	}
	if len(u.RawInput) > 0 {
		d.Input = InputText(u.RawInput)
	}
	for _, l := range u.Locations {
		d.Locations = append(d.Locations, wire.ChatLocation{Path: l.Path, Line: l.Line})
	}
	var texts []string
	var items []struct {
		Type       string          `json:"type"`
		Content    json.RawMessage `json:"content"`
		Path       string          `json:"path"`
		OldText    *string         `json:"oldText"`
		NewText    string          `json:"newText"`
		TerminalID string          `json:"terminalId"`
	}
	if json.Unmarshal(u.Content, &items) == nil {
		for _, it := range items {
			switch it.Type {
			case "content":
				if text := blockText(it.Content); text != "" {
					texts = append(texts, text)
				}
			case "diff":
				old := ""
				if it.OldText != nil {
					old = *it.OldText
				}
				diff := &wire.ChatDiff{Path: it.Path, Old: old, New: it.NewText}
				if len(diff.Old) > maxDiff || len(diff.New) > maxDiff {
					diff.Old, diff.New, diff.Truncated = cut(diff.Old, maxDiff), cut(diff.New, maxDiff), true
				}
				d.Diff = diff
			case "terminal":
				d.Terminal = it.TerminalID
			}
		}
	}
	if len(texts) == 0 && len(u.RawOutput) > 0 {
		var out struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(u.RawOutput, &out) == nil {
			var blocks []json.RawMessage
			if json.Unmarshal(out.Content, &blocks) == nil {
				for _, b := range blocks {
					if text := blockText(b); text != "" {
						texts = append(texts, text)
					}
				}
			}
		}
	}
	d.Output = outputText(texts, input)
	return d
}

// outputText joins a tool's text output, leaving out the echo of its own
// command line and a text that only repeats the one before it.
func outputText(texts []string, input string) string {
	var kept []string
	for _, t := range texts {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" || (input != "" && trimmed == "$ "+input) {
			continue
		}
		if len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == trimmed {
			continue
		}
		kept = append(kept, t)
	}
	return cut(strings.Join(kept, "\n"), maxOutput)
}

// ToolKind maps an ACP tool kind to Oni's; the two lists are the same but
// for switch_mode and anything unknown, which are other.
func ToolKind(kind string) string {
	switch kind {
	case "read", "edit", "delete", "move", "search", "execute", "think", "fetch":
		return kind
	}
	return "other"
}

func toolStatus(status string) string {
	switch status {
	case "pending":
		return wire.ChatToolPending
	case "in_progress":
		return wire.ChatToolRunning
	case "completed":
		return wire.ChatToolDone
	case "failed":
		return wire.ChatToolFailed
	}
	return ""
}

// inputKeys are the arguments that say most about a tool call, in order.
var inputKeys = []string{"command", "path", "file_path", "pattern", "query", "url"}

// InputText is a tool call's input as one line a person reads: its
// command, path, pattern, query or URL when it has one, else its JSON.
func InputText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return cut(s, maxInput)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		for _, k := range inputKeys {
			if json.Unmarshal(obj[k], &s) == nil && s != "" {
				return cut(s, maxInput)
			}
		}
	}
	var compact strings.Builder
	if v, err := json.Marshal(json.RawMessage(raw)); err == nil {
		compact.Write(v)
	}
	if compact.Len() == 0 || compact.String() == "null" {
		return ""
	}
	return cut(compact.String(), maxInput)
}

// blockText is the text of a content block, or of a list of them.
func blockText(raw json.RawMessage) string {
	var b ContentBlock
	if json.Unmarshal(raw, &b) == nil {
		if b.Type == "text" {
			return b.Text
		}
		return ""
	}
	var list []ContentBlock
	if json.Unmarshal(raw, &list) == nil {
		var sb strings.Builder
		for _, item := range list {
			if item.Type == "text" {
				sb.WriteString(item.Text)
			}
		}
		return sb.String()
	}
	return ""
}

func firstNonEmpty(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

// cut keeps at most n bytes of s, at a rune boundary, marking the cut.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}
