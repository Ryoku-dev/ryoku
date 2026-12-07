package bots

import (
	"strings"
	"unicode"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/widgets"
	"ryoku/oni/wire"
)

// what a draft makes
const (
	makeBot = iota
	makeDream
)

// draft is a new bot or dream in the work pane: the sentence of what it is
// for first, a template to start from, then where it runs. Nothing exists
// until Create.
type draft struct {
	kind     kit.Segmented
	sentence look.MultiLine
	name     kit.TextField
	harness  look.Select
	manager  look.Select
	folder   env.PathField
	budget   widgets.TokenStepper
	create   kit.Plaque
	imports  kit.Plaque
	empty    kit.Plaque
	chips    map[string]*kit.Plaque

	// managers are the bots the dream's manager can be, after the new one
	managers  []string
	managerAt int

	templates []wire.BotTemplate
	read      bool
	template  string
	harnessID string
	busy      bool
}

func (d *draft) open(e *env.Env, place env.BotsPlace) {
	d.sentence.SetText(place.Sentence)
	d.name.SetText("")
	d.folder.SetText("")
	d.template, d.busy = place.Template, false
	d.kind.Selected = makeBot
	if place.View == env.BotsDreams {
		d.kind.Selected = makeDream
	}
	d.sentence.Focus()
	d.readTemplates(e)
}

// readTemplates asks onid once for the bots it offers to start from.
func (d *draft) readTemplates(e *env.Env) {
	if d.read {
		return
	}
	d.read = true
	var result wire.BotTemplatesResult
	call(e, wire.OpBotTemplates, wire.Empty{}, &result, func(err error) {
		if err != nil {
			d.read = false
			return
		}
		d.templates = result.Templates
	})
}

func (d *draft) chosen() (wire.BotTemplate, bool) {
	for _, t := range d.templates {
		if t.ID == d.template {
			return t, true
		}
	}
	return wire.BotTemplate{}, false
}

// nameFor is a bot's name from what it is for: its template's, else the
// sentence's first words.
func (d *draft) nameFor() string {
	if name := strings.TrimSpace(d.name.Text()); name != "" {
		return name
	}
	if t, ok := d.chosen(); ok {
		return t.Name
	}
	words := strings.FieldsFunc(d.sentence.Text(), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	words = words[:min(len(words), 3)]
	name := strings.Join(words, " ")
	if name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func (d *draft) layout(gtx layout.Context, e *env.Env, s *state) layout.Dimensions {
	th := e.Theme
	d.readTemplates(e)
	pad := gutter(gtx, th)
	d.kind.Labels = []string{i18n.T("A bot"), i18n.T("A dream")}
	if index, ok := d.kind.Changed(); ok {
		d.kind.Selected = index
	}
	dream := d.kind.Selected == makeDream
	harnesses, selected := []wire.Harness(nil), ""
	if chats := e.Client.Chats(); chats != nil {
		harnesses, selected = chats.Harnesses()
	}
	if d.harnessID == "" {
		d.harnessID = selected
	}
	title := i18n.T("New bot")
	d.sentence.Label, d.sentence.Placeholder, d.sentence.Lines = i18n.T("What should it do?"), i18n.T("Check my mail every morning and draft replies; ask me before anything is sent."), 3
	if dream {
		title = i18n.T("New dream")
		d.sentence.Label, d.sentence.Placeholder = i18n.T("What is your dream?"), i18n.T("A small site that lists the bakeries near me with their hours, kept up to date.")
	}
	d.name.Label, d.name.Placeholder = i18n.T("Name"), d.nameFor()
	d.name.SingleLine = true
	d.folder.Title = i18n.T("Where it works")
	d.folder.SingleLine = true
	d.create.Kind, d.create.Label, d.create.Busy = kit.PlaqueGold, i18n.T("Create"), d.busy
	if dream {
		d.create.Label = i18n.T("Start the dream")
	}
	ready := strings.TrimSpace(d.sentence.Text()) != "" && d.nameFor() != ""
	if (d.create.Clicked(gtx) || d.sentence.Submitted(gtx)) && ready {
		if dream {
			d.startDream(e, s)
		} else {
			d.makeBot(e)
		}
	}
	d.imports.Kind, d.imports.Small, d.imports.Icon, d.imports.Label = kit.PlaqueQuiet, true, look.Icon.Import, i18n.T("Import a bot…")
	if d.imports.Clicked(gtx) {
		s.dialogs.imports.open(i18n.T("Import a bot"), i18n.T("Import"), i18n.T("A folder another Oni exported. The bot arrives paused, its schedules off."), "")
	}

	var children []layout.FlexChild
	add := func(w layout.Widget) { children = append(children, layout.Rigid(w)) }
	space := func(size unitDp) { children = append(children, vgap(th, size)) }
	add(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.RawText(th.Theme, th.T.Section, th.R.Fg, title)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.imports.Layout(gtx, th.Theme) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(240)
				return d.kind.Layout(gtx, th.Theme)
			}),
		)
	})
	space(th.Sp.S4)
	add(func(gtx layout.Context) layout.Dimensions { return d.sentence.Layout(gtx, th) })
	if !dream {
		space(th.Sp.S3)
		add(func(gtx layout.Context) layout.Dimensions { return d.layoutTemplates(gtx, e) })
	} else {
		space(th.Sp.S2)
		add(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("A manager bot interviews you, hires the helpers it needs inside the dream's folder and budget, builds, tests and presents. It asks you only about the design and the task.")))
	}
	space(th.Sp.S4)
	// where it runs: the harness, the folder and the name, in one row as the new-chat composer sets them
	add(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return d.name.Layout(gtx, th.Theme) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return look.Named(gtx, i18n.T("Harness"), func(gtx layout.Context) layout.Dimensions {
					return d.layoutHarness(gtx, e, harnesses)
				})
			}),
		)
	})
	space(th.Sp.S3)
	add(func(gtx layout.Context) layout.Dimensions {
		return look.Named(gtx, i18n.T("Folder it works in"), func(gtx layout.Context) layout.Dimensions {
			d.folder.Placeholder = i18n.T("~/Mail, or empty for its own folder only")
			if dream {
				d.folder.Placeholder = i18n.T("empty for a new folder under ~/Dreams")
			}
			return d.folder.Layout(gtx, e)
		})
	})
	if dream {
		space(th.Sp.S3)
		add(func(gtx layout.Context) layout.Dimensions { return d.layoutDreamFacts(gtx, e) })
	}
	space(th.Sp.S5)
	add(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, d.promise(dream))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ready {
					gtx = gtx.Disabled()
				}
				return d.create.Layout(gtx, th.Theme)
			}),
		)
	})
	return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(720))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// promise says what Create makes and what it leaves off.
func (d *draft) promise(dream bool) string {
	if dream {
		return i18n.T("The manager starts at once with a short interview.")
	}
	if t, ok := d.chosen(); ok && len(t.Schedules) > 0 {
		return i18n.Tf("Its %d schedules arrive off; nothing runs until you turn one on. Its first run is a greeting and one question.", len(t.Schedules))
	}
	return i18n.T("Nothing exists until Create. Its first run is a greeting and one question.")
}

func (d *draft) layoutHarness(gtx layout.Context, e *env.Env, harnesses []wire.Harness) layout.Dimensions {
	th := e.Theme
	options, at := make([]look.SelectOption, 0, len(harnesses)), 0
	for index, h := range harnesses {
		detail := ""
		if !h.AcpReady {
			detail = i18n.T("not ready")
		}
		options = append(options, look.SelectOption{Label: h.Name, Detail: detail, Disabled: !h.AcpReady})
		if h.ID == d.harnessID {
			at = index
		}
	}
	d.harness.Form = look.SelectChip
	if index, ok := d.harness.Changed(); ok && index < len(harnesses) {
		d.harnessID = harnesses[index].ID
	}
	gtx.Constraints.Max.X = gtx.Dp(220)
	return d.harness.LayoutOptions(gtx, th, e.Overlays, options, at)
}

// layoutTemplates are the bots to start from, as chips; one is chosen or none.
func (d *draft) layoutTemplates(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if d.chips == nil {
		d.chips = map[string]*kit.Plaque{}
	}
	if len(d.templates) == 0 {
		return layout.Dimensions{}
	}
	flow := look.Flow{Gap: th.Sp.S2}
	dims := flow.Layout(gtx, len(d.templates), func(gtx layout.Context, index int) layout.Dimensions {
		t := d.templates[index]
		chip := d.chips[t.ID]
		if chip == nil {
			chip = new(kit.Plaque)
			d.chips[t.ID] = chip
		}
		chip.Small, chip.Label, chip.Kind = true, t.Name, kit.PlaqueLine
		if t.ID == d.template {
			chip.Kind = kit.PlaqueOn
		}
		if chip.Clicked(gtx) {
			if d.template == t.ID {
				d.template = ""
			} else {
				d.template = t.ID
				if strings.TrimSpace(d.sentence.Text()) == "" {
					d.sentence.SetText(t.About)
				}
			}
		}
		return chip.Layout(gtx, th.Theme)
	})
	if t, ok := d.chosen(); ok && t.Needs != "" {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return dims }),
			vgap(th, th.Sp.S2),
			layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg2, t.Needs)),
		)
	}
	return dims
}

// layoutDreamFacts are who manages the dream and how much it may spend.
func (d *draft) layoutDreamFacts(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	options := []look.SelectOption{{Label: i18n.T("A new manager bot")}}
	d.managers = d.managers[:0]
	for _, bot := range snap.Bots {
		if bot.State != wire.BotStateDeleted && bot.HiredBy == "" {
			options = append(options, look.SelectOption{Label: bot.Name, Detail: harnessName(e, bot.Harness)})
			d.managers = append(d.managers, bot.ID)
		}
	}
	d.manager.Form = look.SelectChip
	if index, ok := d.manager.Changed(); ok {
		d.managerAt = index
	}
	at := min(d.managerAt, len(options)-1)
	if d.budget.Value == 0 {
		d.budget.Value = 2_000_000
	}
	return layout.Flex{Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.T("Managed by"), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(260)
				return d.manager.LayoutOptions(gtx, th, e.Overlays, options, at)
			})
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S5}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.T("Tokens a month, manager and hires together"), func(gtx layout.Context) layout.Dimensions {
				return d.budget.Layout(gtx, th)
			})
		}),
	)
}

func (d *draft) makeBot(e *env.Env) {
	d.busy = true
	args := wire.BotCreateArgs{Name: d.nameFor(), Harness: d.harnessID, Soul: strings.TrimSpace(d.sentence.Text()), Template: d.template}
	folder := strings.TrimSpace(d.folder.Path())
	var made wire.Bot
	call(e, wire.OpBotCreate, args, &made, func(err error) {
		d.busy = false
		if err != nil {
			e.Report(err)
			return
		}
		if folder != "" {
			folders := append(append([]wire.BotFolder{}, made.Folders...), wire.BotFolder{Path: expand(folder), Write: true})
			update(e, wire.BotUpdateArgs{ID: made.ID, Folders: &folders})
		}
		e.Notify(i18n.Tf("%s is made. Ask it something, or give it a schedule.", made.Name))
		openBot(e, made.ID, env.BotOverview)
	})
}

func (d *draft) startDream(e *env.Env, _ *state) {
	d.busy = true
	args := wire.BotDreamCreateArgs{
		Statement: strings.TrimSpace(d.sentence.Text()), Name: strings.TrimSpace(d.name.Text()), Harness: d.harnessID,
		Folder: expand(strings.TrimSpace(d.folder.Path())), MonthTokens: d.budget.Value,
	}
	// the first option makes a new manager; the others are the bots listed after it
	if d.managerAt > 0 && d.managerAt <= len(d.managers) {
		args.Bot = d.managers[d.managerAt-1]
	}
	var result wire.BotDreamResult
	call(e, wire.OpBotDreamCreate, args, &result, func(err error) {
		d.busy = false
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(i18n.Tf("%s started the dream; it begins with an interview.", result.Bot.Name))
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: result.Bot.ID, View: env.BotWork, Task: result.Task.ID})
	})
}

// layoutEmpty is the Bots tab with no bot yet: what a bot is, and the way
// to make the first.
func (d *draft) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	d.empty.Kind, d.empty.Label = kit.PlaqueGold, i18n.T("New bot")
	if d.empty.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot})
	}
	return kit.Empty{
		Icon: look.Icon.Agents, Title: i18n.T("No bot yet"),
		Body:    i18n.T("A bot is a named assistant with its own memory, folder, tasks and schedules. It works while you are signed in and asks you when it needs you."),
		Actions: []*kit.Plaque{&d.empty},
	}.Layout(gtx, e.Theme.Theme)
}
