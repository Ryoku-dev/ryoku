package shell

import (
	"slices"
	"strings"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/oni/host"
	"ryoku/oni/app/internal/protocol"
)

// Target is the place a route names, as the window opens it.
type Target struct {
	Tab, Session, Project, WorkTab, Worktree string
	SettingsSection                          string
	// what the Memory page shows, when the route names it
	Memory env.MemoryPlace
	// a place of the Bots destination or the Inbox, when the route names one
	Bots env.BotsPlace
	// Oni is the place inside the Oni area, "page" or "page/sub"; empty is
	// the page it showed last
	Oni string
}

// ParseRoute reads a route, the one grammar of the window, of --route and
// of what a later launch hands the running window:
//
//	chat, ask[/<session>], agent[/<session>], projects/<id>[/<view>[/<worktree>]],
//	index[/collections/...], settings[/<section>], learning[/<section>],
//	memory[/<filter>|/<id>], inbox, bots[/...], schedules[/...], runs[/...],
//	work (the projects), and the old teams, dreams, routines and ledger,
//	which open the Bots destination,
//	oni, oni/<page>[/<sub>], or an Oni page alone: overview, harnesses,
//	models, kura, approvals, activity or knowledge.
//
// An empty route names no place: the zero Target.
func ParseRoute(value string) Target {
	value = strings.TrimSpace(value)
	path := strings.Trim(value, "/")
	if path == "" {
		return Target{}
	}
	parts := strings.Split(path, "/")
	switch {
	case parts[0] == env.TabOni:
		return Target{Tab: env.TabOni, Oni: strings.Join(parts[1:], "/")}
	case slices.Contains(host.Pages(), parts[0]):
		return Target{Tab: env.TabOni, Oni: path}
	}
	if place, ok := BotsRoute(path); ok {
		return Target{Tab: place.Tab, Bots: place}
	}
	target := Target{Tab: parts[0]}
	switch target.Tab {
	case "agents", "chat", "chats":
		target.Tab = protocol.TabAgent
	case "work":
		// the Work place holds the projects; a team's work is a bot's now
		return Target{Tab: protocol.TabProjects}
	}
	switch target.Tab {
	case protocol.TabAsk, protocol.TabAgent:
		if len(parts) > 1 && parts[1] != "new" {
			target.Session = parts[1]
		}
	case protocol.TabIndex:
		if len(parts) > 1 && parts[1] == "collections" {
			target.Session = strings.Join(parts[1:], "/")
		}
	case protocol.TabProjects:
		if len(parts) > 1 {
			target.Project = parts[1]
		}
		if len(parts) > 2 {
			target.WorkTab = parts[2]
		}
		// a worktree comes as a name or as a path with its own slashes
		if len(parts) > 3 {
			target.Worktree = strings.Join(parts[3:], "/")
			if len(parts) > 4 {
				target.Worktree = "/" + strings.TrimPrefix(target.Worktree, "/")
			}
		}
	case protocol.TabSettings, protocol.TabLearning:
		if len(parts) > 1 {
			target.SettingsSection = parts[1]
		}
	case protocol.TabMemory:
		target.Memory, _ = MemoryRoute(path)
	}
	return target
}

// LaunchRoute folds the launch flags into one route, so a launch that hands
// its place to the running window hands all of it. With no flag the route
// is as given. A session named alone opens in the destination its kind
// lives in.
func LaunchRoute(route, session, project, view, worktree string) string {
	if session == "" && project == "" && view == "" && worktree == "" {
		return route
	}
	target := ParseRoute(route)
	if target.Tab == "" {
		target.Tab = protocol.TabAsk
		if kind, ok := protocol.KindOfSession(session); ok && kind == protocol.KindAgent {
			target.Tab = protocol.TabAgent
		}
	}
	if session != "" {
		target.Session = session
	}
	if project != "" {
		target.Tab, target.Project = protocol.TabProjects, project
	}
	if view != "" {
		if (target.Tab == protocol.TabSettings || target.Tab == protocol.TabLearning) && target.Project == "" {
			target.SettingsSection = view
		} else {
			target.WorkTab = view
		}
	}
	if worktree != "" {
		target.Worktree = worktree
	}
	switch target.Tab {
	case protocol.TabProjects:
		if target.Project == "" {
			return target.Tab
		}
		view := target.WorkTab
		if view == "" {
			view = env.ViewOverview
		}
		route := target.Tab + "/" + target.Project + "/" + view
		if target.Worktree != "" {
			route += "/" + target.Worktree
		}
		return route
	case protocol.TabAsk, protocol.TabAgent, protocol.TabIndex:
		return strings.TrimSuffix(target.Tab+"/"+target.Session, "/")
	case protocol.TabSettings, protocol.TabLearning:
		return strings.TrimSuffix(target.Tab+"/"+target.SettingsSection, "/")
	}
	return route
}

// SetTarget makes the launch open at the place the target names.
func (options *Options) SetTarget(target Target) {
	options.Route, options.Session, options.Project = target.Tab, target.Session, target.Project
	options.WorkTab, options.Worktree, options.SettingsSection = target.WorkTab, target.Worktree, target.SettingsSection
	options.Memory, options.Bots, options.Oni = target.Memory, target.Bots, target.Oni
}

// openRoute shows the place a route names, on the window's history. A
// route that names no place leaves the window where it is.
func (s *uiShell) openRoute(route string) {
	target := ParseRoute(route)
	switch {
	case target.Tab == "":
	case target.Tab == env.TabOni:
		s.openOni(target.Oni)
	case target.Project != "":
		s.navigateWork(target.Project, target.WorkTab, target.Worktree)
	case target.Bots.Tab != "":
		s.navigateBots(target.Bots)
	case target.Tab == protocol.TabSettings:
		s.openSettings(target.SettingsSection)
	case target.Tab == protocol.TabLearning:
		s.router.Push(Place{Tab: target.Tab, SettingsSection: target.SettingsSection})
	case target.Tab == protocol.TabMemory:
		s.openMemory(target.Memory)
	default:
		s.navigate(target.Tab, target.Session)
	}
}
