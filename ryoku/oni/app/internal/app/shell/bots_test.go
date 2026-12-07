package shell

import (
	"image"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/protocol"
)

func TestEveryBotsRouteParses(t *testing.T) {
	for route, want := range map[string]env.BotsPlace{
		"inbox":                       {Tab: protocol.TabInbox},
		"inbox/mail-desk":             {Tab: protocol.TabInbox, Bot: "mail-desk"},
		"bots":                        {Tab: env.TabBots},
		"bots/new":                    {Tab: env.TabBots, Draft: env.DraftBot},
		"bots/new/morning-brief":      {Tab: env.TabBots, Draft: env.DraftBot, Template: "morning-brief"},
		"bots/dreams":                 {Tab: env.TabBots, View: env.BotsDreams},
		"bots/mail-desk":              {Tab: env.TabBots, Bot: "mail-desk"},
		"/bots/mail-desk/work/task-1": {Tab: env.TabBots, Bot: "mail-desk", View: env.BotWork, Task: "task-1"},
		"schedules":                   {Tab: env.TabSchedules},
		"schedules/new/mail-desk":     {Tab: env.TabSchedules, Draft: env.DraftSchedule, Bot: "mail-desk"},
		"schedules/mail-desk/s-1":     {Tab: env.TabSchedules, Bot: "mail-desk", Schedule: "s-1"},
		"runs":                        {Tab: env.TabRuns},
		"runs/mail-desk/run-1":        {Tab: env.TabRuns, Bot: "mail-desk", Run: "run-1"},
		// the Teams it replaced land here
		"teams":           {Tab: env.TabBots},
		"teams/new":       {Tab: env.TabBots, Draft: env.DraftBot},
		"teams/team-a1":   {Tab: env.TabBots, Bot: "team-a1"},
		"dreams":          {Tab: env.TabBots, View: env.BotsDreams},
		"dreams/new":      {Tab: env.TabBots, Draft: env.DraftBot, View: env.BotsDreams},
		"routines":        {Tab: env.TabSchedules},
		"routines/new":    {Tab: env.TabSchedules, Draft: env.DraftSchedule},
		"routines/rout-1": {Tab: env.TabSchedules},
		"ledger":          {Tab: env.TabRuns},
	} {
		got, ok := BotsRoute(route)
		if !ok || got != want {
			t.Errorf("route %q = %+v, %v; want %+v", route, got, ok, want)
		}
	}
	// work is the Work place's projects, and activity is Oni's
	for _, route := range []string{"", "ask", "agent/agent-1", "projects/hyperion", "settings/work", "activity", "oni/kura", "work"} {
		if place, ok := BotsRoute(route); ok {
			t.Errorf("route %q read as the Bots place %+v", route, place)
		}
	}
	if got := ParseRoute("work"); got.Tab != protocol.TabProjects {
		t.Errorf("work opens %+v, want the projects", got)
	}
}

// The rail holds the five places and Settings; each page under a place is a
// tab of that place, reached in two presses at most.
func TestTheRailAndItsTabsReachEveryDestination(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	for _, name := range []string{"Chat", "Inbox", "Work", "Bots", "Oni", "Settings"} {
		if _, ok := stage.named(name); !ok {
			t.Errorf("the rail shows no %s", name)
		}
	}
	for _, check := range []struct{ place, tab, want string }{
		{"Work", "Projects", protocol.TabProjects},
		{"Work", "Index", protocol.TabIndex},
		{"Bots", "Schedules", env.TabSchedules},
		{"Bots", "Runs", env.TabRuns},
	} {
		stage.clickControl(check.place, semantic.Button)
		stage.clickControl(check.tab, semantic.Button)
		if stage.shell.router.Tab != check.want {
			t.Fatalf("%s, %s went to %q", check.place, check.tab, stage.shell.router.Tab)
		}
	}
	stage.clickControl("Inbox", semantic.Button)
	if stage.shell.router.Tab != protocol.TabInbox {
		t.Fatalf("Inbox went to %q", stage.shell.router.Tab)
	}
	stage.clickControl("Oni", semantic.Button)
	if stage.shell.router.Tab != env.TabOni {
		t.Fatalf("Oni went to %q", stage.shell.router.Tab)
	}
}
