package shell

import (
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// an agent session, a project view, a Bots place or a page of Oni is worth coming back to, a question is one exchange so the app opens on a new one
func lastPlace(place Place) state.LastPlace {
	switch {
	case place.Tab == protocol.TabAgent:
		return state.LastPlace{Tab: place.Tab, Session: place.Session}
	case place.Tab == protocol.TabProjects:
		return state.LastPlace{Tab: place.Tab, Project: place.Project, View: place.ProjectView, Worktree: place.Worktree}
	case botsTab(place.Tab) && place.Draft != "":
		// a draft is not kept, the destination it was started in is
		return state.LastPlace{Tab: place.Tab}
	case botsTab(place.Tab):
		return state.LastPlace{Tab: place.Tab, Bot: place.Bot, View: place.BotView, Task: place.BotTask, Schedule: place.Schedule, Run: place.Run}
	case place.Tab == env.TabOni:
		return state.LastPlace{Tab: place.Tab, Oni: place.Oni}
	}
	return state.LastPlace{}
}

// the place a remembered one stands for, its view belongs to a bot's page in Bots and to a project elsewhere
func restoredPlace(last state.LastPlace) Place {
	place := Place{
		Tab: last.Tab, Session: last.Session, Project: last.Project, Worktree: last.Worktree,
		Bot: last.Bot, BotTask: last.Task, Schedule: last.Schedule, Run: last.Run, Oni: last.Oni,
	}
	if botsTab(last.Tab) {
		place.BotView = last.View
	} else {
		place.ProjectView = last.View
	}
	return place
}

// a launch that named nothing opens where the window was closed
func resume(options Options) Options {
	last := options.Preferences.Last
	named := options.Route != "" || options.Session != "" || options.Project != "" || options.SettingsSection != "" || options.Bots.Tab != ""
	if named || last.Tab == "" {
		return options
	}
	if last.Tab == env.TabOni {
		options.Route, options.Oni = last.Tab, last.Oni
		return options
	}
	if botsTab(last.Tab) {
		options.Bots = restoredPlace(last).bots()
		return options
	}
	options.Route, options.Session = last.Tab, last.Session
	options.Project, options.WorkTab, options.Worktree = last.Project, last.View, last.Worktree
	return options
}
