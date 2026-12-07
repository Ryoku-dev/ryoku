package bots

import (
	"image"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// dialogs are the destination's dialogs and its menus: a bot's menu, its
// name, the folder it is exported to or imported from, a run with a brief
// of its own, a schedule's removal and a webhook's new secret.
type dialogs struct {
	menu kit.Menu

	name     textDialog
	export   folderDialog
	imports  folderDialog
	brief    textDialog
	dropSch  kit.Confirm
	secret   secretDialog
	pick     folderDialog
	picked   func(string)
	bot      wire.Bot
	schedule wire.BotScheduleOf
}

// textDialog asks for one line or a few.
type textDialog struct {
	dialog      kit.Dialog
	field       kit.TextField
	ok, cancel  kit.Plaque
	focused     bool
	title, verb string
}

func (d *textDialog) open(title, verb, label, value string) {
	d.dialog.Open, d.focused, d.title, d.verb = true, false, title, verb
	d.field.Label = label
	d.field.SingleLine, d.field.Submit = true, true
	d.field.SetText(value)
}

// layout draws the dialog and returns the text once it is given.
func (d *textDialog) layout(gtx layout.Context, e *env.Env) (string, bool) {
	th := e.Theme
	submitted := false
	for {
		ev, ok := d.field.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.ok.Kind, d.ok.Label = kit.PlaqueGold, d.verb
	text := strings.TrimSpace(d.field.Text())
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	given := false
	if (d.ok.Clicked(gtx) || submitted) && text != "" {
		given = true
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Width = 480
	d.dialog.Layout(gtx, th.Theme, d.title,
		func(gtx layout.Context) layout.Dimensions {
			if d.dialog.Open && !d.focused {
				d.field.Focus(gtx)
				d.focused = true
			}
			return d.field.Layout(gtx, th.Theme)
		},
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions {
			if text == "" {
				gtx = gtx.Disabled()
			}
			return d.ok.Layout(gtx, th.Theme)
		},
	)
	return text, given
}

// folderDialog asks for a folder.
type folderDialog struct {
	dialog      kit.Dialog
	path        env.PathField
	ok, cancel  kit.Plaque
	title, verb string
	help        string
}

func (d *folderDialog) open(title, verb, help, value string) {
	d.dialog.Open, d.title, d.verb, d.help = true, title, verb, help
	d.path.Title = title
	d.path.SingleLine, d.path.Submit = true, true
	d.path.SetText(value)
}

func (d *folderDialog) layout(gtx layout.Context, e *env.Env) (string, bool) {
	th := e.Theme
	submitted := false
	for {
		ev, ok := d.path.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	d.path.Label, d.path.Help = i18n.T("Folder"), d.help
	d.cancel.Kind, d.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	d.ok.Kind, d.ok.Label = kit.PlaqueGold, d.verb
	folder := d.path.Path()
	if d.cancel.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	given := false
	if (d.ok.Clicked(gtx) || submitted) && folder != "" {
		given = true
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Width = 520
	d.dialog.Layout(gtx, th.Theme, d.title,
		func(gtx layout.Context) layout.Dimensions { return d.path.Layout(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return d.cancel.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions {
			if folder == "" {
				gtx = gtx.Disabled()
			}
			return d.ok.Layout(gtx, th.Theme)
		},
	)
	return folder, given
}

// secretDialog shows a webhook's new secret once, with where to send it.
type secretDialog struct {
	dialog     kit.Dialog
	hook       wire.BotHookSecret
	copy, done kit.Plaque
}

func (d *secretDialog) layout(gtx layout.Context, e *env.Env) {
	th := e.Theme
	d.copy.Kind, d.copy.Icon, d.copy.Label = kit.PlaqueTonal, look.Icon.Copy, i18n.T("Copy the secret")
	d.done.Kind, d.done.Label = kit.PlaqueGold, i18n.T("Done")
	if d.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: readCloser(d.hook.Secret)})
		e.Notify(i18n.T("Copied. It is not shown again."))
	}
	if d.done.Clicked(gtx) {
		d.dialog.Dismiss(gtx)
	}
	d.dialog.Width = 560
	d.dialog.Layout(gtx, th.Theme, i18n.T("The webhook's secret"),
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, i18n.Tf("Send a POST to this address with the secret in the %s header. Anyone with both can start the schedule; this is the only time the secret is shown.", d.hook.Header))),
				vgap(th, th.Sp.S3),
				layout.Rigid(kit.Text(th.Theme, th.T.Mono, th.R.Fg, d.hook.URL)),
				vgap(th, th.Sp.S2),
				layout.Rigid(kit.Text(th.Theme, th.T.Mono, th.R.GoldInk, d.hook.Secret)),
			)
		},
		func(gtx layout.Context) layout.Dimensions { return d.copy.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions { return d.done.Layout(gtx, th.Theme) },
	)
}

// botMenu opens a bot's menu where the pointer stands.
func (d *dialogs) botMenu(e *env.Env, s *state, bot wire.BotSummary, at image.Point) {
	d.botMenuAt(e, s, bot, image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))})
}

// botMenuAt opens a bot's menu at an anchor: Ask, run one of its schedules
// or a brief of its own, pause, rename, duplicate, export, delete.
func (d *dialogs) botMenuAt(e *env.Env, s *state, bot wire.BotSummary, anchor image.Rectangle) {
	var schedules []wire.BotScheduleOf
	for _, sch := range snapshot(e).Schedules {
		if sch.Bot == bot.ID {
			schedules = append(schedules, sch)
		}
	}
	pause := kit.MenuItem{Icon: look.Icon.Pause, Label: i18n.T("Pause")}
	if bot.Paused {
		pause = kit.MenuItem{Icon: look.Icon.Play, Label: i18n.T("Resume")}
	}
	items := []kit.MenuItem{{Icon: look.Icon.Ask, Label: i18n.Tf("Ask %s", bot.Name)}}
	for _, sch := range schedules {
		items = append(items, kit.MenuItem{Icon: look.Icon.Play, Label: i18n.Tf("Run «%s» now", sch.Title), Disabled: bot.Paused})
	}
	items = append(items,
		kit.MenuItem{Icon: look.Icon.Play, Label: i18n.T("Run with a brief…"), Disabled: bot.Paused},
		pause,
		kit.MenuItem{Icon: look.Icon.Rename, Label: i18n.T("Rename")},
		kit.MenuItem{Icon: look.Icon.Copy, Label: i18n.T("Duplicate")},
		kit.MenuItem{Icon: look.Icon.Export, Label: i18n.T("Export…")},
		kit.MenuItem{Divider: true},
		kit.MenuItem{Icon: look.Icon.Delete, Label: i18n.T("Delete"), Danger: true},
	)
	tag := &d.menu
	e.Overlays.Open(tag, anchor, look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dims := d.menu.Layout(gtx, e.Theme.Theme, items)
		index, ok := d.menu.Clicked(gtx)
		if !ok {
			return dims
		}
		e.Overlays.Close(tag)
		switch {
		case index == 0:
			askBot(e, bot.Bot)
		case index <= len(schedules):
			runSchedule(e, bot.ID, schedules[index-1].BotSchedule)
		default:
			switch index - len(schedules) {
			case 1:
				d.bot = bot.Bot
				d.brief.open(i18n.Tf("Run %s now", bot.Name), i18n.T("Run"), i18n.T("What should it do?"), "")
			case 2:
				togglePause(e, bot.Bot)
			case 3:
				d.rename(bot.Bot)
			case 4:
				duplicate(e, bot.Bot)
			case 5:
				d.bot = bot.Bot
				d.export.open(i18n.Tf("Export %s", bot.Name), i18n.T("Export"), i18n.T("A new folder. The copy keeps its soul, memory, skills and schedules; never its runs, tasks or any secret."), "")
			case 7:
				deleteBot(e, bot.Bot)
			}
		}
		return dims
	})
}

func (d *dialogs) rename(bot wire.Bot) {
	d.bot = bot
	d.name.open(i18n.T("Rename the bot"), i18n.T("Rename"), i18n.T("Name"), bot.Name)
}

func (d *dialogs) layout(gtx layout.Context, e *env.Env, s *state) bool {
	if name, ok := d.name.layout(gtx, e); ok {
		update(e, wire.BotUpdateArgs{ID: d.bot.ID, Name: &name})
	}
	if brief, ok := d.brief.layout(gtx, e); ok {
		runBrief(e, d.bot, brief)
	}
	if folder, ok := d.export.layout(gtx, e); ok {
		var out wire.BotExported
		call(e, wire.OpBotExport, wire.BotExportArgs{ID: d.bot.ID, Dir: expand(folder)}, &out, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.NotifyAction(i18n.Tf("Exported to %s.", out.Dir), i18n.T("Open"), func() { e.OpenFolder(out.Dir) })
		})
	}
	if folder, ok := d.imports.layout(gtx, e); ok {
		var made wire.Bot
		call(e, wire.OpBotImport, wire.BotImportArgs{Dir: expand(folder)}, &made, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(i18n.Tf("%s arrived paused, its schedules off.", made.Name))
			openBot(e, made.ID, env.BotOverview)
		})
	}
	if folder, ok := d.pick.layout(gtx, e); ok && d.picked != nil {
		d.picked(expand(folder))
	}
	if d.schedule.ID != "" {
		body := i18n.Tf("«%s» stops and its runs stay in the ledger.", d.schedule.Title)
		if d.dropSch.Layout(gtx, e.Theme.Theme, i18n.T("Delete this schedule?"), body, i18n.T("Delete"), "") {
			sch := d.schedule
			call(e, wire.OpBotScheduleDelete, wire.BotScheduleRef{ID: sch.Bot, Schedule: sch.ID}, nil, func(err error) {
				if err != nil {
					e.Report(err)
					return
				}
				s.schedules.close()
				e.Notify(i18n.Tf("Deleted «%s».", sch.Title))
			})
		}
		if d.dropSch.Closed() {
			d.schedule = wire.BotScheduleOf{}
		}
	}
	if d.secret.dialog.Open {
		d.secret.layout(gtx, e)
	}
	return look.AnyOpen(&d.name.dialog, &d.brief.dialog, &d.export.dialog, &d.imports.dialog, &d.pick.dialog, &d.dropSch.Dialog, &d.secret.dialog)
}

// pickFolder asks for a folder, then gives it to picked.
func (d *dialogs) pickFolder(_ *env.Env, title, help string, picked func(string)) {
	d.picked = picked
	d.pick.open(title, i18n.T("Add"), help, "")
}

// dropSchedule asks before a schedule goes.
func (d *dialogs) dropSchedule(sch wire.BotScheduleOf) {
	d.schedule = sch
	d.dropSch.Dialog.Open, d.dropSch.Danger = true, true
}

// showSecret shows a webhook's new secret once.
func (d *dialogs) showSecret(hook wire.BotHookSecret) {
	d.secret.hook = hook
	d.secret.dialog.Open = true
}

func runSchedule(e *env.Env, bot string, sch wire.BotSchedule) {
	call(e, wire.OpBotRun, wire.BotRunArgs{ID: bot, Schedule: sch.ID}, new(wire.BotRun), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(i18n.Tf("«%s» runs now; Only if was skipped.", sch.Title))
	})
}

func runBrief(e *env.Env, bot wire.Bot, brief string) {
	call(e, wire.OpBotRun, wire.BotRunArgs{ID: bot.ID, Text: brief}, new(wire.BotRun), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(i18n.Tf("%s is on it.", bot.Name))
	})
}

// stopRun stops a running or parked run; its task goes back to how it was,
// to be retried.
func stopRun(e *env.Env, r wire.BotRun) {
	call(e, wire.OpBotRunStop, wire.BotRunRef{ID: r.Bot, Run: r.ID}, new(wire.BotRun), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(i18n.T("Stopped the run. Its task can be retried."))
	})
}

func togglePause(e *env.Env, bot wire.Bot) {
	op, line := wire.OpBotPause, i18n.Tf("%s is paused. Its running run stopped.", bot.Name)
	if bot.Paused {
		op, line = wire.OpBotResume, i18n.Tf("%s works again.", bot.Name)
	}
	call(e, op, wire.IDArgs{ID: bot.ID}, new(wire.Bot), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(line)
	})
}

func duplicate(e *env.Env, bot wire.Bot) {
	var made wire.Bot
	call(e, wire.OpBotDuplicate, wire.BotDuplicateArgs{ID: bot.ID}, &made, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		e.Notify(i18n.Tf("%s is a copy of %s, its schedules off.", made.Name, bot.Name))
		openBot(e, made.ID, env.BotOverview)
	})
}

// deleteBot removes a bot at once and offers it back: no confirm, an Undo.
func deleteBot(e *env.Env, bot wire.Bot) {
	call(e, wire.OpBotDelete, wire.IDArgs{ID: bot.ID}, new(wire.BotDeleted), func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		open(e, env.BotsPlace{Tab: env.TabBots})
		e.NotifyAction(i18n.Tf("Deleted %s.", bot.Name), i18n.T("Undo"), func() {
			call(e, wire.OpBotRestore, wire.IDArgs{ID: bot.ID}, new(wire.Bot), func(err error) {
				if err == nil {
					openBot(e, bot.ID, env.BotOverview)
				} else {
					e.Report(err)
				}
			})
		})
	})
}

// expand reads ~ as the home folder.
func expand(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok {
		return homeDir() + rest
	}
	return path
}
