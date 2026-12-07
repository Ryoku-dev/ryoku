// Package entry is the Rashin app's former command: its flags, launch target
// and window start, callable from the merged ryoni-app main.
package entry

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	gioapp "gioui.org/app"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/shell"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// Run parses the Rashin app's flags from arguments, then renders a PNG or
// opens the window. It returns the process exit code.
func Run(arguments []string) (int, error) {
	flags := flag.NewFlagSet("rashin", flag.ContinueOnError)
	pngPath := flags.String("png", "", i18n.T("Render one frame or contact sheet to a PNG and exit"))
	size := flags.String("size", "", i18n.T("Window or PNG size as WIDTHxHEIGHT"))
	route := flags.String("route", "", i18n.T("Initial route: ask, agent, projects, index, memory, learning, settings, inbox, teams, work, routines, vault or activity"))
	tab := flags.String("tab", "", i18n.T("Initial tab: ask, agent, projects, index, memory, learning, settings, inbox, teams, work, routines, vault or activity"))
	session := flags.String("session", "", i18n.T("Open this session"))
	project := flags.String("project", "", i18n.T("Open this project"))
	view := flags.String("view", "", i18n.T("Project view: overview, graph, changes, tasks or activity"))
	worktree := flags.String("worktree", "", i18n.T("Open this worktree"))
	mode := flags.String("mode", "", i18n.T("Force dark, light or follow for this run (LITHIC_MODE)"))
	zoom := flags.Int("zoom", 0, i18n.T("App zoom percent from 80 to 150"))
	script := flags.String("script", "", i18n.T("Storyboard event script"))
	shotText := flags.String("shots", "", i18n.T("Storyboard shot times in milliseconds"))
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, nil
		}
		return 2, nil
	}

	width, height := 0, 0
	if *size != "" {
		var err error
		width, height, err = parseSize(*size)
		if err != nil {
			return 2, err
		}
	}
	target := launchTarget(*route, *tab, *session, *project, *view, *worktree)
	shots, err := parseShots(*shotText)
	if err != nil {
		return 2, err
	}
	if *zoom != 0 && (*zoom < 80 || *zoom > 150 || *zoom%10 != 0) {
		return 2, fmt.Errorf("invalid --zoom %d: use 80 to 150 in steps of 10", *zoom)
	}
	options := shell.Options{
		PNG: *pngPath, Width: width, Height: height, Mode: *mode,
		Route: target.tab, Session: target.session, Project: target.project,
		WorkTab: target.workTab, Worktree: target.worktree, SettingsSection: target.settingsSection, Memory: target.memory, Teams: target.teams,
		ZoomPercent: *zoom, Script: *script, Shots: shots,
	}
	if options.PNG != "" {
		if err := shell.Run(options); err != nil {
			return 1, err
		}
		return 0, nil
	}

	lock, err := state.AcquireAppLock()
	if err != nil {
		return 1, err
	}
	go exitAfterShell(options, lock)
	gioapp.Main()
	return 0, nil
}

func exitAfterShell(options shell.Options, lock *state.AppLock) {
	err := shell.Run(options)
	if closeErr := lock.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tf("Rashin could not open: %v", err))
		os.Exit(1)
	}
	os.Exit(0)
}

type routeTarget struct {
	tab, session, project, workTab, worktree string
	settingsSection                          string
	// what the Memory page shows, when the route names it
	memory env.MemoryPlace
	// a Teams place, when the route names one
	teams env.TeamsPlace
}

// launchTarget is the place the flags name. With no flag the place is left to
// the app, which goes back to where it was. A session named alone opens in the
// tab its kind lives in: an agent session used to open as an empty ask.
func launchTarget(route, tab, session, project, view, worktree string) routeTarget {
	target := applyLaunchTarget(parseRouteTarget(route), tab, session, project, view, worktree)
	switch {
	case route != "" || tab != "" || project != "":
	case session == "":
		target.tab = ""
	default:
		if kind, ok := protocol.KindOfSession(session); ok && kind == protocol.KindAgent {
			target.tab = protocol.TabAgent
		}
	}
	return target
}

func applyLaunchTarget(target routeTarget, tab, session, project, view, worktree string) routeTarget {
	if tab != "" {
		if tab != target.teams.Tab {
			target.teams = env.TeamsPlace{}
		}
		if tab != target.tab {
			target.settingsSection = ""
		}
		target.tab = tab
	}
	if session != "" {
		target.session = session
	}
	if project != "" {
		target.project = project
	}
	if view != "" {
		if (target.tab == protocol.TabSettings || target.tab == protocol.TabLearning) && target.project == "" {
			target.settingsSection = view
		} else {
			target.workTab = view
		}
	}
	if worktree != "" {
		target.worktree = worktree
	}
	if target.project != "" {
		target.tab = protocol.TabProjects
		target.session = ""
		target.teams = env.TeamsPlace{}
		if target.workTab == "" {
			target.workTab = "overview"
		}
	}
	return target
}

func parseRouteTarget(value string) routeTarget {
	target := routeTarget{tab: protocol.TabAsk}
	parts := strings.Split(strings.Trim(value, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return target
	}
	if place, ok := shell.TeamsRoute(value); ok {
		return routeTarget{tab: place.Tab, teams: place}
	}
	target.tab = parts[0]
	if target.tab == "agents" {
		target.tab = protocol.TabAgent
	}
	switch target.tab {
	case protocol.TabAsk, protocol.TabAgent:
		if len(parts) > 1 && parts[1] != "new" {
			target.session = parts[1]
		}
	case protocol.TabIndex:
		if len(parts) > 1 && parts[1] == "collections" {
			target.session = strings.Join(parts[1:], "/")
		}
	case protocol.TabProjects:
		if len(parts) > 1 {
			target.project = parts[1]
		}
		if len(parts) > 2 {
			target.workTab = parts[2]
		}
		// a worktree comes as a name or as a path with its own slashes
		if len(parts) > 3 {
			target.worktree = strings.Join(parts[3:], "/")
			if len(parts) > 4 {
				target.worktree = "/" + strings.TrimPrefix(target.worktree, "/")
			}
		}
	case protocol.TabSettings, protocol.TabLearning:
		if len(parts) > 1 {
			target.settingsSection = parts[1]
		}
	case protocol.TabMemory:
		target.memory, _ = shell.MemoryRoute(value)
	}
	return target
}

func parseSize(value string) (int, int, error) {
	widthText, heightText, ok := strings.Cut(strings.ToLower(strings.TrimSpace(value)), "x")
	if !ok {
		return 0, 0, fmt.Errorf("invalid --size %q: use WIDTHxHEIGHT", value)
	}
	width, widthErr := strconv.Atoi(widthText)
	height, heightErr := strconv.Atoi(heightText)
	if widthErr != nil || heightErr != nil || width <= 0 || height <= 0 {
		return 0, 0, fmt.Errorf("invalid --size %q: use positive dimensions", value)
	}
	return width, height, nil
}

func parseShots(value string) ([]int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	shots := make([]int, len(parts))
	for index, part := range parts {
		milliseconds, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || milliseconds < 0 {
			return nil, fmt.Errorf("invalid --shots %q: use comma-separated nonnegative milliseconds", value)
		}
		shots[index] = milliseconds
	}
	return shots, nil
}
