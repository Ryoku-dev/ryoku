package bots

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/cron"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// overview is a bot's first tab: what it needs from the reader, what it is
// doing, when it runs next, what it spent and what it did last.
type overview struct {
	scroll   look.Scroller
	stop     kit.Plaque
	openChat kit.Plaque
	dream    kit.Plaque
	allRuns  kit.Click
	runRows  rows
	// steps are the actions of the bot's next steps, by key
	steps map[string]*kit.Plaque
}

func (o *overview) layout(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	pad := gutter(gtx, th)
	snap := snapshot(e)
	var blocks []layout.Widget
	if s.needs.BotWaits(e, bot.ID) > 0 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return s.needs.LayoutBot(gtx, e, bot.ID) })
	}
	if len(bot.Steps) > 0 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return o.layoutSteps(gtx, e, bot) })
	}
	for _, task := range bot.Tasks {
		if task.Kind == "dream" && task.Dream != nil && task.Dream.Done == nil {
			task := task
			blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return o.layoutDream(gtx, e, bot, task) })
			break
		}
	}
	for _, r := range snap.Runs {
		if r.Bot == bot.ID && r.Status == wire.BotRunRunning {
			r := r
			blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return o.layoutLive(gtx, e, snap, r) })
			break
		}
	}
	blocks = append(blocks,
		func(gtx layout.Context) layout.Dimensions { return o.layoutFacts(gtx, e, bot) },
		func(gtx layout.Context) layout.Dimensions { return o.layoutRecent(gtx, e, s, bot) },
	)
	gtx.Constraints.Min = gtx.Constraints.Max
	return o.scroll.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
		top := th.Sp.S3
		if index == 0 {
			top = th.Sp.S4
		}
		return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: top}.Layout(gtx, blocks[index])
	})
}

// layoutLive is the run at work now: its step, Stop and Open chat.
func (o *overview) layoutLive(gtx layout.Context, e *env.Env, snap snapOf, r wire.BotRun) layout.Dimensions {
	th := e.Theme
	o.stop.Kind, o.stop.Small, o.stop.Icon, o.stop.Label = kit.PlaqueTonal, true, look.Icon.Stop, i18n.T("Stop")
	o.openChat.Kind, o.openChat.Small, o.openChat.Icon, o.openChat.Label = kit.PlaqueLine, true, look.Icon.Ask, i18n.T("Open chat")
	if o.stop.Clicked(gtx) {
		stopRun(e, r)
	}
	if o.openChat.Clicked(gtx) && r.Chat != "" {
		e.Attach(r.Chat, nil)
		e.Navigate(protocol.TabAgent, r.Chat)
	}
	return card(gtx, th, gtx.Dp(th.Sp.S4), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return look.Working{}.Layout(gtx, th.Theme)
			}),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, i18n.Tf("Working on «%s»", scheduleTitle(snap, r)))),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("step %d · started %s · %s tokens so far", max(1, r.Turns), look.Ago(gtx.Now, r.Started), teamsui.Tokens(r.Tokens)))),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.stop.Layout(gtx, th.Theme) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.openChat.Layout(gtx, th.Theme) }),
		)
	})
}

// layoutDream is the dream the bot manages: its statement and its phase.
func (o *overview) layoutDream(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	o.dream.Kind, o.dream.Small, o.dream.Label = kit.PlaqueLine, true, i18n.T("Open the dream")
	if o.dream.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotWork, Task: task.ID})
	}
	return card(gtx, th, gtx.Dp(th.Sp.S4), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return section(gtx, th, i18n.T("Dream"), phaseWord(task.Dream.Phase))
					}),
					vgap(th, th.Sp.S1),
					layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, task.Dream.Statement)),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.dream.Layout(gtx, th.Theme) }),
		)
	})
}

// layoutFacts are the next runs in words beside this month's tokens.
func (o *overview) layoutFacts(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	gap := gtx.Dp(th.Sp.S3)
	width := (gtx.Constraints.Max.X - gap) / 2
	next := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Next"), "") }), vgap(th, th.Sp.S2)}
		if bot.Paused {
			children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, i18n.T("Paused: nothing runs until you resume it."))))
		}
		shown := 0
		for _, at := range bot.Next {
			if shown == 3 {
				break
			}
			title := ""
			// the schedule that fires then: its next run, or a later fire of its cron
			for _, sch := range bot.Schedules {
				if sch.NextRun != nil && sch.NextRun.Equal(at) {
					title = sch.Title
					break
				}
				if parsed, err := cron.Parse(sch.When.Cron); err == nil && sch.Enabled && sch.When.Kind == wire.BotWhenCron && parsed.Next(at.Add(-time.Second)).Equal(at) {
					title = sch.Title
				}
			}
			shown++
			children = append(children,
				layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg, capital(look.When(gtx.Now, at)))),
				layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, title)),
				vgap(th, th.Sp.S1),
			)
		}
		if shown == 0 && !bot.Paused {
			children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, i18n.T("No schedule is on. It runs when you ask it."))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	month := func(gtx layout.Context) layout.Dimensions {
		spend := bot.Spend
		limit, used, warn := spend.Cap, spend.Tokens, spend.WarnPercent
		if spend.Month == "" {
			limit, used, warn = bot.Budget.MonthTokens, bot.MonthTokens, wire.BotWarnPercent
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("This month"), "") }),
			vgap(th, th.Sp.S2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(kit.RawText(th.Theme, th.T.Name, th.R.Fg, teamsui.Tokens(used))),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, limitWords(limit))),
				)
			}),
			vgap(th, th.Sp.S2),
		}
		if limit > 0 {
			children = append(children,
				layout.Rigid(teamsui.MonthMeter(th, used, limit, warn)),
				vgap(th, th.Sp.S1),
				layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("Warns at %d%%. A bot at its limit pauses itself.", warn))),
			)
		} else {
			children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("No monthly limit. Set one under Settings, Limits."))))
		}
		// where the month went: the schedules and the tasks that used most
		spent := func(title string, list []wire.BotNamedSpend) {
			if len(list) == 0 {
				return
			}
			children = append(children, vgap(th, th.Sp.S3), layout.Rigid(kit.RawText(th.Theme, th.T.Group, th.R.Fg3, strings.ToUpper(title))))
			for _, n := range list[:min(len(list), 3)] {
				n := n
				children = append(children, vgap(th, th.Sp.S1), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg, n.Name)),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, runsWord(n.Runs))),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(kit.RawText(th.Theme, th.T.Detail, th.R.Fg2, teamsui.Tokens(n.Tokens))),
					)
				}))
			}
		}
		spent(i18n.T("By schedule"), spend.Schedules)
		spent(i18n.T("By task"), spend.Tasks)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	pad := gtx.Dp(th.Sp.S4)
	left, leftDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return card(gtx, th, pad, next)
	})
	right, rightDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return card(gtx, th, pad, month)
	})
	height := max(leftDims.Size.Y, rightDims.Size.Y)
	// the shorter card stands as tall as the other, drawn again at that height
	if leftDims.Size.Y < height {
		left, _ = measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X, gtx.Constraints.Min.Y = width, height
			return card(gtx, th, pad, next)
		})
	}
	if rightDims.Size.Y < height {
		right, _ = measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X, gtx.Constraints.Min.Y = width, height
			return card(gtx, th, pad, month)
		})
	}
	place(gtx, image.Point{}, left)
	place(gtx, image.Pt(width+gap, 0), right)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

// layoutRecent are the bot's last runs, with the way to all of them.
func (o *overview) layoutRecent(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	if o.allRuns.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabRuns, Bot: bot.ID})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.RawText(th.Theme, th.T.Title, th.R.Fg, i18n.T("Recent runs"))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return o.allRuns.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(look.IconWidget(look.Icon.Forward, 14, th.R.Fg2)),
							layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
							layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("All runs"))),
						)
					})
				}),
			)
		}),
		vgap(th, th.Sp.S2),
	}
	if len(bot.Runs) == 0 {
		children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No run yet."))))
	}
	for index, r := range bot.Runs[:min(len(bot.Runs), 3)] {
		r := r
		if index > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				look.FillRect(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, max(1, gtx.Dp(1))), th.R.Line())
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))}
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return o.layoutRunRow(gtx, e, snap, r)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutRunRow is one run in a line: when, what, and its result.
func (o *overview) layoutRunRow(gtx layout.Context, e *env.Env, snap snapOf, r wire.BotRun) layout.Dimensions {
	th := e.Theme
	rw := o.runRows.get(r.ID)
	if rw.click.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabRuns, Bot: r.Bot, Run: r.ID})
	}
	width := gtx.Constraints.Max.X
	height := gtx.Dp(36)
	return rw.layout(gtx, th, scheduleTitle(snap, r), false, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(th.Sp.S2)
		when, whenDims := measure(gtx, kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, dayClock(gtx.Now, r.Started)))
		place(gtx, image.Pt(pad, (height-whenDims.Size.Y)/2), when)
		word, tone, glyph := runWord(r)
		result, resultDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return resultWord(gtx, th, word, tone, glyph) })
		place(gtx, image.Pt(width-pad-resultDims.Size.X, (height-resultDims.Size.Y)/2), result)
		what, whatDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-gtx.Dp(180)-resultDims.Size.X)
			return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, scheduleTitle(snap, r))
		})
		place(gtx, image.Pt(gtx.Dp(150), (height-whatDims.Size.Y)/2), what)
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// limitWords says a monthly limit after the tokens used.
func limitWords(limit int64) string {
	if limit <= 0 {
		return i18n.T("tokens, no limit")
	}
	return i18n.Tf("of %s tokens", teamsui.Tokens(limit))
}

// capital starts a phrase with a capital.
func capital(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

// layoutSteps are what the bot lacks to work, each a line with the one
// action that gives it.
func (o *overview) layoutSteps(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	if o.steps == nil {
		o.steps = map[string]*kit.Plaque{}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Next steps"), "") }),
	}
	for i, step := range bot.Steps {
		step := step
		action := o.steps[step.Key]
		if action == nil {
			action = &kit.Plaque{}
			o.steps[step.Key] = action
		}
		action.Kind, action.Small, action.Label = kit.PlaqueQuiet, true, step.Action
		if i == 0 {
			action.Kind = kit.PlaqueTonal
		}
		if action.Clicked(gtx) {
			o.doStep(e, bot, step)
		}
		children = append(children, vgap(th, th.Sp.S2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg, step.Line)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return action.Layout(gtx, th.Theme) }),
			)
		}))
	}
	return card(gtx, th, gtx.Dp(th.Sp.S4), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// doStep takes a next step's action: a change that needs the reader's
// choice opens where it is made; resume and a first run happen at once.
func (o *overview) doStep(e *env.Env, bot wire.BotDetail, step wire.BotStep) {
	switch step.Kind {
	case wire.BotStepPaused:
		togglePause(e, bot.Bot)
	case wire.BotStepFirst:
		runBrief(e, bot.Bot, "")
	case wire.BotStepSchedule:
		open(e, env.BotsPlace{Tab: env.TabSchedules, Draft: env.DraftSchedule, Bot: bot.ID})
	default:
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotSettings})
	}
}

func runsWord(n int) string {
	if n == 1 {
		return i18n.T("1 run")
	}
	return i18n.Tf("%d runs", n)
}
