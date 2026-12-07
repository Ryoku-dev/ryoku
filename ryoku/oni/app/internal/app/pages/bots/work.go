package bots

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/wire"
)

// the order the board stands its tasks in
var taskOrder = []string{
	wire.BotTaskNeedsYou, wire.BotTaskWorking, wire.BotTaskWaiting, wire.BotTaskReady,
	wire.BotTaskBlocked, wire.BotTaskStopped, wire.BotTaskDone,
}

// dream phases in the order a dream moves through them
var dreamPhases = []string{
	wire.BotDreamInterviewing, wire.BotDreamDesigning, wire.BotDreamPlanning, wire.BotDreamBuilding,
	wire.BotDreamTesting, wire.BotDreamPresenting, wire.BotDreamDone,
}

// phaseWord is a dream's phase as a word.
func phaseWord(phase string) string {
	switch phase {
	case wire.BotDreamInterviewing:
		return i18n.T("Interviewing")
	case wire.BotDreamDesigning:
		return i18n.T("Designing")
	case wire.BotDreamPlanning:
		return i18n.T("Planning")
	case wire.BotDreamBuilding:
		return i18n.T("Building")
	case wire.BotDreamTesting:
		return i18n.T("Testing")
	case wire.BotDreamPresenting:
		return i18n.T("Presenting")
	case wire.BotDreamDone:
		return i18n.T("Done")
	}
	return phase
}

// originWord says where a task came from.
func originWord(origin string) string {
	switch origin {
	case wire.BotOriginYou:
		return i18n.T("from you")
	case wire.BotOriginSchedule:
		return i18n.T("from a schedule")
	case wire.BotOriginBot:
		return i18n.T("its own")
	case wire.BotOriginHelper:
		return i18n.T("handed over")
	case wire.BotOriginTrigger:
		return i18n.T("from an event")
	case wire.BotOriginDream:
		return i18n.T("for a dream")
	}
	return origin
}

// work is a bot's tasks: a field that gives it one, the board, a task's own
// page, and the bot's runs under the board.
type work struct {
	scroll look.Scroller
	add    kit.TextField
	rows   rows

	back  kit.Click
	note  kit.TextField
	retry kit.Plaque
	stop  kit.Plaque
	done  kit.Plaque

	accept, notes, resume kit.Plaque
	notesField            kit.TextField

	runRows rows
	// clear takes the finished tasks away
	clear kit.Plaque
}

func (w *work) layout(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	if s.place.Task != "" {
		for _, task := range bot.Tasks {
			if task.ID == s.place.Task {
				return w.layoutTask(gtx, e, s, bot, task)
			}
		}
	}
	th := e.Theme
	pad := gutter(gtx, th)
	var blocks []layout.Widget
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutAdd(gtx, e, bot) })
	var dreams []wire.BotTask
	groups := map[string][]wire.BotTask{}
	for _, task := range bot.Tasks {
		if task.Kind == "dream" {
			dreams = append(dreams, task)
			continue
		}
		groups[task.Status] = append(groups[task.Status], task)
	}
	for _, task := range dreams {
		task := task
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutDreamRow(gtx, e, bot, task) })
	}
	finished := len(groups[wire.BotTaskDone]) + len(groups[wire.BotTaskStopped])
	w.clear.Kind, w.clear.Small, w.clear.Label = kit.PlaqueQuiet, true, i18n.T("Clear finished")
	if w.clear.Clicked(gtx) && finished > 0 && !w.clear.Busy {
		w.clear.Busy = true
		var result wire.BotTaskClearResult
		call(e, wire.OpBotTaskClear, wire.IDArgs{ID: bot.ID}, &result, func(err error) {
			w.clear.Busy = false
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(i18n.Tf("Cleared %d finished tasks.", result.Removed))
		})
	}
	clearShown := false
	for _, status := range taskOrder {
		list := groups[status]
		if len(list) == 0 {
			continue
		}
		word, tone := taskWord(status)
		// the first finished group carries the action that clears them all
		withClear := !clearShown && (status == wire.BotTaskDone || status == wire.BotTaskStopped)
		clearShown = clearShown || withClear
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ink := th.R.Fg3
				if toneInk, ok := look.ToneInk(th, tone); ok {
					ink = toneInk
				}
				head := kit.RawText(th.Theme, th.T.Group, ink, strings.ToUpper(word))
				if !withClear {
					return head(gtx)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, head),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.clear.Layout(gtx, th.Theme) }),
				)
			})
		})
		for _, task := range list {
			task := task
			blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutTaskRow(gtx, e, bot, task) })
		}
	}
	if len(bot.Tasks) == 0 {
		blocks = append(blocks, kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No task yet. Give it one above; it starts on it at once.")))
	}
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.RawText(th.Theme, th.T.Title, th.R.Fg, i18n.T("Runs"))),
				vgap(th, th.Sp.S2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.layoutRuns(gtx, e, bot) }),
			)
		})
	})
	gtx.Constraints.Min = gtx.Constraints.Max
	return w.scroll.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
		top := th.Sp.S1
		if index == 0 {
			top = th.Sp.S4
		}
		return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: top}.Layout(gtx, blocks[index])
	})
}

// layoutAdd is the field that gives the bot a task: Enter gives it.
func (w *work) layoutAdd(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	w.add.SingleLine, w.add.Submit = true, true
	w.add.Placeholder = i18n.Tf("Give %s a task…", bot.Name)
	for {
		ev, ok := w.add.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			title := strings.TrimSpace(w.add.Text())
			if title == "" {
				continue
			}
			w.add.SetText("")
			call(e, wire.OpBotTaskAdd, wire.BotTaskAddArgs{ID: bot.ID, Title: title}, new(wire.BotTask), func(err error) {
				if err != nil {
					e.Report(err)
					return
				}
				e.Notify(i18n.Tf("%s has the task.", bot.Name))
			})
		}
	}
	return w.add.Layout(gtx, th.Theme)
}

// layoutTaskRow is one task: its title, where it came from and its status.
func (w *work) layoutTaskRow(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	r := w.rows.get(task.ID)
	if r.click.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotWork, Task: task.ID})
	}
	width, height := gtx.Constraints.Max.X, gtx.Dp(48)
	return r.layout(gtx, th, task.Title, false, func(gtx layout.Context) layout.Dimensions {
		pad := gtx.Dp(th.Sp.S2)
		word, tone := taskWord(task.Status)
		stateCall, stateDims := measure(gtx, look.StateWord(th, tone, th.T.Caption, th.R.Fg2, word))
		place(gtx, image.Pt(width-pad-stateDims.Size.X, (height-stateDims.Size.Y)/2), stateCall)
		room := max(0, width-2*pad-stateDims.Size.X-gtx.Dp(th.Sp.S3))
		line := originWord(task.Origin) + " · " + look.Ago(gtx.Now, task.Updated)
		if task.Waiting != nil {
			line = i18n.Tf("waits on %s; %s wakes it", task.Waiting.On, task.Waiting.Wakes)
		} else if task.Question != nil && task.Status == wire.BotTaskNeedsYou {
			line = task.Question.Ask
		}
		title, titleDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, task.Title)
		})
		fact, factDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = room
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, line)
		})
		y := (height - titleDims.Size.Y - factDims.Size.Y) / 2
		place(gtx, image.Pt(pad, y), title)
		place(gtx, image.Pt(pad, y+titleDims.Size.Y), fact)
		return layout.Dimensions{Size: image.Pt(width, height)}
	})
}

// layoutDreamRow is a dream on the board: its statement and its phase.
func (w *work) layoutDreamRow(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	r := w.rows.get("dream:" + task.ID)
	if r.click.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotWork, Task: task.ID})
	}
	return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return r.layout(gtx, th, task.Dream.Statement, false, func(gtx layout.Context) layout.Dimensions {
			return card(gtx, th, gtx.Dp(th.Sp.S4), func(gtx layout.Context) layout.Dimensions {
				phase := phaseWord(task.Dream.Phase)
				if task.Dream.Done != nil {
					phase = i18n.T("Accepted")
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(look.Icon.Dreams, 20, th.R.Fg2)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, task.Dream.Statement)),
							layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("Dream · %d helpers hired · round %d", len(task.Dream.Hires), max(1, task.Dream.Rounds)))),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return look.Tag(gtx, th, palette.Becoming, look.Icon.Dreams, phase)
					}),
				)
			})
		})
	})
}

// layoutRuns are the bot's runs, the ledger's rows for it alone.
func (w *work) layoutRuns(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	snap := snapshot(e)
	var children []layout.FlexChild
	for _, r := range snap.Runs {
		if r.Bot != bot.ID {
			continue
		}
		r := r
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layoutLedgerRow(gtx, e, &w.runRows, snap, r, false, func() {
				open(e, env.BotsPlace{Tab: env.TabRuns, Bot: r.Bot, Run: r.ID})
			})
		}))
	}
	if len(children) == 0 {
		children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No run yet."))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutTask is a task's own page: what it is, what done means, what it
// asks or waits on, its notes and runs, and Retry with a note.
func (w *work) layoutTask(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	pad := gutter(gtx, th)
	if w.back.Clicked(gtx) {
		open(e, env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotWork})
	}
	var blocks []layout.Widget
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		return w.back.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(look.IconWidget(look.Icon.Back, 14, th.R.Fg2)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("All tasks"))),
			)
		})
	})
	word, tone := taskWord(task.Status)
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.Text(th.Theme, th.T.Section, th.R.Fg, task.Title)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.Tag(gtx, th, tone, nil, word) }),
		)
	})
	blocks = append(blocks, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.Tf("%s · made %s · version %d", capital(originWord(task.Origin)), look.Ago(gtx.Now, task.Created), task.Version)))
	if task.Kind == "dream" && task.Dream != nil {
		blocks = append(blocks, w.dreamBlocks(e, bot, task)...)
	} else {
		if task.DoneMeans != "" {
			blocks = append(blocks, labelled(th, i18n.T("Done means"), task.DoneMeans))
		}
		if task.Brief != "" {
			blocks = append(blocks, labelled(th, i18n.T("Brief"), task.Brief))
		}
	}
	if q := task.Question; q != nil {
		answer := i18n.Tf("Options: %s", strings.Join(q.Options, " · "))
		if q.Answer != "" {
			answer = i18n.Tf("You answered: %s", q.Answer)
		}
		blocks = append(blocks, labelled(th, i18n.T("It asked"), q.Ask+"\n"+answer))
	}
	if task.Waiting != nil {
		blocks = append(blocks, labelled(th, i18n.T("Waiting"), i18n.Tf("On %s. %s wakes it.", task.Waiting.On, capital(task.Waiting.Wakes))))
	}
	if task.Parent != "" {
		blocks = append(blocks, labelled(th, i18n.T("Handed over by"), i18n.Tf("%s, %d hops from where it began", botName(snapshot(e), strings.SplitN(task.Parent, "/", 2)[0]), task.Hops)))
	}
	if len(task.Notes) > 0 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Activity"), "") }), vgap(th, th.Sp.S2)}
			for _, note := range task.Notes {
				note := note
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(120)
							return kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, dayClock(gtx.Now, note.Time))(gtx)
						}),
						layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg, note.By+": "+note.Text)),
					)
				}), vgap(th, th.Sp.S1))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if len(task.Runs) > 0 {
		snap := snapshot(e)
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Its runs"), "") }), vgap(th, th.Sp.S1)}
			for _, r := range snap.Runs {
				if r.Bot != bot.ID || !containsString(task.Runs, r.ID) {
					continue
				}
				r := r
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutLedgerRow(gtx, e, &w.runRows, snap, r, false, func() {
						open(e, env.BotsPlace{Tab: env.TabRuns, Bot: r.Bot, Run: r.ID})
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if task.Kind != "dream" {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutTaskActions(gtx, e, bot, task) })
	}
	gtx.Constraints.Min = gtx.Constraints.Max
	return w.scroll.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
		top := th.Sp.S3
		if index == 0 {
			top = th.Sp.S4
		}
		return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
			return blocks[index](gtx)
		})
	})
}

// layoutTaskActions are what the reader may do with a task: retry it with
// a note, stop it, or call it done.
func (w *work) layoutTaskActions(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	set := func(status, note, line string) {
		args := wire.BotTaskSetArgs{ID: bot.ID, Task: task.ID, Version: task.Version, Status: &status, Note: note}
		call(e, wire.OpBotTaskSet, args, new(wire.BotTask), func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(line)
		})
	}
	w.note.SingleLine, w.note.Label, w.note.Placeholder = true, i18n.T("Retry with a note"), i18n.T("What it should do differently")
	w.retry.Kind, w.retry.Icon, w.retry.Label = kit.PlaqueGold, look.Icon.Retry, i18n.T("Retry")
	w.stop.Kind, w.stop.Label = kit.PlaqueLine, i18n.T("Stop it")
	w.done.Kind, w.done.Label = kit.PlaqueQuiet, i18n.T("Mark done")
	if w.retry.Clicked(gtx) {
		note := strings.TrimSpace(w.note.Text())
		w.note.SetText("")
		set(wire.BotTaskReady, note, i18n.Tf("%s tries «%s» again.", bot.Name, task.Title))
	}
	if w.stop.Clicked(gtx) {
		set(wire.BotTaskStopped, "", i18n.Tf("Stopped «%s».", task.Title))
	}
	if w.done.Clicked(gtx) {
		set(wire.BotTaskDone, "", i18n.Tf("«%s» is done.", task.Title))
	}
	live := task.Status == wire.BotTaskWorking || task.Status == wire.BotTaskReady || task.Status == wire.BotTaskWaiting
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.End}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return w.note.Layout(gtx, th.Theme) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.retry.Layout(gtx, th.Theme) }),
			)
		}),
		vgap(th, th.Sp.S3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !live {
						gtx = gtx.Disabled()
					}
					return w.stop.Layout(gtx, th.Theme)
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if task.Status == wire.BotTaskDone {
						gtx = gtx.Disabled()
					}
					return w.done.Layout(gtx, th.Theme)
				}),
			)
		}),
	)
}

// dreamBlocks are a dream's own page: its phases, its statement and folder,
// the helpers its manager hired, and what it presents, which the reader
// accepts or sends back with notes.
func (w *work) dreamBlocks(e *env.Env, bot wire.BotDetail, task wire.BotTask) []layout.Widget {
	th := e.Theme
	d := *task.Dream
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return layoutPhases(gtx, th, d) },
		func(gtx layout.Context) layout.Dimensions {
			text := d.Statement
			if d.Brief != "" {
				text += "\n\n" + d.Brief
			}
			return labelled(th, i18n.T("The dream"), text)(gtx)
		},
	}
	if d.Summary != "" {
		blocks = append(blocks, labelled(th, i18n.T("Where it stands"), d.Summary))
	}
	blocks = append(blocks, labelled(th, i18n.T("Its folder"), paths.Short(d.Folder)+"\n"+i18n.T("The manager and its hires change files here and nowhere else they were not given.")))
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return section(gtx, th, i18n.T("Helpers it hired"), i18n.T("inside the dream's folder and budget, without asking you"))
		}), vgap(th, th.Sp.S2)}
		if len(d.Hires) == 0 {
			children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("None yet."))))
		}
		for _, h := range d.Hires {
			h := h
			state := i18n.Tf("hired %s", look.Ago(gtx.Now, h.Hired))
			if h.Released != nil {
				state = i18n.Tf("released %s", look.Ago(gtx.Now, *h.Released))
			}
			name := h.Name
			if h.Title != "" {
				name += " · " + h.Title
			}
			if h.New {
				name += " · " + i18n.T("made for the dream")
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{}.Layout(gtx,
							layout.Flexed(1, kit.Text(th.Theme, th.T.Row, th.R.Fg, name)),
							layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, state)),
						)
					}),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg2, h.Why)),
					vgap(th, th.Sp.S2),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	if p := d.Presentation; p != nil {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutPresentation(gtx, e, bot, task, *p) })
	} else if d.Done == nil {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return w.layoutResume(gtx, e, bot, task) })
	}
	return blocks
}

// layoutPhases is the dream's way from the interview to the hand-over, the
// phase it is in lit.
func layoutPhases(gtx layout.Context, th *look.Theme, d wire.BotDream) layout.Dimensions {
	at := -1
	for index, phase := range dreamPhases {
		if phase == d.Phase {
			at = index
		}
	}
	if d.Done != nil {
		at = len(dreamPhases) - 1
	}
	var children []layout.FlexChild
	for index, phase := range dreamPhases {
		index, phase := index, phase
		if index > 0 {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := th.R.Line()
				if index <= at {
					ink = th.R.GoldInk
				}
				h := max(1, gtx.Dp(2))
				y := gtx.Dp(10)
				look.FillRect(gtx, image.Rect(gtx.Dp(4), y, gtx.Constraints.Max.X-gtx.Dp(4), y+h), ink)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(20))}
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ink, style := th.R.Fg3, th.T.Caption
			if index == at {
				ink, style = th.R.GoldInk, th.T.Label
			} else if index < at {
				ink = th.R.Fg2
			}
			return kit.RawText(th.Theme, style, ink, phaseWord(phase))(gtx)
		}))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// layoutPresentation is what the manager hands over: the reader accepts it
// or sends it back with notes.
func (w *work) layoutPresentation(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask, p wire.BotPresentation) layout.Dimensions {
	th := e.Theme
	answer := func(verdict, note, line string) {
		args := wire.BotDreamAnswerArgs{ID: bot.ID, Task: task.ID, Verdict: verdict, Note: note}
		call(e, wire.OpBotDreamAnswer, args, nil, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(line)
		})
	}
	w.accept.Kind, w.accept.Label = kit.PlaqueGold, i18n.T("Accept")
	w.notes.Kind, w.notes.Label = kit.PlaqueLine, i18n.T("Send notes")
	w.notesField.Label, w.notesField.Placeholder = i18n.T("Notes"), i18n.T("What to change before you accept it")
	decided := p.Verdict != ""
	if w.accept.Clicked(gtx) && !decided {
		answer(wire.BotDreamAccepted, "", i18n.T("Accepted. The dream is done and its hires are released."))
	}
	if w.notes.Clicked(gtx) && !decided {
		note := strings.TrimSpace(w.notesField.Text())
		if note == "" {
			e.Notify(i18n.T("Say what to change first."))
		} else {
			w.notesField.SetText("")
			answer(wire.BotDreamNotes, note, i18n.T("Sent back with your notes; the manager goes on."))
		}
	}
	return card(gtx, th, gtx.Dp(th.Sp.S4), func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return section(gtx, th, i18n.T("Presented"), look.Ago(gtx.Now, p.At))
			}),
			vgap(th, th.Sp.S2),
			layout.Rigid(kit.Text(th.Theme, th.T.Title, th.R.Fg, p.Title)),
			vgap(th, th.Sp.S2),
			layout.Rigid(kit.Text(th.Theme, th.T.Body, th.R.Fg, p.Body)),
		}
		if p.Tests != "" {
			children = append(children, vgap(th, th.Sp.S3), layout.Rigid(labelled(th, i18n.T("How it was tested"), p.Tests)))
		}
		if len(p.Files) > 0 {
			children = append(children, vgap(th, th.Sp.S3), layout.Rigid(labelled(th, i18n.T("Files"), strings.Join(shortPaths(p.Files), "\n"))))
		}
		if len(p.Sources) > 0 {
			children = append(children, vgap(th, th.Sp.S3), layout.Rigid(labelled(th, i18n.T("Sources"), strings.Join(p.Sources, "\n"))))
		}
		children = append(children, vgap(th, th.Sp.S4))
		if decided {
			verdict := i18n.T("You accepted it.")
			if p.Verdict == wire.BotDreamNotes {
				verdict = i18n.Tf("You sent notes: %s", p.Note)
			}
			children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg2, verdict)))
		} else {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.End}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return w.notesField.Layout(gtx, th.Theme) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.notes.Layout(gtx, th.Theme) }),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.accept.Layout(gtx, th.Theme) }),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// layoutResume starts the manager again on a dream whose run ended.
func (w *work) layoutResume(gtx layout.Context, e *env.Env, bot wire.BotDetail, task wire.BotTask) layout.Dimensions {
	th := e.Theme
	for _, r := range snapshot(e).Runs {
		if r.Bot == bot.ID && r.Task == task.ID && (r.Status == wire.BotRunRunning || r.Status == wire.BotRunParked) {
			return kit.Text(th.Theme, th.T.Detail, th.R.Fg2, i18n.T("The manager is at work; it presents when there is something to look at."))(gtx)
		}
	}
	w.resume.Kind, w.resume.Icon, w.resume.Label = kit.PlaqueTonal, look.Icon.Play, i18n.T("Go on with the dream")
	if w.resume.Clicked(gtx) {
		call(e, wire.OpBotDreamResume, wire.BotTaskRef{ID: bot.ID, Task: task.ID}, nil, func(err error) {
			if err != nil {
				e.Report(err)
				return
			}
			e.Notify(i18n.T("The manager is back on the dream."))
		})
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg2, i18n.T("Its last run ended before it presented."))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return w.resume.Layout(gtx, th.Theme) }),
	)
}

// labelled is a small head over a paragraph.
func labelled(th *look.Theme, title, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, title, "") }),
			vgap(th, th.Sp.S1),
			layout.Rigid(look.Paragraph(th, th.T.Detail, th.R.Fg, text)),
		)
	}
}

func shortPaths(list []string) []string {
	out := make([]string, len(list))
	for index, path := range list {
		out[index] = paths.Short(path)
	}
	return out
}

func containsString(list []string, value string) bool {
	for _, each := range list {
		if each == value {
			return true
		}
	}
	return false
}
