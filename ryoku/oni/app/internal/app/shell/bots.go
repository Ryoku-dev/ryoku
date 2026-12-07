package shell

import (
	"context"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// botsTabs are the Bots destination's tabs and the Inbox, which reads the
// bots' cards and opens a place of theirs.
var botsTabs = []string{protocol.TabInbox, env.TabBots, env.TabSchedules, env.TabRuns}

func botsTab(tab string) bool { return slices.Contains(botsTabs, tab) }

// BotsRoute reads a Bots route: inbox[/<bot>], bots, bots/new[/<template>],
// bots/dreams, bots/<bot>[/<view>[/<task>]], schedules,
// schedules/new[/<bot>], schedules/<bot>/<schedule>, runs, runs/<bot> or
// runs/<bot>/<run>. The routes of the Teams it replaced land here too:
// teams[/<id>[/<view>]], teams/new, dreams, dreams/new, routines[/new] and
// ledger. It is false for any other route; work names the Work place's
// projects, not a bot's work.
func BotsRoute(route string) (env.BotsPlace, bool) {
	parts := strings.Split(strings.Trim(route, "/"), "/")
	part := func(index int) string {
		if index < len(parts) {
			return parts[index]
		}
		return ""
	}
	switch parts[0] {
	case protocol.TabInbox:
		// inbox/<bot> opens the feed on that bot's cards
		return env.BotsPlace{Tab: protocol.TabInbox, Bot: part(1)}, true
	case env.TabBots, "teams":
		place := env.BotsPlace{Tab: env.TabBots}
		switch part(1) {
		case "":
		case "new":
			place.Draft, place.Template = env.DraftBot, part(2)
		case env.BotsDreams:
			place.View = env.BotsDreams
		default:
			place.Bot, place.View, place.Task = part(1), part(2), part(3)
		}
		return place, true
	case "dreams":
		if part(1) == "new" {
			return env.BotsPlace{Tab: env.TabBots, Draft: env.DraftBot, View: env.BotsDreams}, true
		}
		return env.BotsPlace{Tab: env.TabBots, View: env.BotsDreams}, true
	case env.TabSchedules, "routines":
		place := env.BotsPlace{Tab: env.TabSchedules}
		switch {
		case part(1) == "new":
			place.Draft, place.Bot = env.DraftSchedule, part(2)
		case parts[0] == env.TabSchedules && part(2) != "":
			place.Bot, place.Schedule = part(1), part(2)
		}
		return place, true
	case env.TabRuns, "ledger":
		place := env.BotsPlace{Tab: env.TabRuns}
		if parts[0] == env.TabRuns {
			place.Bot, place.Run = part(1), part(2)
		}
		return place, true
	}
	return env.BotsPlace{}, false
}

// the Bots part of a place, as the Bots pages read it
func (place Place) bots() env.BotsPlace {
	return env.BotsPlace{
		Tab: place.Tab, Bot: place.Bot, View: place.BotView, Task: place.BotTask, Schedule: place.Schedule, Run: place.Run,
		Draft: place.Draft, Template: place.Template, Sentence: place.Sentence,
	}
}

func botsPlace(bots env.BotsPlace) Place {
	return Place{
		Tab: bots.Tab, Bot: bots.Bot, BotView: bots.View, BotTask: bots.Task, Schedule: bots.Schedule, Run: bots.Run,
		Draft: bots.Draft, Template: bots.Template, Sentence: bots.Sentence,
	}
}

// a ui.focus that names a bot or a Bots destination
func focusedBots(focus protocol.UIOpenParams) (env.BotsPlace, bool) {
	switch {
	case focus.Bot != "":
		return env.BotsPlace{Tab: env.TabBots, Bot: focus.Bot, View: focus.View}, true
	case botsTab(focus.Tab):
		return env.BotsPlace{Tab: focus.Tab}, true
	}
	return env.BotsPlace{}, false
}

func (s *uiShell) navigateBots(place env.BotsPlace) {
	s.router.Push(botsPlace(place))
}

func (s *uiShell) botsPage(tab string) env.BotsPage {
	switch tab {
	case env.TabBots:
		return s.bots
	case env.TabSchedules:
		return s.schedules
	case env.TabRuns:
		return s.runs
	default:
		return s.inbox
	}
}

// pauseAllBots is the head's switch over every bot: Pause all holds them
// whatever each one's own switch says, Resume all lets them run again. It
// stands only once onid gave what the bots share.
func (s *uiShell) pauseAllBots(gtx layout.Context, e *env.Env) layout.Widget {
	bots := e.Client.Bots()
	snap := bots.Snapshot()
	if !snap.SettingsRead {
		return nil
	}
	settings := snap.Settings
	plaque := &s.pauseAll
	plaque.Kind, plaque.Small, plaque.Icon, plaque.Label = kit.PlaqueQuiet, true, look.Icon.Pause, i18n.T("Pause all")
	if settings.Paused {
		plaque.Kind, plaque.Icon, plaque.Label = kit.PlaqueTonal, look.Icon.Play, i18n.T("Resume all")
	}
	if plaque.Clicked(gtx) && !plaque.Busy {
		plaque.Busy = true
		next := settings
		next.Paused = !settings.Paused
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := bots.Call(ctx, wire.OpBotSettingsSet, next, new(wire.BotSettings))
			done := func() {
				plaque.Busy = false
				switch {
				case err != nil:
					e.Report(err)
				case next.Paused:
					e.Notify(i18n.T("Every bot is paused. The runs going stopped."))
				default:
					e.Notify(i18n.T("Bots run again."))
				}
			}
			if e.Post != nil {
				e.Post(done)
			} else {
				done()
			}
		}()
	}
	return func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, e.Theme.Theme) }
}
