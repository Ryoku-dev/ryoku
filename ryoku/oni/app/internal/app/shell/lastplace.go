package shell

import (
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// an agent session, a project view, a Teams place or a page of Oni is worth coming back to, a question is one exchange so the app opens on a new one
func lastPlace(place Place) state.LastPlace {
	switch {
	case place.Tab == protocol.TabAgent:
		return state.LastPlace{Tab: place.Tab, Session: place.Session}
	case place.Tab == protocol.TabProjects:
		return state.LastPlace{Tab: place.Tab, Project: place.Project, View: place.ProjectView, Worktree: place.Worktree}
	case teamsTab(place.Tab) && place.Draft != "":
		// a draft is not kept, the destination it was started in is
		return state.LastPlace{Tab: place.Tab}
	case teamsTab(place.Tab):
		return state.LastPlace{Tab: place.Tab, Team: place.Team, View: place.TeamView, Task: place.TeamTask, Routine: place.Routine}
	case place.Tab == env.TabOni:
		return state.LastPlace{Tab: place.Tab, Oni: place.Oni}
	}
	return state.LastPlace{}
}

// the place a remembered one stands for, its view belongs to a team page in Teams and to a project elsewhere
func restoredPlace(last state.LastPlace) Place {
	place := Place{
		Tab: last.Tab, Session: last.Session, Project: last.Project, Worktree: last.Worktree,
		Team: last.Team, TeamTask: last.Task, Routine: last.Routine, Oni: last.Oni,
	}
	if teamsTab(last.Tab) {
		place.TeamView = last.View
	} else {
		place.ProjectView = last.View
	}
	return place
}

// a launch that named nothing opens where the window was closed
func resume(options Options) Options {
	last := options.Preferences.Last
	named := options.Route != "" || options.Session != "" || options.Project != "" || options.SettingsSection != "" || options.Teams.Tab != ""
	if named || last.Tab == "" {
		return options
	}
	if last.Tab == env.TabOni {
		options.Route, options.Oni = last.Tab, last.Oni
		return options
	}
	if teamsTab(last.Tab) {
		options.Teams = restoredPlace(last).teams()
		return options
	}
	options.Route, options.Session = last.Tab, last.Session
	options.Project, options.WorkTab, options.Worktree = last.Project, last.View, last.Worktree
	return options
}
