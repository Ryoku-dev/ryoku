package bots

import (
	"fmt"
	"image"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/widgets"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/wire"
)

// toolClasses are the tool classes a bot's computer names, in the order its
// Settings list them.
var toolClasses = [...]string{wire.ClassApps, wire.ClassBrowser, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot, wire.ClassChat}

// the values a class, an access mode and the notifications take, in the
// order their segmented controls show them
var (
	toolValues   = [...]string{wire.BotToolAsk, wire.BotToolAllow, wire.BotToolOff}
	modeValues   = [...]string{"read-only", "ask", "auto"}
	notifyValues = [...]string{wire.BotNotifyAll, wire.BotNotifyNeeds, wire.BotNotifyNone}
	secretKinds  = [...]string{"http", "run"}
)

// settings is a bot's Settings tab: its harness and model, how unattended
// runs treat a permission, its computer (folders, hidden paths, tools by
// class, the secrets it may use), notifications, limits, helpers and the
// danger zone. Every switch and choice saves at once; the limits save
// through a bar while they differ from the bot.
type settings struct {
	scroll look.Scroller

	// the bot and its last change the limits were filled from
	filledFrom, filledBot string

	harness, model         look.Select
	harnessHeld, modelHeld widgets.Held[string]
	mode, notify           kit.Segmented
	modeHeld, notifyHeld   widgets.Held[string]

	folder      env.PathField
	addFolder   kit.Plaque
	writes      map[string]*kit.Toggle
	dropFolders map[string]*kit.IconPlaque
	hidden      widgets.PathList

	tools map[string]*kit.Segmented

	grants    wire.BotGrantsResult
	grantsFor string
	grantsAt  time.Time
	revokes   map[string]*kit.Plaque
	items     []wire.Item
	itemsRead bool
	item      look.Select
	itemPick  int
	itemKind  kit.Segmented
	addSecret kit.Plaque
	kura      kit.Plaque

	quiet          kit.Toggle
	quietFrom      look.Select
	quietTo        look.Select
	approvalHours  kit.Stepper
	approvalsHeld  widgets.Held[int]
	limit          widgets.TokenStepper
	capped         kit.Toggle
	turns, minutes kit.Stepper
	// warn is the share of the cap where its Inbox card says so; running
	// is how many tasks it works at once. Both save with the limits.
	warn, running kit.Stepper
	runningBase   int
	budgetBase    wire.BotBudget
	discard, save kit.Plaque

	helpers map[string]*kit.Toggle

	duplicate, export, remove kit.Plaque
}

func (st *settings) budget() wire.BotBudget {
	b := wire.BotBudget{TaskTurns: st.turns.Value, TaskMinutes: st.minutes.Value, WarnPercent: st.warn.Value}
	if st.capped.Value {
		b.MonthTokens = st.limit.Value
	}
	return b
}

func (st *settings) setBudget(b wire.BotBudget) {
	st.capped.Value = b.MonthTokens > 0
	st.limit.Value = b.MonthTokens
	if st.limit.Value == 0 {
		st.limit.Value = 1_000_000
	}
	st.turns.Value, st.minutes.Value = b.TaskTurns, b.TaskMinutes
	st.warn.Value = warnOf(b)
	st.budgetBase = st.budget()
}

// warnOf is where a budget warns, its own share or Oni's.
func warnOf(b wire.BotBudget) int {
	if b.WarnPercent == 0 {
		return wire.BotWarnPercent
	}
	return b.WarnPercent
}

// budgetOf is a bot's budget as the steppers hold it, its warning spelt out.
func budgetOf(b wire.BotBudget) wire.BotBudget {
	b.WarnPercent = warnOf(b)
	return b
}

// runningOf is how many tasks a bot works at once; 0 reads as one.
func runningOf(bot wire.Bot) int {
	return max(bot.Running, 1)
}

// fill takes the bot's limits into the steppers unless they hold an edit
// that is not saved; another bot always replaces them.
func (st *settings) fill(bot wire.Bot) {
	key := bot.ID + "\x00" + bot.Updated.String()
	if st.filledFrom == key {
		return
	}
	st.filledFrom = key
	another := st.filledBot != bot.ID
	st.filledBot = bot.ID
	if another || st.budget() == st.budgetBase {
		st.setBudget(bot.Budget)
	}
	if another || st.running.Value == st.runningBase {
		st.running.Value = runningOf(bot)
		st.runningBase = st.running.Value
	}
	if another {
		st.itemsRead = false
	}
}

func (st *settings) layout(gtx layout.Context, e *env.Env, s *state, detail wire.BotDetail) layout.Dimensions {
	th := e.Theme
	bot := detail.Bot
	st.fill(bot)
	st.readGrants(e, detail)
	st.readItems(s)
	groups := []layout.Widget{
		st.harnessGroup(gtx, e, bot),
		st.computerGroup(gtx, e, s, bot),
		st.secretsGroup(gtx, e, s, bot),
		st.notifyGroup(gtx, e, bot),
		st.limitsGroup(gtx, e, bot, detail.MonthTokens),
		st.helpersGroup(gtx, e, bot),
		st.dangerGroup(gtx, e, s, bot),
	}
	side := gutter(gtx, th)
	column := min(gtx.Dp(look.SettingsColumn), max(0, gtx.Constraints.Max.X-2*side))
	inset := side
	gtx.Constraints.Min = gtx.Constraints.Max
	return st.scroll.Layout(gtx, th, len(groups), func(gtx layout.Context, index int) layout.Dimensions {
		top, bottom := th.Sp.S4, th.Sp.S1
		if index == len(groups)-1 {
			bottom = th.Sp.S6
		}
		full := gtx.Constraints.Max.X
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = min(gtx.Constraints.Min.X, column), column
		defer op.Offset(image.Pt(inset, 0)).Push(gtx.Ops).Pop()
		dims := layout.Inset{Top: top, Bottom: bottom}.Layout(gtx, groups[index])
		return layout.Dimensions{Size: image.Pt(full, dims.Size.Y)}
	})
}

// harnessGroup is the harness and model a run starts, and what an
// unattended run does with a permission the harness asks for.
func (st *settings) harnessGroup(gtx layout.Context, e *env.Env, bot wire.Bot) layout.Widget {
	th := e.Theme
	var harnesses []wire.Harness
	chats := e.Client.Chats()
	if chats != nil {
		harnesses, _ = chats.Harnesses()
	}
	harness := st.harnessHeld.Show(bot.Harness)
	hOptions, hAt := make([]look.SelectOption, 0, len(harnesses)+1), -1
	for index, h := range harnesses {
		detail := ""
		if !h.AcpReady {
			detail = i18n.T("not ready")
		}
		hOptions = append(hOptions, look.SelectOption{Label: h.Name, Detail: detail, Disabled: !h.AcpReady})
		if h.ID == harness {
			hAt = index
		}
	}
	if hAt < 0 {
		hOptions = append(hOptions, look.SelectOption{Label: harnessName(e, harness), Detail: i18n.T("not in Oni")})
		hAt = len(hOptions) - 1
	}
	if index, changed := st.harness.Changed(); changed && index < len(harnesses) && harnesses[index].ID != harness {
		id := harnesses[index].ID
		st.harnessHeld.Hold(id)
		empty := ""
		st.modelHeld.Hold(empty)
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Harness: &id, Model: &empty}, new(wire.Bot), func(err error) {
			st.harnessHeld.Drop(err)
			st.modelHeld.Drop(err)
			if err != nil {
				e.Report(err)
			}
		})
	}

	model := st.modelHeld.Show(bot.Model)
	mOptions := []look.SelectOption{{Label: i18n.T("The harness's own"), Detail: i18n.T("whatever it is set to")}}
	mAt := 0
	var models []wire.ModelOption
	loading := false
	if chats != nil && harness != "" {
		list := chats.Models(harness)
		models, loading = list.Result.Models, list.Loading
	}
	for index, m := range models {
		label := m.Name
		if label == "" {
			label = m.ID
		}
		mOptions = append(mOptions, look.SelectOption{Label: label, Detail: m.Provider})
		if m.ID == model {
			mAt = index + 1
		}
	}
	if model != "" && mAt == 0 {
		mOptions = append(mOptions, look.SelectOption{Label: model})
		mAt = len(mOptions) - 1
	}
	if index, changed := st.model.Changed(); changed {
		next := ""
		if index > 0 && index-1 < len(models) {
			next = models[index-1].ID
		} else if index > 0 {
			next = model
		}
		if next != model {
			st.modelHeld.Hold(next)
			call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Model: &next}, new(wire.Bot), func(err error) {
				st.modelHeld.Drop(err)
				if err != nil {
					e.Report(err)
				}
			})
		}
	}
	modelDetail := i18n.T("Its runs use this model; its own chat can change it for one chat.")
	if loading {
		modelDetail = i18n.T("Reading the harness's models…")
	}

	mode := st.modeHeld.Show(bot.Mode)
	if mode == "" {
		mode = "ask"
	}
	st.mode.Labels = []string{i18n.T("Read-only"), i18n.T("Ask"), i18n.T("Auto")}
	if index, changed := st.mode.Changed(); changed && index < len(modeValues) && modeValues[index] != mode {
		next := modeValues[index]
		st.modeHeld.Hold(next)
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Mode: &next}, new(wire.Bot), func(err error) {
			st.modeHeld.Drop(err)
			if err != nil {
				e.Report(err)
			}
		})
		mode = next
	}
	st.mode.Selected = max(0, slices.Index(modeValues[:], mode))
	rows := []look.Setting{
		{Title: i18n.T("Harness"), Detail: i18n.T("What its runs and its chat start. A run already going keeps its own."),
			Control: func(gtx layout.Context) layout.Dimensions {
				st.harness.Form, st.harness.Label = look.SelectQuiet, i18n.T("Harness")
				return st.harness.LayoutOptions(gtx, th, e.Overlays, hOptions, hAt)
			}},
		{Title: i18n.T("Model"), Detail: modelDetail,
			Control: func(gtx layout.Context) layout.Dimensions {
				st.model.Form, st.model.Label, st.model.Searched = look.SelectQuiet, i18n.T("Model"), len(mOptions) > 8
				return st.model.LayoutOptions(gtx, th, e.Overlays, mOptions, mAt)
			}},
		{Title: i18n.T("Access when you are away"), Detail: modeSentence(mode),
			Control: func(gtx layout.Context) layout.Dimensions { return st.mode.Layout(gtx, th.Theme) }},
	}
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Harness and model")}, rows)
	}
}

func modeSentence(mode string) string {
	switch mode {
	case "read-only":
		return i18n.T("Unattended runs only read; anything that would change something is refused and said in the report.")
	case "auto":
		return i18n.T("Unattended runs go ahead inside its computer for the tools set to Allow. High-risk steps still ask.")
	}
	return i18n.T("Anything its tools do not allow parks the task and asks you in the Inbox. Live chats ask as usual.")
}

// computerGroup is what its computer holds: the folders it reads or
// changes, the paths hidden from it and each tool class's say.
func (st *settings) computerGroup(gtx layout.Context, e *env.Env, s *state, bot wire.Bot) layout.Widget {
	th := e.Theme
	if st.writes == nil {
		st.writes, st.dropFolders, st.tools = map[string]*kit.Toggle{}, map[string]*kit.IconPlaque{}, map[string]*kit.Segmented{}
	}
	sendFolders := func(next []wire.BotFolder) {
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Folders: &next}, new(wire.Bot), nil)
	}
	var folderRows []layout.FlexChild
	for index, f := range bot.Folders {
		index, f := index, f
		write := st.writes[f.Path]
		if write == nil {
			write = &kit.Toggle{}
			st.writes[f.Path] = write
		}
		drop := st.dropFolders[f.Path]
		if drop == nil {
			drop = &kit.IconPlaque{}
			st.dropFolders[f.Path] = drop
		}
		if write.Changed() {
			next := slices.Clone(bot.Folders)
			next[index].Write = write.Value
			sendFolders(next)
		} else {
			write.Value = f.Write
		}
		drop.Kind, drop.Small, drop.Icon, drop.Description = kit.PlaqueQuiet, true, look.Icon.Close, i18n.Tf("Take %s away from it", f.Path)
		if drop.Clicked(gtx) {
			sendFolders(slices.Delete(slices.Clone(bot.Folders), index, index+1))
		}
		folderRows = append(folderRows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, look.Paragraph(th, th.T.MonoSm, th.R.Fg, paths.Short(f.Path))),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("Can change"))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return look.Named(gtx, i18n.Tf("%s can be changed", f.Path), func(gtx layout.Context) layout.Dimensions { return write.Layout(gtx, th.Theme) })
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drop.Layout(gtx, th.Theme) }),
				)
			})
		}))
	}
	path := st.folder.Path()
	known := slices.ContainsFunc(bot.Folders, func(f wire.BotFolder) bool { return f.Path == expand(path) || f.Path == path })
	addable := path != "" && !known && len(bot.Folders) < wire.BotWritableMax
	st.addFolder.Kind, st.addFolder.Small, st.addFolder.Icon, st.addFolder.Label = kit.PlaqueTonal, true, look.Icon.Add, i18n.T("Add folder")
	if st.addFolder.Clicked(gtx) && addable {
		sendFolders(append(slices.Clone(bot.Folders), wire.BotFolder{Path: expand(path)}))
		st.folder.SetText("")
	}
	st.folder.Title, st.folder.Placeholder = i18n.T("A folder this bot may read"), i18n.T("~/Work/project")
	folderRows = append(folderRows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return st.folder.Layout(gtx, e) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !addable {
					gtx = gtx.Disabled()
				}
				return st.addFolder.Layout(gtx, th.Theme)
			}),
		)
	}))
	if list, changed := st.hidden.Changed(); changed {
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Hidden: &list}, new(wire.Bot), nil)
	}
	st.hidden.Title, st.hidden.Placeholder = i18n.T("A path hidden from this bot"), i18n.T("~/Documents/private")
	rows := []look.Setting{
		{Title: i18n.T("Folders"), Below: true,
			Detail: i18n.T("It reads these, and changes only the ones marked. Its own work folder is always its own; it never sees another bot's."),
			Control: func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, folderRows...)
			}},
		{Title: i18n.T("Hidden paths"), Below: true,
			Detail:  i18n.T("It sees these as empty, on top of what Settings hides from every bot."),
			Control: func(gtx layout.Context) layout.Dimensions { return st.hidden.Layout(gtx, e, bot.Hidden) }},
	}
	for _, class := range toolClasses {
		class := class
		seg := st.tools[class]
		if seg == nil {
			seg = &kit.Segmented{}
			st.tools[class] = seg
		}
		seg.Labels = []string{i18n.T("Ask"), i18n.T("Allow"), i18n.T("Off")}
		value := bot.Tools[class]
		if value == "" {
			value = wire.BotToolAsk
		}
		if index, changed := seg.Changed(); changed && index < len(toolValues) && toolValues[index] != value {
			next := map[string]string{}
			for k, v := range bot.Tools {
				next[k] = v
			}
			next[class] = toolValues[index]
			call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Tools: &next}, new(wire.Bot), nil)
			value = toolValues[index]
		}
		seg.Selected = max(0, slices.Index(toolValues[:], value))
		title, detail := toolClassWords(class)
		rows = append(rows, look.Setting{Title: title, Detail: detail,
			Control: func(gtx layout.Context) layout.Dimensions { return seg.Layout(gtx, th.Theme) }})
	}
	rows = append(rows, look.Setting{Title: i18n.T("Network"),
		Detail: i18n.T("Shared with this computer: it can reach the internet and services on your local network.")})
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Its computer")}, rows)
	}
}

func toolClassWords(class string) (string, string) {
	switch class {
	case wire.ClassApps:
		return i18n.T("Apps"), i18n.T("Opening and closing apps on its screen")
	case wire.ClassBrowser:
		return i18n.T("Browser"), i18n.T("Its own browser profile; logins only through Kura")
	case wire.ClassExec:
		return i18n.T("Commands"), i18n.T("Running programs inside its sandbox")
	case wire.ClassInput:
		return i18n.T("Keyboard and mouse"), i18n.T("Typing and clicking in an app")
	case wire.ClassScreenshot:
		return i18n.T("Screenshots"), i18n.T("Looking at the screen")
	case wire.ClassChat:
		return i18n.T("Chats"), i18n.T("Starting chats and reading the ones it is given")
	}
	return class, ""
}

// readGrants asks for the bot's Kura grants when the bot changes, and again
// after every change onid reports for it.
func (st *settings) readGrants(e *env.Env, detail wire.BotDetail) {
	if st.grantsFor == detail.ID && !detail.Updated.After(st.grantsAt) {
		return
	}
	st.grantsFor, st.grantsAt = detail.ID, detail.Updated
	id := detail.ID
	var out wire.BotGrantsResult
	call(e, wire.OpBotGrants, wire.IDArgs{ID: id}, &out, func(err error) {
		if err == nil && st.grantsFor == id {
			st.grants = out
		}
	})
}

// readItems lists Kura's items once a bot is shown, so a secret can be added.
func (st *settings) readItems(s *state) {
	if st.itemsRead || s.oni == nil {
		return
	}
	st.itemsRead = true
	s.oni.KuraItems(wire.KuraItemsArgs{}, func(out wire.KuraItemsResult, err error) {
		if err == nil {
			st.items = out.Items
		}
	})
}

// secretsGroup is the stored items the bot may use, each with the grants
// Kura holds for it and a way to take them back, and one to add.
func (st *settings) secretsGroup(gtx layout.Context, e *env.Env, s *state, bot wire.Bot) layout.Widget {
	th := e.Theme
	if st.revokes == nil {
		st.revokes = map[string]*kit.Plaque{}
	}
	requester := "bot:" + bot.ID
	var rows []look.Setting
	for _, g := range st.grants.Grants {
		g := g
		revoke := st.revokes[g.ID]
		if revoke == nil {
			revoke = &kit.Plaque{}
			st.revokes[g.ID] = revoke
		}
		revoke.Kind, revoke.Small, revoke.Label = kit.PlaqueLine, true, i18n.T("Revoke")
		if revoke.Clicked(gtx) {
			call(e, wire.OpBotGrantRevoke, wire.BotGrantRef{ID: bot.ID, Grant: g.ID}, nil, func(err error) {
				if err != nil {
					e.Report(err)
					return
				}
				st.grantsAt = time.Time{}
				next := slices.DeleteFunc(slices.Clone(bot.Kura), func(k wire.BotSecret) bool { return k.Item == g.Item && k.Kind == g.Kind })
				if len(next) != len(bot.Kura) {
					call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Kura: &next}, new(wire.Bot), nil)
				}
				e.Notify(i18n.Tf("%s no longer uses %s.", bot.Name, st.itemName(g.Item)))
			})
		}
		detail := secretKindWord(g.Kind)
		if g.Target != "" {
			detail += " · " + g.Target
		}
		if g.Expires > 0 {
			detail += " · " + i18n.Tf("until %s", time.UnixMilli(g.Expires).Format("Jan 2 15:04"))
		}
		rows = append(rows, look.Setting{Title: st.itemName(g.Item), Detail: detail,
			Control: func(gtx layout.Context) layout.Dimensions { return revoke.Layout(gtx, th.Theme) }})
	}
	for _, k := range bot.Kura {
		granted := slices.ContainsFunc(st.grants.Grants, func(g wire.KuraGrant) bool { return g.Item == k.Item && g.Kind == k.Kind })
		if granted {
			continue
		}
		rows = append(rows, look.Setting{Title: st.itemName(k.Item), Detail: secretKindWord(k.Kind) + " · " + i18n.T("asks you each time")})
	}
	if len(rows) == 0 {
		rows = append(rows, look.Setting{Title: i18n.T("No secret yet"), Detail: i18n.T("It never sees a value. Kura adds the secret where the item is bound, only for the uses you allow here.")})
	}
	if st.grants.Locked {
		rows = append(rows, look.Setting{Title: i18n.T("Kura is locked"), Detail: i18n.T("A run that needs a secret waits for you to unlock it.")})
	}
	options := make([]look.SelectOption, 0, len(st.items))
	for _, item := range st.items {
		options = append(options, look.SelectOption{Label: item.Name, Detail: item.Provider})
	}
	if index, changed := st.item.Changed(); changed {
		st.itemPick = index
	}
	st.itemKind.Labels = []string{i18n.T("Web requests"), i18n.T("Programs")}
	st.addSecret.Kind, st.addSecret.Small, st.addSecret.Icon, st.addSecret.Label = kit.PlaqueTonal, true, look.Icon.Key, i18n.T("Allow")
	st.kura.Kind, st.kura.Small, st.kura.Label = kit.PlaqueQuiet, true, i18n.T("Open Kura")
	if st.kura.Clicked(gtx) && e.OpenOni != nil {
		e.OpenOni("kura")
	}
	chosen := st.chosenItem()
	if st.addSecret.Clicked(gtx) && chosen != nil && s.oni != nil {
		kind := secretKinds[min(st.itemKind.Selected, len(secretKinds)-1)]
		item := *chosen
		s.oni.KuraGrantAdd(wire.KuraGrantAddArgs{Item: item.ID, Kind: kind, Requester: requester}, func(_ wire.KuraGrantsResult, err error) {
			if err != nil {
				e.Report(err)
				return
			}
			st.grantsAt = time.Time{}
			if !slices.Contains(bot.Kura, wire.BotSecret{Item: item.Name, Kind: kind}) {
				next := append(slices.Clone(bot.Kura), wire.BotSecret{Item: item.Name, Kind: kind})
				call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Kura: &next}, new(wire.Bot), nil)
			} else {
				call(e, wire.OpBotGet, wire.IDArgs{ID: bot.ID}, new(wire.BotDetail), nil)
			}
			e.Notify(i18n.Tf("%s may use %s.", bot.Name, item.Name))
		})
	}
	if len(options) > 0 {
		rows = append(rows, look.Setting{Title: i18n.T("Allow a secret"), Below: true,
			Detail: i18n.T("Pick a Kura item and what it is for. Making the grant needs Kura unlocked."),
			Control: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						st.item.Form, st.item.Label, st.item.Searched, st.item.Icon = look.SelectQuiet, i18n.T("Kura item"), len(options) > 8, look.Icon.Key
						return st.item.LayoutOptions(gtx, th, e.Overlays, options, st.itemPick)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return st.itemKind.Layout(gtx, th.Theme) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return st.addSecret.Layout(gtx, th.Theme) }),
				)
			}})
	}
	rows = append(rows, look.Setting{Title: i18n.T("Keys are kept in Kura"),
		Detail:  i18n.T("Bindings, approvals and every use live there; a bot never sees a value."),
		Control: func(gtx layout.Context) layout.Dimensions { return st.kura.Layout(gtx, th.Theme) }})
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Secrets it may use")}, rows)
	}
}

func (st *settings) chosenItem() *wire.Item {
	if st.itemPick >= 0 && st.itemPick < len(st.items) {
		return &st.items[st.itemPick]
	}
	return nil
}

// itemName is a Kura item as the person named it.
func (st *settings) itemName(id string) string {
	for _, item := range st.items {
		if item.ID == id || item.Name == id {
			return item.Name
		}
	}
	return id
}

func secretKindWord(kind string) string {
	switch kind {
	case "http":
		return i18n.T("web requests")
	case "run":
		return i18n.T("programs")
	case "fill":
		return i18n.T("typing into a window")
	}
	return kind
}

// notifyGroup is what reaches the desktop, the hours it keeps quiet and how
// long a question waits before it counts as no.
func (st *settings) notifyGroup(gtx layout.Context, e *env.Env, bot wire.Bot) layout.Widget {
	th := e.Theme
	notify := st.notifyHeld.Show(bot.Notify)
	if notify == "" {
		notify = wire.BotNotifyNeeds
	}
	st.notify.Labels = []string{i18n.T("All"), i18n.T("Needs me"), i18n.T("None")}
	if index, changed := st.notify.Changed(); changed && index < len(notifyValues) && notifyValues[index] != notify {
		next := notifyValues[index]
		st.notifyHeld.Hold(next)
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Notify: &next}, new(wire.Bot), func(err error) {
			st.notifyHeld.Drop(err)
			if err != nil {
				e.Report(err)
			}
		})
		notify = next
	}
	st.notify.Selected = max(0, slices.Index(notifyValues[:], notify))

	hours := make([]string, 24)
	for h := range hours {
		hours[h] = fmt.Sprintf("%02d:00", h)
	}
	from, to := 22, 7
	if bot.Quiet != nil {
		from, to = hourOf(bot.Quiet.From, 22), hourOf(bot.Quiet.To, 7)
	}
	sendQuiet := func(q *wire.BotQuiet) {
		if q == nil {
			q = &wire.BotQuiet{}
		}
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Quiet: q}, new(wire.Bot), nil)
	}
	if st.quiet.Changed() {
		if st.quiet.Value {
			sendQuiet(&wire.BotQuiet{From: hours[from], To: hours[to]})
		} else {
			sendQuiet(nil)
		}
	} else {
		st.quiet.Value = bot.Quiet != nil && bot.Quiet.From != ""
	}
	if index, changed := st.quietFrom.Changed(); changed && index != from {
		sendQuiet(&wire.BotQuiet{From: hours[index], To: hours[to]})
	}
	if index, changed := st.quietTo.Changed(); changed && index != to {
		sendQuiet(&wire.BotQuiet{From: hours[from], To: hours[index]})
	}
	approval := st.approvalsHeld.Show(bot.ApprovalHours)
	if approval == 0 {
		approval = wire.BotApprovalHours
	}
	st.approvalHours.Min, st.approvalHours.Max, st.approvalHours.Step, st.approvalHours.Unit = 1, 168, 1, i18n.T("hours")
	if st.approvalHours.Changed() {
		next := st.approvalHours.Value
		st.approvalsHeld.Hold(next)
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, ApprovalHours: &next}, new(wire.Bot), func(err error) { st.approvalsHeld.Drop(err) })
	} else {
		st.approvalHours.Value = approval
	}
	rows := []look.Setting{
		{Title: i18n.T("Notifications"), Detail: notifyWords(notify),
			Control: func(gtx layout.Context) layout.Dimensions { return st.notify.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Quiet hours"), Detail: i18n.T("Runs go on; what would reach the desktop waits until they end."),
			Control: func(gtx layout.Context) layout.Dimensions {
				return look.Named(gtx, i18n.T("Quiet hours"), func(gtx layout.Context) layout.Dimensions { return st.quiet.Layout(gtx, th.Theme) })
			}},
	}
	if st.quiet.Value {
		rows = append(rows, look.Setting{Title: i18n.T("From and to"), Detail: i18n.T("In this computer's time zone; past midnight is fine."),
			Control: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						st.quietFrom.Form, st.quietFrom.Label = look.SelectChip, i18n.T("Quiet from")
						return st.quietFrom.Layout(gtx, th, e.Overlays, hours, from)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("to"))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						st.quietTo.Form, st.quietTo.Label = look.SelectChip, i18n.T("Quiet to")
						return st.quietTo.Layout(gtx, th, e.Overlays, hours, to)
					}),
				)
			}})
	}
	rows = append(rows, look.Setting{Title: i18n.T("A question waits"),
		Detail:  i18n.T("Then it counts as no and the task stops, never as yes."),
		Control: func(gtx layout.Context) layout.Dimensions { return st.approvalHours.Layout(gtx, th.Theme) }})
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Notifications")}, rows)
	}
}

func hourOf(clock string, fallback int) int {
	var h, m int
	if _, err := fmt.Sscanf(clock, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 {
		return fallback
	}
	return h
}

func notifyWords(notify string) string {
	switch notify {
	case wire.BotNotifyAll:
		return i18n.T("Every report and every question reaches the desktop.")
	case wire.BotNotifyNone:
		return i18n.T("Nothing reaches the desktop; everything waits in the Inbox.")
	}
	return i18n.T("Only its questions reach the desktop; reports wait in the Inbox.")
}

// limitsGroup is the month's tokens with where it warns, and a run's turns
// and minutes; they save through a bar while they differ from the bot.
func (st *settings) limitsGroup(gtx layout.Context, e *env.Env, bot wire.Bot, used int64) layout.Widget {
	th := e.Theme
	st.turns.Min, st.turns.Max, st.turns.Step, st.turns.Unit = 0, 200, 5, i18n.T("turns")
	st.minutes.Min, st.minutes.Max, st.minutes.Step, st.minutes.Unit = 0, 1440, 15, i18n.T("minutes")
	st.warn.Min, st.warn.Max, st.warn.Step, st.warn.Unit = 50, 100, 5, "%"
	st.running.Min, st.running.Max, st.running.Step, st.running.Unit = 1, wire.BotRunningMax, 1, i18n.T("at once")
	running := i18n.T("One task at a time: the next run waits for the one going.")
	if st.running.Value > 1 {
		running = i18n.Tf("Up to %d tasks work side by side; another run waits its turn.", st.running.Value)
	}
	turns := i18n.T("A run that uses them all stops and says so.")
	if st.turns.Value == 0 {
		turns = i18n.T("No cap: Oni's default for every bot applies.")
	}
	minutes := i18n.T("A run that goes past it stops and says so.")
	if st.minutes.Value == 0 {
		minutes = i18n.T("No time limit: a run works until it reports or runs out of turns.")
	}
	tokens := i18n.Tf("%s used this month. It pauses itself at the cap.", widgets.Tokens(used))
	if !st.capped.Value {
		tokens = i18n.Tf("%s used this month, with no cap.", widgets.Tokens(used))
	}
	rows := []look.Setting{
		{Title: i18n.T("Tokens a month"), Detail: tokens, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !st.capped.Value {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return st.limit.Layout(gtx, th) })
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return look.Named(gtx, i18n.T("Cap its tokens"), func(gtx layout.Context) layout.Dimensions { return st.capped.Layout(gtx, th.Theme) })
				}),
			)
		}},
	}
	if st.capped.Value {
		rows = append(rows, look.Setting{Title: i18n.T("Warn me at"), Detail: i18n.Tf("An Inbox card says so once it has used %d%% of the cap.", st.warn.Value), Control: func(gtx layout.Context) layout.Dimensions { return st.warn.Layout(gtx, th.Theme) }})
	}
	rows = append(rows, []look.Setting{
		{Title: i18n.T("Tasks at once"), Detail: running, Control: func(gtx layout.Context) layout.Dimensions { return st.running.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Turns a run"), Detail: turns, Control: func(gtx layout.Context) layout.Dimensions { return st.turns.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Minutes a run"), Detail: minutes, Control: func(gtx layout.Context) layout.Dimensions { return st.minutes.Layout(gtx, th.Theme) }},
	}...)
	st.discard.Kind, st.discard.Small, st.discard.Label = kit.PlaqueQuiet, true, i18n.T("Discard")
	st.save.Kind, st.save.Small, st.save.Label = kit.PlaqueGold, true, i18n.T("Save")
	if st.discard.Clicked(gtx) {
		st.setBudget(bot.Budget)
		st.running.Value = runningOf(bot)
	}
	next, nextRunning := st.budget(), st.running.Value
	changed := next != budgetOf(bot.Budget) || nextRunning != runningOf(bot)
	if st.save.Clicked(gtx) && changed && !st.save.Busy {
		st.save.Busy = true
		call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Budget: &next, Running: &nextRunning}, new(wire.Bot), func(err error) {
			st.save.Busy = false
			if err != nil {
				e.Report(err)
				return
			}
			st.budgetBase, st.runningBase = next, nextRunning
		})
	}
	if changed {
		rows = append(rows, look.Setting{Title: i18n.T("Unsaved changes"), Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return st.discard.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return st.save.Layout(gtx, th.Theme) }),
			)
		}})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Limits")}, rows)
	}
}

// helpersGroup is the other bots this one may hand a task to; a hand-off
// goes at most four hops so two bots cannot pass one back and forth.
func (st *settings) helpersGroup(gtx layout.Context, e *env.Env, bot wire.Bot) layout.Widget {
	th := e.Theme
	if st.helpers == nil {
		st.helpers = map[string]*kit.Toggle{}
	}
	var rows []look.Setting
	for _, other := range snapshot(e).Bots {
		if other.ID == bot.ID || other.Deleted != nil {
			continue
		}
		other := other
		toggle := st.helpers[other.ID]
		if toggle == nil {
			toggle = &kit.Toggle{}
			st.helpers[other.ID] = toggle
		}
		on := slices.Contains(bot.Helpers, other.ID)
		if toggle.Changed() {
			next := slices.DeleteFunc(slices.Clone(bot.Helpers), func(id string) bool { return id == other.ID })
			if toggle.Value {
				next = append(next, other.ID)
			}
			call(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Helpers: &next}, new(wire.Bot), nil)
		} else {
			toggle.Value = on
		}
		detail := other.About
		if detail == "" {
			detail = facts(e, other.Bot)
		}
		if other.HiredBy == bot.ID {
			detail = i18n.T("Hired for a dream; released when it is done.")
		}
		rows = append(rows, look.Setting{Title: other.Name, Detail: detail,
			Control: func(gtx layout.Context) layout.Dimensions {
				return look.Named(gtx, other.Name, func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th.Theme) })
			}})
	}
	if len(rows) == 0 {
		rows = append(rows, look.Setting{Title: i18n.T("No other bot yet"), Detail: i18n.T("A helper is another bot this one may hand a task to.")})
	}
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Helpers")}, rows)
	}
}

// dangerGroup is the copy, the export and the delete; delete offers Undo
// rather than asking first.
func (st *settings) dangerGroup(gtx layout.Context, e *env.Env, s *state, bot wire.Bot) layout.Widget {
	th := e.Theme
	st.duplicate.Kind, st.duplicate.Small, st.duplicate.Icon, st.duplicate.Label = kit.PlaqueLine, true, look.Icon.Copy, i18n.T("Duplicate")
	st.export.Kind, st.export.Small, st.export.Icon, st.export.Label = kit.PlaqueLine, true, look.Icon.Export, i18n.T("Export…")
	st.remove.Kind, st.remove.Small, st.remove.Icon, st.remove.Label = kit.PlaqueDangerLine, true, look.Icon.Delete, i18n.T("Delete bot")
	if st.duplicate.Clicked(gtx) {
		duplicate(e, bot)
	}
	if st.export.Clicked(gtx) {
		s.dialogs.bot = bot
		s.dialogs.export.open(i18n.Tf("Export %s", bot.Name), i18n.T("Export"), i18n.T("A new folder. The copy keeps its soul, memory, skills and schedules; never its runs, tasks or any secret."), "")
	}
	if st.remove.Clicked(gtx) {
		deleteBot(e, bot)
	}
	rows := []look.Setting{
		{Title: i18n.T("Duplicate"), Detail: i18n.T("A copy with the same soul, memory and skills; its schedules arrive off."),
			Control: func(gtx layout.Context) layout.Dimensions { return st.duplicate.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Export"), Detail: i18n.T("To a folder another computer can import. Secrets go by name only."),
			Control: func(gtx layout.Context) layout.Dimensions { return st.export.Layout(gtx, th.Theme) }},
		{Title: i18n.T("Delete bot"), Detail: i18n.T("Its schedules stop. You can undo it for a while; its folders stay."),
			Control: func(gtx layout.Context) layout.Dimensions { return st.remove.Layout(gtx, th.Theme) }},
	}
	return func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSection(gtx, th, look.Head{Title: i18n.T("Danger zone")}, rows)
	}
}
