// Package chat is the conversation surface of Ryoni: the transcript
// model reduced from session events, the transcript view (Markdown, code
// blocks, tool calls, subagent boxes, diffs, terminal output, plans, requests
// and questions, notices, answer actions) and the multi-line composer. It
// depends only on the protocol and the Lithic library, so pages compose it
// without knowing how it draws.
//
// This file is the seam the app shell codes against; the package owner
// replaces the bodies.
package chat

import (
	"image/color"
	"sync"
	"time"

	"gioui.org/layout"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// ActionKind says what the user asked for from inside the transcript.
type ActionKind int

const (
	// ActPermission answers a permission request: Request and Option are set.
	ActPermission ActionKind = iota + 1
	// ActCopy copies Value to the clipboard.
	ActCopy
	// ActOpenPath opens the file or folder at Value.
	ActOpenPath
	// ActOpenURL opens the link in Value.
	ActOpenURL
	// ActRunCommand runs the command in Value in a terminal window.
	ActRunCommand
	// ActRunHere runs the command in Value in the conversation, in the
	// background, where its output shows as it comes.
	ActRunHere
	// ActHandoff moves this Ask session to an Agent session.
	ActHandoff
	// ActCancel cancels the running turn.
	ActCancel
	// ActUnqueue removes the queued prompt named by Value.
	ActUnqueue
	// ActTurnChanges opens the checkpoint diff for Turn.
	ActTurnChanges
	// ActRevertTurn asks the host to confirm and revert files to before Turn.
	ActRevertTurn
	// ActFork forks the session at event Seq.
	ActFork
	// ActRetry asks again what the reader asked in Turn; Value is that
	// question and Attached the files that went with it.
	ActRetry
	// ActRelease says the transcript is done with the keyboard, which it
	// takes while text in it is marked, so the composer can have it back.
	ActRelease
	// ActQuote puts Value, words the reader marked in the transcript, into
	// the composer as a quotation to write under.
	ActQuote
	// ActAllow allows the request on screen once and ActRefuse refuses it.
	// The composer raises them for Enter and Escape pressed with nothing
	// typed; View.Answer turns one into the ActPermission that says so.
	ActAllow
	ActRefuse
	// ActMemoryUndo undoes the memory change named by Value and
	// ActMemoryRedo does it again.
	ActMemoryUndo
	ActMemoryRedo
	// ActMemoryEdit opens the memory named by Value on the Memory page.
	ActMemoryEdit
	// ActMemoryCard shows what Ask sees: the card about the reader.
	ActMemoryCard
	// ActMemorySuppress stops the memory named by Value being used in this
	// conversation again.
	ActMemorySuppress
	// ActMemoryKeep and ActMemoryDismiss answer the suggested memory named
	// by Value.
	ActMemoryKeep
	ActMemoryDismiss
	// ActRememberOnce remembers Value, a sensitive fact the reader chose to
	// keep this once.
	ActRememberOnce
	// ActMemorySettings opens Settings > Memory.
	ActMemorySettings
	// ActOpenKura opens Kura, where keys and passwords are kept.
	ActOpenKura
	// ActOpenSession opens the past conversation named by Value; Option is
	// its kind.
	ActOpenSession
	// ActOpenChat opens the chat named by Value, a child or a linked one.
	ActOpenChat
	// ActStopChat stops the running turn of the chat named by Value, a
	// child of this one.
	ActStopChat
	// ActLink links the chat named by Value into the next message, as the
	// composer's @ picker chose it; ActUnlink takes it out again.
	ActLink
	ActUnlink
)

// Action is one user request raised by the view.
type Action struct {
	Kind     ActionKind
	Request  string
	Option   string
	Value    string
	Attached []string
	Seq      int64
	Turn     int
}

// Model is the transcript of one session.
type Model struct {
	mu    sync.RWMutex
	info  protocol.SessionInfo
	state *modelState
}

// NewModel starts an empty transcript for info.
func NewModel(info protocol.SessionInfo) *Model {
	return &Model{info: cloneSessionInfo(info), state: newModelState()}
}

// Info is the session's current info.
func (m *Model) Info() protocol.SessionInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneSessionInfo(m.info)
}

// SetInfo replaces the session info (state, model, title).
func (m *Model) SetInfo(info protocol.SessionInfo) {
	m.mu.Lock()
	m.info = cloneSessionInfo(info)
	m.mu.Unlock()
}

// Reset replaces the transcript with a full replay.
func (m *Model) Reset(info protocol.SessionInfo, events []protocol.SessionEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.info = cloneSessionInfo(info)
	m.state = newModelState()
	for _, event := range events {
		m.state.apply(m, event)
	}
}

// Apply folds one event in. Events at or below LastSeq are ignored, so a
// replay overlapping live events is harmless.
func (m *Model) Apply(event protocol.SessionEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state == nil {
		m.state = newModelState()
	}
	m.state.apply(m, event)
}

// LastSeq is the highest seq applied.
func (m *Model) LastSeq() int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return 0
	}
	return m.state.lastSeq
}

// Busy reports a running turn.
func (m *Model) Busy() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state != nil && m.state.activeTurn != nil
}

// Pending lists permission requests not yet resolved, oldest first.
func (m *Model) Pending() []protocol.PermissionData {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	return m.state.pendingPermissions()
}

// PlanProgress counts the latest plan's finished steps and all its steps.
func (m *Model) PlanProgress() (done, total int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return 0, 0
	}
	for index := len(m.state.rows) - 1; index >= 0; index-- {
		row := &m.state.rows[index]
		if row.kind != rowPlan {
			continue
		}
		for _, entry := range row.plan {
			if entry.Status == "completed" {
				done++
			}
		}
		return done, len(row.plan)
	}
	return 0, 0
}

// Linked lists the chats the reader linked into this chat's messages, oldest
// link first, each once.
func (m *Model) Linked() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for index := range m.state.rows {
		row := &m.state.rows[index]
		if row.kind != rowUser {
			continue
		}
		for _, id := range row.user.Links {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// ModelChoice returns the latest model selection and available options.
func (m *Model) ModelChoice() protocol.ChoiceData {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return protocol.ChoiceData{}
	}
	return cloneChoiceData(m.state.model)
}

// ModeChoice returns the latest mode selection and available options.
func (m *Model) ModeChoice() protocol.ChoiceData {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return protocol.ChoiceData{}
	}
	return cloneChoiceData(m.state.mode)
}

// Options returns what the session's model offers beside its model and mode.
// The slice is the model's own: read it, do not change it.
func (m *Model) Options() []protocol.SessionOption {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	return m.state.options.Options
}

// ChoiceRevision changes whenever the model, mode or options did, so a caller
// can keep what it built from them until then.
func (m *Model) ChoiceRevision() uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return 0
	}
	return m.state.choices
}

// Commands returns the latest slash commands the session offers.
func (m *Model) Commands() []protocol.Command {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	return append([]protocol.Command(nil), m.state.commands.Commands...)
}

// Prompts returns what the reader sent in this conversation, oldest first.
func (m *Model) Prompts() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	var prompts []string
	for index := range m.state.rows {
		if row := &m.state.rows[index]; row.kind == rowUser && row.user.Text != "" {
			prompts = append(prompts, row.user.Text)
		}
	}
	return prompts
}

func cloneSessionInfo(info protocol.SessionInfo) protocol.SessionInfo {
	info.Queue = append([]protocol.QueuedPrompt(nil), info.Queue...)
	return info
}

func cloneChoiceData(choice protocol.ChoiceData) protocol.ChoiceData {
	choice.Options = append([]protocol.Choice(nil), choice.Options...)
	return choice
}

// View lays out a transcript. It keeps scroll position, selection and
// expansion state, and follows the end while a turn streams unless the user
// scrolled up.
type View struct {
	state *viewState
}

// Layout draws m and records the actions the user took this frame. Menus
// open through overlays.
func (v *View) Layout(gtx layout.Context, th *look.Theme, overlays *look.Overlays, m *Model) layout.Dimensions {
	m.mu.RLock()
	defer m.mu.RUnlock()
	state := v.ensureState()
	state.overlays = overlays
	return state.layout(gtx, th, m.info, m.state)
}

// Actions returns and clears the actions recorded since the last call.
func (v *View) Actions() []Action { return v.ensureState().takeActions() }

// AnswerKeys says which keys answer the request on screen from a composer
// with nothing typed in it. Hand View.Asking's value to the composer as it
// is.
type AnswerKeys struct {
	Allow, Refuse bool
	// Asked says a request is on screen at all, whatever answers it: a
	// question takes no key, and still owns the view's gold.
	Asked bool
	// Plan says the request is a plan waiting to be built, so Enter starts
	// building and Escape keeps planning.
	Plan bool
}

// Asking reports which keys can answer the oldest request still open. It is
// none while that request is not on screen: nobody consents to what they
// cannot see.
func (v *View) Asking(m *Model) AnswerKeys {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return v.ensureState().asking(m.state)
}

// Answer turns ActAllow or ActRefuse into the answer to the request on
// screen. It gives none for a request drawn less than half a second ago,
// since the key was pressed before anyone could have read it.
func (v *View) Answer(m *Model, kind ActionKind, now time.Time) (Action, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return v.ensureState().answer(m.state, kind, now)
}

// Scrolled reports whether the transcript has moved beneath its top edge, so
// the header above it can draw its vein.
func (v *View) Scrolled() bool {
	position := v.ensureState().scroller.Position
	return position.First > 0 || position.Offset > 0
}

// Progress is how far through the transcript the reader is, from 0 to 1, and
// below zero while all of it fits, for a running head's scroll marker.
func (v *View) Progress() float32 {
	state := v.ensureState()
	return state.scroller.progress(len(state.visible) + 1)
}

// MemoryChanges lists the memory changes this transcript's lines show, so the
// page can ask the daemon after those the store has not heard of.
func (m *Model) MemoryChanges() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state == nil {
		return nil
	}
	var ids []string
	for index := range m.state.rows {
		if row := &m.state.rows[index]; row.kind == rowMemory && row.memory.Change != nil {
			ids = append(ids, row.memory.Change.ID)
		}
	}
	return ids
}

// SetMemoryChanges hands the view the latest word on memory changes by id,
// so a line whose change was undone, here or on the Memory page, says so.
func (v *View) SetMemoryChanges(changes map[string]protocol.MemoryChange) {
	v.ensureState().changes = changes
}

// MemoryText says how the memory lines' popovers set a memory's text, the
// way the Memory page does: Fact draws it with its code spans in mono, Plain
// gives it on one line without their marks.
type MemoryText struct {
	Fact  func(gtx layout.Context, th *look.Theme, ink color.NRGBA, text string) layout.Dimensions
	Plain func(text string) string
}

// SetMemoryText hands the view how memories' text is set.
func (v *View) SetMemoryText(text MemoryText) { v.ensureState().memoryText = text }

// ComposerOptions configure one frame of the composer.
type ComposerOptions struct {
	Placeholder string
	// Busy changes the submit actions to Queue and Steer and shows Stop.
	Busy bool
	// Queue lists follow-up prompts waiting for the running turn to end.
	Queue []protocol.QueuedPrompt
	// Controls are the caller's compact controls beside the attach control,
	// such as the model and mode choices.
	Controls []layout.Widget
	// CanAttach shows the attach control.
	CanAttach bool
	// Disabled greys the composer (no daemon or no session).
	Disabled bool
	// Answer is the keys that answer a request waiting in the transcript.
	// With nothing typed, Enter and Escape raise ActAllow and ActRefuse, and
	// the composer says so where it otherwise says what Enter sends.
	Answer AnswerKeys
	// Attach is called when the attach control is pressed, to ask the system
	// for files. Without it the composer opens its own path field.
	Attach func()
	// PasteImage is called on a paste, so the page can attach an image the
	// clipboard holds. The editor itself only pastes text.
	PasteImage func()
	// History returns the prompts already sent here, oldest first. Up in an
	// empty composer walks back through them. It is only called on that key.
	History func() []string
	// Commands returns the slash commands the session offers. Typing a slash
	// lists them above the field. It is only called while a command is typed.
	Commands func() []protocol.Command
	// Links are the chats linked into the next message, drawn as chips
	// above the text; a chip's cross raises ActUnlink.
	Links []LinkChip
	// Mentions lists the chats an @ typed at the end of the text may link,
	// matching query; picking one raises ActLink and takes the @ word out.
	Mentions func(query string) []Mention
	// Target outlines the composer in the accent: something dragged over it
	// will land in it.
	Target bool
}

// Submission is what the user sent. Steer cancels the running turn and sends
// this submission at once; otherwise a busy session queues it.
type Submission struct {
	Text   string
	Images []string
	Steer  bool
	// Links are the chats linked into it; the page fills them, the composer
	// only draws them.
	Links []string
}

// Composer is the multi-line prompt editor: Enter sends, Shift+Enter breaks a
// line, it grows to a bounded height and scrolls past it.
type Composer struct {
	state *composerState
}

// Layout draws the composer at the width it is given.
func (c *Composer) Layout(gtx layout.Context, th *look.Theme, opts ComposerOptions) layout.Dimensions {
	return c.ensureState().layout(gtx, th.Theme, opts)
}

// Submitted returns a submission made since the last call.
func (c *Composer) Submitted() (Submission, bool) {
	return c.ensureState().submittedValue()
}

// Actions returns and clears actions raised by controls around the composer,
// such as removing a queued prompt.
func (c *Composer) Actions() []Action { return c.ensureState().takeActions() }

// StopClicked reports a press of Stop since the last call.
func (c *Composer) StopClicked() bool { return c.ensureState().takeStop() }

// Focus asks for keyboard focus on the next frame.
func (c *Composer) Focus() { c.ensureState().wantFocus = true }

// FocusTag is the composer's text as a focus target, for whatever hands the
// keyboard back to it: a menu that closed, a dialog, the search field.
func (c *Composer) FocusTag() any { return &c.ensureState().editor }

// SetText replaces the composer's text (used to prefill a follow-up).
func (c *Composer) SetText(text string) { c.ensureState().setText(text) }

// Quote adds text to the draft as a Markdown quotation, with the caret on
// the line after it, and takes the keyboard.
func (c *Composer) Quote(text string) { c.ensureState().quote(text) }

// AddAttachment adds an image or file path to the composer.
func (c *Composer) AddAttachment(path string) { c.ensureState().addAttachment(path) }

// ShowAttachField opens the path field, for when no system chooser answers.
func (c *Composer) ShowAttachField() { c.ensureState().showAttachField() }

// Draft is what a composer holds before it is sent.
type Draft struct {
	Text        string
	Attachments []string
}

// Draft returns what the composer holds now.
func (c *Composer) Draft() Draft {
	state := c.ensureState()
	return Draft{Text: state.editor.Text(), Attachments: append([]string(nil), state.images...)}
}

// HasText reports whether the composer has typed text without copying its draft or attachments.
func (c *Composer) HasText() bool { return c.ensureState().editor.Len() != 0 }

// SetDraft replaces what the composer holds, as when another conversation
// opens with the draft it was left with.
func (c *Composer) SetDraft(draft Draft) { c.ensureState().setDraft(draft) }
