package shell

import (
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/conn"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/wire"
)

// the commands of the Bots destination, which lead an empty search there
func (s *uiShell) botsCommands(e *env.Env) []paletteAction {
	command := i18n.T("Command")
	actions := []paletteAction{
		{icon: look.Icon.Add, label: i18n.T("New bot"), kind: command, run: func() {
			s.navigateBots(env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot})
		}},
		{icon: look.Icon.Tasks, label: i18n.T("Give a bot a task"), kind: command, run: func() { s.giveABotATask(e) }},
		{icon: look.Icon.Schedule, label: i18n.T("New schedule"), kind: command, run: func() {
			s.navigateBots(env.BotsPlace{Tab: env.TabSchedules, Draft: env.DraftSchedule})
		}},
		{icon: look.Icon.Dreams, label: i18n.T("New dream"), kind: command, run: func() {
			s.navigateBots(env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot, View: env.BotsDreams})
		}},
		{icon: look.Icon.Activity, label: i18n.T("Runs"), kind: command, run: func() { s.navigateBots(env.BotsPlace{Tab: env.TabRuns}) }},
		{icon: look.Icon.Dreams, label: i18n.T("Dreams"), kind: command, run: func() {
			s.navigateBots(env.BotsPlace{Tab: env.TabBots, View: env.BotsDreams})
		}},
	}
	for index := range actions {
		actions[index].group = i18n.T("Commands")
		actions[index].crumb = look.Crumb(actions[index].group, actions[index].label)
	}
	return actions
}

// every bot and every schedule, as onid last told them
func (s *uiShell) botsPlaces(e *env.Env) []paletteAction {
	bots := e.Client.Bots()
	if bots == nil {
		return nil
	}
	snap := bots.Snapshot()
	group := i18n.T("Bots")
	actions := make([]paletteAction, 0, len(snap.Bots)+len(snap.Schedules))
	for _, bot := range snap.Bots {
		if bot.Deleted != nil {
			continue
		}
		place := env.BotsPlace{Tab: env.TabBots, Bot: bot.ID}
		kind := i18n.T("Bot")
		if bot.Manager {
			kind = i18n.T("Dream")
		}
		actions = append(actions, paletteAction{
			icon: look.Icon.Agents, label: bot.Name, kind: kind, group: group,
			crumb: look.Crumb(group, bot.Name), run: func() { s.navigateBots(place) },
		})
		if !bot.Manager {
			work := env.BotsPlace{Tab: env.TabBots, Bot: bot.ID, View: env.BotWork}
			label := i18n.Tf("Give %s a task", bot.Name)
			actions = append(actions, paletteAction{
				icon: look.Icon.Tasks, label: label, kind: i18n.T("Command"), group: group,
				crumb: look.Crumb(group, bot.Name, i18n.T("Work")), run: func() { s.navigateBots(work) },
			})
		}
	}
	for _, sch := range snap.Schedules {
		place := env.BotsPlace{Tab: env.TabSchedules, Bot: sch.Bot, Schedule: sch.ID}
		name := botNameOf(snap.Bots, sch.Bot)
		actions = append(actions, paletteAction{
			icon: look.Icon.Schedule, label: sch.Title, kind: name, group: i18n.T("Schedules"),
			crumb: look.Crumb(group, i18n.T("Schedules"), name, sch.Title), run: func() { s.navigateBots(place) },
		})
	}
	return actions
}

func botNameOf(bots []wire.BotSummary, id string) string {
	for _, bot := range bots {
		if bot.ID == id {
			return bot.Name
		}
	}
	return id
}

// a Bots place from the history, named as what it has open
func (s *uiShell) botsPlaceAction(e *env.Env, place Place) (paletteAction, bool) {
	run := func() { s.router.Push(place) }
	if place.Draft != "" {
		// a draft left behind is not a place to go back to
		return paletteAction{}, false
	}
	bots := e.Client.Bots()
	if bots == nil {
		return s.tabAction(place)
	}
	snap := bots.Snapshot()
	group := i18n.T("Bots")
	switch {
	case place.Tab == env.TabSchedules && place.Schedule != "":
		for _, sch := range snap.Schedules {
			if sch.ID == place.Schedule && sch.Bot == place.Bot {
				name := botNameOf(snap.Bots, sch.Bot)
				return paletteAction{icon: look.Icon.Schedule, label: sch.Title, kind: name, group: i18n.T("Schedules"),
					crumb: look.Crumb(group, i18n.T("Schedules"), name, sch.Title), run: run}, true
			}
		}
		return paletteAction{}, false
	case place.Tab == env.TabBots && place.Bot != "":
		bot, ok := snap.Bot(place.Bot)
		return paletteAction{icon: look.Icon.Agents, label: bot.Name, kind: i18n.T("Bot"), group: group,
			crumb: look.Crumb(group, bot.Name), run: run}, ok && bot.Deleted == nil
	}
	return s.tabAction(place)
}

// giveABotATask opens the Work of the bot open now, or of the first bot
// that takes tasks, where its field gives it one; with no bot it starts one.
func (s *uiShell) giveABotATask(e *env.Env) {
	var snap conn.BotsSnapshot
	if bots := e.Client.Bots(); bots != nil {
		snap = bots.Snapshot()
	}
	takes := func(id string) bool {
		bot, ok := snap.Bot(id)
		return ok && bot.Deleted == nil && !bot.Manager
	}
	id := s.router.Current().Bot
	if !takes(id) {
		id = ""
		for _, bot := range snap.Bots {
			if takes(bot.ID) {
				id = bot.ID
				break
			}
		}
	}
	if id == "" {
		s.navigateBots(env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot})
		return
	}
	s.navigateBots(env.BotsPlace{Tab: env.TabBots, Bot: id, View: env.BotWork})
}
