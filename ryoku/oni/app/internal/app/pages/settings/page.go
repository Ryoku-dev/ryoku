// Package settings is the Settings page: whether Rashin runs, the providers
// and local models it routes through, how Ask and the agents behave, what is
// indexed and how the app wears the desktop's look.
package settings

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/config"
	"ryoku/oni/app/internal/protocol"
)

const (
	sectionRashin = iota
	sectionFeatures
	sectionProviders
	sectionAPI
	sectionAsk
	sectionAgents
	sectionTeams
	sectionMemory
	sectionSkills
	sectionIndex
	sectionAppearance
	sectionKeys
	sectionCount
)

// the least a select takes beside its row's words, so its value never wraps to a second line
const selectWidth unit.Dp = 260

// every control applies as it changes, there's nothing to save
type Page struct {
	askMore     foldRow
	askMoreOpen bool
	scroll      look.Scroller
	blocks      []layout.Widget
	// the sections stand in the sidebar's list with a search over them, a picker tops the column while the sidebar can't show them
	sections look.SideList
	find     kit.Search
	index    look.Select
	listed   bool
	current  int
	jumped   bool

	// what a machine that never changed a setting has, and what differs from it this frame
	defaults protocol.Settings
	changed  changes

	turnOff  kit.Plaque
	off      kit.Confirm
	offOpen  bool
	log      kit.Plaque
	features featuresPanel

	providers map[string]*providerRow
	open      string
	// provider ids in the order they were sorted into when Settings opened
	providerOrder []string
	usage         env.Usage
	limits        env.LimitsWatch
	local         localPanel
	api           apiPanel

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
	teams      teamsPanel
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
	return &Page{providers: make(map[string]*providerRow), defaults: config.Defaults()}
}

// a name it doesn't know leaves the page where it is
func (p *Page) OpenSection(name string) {
	p.providerOrder = nil
	p.usage.Forget()
	p.limits.Forget()
	p.skills.list.Forget()
	// the older names still lead to their section
	aliases := map[string]string{"about": "rashin", "agent": "agents", "keyboard": "keys"}
	if alias, ok := aliases[name]; ok {
		name = alias
	}
	all := sections()
	if at := slices.IndexFunc(all[:], func(item section) bool { return item.name == name }); at >= 0 {
		p.jump(at)
	}
}

// the question that stands before turning Rashin off
func (p *Page) AskTurnOff() { p.offOpen, p.off.Dialog.Open, p.off.Danger = true, true, true }

func (p *Page) jump(section int) {
	p.current, p.jumped = section, true
}

func (p *Page) ListShown(shown bool) { p.listed = shown }

// settings lists its own sections while it is open, the New plaque still belongs to where it was opened from
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions {
	th := e.Theme
	all := sections()
	p.find.Submit = true
	p.find.Placeholder, p.find.Hint = i18n.T("Search settings"), "Ctrl F"
	// down from the search walks the sections it left, asked before the editor takes the key
	for {
		event, ok := gtx.Event(key.Filter{Focus: &p.find.Editor, Name: key.NameDownArrow})
		if !ok {
			break
		}
		if pressed, ok := event.(key.Event); ok && pressed.State == key.Press {
			p.sections.Focus(gtx)
		}
	}
	for {
		event, ok := p.find.Editor.Update(gtx)
		if !ok {
			break
		}
		if submitted, ok := event.(widget.SubmitEvent); ok {
			if first := slices.IndexFunc(all[:], func(item section) bool { return item.matches(submitted.Text) }); first >= 0 {
				p.jump(first)
				p.find.SetText("")
			}
		}
	}
	query := p.find.Text()
	size := gtx.Constraints.Max
	field := look.Place(gtx, image.Rectangle{Max: size}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(36))
		return p.find.Layout(gtx, th.Theme)
	})
	top := field.Size.Y + gtx.Dp(th.Sp.S2)

	groups := []look.SideGroup{
		{},
		{Title: i18n.T("Assistant")},
		{Title: i18n.T("Tools and connections")},
	}
	for _, index := range [...]int{sectionRashin, sectionAppearance, sectionKeys, sectionFeatures, sectionAsk, sectionAgents, sectionTeams, sectionMemory, sectionProviders, sectionSkills, sectionIndex, sectionAPI} {
		item := all[index]
		if !item.matches(query) {
			continue
		}
		group := 0
		switch index {
		case sectionAsk, sectionAgents, sectionTeams, sectionMemory:
			group = 1
		case sectionProviders, sectionSkills, sectionIndex, sectionAPI:
			group = 2
		}
		groups[group].Rows = append(groups[group].Rows, look.SideRow{ID: item.name, Title: item.label, Icon: item.icon})
	}
	p.sections.Empty = i18n.T("No settings found")
	p.sections.LocalSelection = true
	p.sections.RowHeight = 36
	list := gtx
	list.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-top)))
	offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	dimensions := p.sections.Layout(list, th, e.Overlays,
		slices.DeleteFunc(groups, func(group look.SideGroup) bool { return len(group.Rows) == 0 }), all[p.current].name)
	offset.Pop()
	for _, event := range p.sections.Events() {
		if at := slices.IndexFunc(all[:], func(item section) bool { return item.name == event.ID }); event.Kind == look.SideOpen && at >= 0 {
			p.jump(at)
			p.find.SetText("")
		}
	}
	dimensions.Selected = dimensions.Selected.Add(image.Pt(0, top))
	dimensions.Size = size
	return dimensions
}

// settings makes nothing new
func (p *Page) New(*env.Env) {}

func (p *Page) NewLabel() string { return "" }

func (p *Page) SectionTitle() string { return sections()[p.current].label }

func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool {
	p.skills.dialog.Layout(gtx, e.Theme.Theme, "", p.skills.detail(e))
	if p.skills.dialog.Open {
		return true
	}
	if p.local.overlay(gtx, e) || p.api.overlay(gtx, e) || p.memory.overlay(gtx, e) || p.mcp.overlay(gtx, e) || p.disk.overlay(gtx, e) {
		return true
	}
	if !p.offOpen {
		return false
	}
	body := i18n.T("Its daemon stops, every agent stops with it, and nothing runs until you turn it on again. Your sessions and settings stay.")
	if p.off.Layout(gtx, e.Theme.Theme, i18n.T("Turn Rashin off?"), body, i18n.T("Turn off"), "") {
		e.Rashin(nil, "off")
	}
	if p.off.Closed() {
		p.offOpen = false
	}
	return p.off.Dialog.Open
}

type section struct {
	// as OpenSection and the routes name it
	name  string
	label string
	icon  *widget.Icon
	// words beside its name that find it, translated as one line
	keywords string
}

func sections() [sectionCount]section {
	return [sectionCount]section{
		{"rashin", i18n.T("General"), look.Icon.Thought, i18n.T("rashin on off turn daemon log about version")},
		{"features", i18n.T("Features"), look.Icon.Features, i18n.T("optional on off compare research schedules prompts enhance writing analyze audio video share quote history search steps mind maps artifacts collections profile setup cards mcp disk care learn skills decisions rules reports tools learning Theia desktop")},
		{"providers", i18n.T("Providers"), look.Icon.Graph, i18n.T("models routing route keys usage spend free paid local ollama llama.cpp address download gguf hugging face lfm graphics card vulkan cuda idle light")},
		{"api", i18n.T("Local API"), look.Icon.Link, i18n.T("address port key token exports openai")},
		{"ask", i18n.T("Ask"), look.Icon.Ask, i18n.T("answers model auto memory habits shell approvals changes resume history minutes pick up prompts library templates snippets variables")},
		{"agents", i18n.T("Agents"), look.Icon.Agents, i18n.T("model default thinking effort plan first approvals asking notices idle stop mcp servers tools connections")},
		{"teams", i18n.T("Teams"), look.Icon.Teams, i18n.T("model default ledger budget spend members sandbox mail hidden secrets quiet hours notifications disk care usage storage clean free space")},
		{"memory", i18n.T("Memory"), look.Icon.Memory, i18n.T("memory remember forget learn temporary privacy Honcho Hindsight profile about me you name work traits answers brief detailed plain technical warm direct examples step by step")},
		{"skills", i18n.T("Skills"), look.Icon.Skills, i18n.T("skills built in sets specs plans designs reviews debugging tests teams")},
		{"index", i18n.T("Index"), look.Icon.Index, i18n.T("search meaning semantic system folders hide code embeddings")},
		{"appearance", i18n.T("Appearance"), look.Icon.Show, i18n.T("look style design lithic material adwaita fluent theme colours colors wallpaper dark light contrast tint motion gloss zoom desktop Ryoku Settings")},
		{"keys", i18n.T("Keyboard"), look.Icon.Key, i18n.T("keys shortcuts keybinds")},
	}
}

// every word typed has to start a word of the section's name or keywords
func (item section) matches(query string) bool {
	words := strings.Fields(strings.ToLower(item.label + " " + item.keywords))
	for _, typed := range strings.Fields(strings.ToLower(query)) {
		if !slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, typed) }) {
			return false
		}
	}
	return true
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	// The settings search owns Ctrl+F while the modal is open.
	for {
		event, ok := gtx.Event(key.Filter{Name: "F", Required: key.ModShortcut})
		if !ok {
			break
		}
		if pressed, ok := event.(key.Event); ok && pressed.State == key.Press && p.listed {
			p.find.Focus(gtx)
		}
	}
	p.changed = changesOf(e.Snapshot().Settings, p.defaults, e)
	return p.layoutBody(gtx, e)
}

func (p *Page) layoutBody(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	side := gtx.Dp(th.Sp.S5)
	if size.X < gtx.Dp(600) {
		side = gtx.Dp(th.Sp.S4)
	}
	width := min(gtx.Dp(848), max(0, size.X-2*side))
	left := (size.X - width) / 2
	top := 0
	// the sections stand in the sidebar while it is open, otherwise a picker tops the column
	if !p.listed {
		all := sections()
		labels := make([]string, 0, sectionCount)
		for _, item := range all {
			labels = append(labels, item.label)
		}
		gap := gtx.Dp(th.Sp.S2)
		top = look.Place(gtx, image.Rect(left, gap, left+width, size.Y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return p.index.Layout(gtx, th, e.Overlays, labels, p.current)
		}).Size.Y + gap
		p.choose()
	}
	look.Place(gtx, image.Rect(0, top, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return p.layoutCategory(gtx, e, left, width)
	})
	return layout.Dimensions{Size: size}
}

func (p *Page) choose() {
	if selected, ok := p.index.Changed(); ok && selected < sectionCount {
		p.jump(selected)
	}
}

func set(e *env.Env, section string, values map[string]any) {
	e.SetSettings(map[string]any{section: values}, func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
	})
}
