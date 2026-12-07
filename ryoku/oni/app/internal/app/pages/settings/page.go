// Package settings is the Settings place: an index of what can be
// connected and set, each row with how it stands, and the sections this
// package draws itself when a row opens one: how chats and teams behave,
// memory, skills, search, what Ryoni learns, how the app wears the
// desktop's look and what it is. Oni's own settings pages open from the
// same index; the window draws them.
package settings

import (
	"image"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/config"
	"ryoku/oni/app/internal/protocol"
)

const (
	sectionAppearance = iota
	sectionChats
	sectionWork
	sectionBots
	sectionMemory
	sectionSkills
	sectionSearch
	sectionLearn
	sectionAbout
	sectionCount
)

// sectionIndex is the index of rows, the page Settings opens on.
const sectionIndex = -1

// the least a select takes beside its row's words, so its value never wraps to a second line
const selectWidth unit.Dp = 260

// every control applies as it changes, there's nothing to save
type Page struct {
	askMore     foldRow
	askMoreOpen bool
	scroll      look.Scroller
	blocks      []layout.Widget
	current     int
	jumped      bool

	// the index: its search and its rows
	find      kit.Search
	rows      []indexRow
	indexList look.Scroller

	// State says how a row stands, in a word and a tone; the window knows
	// what the rows of Oni's pages say. Nil leaves the row without one.
	State func(id string) (string, palette.Tone)

	// what a machine that never changed a setting has, and what differs from it this frame
	defaults protocol.Settings
	changed  changes

	features featuresPanel
	bots     botsPanel

	askModel env.ModelForm
	// the model the form was last filled from, so a pick stands until the daemon has it
	askFilled  bool
	askStored  string
	askMay     look.Select
	habits     kit.Toggle
	agentModel env.ModelForm
	plan       kit.Toggle
	approvals  look.Select
	idle       kit.Stepper
	notices    kit.Toggle
	memory     memoryPanel
	skills     skillsPanel
	prompts    promptsBlock
	mcp        mcpBlock
	disk       diskBlock
	profile    profileBlock
	resume     resumeBlock

	system   kit.Toggle
	semantic kit.Toggle

	appearance appearancePanel
}

func New() *Page {
	return &Page{defaults: config.Defaults(), current: sectionIndex}
}

// OpenSection shows one of the sections this page draws; "" or a name it
// does not know is the index.
func (p *Page) OpenSection(name string) {
	p.skills.list.Forget()
	if alias, ok := aliases[name]; ok {
		name = alias
	}
	all := sections()
	at := slices.IndexFunc(all[:], func(item section) bool { return item.name == name })
	if at < 0 {
		at = sectionIndex
	}
	if at != p.current {
		p.jump(at)
	}
}

// Section names the section shown, "" for the index.
func (p *Page) Section() string {
	if p.current < 0 || p.current >= sectionCount {
		return ""
	}
	return sections()[p.current].name
}

func (p *Page) jump(section int) {
	p.current, p.jumped = section, true
}

// the index stands in the page itself, so the frame keeps no list for it
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions { return look.ListDimensions{} }

// settings makes nothing new
func (p *Page) New(*env.Env) {}

func (p *Page) NewLabel() string { return "" }

func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.skills.dialog.Layout(gtx, e.Theme.Theme, "", p.skills.detail(e))
	if p.skills.dialog.Open {
		return true
	}
	return p.memory.overlay(gtx, e) || p.mcp.overlay(gtx, e) || p.disk.overlay(gtx, e)
}

type section struct {
	// as OpenSection and the routes name it
	name  string
	label string
	icon  *widget.Icon
}

func sections() [sectionCount]section {
	return [sectionCount]section{
		{"appearance", i18n.T("Appearance"), look.Icon.Show},
		{"chats", i18n.T("Chats"), look.Icon.Ask},
		{"work", i18n.T("Work"), look.Icon.FolderOpen},
		{"bots", i18n.T("Bots"), look.Icon.Agents},
		{"memory", i18n.T("Memory"), look.Icon.Memory},
		{"skills", i18n.T("Skills"), look.Icon.Skills},
		{"search", i18n.T("Search"), look.Icon.Index},
		{"learn", i18n.T("What it learns"), look.Icon.Thought},
		{"about", i18n.T("About Ryoni"), look.Icon.Thought},
	}
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	p.changed = changesOf(e.Snapshot().Settings, p.defaults, e)
	if p.current == sectionIndex {
		return p.layoutIndex(gtx, e)
	}
	// Ctrl F finds a setting from any section: it goes back to the index with the search in hand
	for {
		event, ok := gtx.Event(key.Filter{Name: "F", Required: key.ModShortcut})
		if !ok {
			break
		}
		if pressed, ok := event.(key.Event); ok && pressed.State == key.Press && e.OpenSettings != nil {
			e.OpenSettings("")
			p.find.Focus(gtx)
		}
	}
	return p.layoutBody(gtx, e)
}

func (p *Page) layoutBody(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	side := gtx.Dp(look.PlaceBarInset)
	if size.X < gtx.Dp(600) {
		side = gtx.Dp(th.Sp.S4)
	}
	width := min(gtx.Dp(848), max(0, size.X-2*side))
	left := (size.X - width) / 2
	look.Place(gtx, image.Rectangle{Max: size}, func(gtx layout.Context) layout.Dimensions {
		return p.layoutCategory(gtx, e, left, width)
	})
	return layout.Dimensions{Size: size}
}

func set(e *env.Env, section string, values map[string]any) {
	e.SetSettings(map[string]any{section: values}, func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
	})
}
