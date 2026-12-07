package settings

import (
	"maps"
	"slices"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// what every team shares, each team's own settings live on its page; toggles and selects save as they change, numbers and text wait for their group's save
type teamsPanel struct {
	// the always-hidden paths are a long list, shown only when asked for
	alwaysShow kit.Plaque
	alwaysOpen bool
	alwaysFold kit.Disclosure
	// the stored values the held fields were last filled from, so an edit stays until it is saved
	filled   bool
	running  teamsRunning
	defaults protocol.TeamDefaults
	asking   teamsAsking

	paused      kit.Toggle
	wake        kit.Toggle
	atOnce      kit.Stepper
	perTeam     kit.Stepper
	saveRunning kit.Plaque

	engine       env.ModelForm
	inherit      env.ModelInherit
	approvals    look.Select
	notify       look.Select
	limit        teamsui.TokenStepper
	warn         kit.Stepper
	turns        kit.Stepper
	minutes      kit.Stepper
	saveDefaults kit.Plaque

	hours      kit.Stepper
	quiet      kit.Toggle
	from, to   kit.TextField
	saveAsking kit.Plaque

	hidden teamsui.PathList
	memory teamsui.TeamMemoryForm

	keep look.Select
}

type teamsRunning struct{ maxRunning, perTeam int }

type teamsAsking struct {
	hours int
	quiet protocol.QuietHours
	on    bool
}

// where quiet hours start out before anyone set them
const (
	quietFrom = "22:00"
	quietTo   = "07:00"
)

func (p *Page) teamsBlocks(gtx layout.Context, e *env.Env, blocks []layout.Widget) []layout.Widget {
	th := e.Theme
	snapshot := e.Snapshot()
	t := &p.teams
	t.fill(snapshot.Settings.Teams)
	running := t.runningGroup(e, snapshot.Settings.Teams, p.defaults.Teams, p.changed)
	return spacedBlocks(th, append(blocks, running),
		t.defaultsGroup(e, snapshot, p.defaults.Teams.Defaults, p.changed),
		t.askingGroup(e, snapshot.Settings.Teams),
		t.sandboxGroup(e, snapshot),
		t.historyGroup(e, snapshot.Settings.Teams, p.defaults.Teams.KeepDays, p.changed.keep),
	)
}

// a held field is filled again only when what is stored moved, by a save here or from elsewhere
func (t *teamsPanel) fill(settings protocol.TeamsSettings) {
	if running := (teamsRunning{settings.MaxRunning, settings.PerTeam}); !t.filled || running != t.running {
		t.running = running
		t.atOnce.Value, t.perTeam.Value = running.maxRunning, running.perTeam
	}
	stored := settings.Defaults
	if !t.filled || !sameEngine(stored, t.defaults) || stored.Budget != t.defaults.Budget {
		t.defaults = stored
		t.defaults.Options = maps.Clone(stored.Options)
		t.engine.Set(stored.Model, maps.Clone(stored.Options))
		budget := stored.Budget
		t.limit.Value, t.warn.Value, t.turns.Value, t.minutes.Value = budget.MonthTokens, budget.WarnPercent, budget.TaskTurns, budget.TaskMinutes
	}
	asking := teamsAsking{hours: settings.ApprovalHours, on: settings.QuietHours != nil}
	if asking.on {
		asking.quiet = *settings.QuietHours
	}
	if !t.filled || asking != t.asking {
		t.asking = asking
		t.hours.Value = asking.hours
		switch {
		case asking.on:
			t.from.SetText(asking.quiet.From)
			t.to.SetText(asking.quiet.To)
		case t.from.Text() == "" && t.to.Text() == "":
			t.from.SetText(quietFrom)
			t.to.SetText(quietTo)
		}
	}
	t.filled = true
}

func sameEngine(a, b protocol.TeamDefaults) bool {
	return a.Model == b.Model && maps.Equal(a.Options, b.Options)
}

func teamsGroup(th *look.Theme, title, caption string, rows []look.Setting, save layout.Widget) layout.Widget {
	return group(th, title, caption, rows, save)
}

func (t *teamsPanel) runningGroup(e *env.Env, settings, stock protocol.TeamsSettings, diff changes) layout.Widget {
	th := e.Theme
	t.paused.Value, t.wake.Value = settings.Paused, settings.RoutinesWake
	t.atOnce.Min, t.atOnce.Max, t.atOnce.Step = 1, protocol.TeamsMaxRunningMax, 1
	t.perTeam.Min, t.perTeam.Max, t.perTeam.Step = 1, min(protocol.TeamsPerTeamMax, t.atOnce.Value), 1
	t.perTeam.Value = min(t.perTeam.Value, t.perTeam.Max)
	edited := teamsRunning{t.atOnce.Value, t.perTeam.Value}
	changed := edited != t.running
	save := func(gtx layout.Context) layout.Dimensions {
		if t.saveRunning.Clicked(gtx) && changed {
			t.saveRunning.Busy = true
			e.SetSettings(map[string]any{"teams": map[string]any{"maxRunning": edited.maxRunning, "perTeam": edited.perTeam}}, func(err error) {
				t.saveRunning.Busy = false
				if err != nil {
					e.Notify(err.Error())
				}
			})
		}
		return groupSave(th, &t.saveRunning, changed)(gtx)
	}
	rows := []look.Setting{
		{
			Title:   i18n.T("Pause every team"),
			Detail:  i18n.T("Nothing starts and no routine fires until you turn this off"),
			Changed: diff.paused,
			Reset:   func() { set(e, "teams", map[string]any{"paused": stock.Paused}) },
			Control: func(gtx layout.Context) layout.Dimensions {
				return namedSwitch(gtx, th, i18n.T("Pause every team"), &t.paused, func(on bool) {
					set(e, "teams", map[string]any{"paused": on})
				})
			},
		},
		{
			Title:   i18n.T("Tasks at once"),
			Detail:  i18n.T("Team tasks working at the same time across all teams"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.atOnce.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Tasks at once in one team"),
			Detail:  i18n.T("A team can change this in its own settings"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.perTeam.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Wake Rashin for routines"),
			Detail:  i18n.T("Starts Rashin at login and every 30 minutes while a routine is on"),
			Changed: diff.wake,
			Reset:   func() { set(e, "teams", map[string]any{"routinesWake": stock.RoutinesWake}) },
			Control: func(gtx layout.Context) layout.Dimensions {
				return namedSwitch(gtx, th, i18n.T("Wake Rashin for routines"), &t.wake, func(on bool) {
					set(e, "teams", map[string]any{"routinesWake": on})
				})
			},
		},
	}
	return group(th, i18n.T("Running"), "", rows, save)
}

func (t *teamsPanel) defaultsGroup(e *env.Env, snapshot state.Snapshot, stock protocol.TeamDefaults, diff changes) layout.Widget {
	th := e.Theme
	stored := snapshot.Settings.Teams.Defaults
	t.engine.Agents = true
	t.warn.Min, t.warn.Max, t.warn.Step, t.warn.Unit = 1, 99, 1, i18n.T("percent")
	t.turns.Min, t.turns.Max, t.turns.Step, t.turns.Unit = 1, protocol.TeamTaskTurnsMax, 1, i18n.T("turns")
	t.minutes.Min, t.minutes.Max, t.minutes.Step, t.minutes.Unit = 0, protocol.TeamTaskMinutesMax, 15, i18n.T("min")
	model, options := t.engine.Value()
	budget := protocol.TeamBudget{MonthTokens: t.limit.Value, WarnPercent: t.warn.Value, TaskTurns: t.turns.Value, TaskMinutes: t.minutes.Value}
	edited := protocol.TeamDefaults{Model: model, Options: options, Budget: budget}
	changed := !sameEngine(edited, t.defaults) || budget != t.defaults.Budget
	save := func(gtx layout.Context) layout.Dimensions {
		if t.saveDefaults.Clicked(gtx) && changed {
			// the patch merges options key by key, so one no longer picked is sent as null to go
			patched := make(map[string]any, len(t.defaults.Options)+len(options))
			for id := range t.defaults.Options {
				patched[id] = nil
			}
			for id, value := range options {
				patched[id] = value
			}
			t.saveDefaults.Busy = true
			defaults := map[string]any{"model": model, "options": patched, "budget": budget}
			e.SetSettings(map[string]any{"teams": map[string]any{"defaults": defaults}}, func(err error) {
				t.saveDefaults.Busy = false
				if err != nil {
					e.Notify(err.Error())
				}
			})
		}
		return groupSave(th, &t.saveDefaults, changed)(gtx)
	}
	t.engine.Parts, t.engine.Agents = env.ModelOptions|env.ModelCheck, true
	t.inherit = env.ModelInherit{Label: i18n.T("Agents default"), Model: snapshot.Settings.Agent.Model, Options: snapshot.Settings.Agent.Options}
	t.engine.Inherit = &t.inherit
	rows := []look.Setting{
		{
			Title:   i18n.T("Model"),
			Detail:  i18n.T("A member that picks its own model keeps it"),
			Below:   true,
			Control: func(gtx layout.Context) layout.Dimensions { return t.engine.Layout(gtx, e) },
		},
		{
			Title:   i18n.T("Permissions"),
			Detail:  i18n.T("What a new team may do before it asks you"),
			Changed: diff.teamApprovals,
			Reset:   func() { set(e, "teams", map[string]any{"defaults": map[string]any{"approvals": stock.Approvals}}) },
			Control: func(gtx layout.Context) layout.Dimensions {
				dimensions := teamsui.ApprovalsSelect(gtx, e, &t.approvals, stored.Approvals)
				if index, changed := t.approvals.Changed(); changed && index < len(teamsui.ApprovalValues) {
					set(e, "teams", map[string]any{"defaults": map[string]any{"approvals": teamsui.ApprovalValues[index]}})
				}
				return dimensions
			},
		},
		{
			Title:   i18n.T("Tokens a month"),
			Detail:  i18n.T("At the limit the team pauses and asks you to raise it"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.limit.Layout(gtx, th) },
		},
		{
			Title:   i18n.T("Warn at"),
			Detail:  i18n.T("You are told once a month when a team gets this close"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.warn.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Turns per task"),
			Detail:  i18n.T("A task that uses them all stops and says so"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.turns.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Minutes per task"),
			Detail:  i18n.T("A task still working then stops; 0 lets it work as long as it needs"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.minutes.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Notifications"),
			Detail:  i18n.T("What a new team tells you on the desktop"),
			Changed: diff.teamNotify,
			Reset:   func() { set(e, "teams", map[string]any{"defaults": map[string]any{"notify": stock.Notify}}) },
			Control: func(gtx layout.Context) layout.Dimensions {
				dimensions := teamsui.NotifySelect(gtx, e, &t.notify, stored.Notify)
				if index, changed := t.notify.Changed(); changed && index < len(teamsui.NotifyValues) {
					set(e, "teams", map[string]any{"defaults": map[string]any{"notify": teamsui.NotifyValues[index]}})
				}
				return dimensions
			},
		},
	}
	rows = append(rows, t.memory.Rows(e, stored.Memory, func(memory protocol.TeamMemory, done func(error)) {
		e.SetSettings(map[string]any{"teams": map[string]any{"defaults": map[string]any{"memory": memory}}}, func(err error) {
			if err != nil {
				e.Notify(err.Error())
			}
			done(err)
		})
	})...)
	caption := i18n.T("Teams you already have keep their own.")
	return group(th, i18n.T("New teams start with"), caption, rows, save)
}

func (t *teamsPanel) askingGroup(e *env.Env, settings protocol.TeamsSettings) layout.Widget {
	th := e.Theme
	t.quiet.Value = settings.QuietHours != nil
	t.hours.Min, t.hours.Max, t.hours.Step, t.hours.Unit = 1, protocol.TeamsApprovalHoursMax, 1, i18n.T("hours")
	for _, field := range []*kit.TextField{&t.from, &t.to} {
		field.Editor.SingleLine, field.Editor.MaxLen = true, len("15:04")
	}
	t.from.Placeholder, t.to.Placeholder = quietFrom, quietTo
	edited := teamsAsking{hours: t.hours.Value, on: t.asking.on, quiet: protocol.QuietHours{From: t.from.Text(), To: t.to.Text()}}
	if !edited.on {
		edited.quiet = protocol.QuietHours{}
	}
	changed := edited != t.asking
	save := func(gtx layout.Context) layout.Dimensions {
		if t.saveAsking.Clicked(gtx) && changed {
			patch := map[string]any{"approvalHours": edited.hours}
			if edited.on {
				patch["quietHours"] = edited.quiet
			}
			t.saveAsking.Busy = true
			e.SetSettings(map[string]any{"teams": patch}, func(err error) {
				t.saveAsking.Busy = false
				if err != nil {
					e.Notify(err.Error())
				}
			})
		}
		return groupSave(th, &t.saveAsking, changed)(gtx)
	}
	rows := []look.Setting{
		{
			Title:   i18n.T("An unanswered question counts as no after"),
			Detail:  i18n.T("The agent hears no and goes on without it"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.hours.Layout(gtx, th.Theme) },
		},
		{
			Title:  i18n.T("Quiet hours"),
			Detail: i18n.T("No desktop notification between these times; the Inbox still collects"),
			Control: func(gtx layout.Context) layout.Dimensions {
				return namedSwitch(gtx, th, i18n.T("Quiet hours"), &t.quiet, func(on bool) {
					if !on {
						set(e, "teams", map[string]any{"quietHours": nil})
						return
					}
					set(e, "teams", map[string]any{"quietHours": quietWindow(t.from.Text(), t.to.Text())})
				})
			},
		},
	}
	if t.asking.on {
		rows = append(rows, look.Setting{
			Title:   i18n.T("From and to"),
			Detail:  i18n.T("Your computer's time on a 24-hour clock; it may cross midnight"),
			Control: func(gtx layout.Context) layout.Dimensions { return t.layoutQuietTimes(gtx, th) },
		})
	}
	return group(th, i18n.T("Asking and telling"), "", rows, save)
}

// the times typed so far when they read, else the ones quiet hours start out with
func quietWindow(from, to string) protocol.QuietHours {
	start, okFrom := protocol.ParseClock(from)
	end, okTo := protocol.ParseClock(to)
	if !okFrom || !okTo || start == end {
		return protocol.QuietHours{From: quietFrom, To: quietTo}
	}
	return protocol.QuietHours{From: from, To: to}
}

func (t *teamsPanel) layoutQuietTimes(gtx layout.Context, th *look.Theme) layout.Dimensions {
	field := func(text *kit.TextField, name string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(84), gtx.Dp(84)
			return look.Named(gtx, name, func(gtx layout.Context) layout.Dimensions { return text.Layout(gtx, th.Theme) })
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		field(&t.from, i18n.T("Quiet from")),
		layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
		layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("to"))),
		layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
		field(&t.to, i18n.T("Quiet until")),
	)
}

func (t *teamsPanel) sandboxGroup(e *env.Env, snapshot state.Snapshot) layout.Widget {
	th := e.Theme
	always := protocol.TeamsAlwaysHiddenPaths()
	// an old saved list repeats what is now always hidden; it is dropped from what shows and what saves
	hidden := slices.DeleteFunc(slices.Clone(snapshot.Settings.Teams.Hidden), func(path string) bool { return slices.Contains(always, path) })
	t.hidden.Title, t.hidden.Placeholder = i18n.T("Choose a folder to hide"), "~/Private"
	rows := []look.Setting{
		{
			Title:  i18n.T("Always hidden"),
			Detail: i18n.T("Where keys and private state live; team agents see these as empty"),
			Below:  true,
			Control: func(gtx layout.Context) layout.Dimensions {
				if t.alwaysShow.Clicked(gtx) {
					t.alwaysOpen = !t.alwaysOpen
				}
				t.alwaysShow.Kind, t.alwaysShow.Small, t.alwaysShow.Label, t.alwaysShow.Icon = kit.PlaqueQuiet, true, i18n.T("Show the list"), look.Icon.ExpandMore
				if t.alwaysOpen {
					t.alwaysShow.Label, t.alwaysShow.Icon = i18n.T("Hide the list"), look.Icon.ExpandLess
				}
				t.alwaysFold.Open = t.alwaysOpen
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.alwaysShow.Layout(gtx, th.Theme) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.alwaysFold.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layoutAlwaysHidden(gtx, th) })
						})
					}),
				)
			},
		},
		{
			Title:  i18n.T("Also hidden from every team"),
			Detail: i18n.T("Your own folders and files agents see as empty"),
			Below:  true,
			Control: func(gtx layout.Context) layout.Dimensions {
				dimensions := t.hidden.Layout(gtx, e, hidden)
				if list, changed := t.hidden.Changed(); changed {
					// the list is only the user's own, so an empty one is written as empty
					if list == nil {
						list = []string{}
					}
					set(e, "teams", map[string]any{"hidden": list})
				}
				return dimensions
			},
		},
		{
			Title:   i18n.T("Network"),
			Detail:  i18n.T("A team agent can reach your network, local services and tailnet"),
			Control: kit.Text(th.Theme, th.T.Label, th.R.Fg2, i18n.T("Shared")),
		},
	}
	if snapshot.Status.Unscoped {
		// the kernel's Landlock is older than scopes, so an abstract socket such as the desktop's X server stays reachable
		rows = append(rows, look.Setting{
			Title:  i18n.T("Hidden sockets"),
			Detail: i18n.T("This kernel cannot keep team agents from other programs' hidden sockets; Linux 6.12 or newer can"),
		})
	}
	return group(th, i18n.T("Sandbox"), "", rows, nil)
}

// the always-hidden groups have no removable entry
func layoutAlwaysHidden(gtx layout.Context, th *look.Theme) layout.Dimensions {
	var children []layout.FlexChild
	line := func(label string, paths []string) {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout))
		}
		children = append(children,
			layout.Rigid(look.Paragraph(th, th.T.Label, th.R.Fg, label)),
			layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
			// a path never breaks inside itself, the line breaks between them
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return look.Flow{Gap: th.Sp.S3, LineGap: th.Sp.S1}.Layout(gtx, len(paths), func(gtx layout.Context, index int) layout.Dimensions {
					return kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg2, paths[index])(gtx)
				})
			}),
		)
	}
	for _, group := range protocol.TeamsAlwaysHidden() {
		line(teamsui.HiddenKindName(group.Kind), group.Paths)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (t *teamsPanel) historyGroup(e *env.Env, settings protocol.TeamsSettings, stock int, changed bool) layout.Widget {
	th := e.Theme
	labels := []string{i18n.T("Forever"), i18n.T("30 days"), i18n.T("90 days"), i18n.T("1 year")}
	selected := max(0, slices.Index(protocol.TeamsKeepDays, settings.KeepDays))
	rows := []look.Setting{
		{
			Title:   i18n.T("Keep finished tasks"),
			Detail:  i18n.T("Older finished tasks go with their conversations; Activity keeps the newest 5,000 entries"),
			Changed: changed,
			Reset:   func() { set(e, "teams", map[string]any{"keepDays": stock}) },
			Control: func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(180)
				dimensions := t.keep.Layout(gtx, th, e.Overlays, labels, selected)
				if index, changed := t.keep.Changed(); changed && index < len(protocol.TeamsKeepDays) {
					set(e, "teams", map[string]any{"keepDays": protocol.TeamsKeepDays[index]})
				}
				return dimensions
			},
		},
	}
	return group(th, i18n.T("History"), "", rows, nil)
}
