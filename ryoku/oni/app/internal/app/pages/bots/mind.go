package bots

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// upkeepTitle names the schedule that tidies a bot's memory each night; the
// Mind tab's switch makes, switches and finds it by this title.
const upkeepTitle = "Tidy its memory each night"

// mind is a bot's SOUL.md, its MEMORY.md one fact a line with the changes
// that can be undone, and its skills.
type mind struct {
	scroll look.Scroller

	soul     look.MultiLine
	soulOf   string
	soulSave kit.Plaque

	remember kit.TextField
	forget   map[string]*kit.Click
	undo     map[string]*kit.Plaque
	history  kit.Click
	all      bool
	upkeep   kit.Toggle

	skills    wire.BotSkillListResult
	skillsFor string
	skillsAt  time.Time
	switches  map[string]*kit.Toggle
	drops     map[string]*kit.Click
	addSkill  kit.Click
}

func (m *mind) layout(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	pad := gutter(gtx, th)
	m.readSkills(e, bot)
	if m.soulOf != bot.ID {
		m.soulOf = bot.ID
		m.soul.SetText(bot.Soul)
	}
	gtx.Constraints.Min = gtx.Constraints.Max
	return m.scroll.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Left: unitOf(pad, gtx), Right: unitOf(pad, gtx), Top: th.Sp.S4, Bottom: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			left := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.layoutSoul(gtx, e, bot) }),
					vgap(th, th.Sp.S5),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.layoutSkills(gtx, e, s, bot) }),
				)
			}
			right := func(gtx layout.Context) layout.Dimensions { return m.layoutMemory(gtx, e, s, bot) }
			return twoColumns(gtx, th, left, right)
		})
	})
}

// layoutSoul is SOUL.md: who the bot is and how it talks.
func (m *mind) layoutSoul(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	m.soul.Lines, m.soul.MaxLines = 7, 14
	m.soul.Placeholder = i18n.T("Who it is, what it does and how it talks.")
	m.soulSave.Kind, m.soulSave.Small, m.soulSave.Label = kit.PlaqueGold, true, i18n.T("Save")
	changed := m.soul.Text() != bot.Soul
	if m.soulSave.Clicked(gtx) && changed {
		soul := m.soul.Text()
		update(e, wire.BotUpdateArgs{ID: bot.ID, Soul: &soul})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return section(gtx, th, i18n.T("Soul"), i18n.T("who it is and how it talks"))
		}),
		vgap(th, th.Sp.S2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.soul.Layout(gtx, th) }),
		vgap(th, th.Sp.S1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("The first paragraph is what the bot list shows."))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !changed {
						return layout.Dimensions{}
					}
					return m.soulSave.Layout(gtx, th.Theme)
				}),
			)
		}),
	)
}

// facts are a memory's lines: the date as MM-DD and the words.
type fact struct{ date, text string }

func factsOf(memory string) []fact {
	var out []fact
	for _, line := range strings.Split(memory, "\n") {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		date := ""
		if len(t) >= 11 && t[4] == '-' && t[7] == '-' && t[10] == ' ' {
			if _, err := time.Parse("2006-01-02", t[:10]); err == nil {
				date, t = t[5:10], strings.TrimSpace(t[11:])
			}
		}
		out = append(out, fact{date: date, text: t})
	}
	return out
}

// layoutMemory is MEMORY.md one fact a line with its remove, the field
// that remembers something new, the last change with its Undo, and the
// switch that tidies it each night.
func (m *mind) layoutMemory(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	m.remember.SingleLine, m.remember.Submit, m.remember.Placeholder = true, true, i18n.T("Remember something new")
	for {
		ev, ok := m.remember.Editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			text := strings.TrimSpace(m.remember.Text())
			if text == "" {
				continue
			}
			m.remember.SetText("")
			call(e, wire.OpBotMemoryAdd, wire.BotMemoryArgs{ID: bot.ID, Text: text}, new(wire.BotMemoryResult), nil)
		}
	}
	if m.forget == nil {
		m.forget, m.undo = map[string]*kit.Click{}, map[string]*kit.Plaque{}
	}
	facts := factsOf(bot.Memory)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return section(gtx, th, i18n.T("Memory"), i18n.T("one fact a line, newest first"))
		}),
		vgap(th, th.Sp.S2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.remember.Layout(gtx, th.Theme) }),
		vgap(th, th.Sp.S2),
	}
	if len(facts) == 0 {
		children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("Nothing yet. It keeps what it learns here, and you can too."))))
	}
	for _, f := range facts {
		f := f
		click := m.forget[f.text]
		if click == nil {
			click = &kit.Click{}
			m.forget[f.text] = click
		}
		if click.Clicked(gtx) {
			call(e, wire.OpBotMemoryForget, wire.BotMemoryArgs{ID: bot.ID, Text: f.text}, new(wire.BotMemoryResult), nil)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(40)
						return kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, f.date)(gtx)
					}),
					layout.Flexed(1, kit.Text(th.Theme, th.T.Detail, th.R.Fg, f.text)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(2).Layout(gtx, look.IconWidget(look.Icon.Close, 14, th.R.Fg2))
						})
					}),
				)
			})
		}))
	}
	var undoable []wire.BotMemoryLog
	for _, entry := range bot.History {
		if entry.Undo && entry.Undone == nil {
			undoable = append(undoable, entry)
		}
	}
	if len(undoable) > 0 {
		shown := undoable[:1]
		if m.all {
			shown = undoable
		}
		children = append(children, vgap(th, th.Sp.S3))
		for _, entry := range shown {
			entry := entry
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return m.layoutChange(gtx, e, bot, entry)
				})
			}))
		}
		if len(undoable) > 1 {
			if m.history.Clicked(gtx) {
				m.all = !m.all
			}
			word := i18n.Tf("Every change that can be undone (%d)", len(undoable))
			if m.all {
				word = i18n.T("Only the last change")
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return m.history.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, word))
			}))
		}
	}
	children = append(children, vgap(th, th.Sp.S3), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.layoutUpkeep(gtx, e, bot) }))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutChange is one change of the memory, said in words, with Undo.
func (m *mind) layoutChange(gtx layout.Context, e *env.Env, bot wire.BotDetail, entry wire.BotMemoryLog) layout.Dimensions {
	th := e.Theme
	undo := m.undo[entry.ID]
	if undo == nil {
		undo = &kit.Plaque{}
		m.undo[entry.ID] = undo
	}
	undo.Kind, undo.Small, undo.Label = kit.PlaqueLine, true, i18n.T("Undo")
	if undo.Clicked(gtx) {
		call(e, wire.OpBotMemoryUndo, wire.BotMemoryUndoArgs{ID: bot.ID, Entry: entry.ID}, new(wire.BotMemoryResult), nil)
	}
	what := i18n.Tf("Added: %s", entry.Line)
	if entry.Kind == "forgot" {
		what = i18n.Tf("Forgot: %s", entry.Line)
	} else if entry.Kind == "restored" {
		what = i18n.Tf("Put back: %s", entry.Line)
	}
	who := i18n.T("by you")
	switch entry.By {
	case "bot":
		who = i18n.T("by the bot")
	case "oni":
		who = i18n.T("by Oni")
	}
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S3)
	button, buttonDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return undo.Layout(gtx, th.Theme) })
	text, textDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-3*pad-gtx.Dp(26)-buttonDims.Size.X)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, what)
			}),
			layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, who+", "+look.Ago(gtx.Now, entry.Time))),
		)
	})
	height := max(textDims.Size.Y, buttonDims.Size.Y) + 2*gtx.Dp(th.Sp.S2)
	kit.Fill(gtx, th.Theme, image.Rect(0, 0, width, height), gtx.Dp(th.Cut.Small), th.R.MineralField(palette.Attention))
	look.PlaceIcon(gtx, look.Icon.Undo, image.Pt(pad, (height-gtx.Dp(16))/2), 16, th.R.Stone(palette.Attention))
	place(gtx, image.Pt(pad+gtx.Dp(26), (height-textDims.Size.Y)/2), text)
	place(gtx, image.Pt(width-pad-buttonDims.Size.X, (height-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// layoutUpkeep is the switch for the nightly schedule that tidies the
// memory: one run without tools, whose changes each have an Undo.
func (m *mind) layoutUpkeep(gtx layout.Context, e *env.Env, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	var upkeep *wire.BotSchedule
	for index := range bot.Schedules {
		if bot.Schedules[index].Title == upkeepTitle {
			upkeep = &bot.Schedules[index]
		}
	}
	if m.upkeep.Changed() {
		switch {
		case upkeep != nil:
			next := *upkeep
			next.Enabled = m.upkeep.Value
			call(e, wire.OpBotScheduleUpdate, wire.BotSchedulePutArgs{ID: bot.ID, Schedule: next}, new(wire.BotSchedule), nil)
		case m.upkeep.Value:
			sch := wire.BotSchedule{
				Title:   upkeepTitle,
				Brief:   "Read MEMORY.md. Merge facts that say the same thing, forget ones that are no longer true, and keep each to one line. Change nothing else.",
				When:    wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 3 * * *"},
				Enabled: true, Missed: wire.BotMissedOnce, GraceMinutes: 120, Overlap: wire.BotOverlapSkip,
				RunsIn: wire.BotRunsInNew, Report: wire.BotReportFiles,
			}
			call(e, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: bot.ID, Schedule: sch}, new(wire.BotSchedule), nil)
		}
	} else {
		m.upkeep.Value = upkeep != nil && upkeep.Enabled
	}
	state := i18n.T("Off. A tool-free run with an Undo.")
	if m.upkeep.Value {
		state = i18n.T("On, at 03:00. A tool-free run; each change has an Undo.")
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.Named(gtx, i18n.T("Tidy its memory each night"), func(gtx layout.Context) layout.Dimensions { return m.upkeep.Layout(gtx, th.Theme) })
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, i18n.T("Tidy its memory each night"))),
				layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg2, state)),
			)
		}),
	)
}

// readSkills asks onid for the bot's skills when the bot changes, and again
// after every change onid reports for it.
func (m *mind) readSkills(e *env.Env, bot wire.BotDetail) {
	if m.skillsFor == bot.ID && !bot.Updated.After(m.skillsAt) {
		return
	}
	m.skillsFor, m.skillsAt = bot.ID, bot.Updated
	id := bot.ID
	var out wire.BotSkillListResult
	call(e, wire.OpBotSkillList, wire.IDArgs{ID: id}, &out, func(err error) {
		if err == nil && m.skillsFor == id {
			m.skills = out
		}
	})
}

// layoutSkills are the bot's skills with a switch each, and a way to add
// one from a folder.
func (m *mind) layoutSkills(gtx layout.Context, e *env.Env, s *state, bot wire.BotDetail) layout.Dimensions {
	th := e.Theme
	if m.switches == nil {
		m.switches, m.drops = map[string]*kit.Toggle{}, map[string]*kit.Click{}
	}
	if m.addSkill.Clicked(gtx) {
		s.dialogs.pickFolder(e, i18n.T("Add a skill from a folder"), i18n.T("The folder holds a SKILL.md and what it uses; it is copied into the bot."), func(dir string) {
			call(e, wire.OpBotSkillAdd, wire.BotSkillAddArgs{ID: bot.ID, Dir: dir}, nil, func(err error) {
				if err != nil {
					e.Report(err)
					return
				}
				m.skillsAt = time.Time{}
			})
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return section(gtx, th, i18n.T("Skills"), "") }),
		vgap(th, th.Sp.S2),
	}
	if len(m.skills.Skills) == 0 {
		children = append(children, layout.Rigid(kit.Text(th.Theme, th.T.Detail, th.R.Fg3, i18n.T("No skill yet. A skill is a folder with a SKILL.md the bot reads when it needs it."))))
	}
	for _, skill := range m.skills.Skills {
		skill := skill
		toggle := m.switches[skill.Name]
		if toggle == nil {
			toggle = &kit.Toggle{}
			m.switches[skill.Name] = toggle
		}
		drop := m.drops[skill.Name]
		if drop == nil {
			drop = &kit.Click{}
			m.drops[skill.Name] = drop
		}
		if toggle.Changed() {
			on := toggle.Value
			call(e, wire.OpBotSkillSet, wire.BotSkillSetArgs{ID: bot.ID, Name: skill.Name, Enabled: on}, nil, func(err error) {
				if err == nil {
					m.skillsAt = time.Time{}
				}
			})
		} else {
			toggle.Value = skill.Enabled
		}
		if drop.Clicked(gtx) {
			call(e, wire.OpBotSkillRemove, wire.BotSkillRef{ID: bot.ID, Name: skill.Name}, nil, func(err error) {
				if err == nil {
					m.skillsAt = time.Time{}
					e.Notify(i18n.Tf("Removed the skill %s.", skill.Name))
				}
			})
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(kit.Text(th.Theme, th.T.Row, th.R.Fg, skill.Name)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if skill.About == "" {
									return layout.Dimensions{}
								}
								return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, skill.About)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return drop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(4).Layout(gtx, look.IconWidget(look.Icon.Delete, 14, th.R.Fg3))
						})
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return look.Named(gtx, skill.Name, func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th.Theme) })
					}),
				)
			})
		}))
	}
	children = append(children, vgap(th, th.Sp.S2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return m.addSkill.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(look.IconWidget(look.Icon.Add, 14, th.R.Fg2)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, i18n.T("Add from a folder"))),
			)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
