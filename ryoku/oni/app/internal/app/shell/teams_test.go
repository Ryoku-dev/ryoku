package shell

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/protocol"
)

func TestEveryTeamsRouteParses(t *testing.T) {
	for route, want := range map[string]env.TeamsPlace{
		"inbox":                  {Tab: protocol.TabInbox},
		"teams":                  {Tab: protocol.TabTeams},
		"teams/new":              {Tab: protocol.TabTeams, Draft: env.DraftTeam},
		"teams/new/research":     {Tab: protocol.TabTeams, Draft: env.DraftTeam, Template: "research"},
		"teams/team-a1":          {Tab: protocol.TabTeams, Team: "team-a1"},
		"teams/team-a1/spend":    {Tab: protocol.TabTeams, Team: "team-a1", View: env.TeamSpend},
		"dreams":                 {Tab: protocol.TabDreams},
		"dreams/new":             {Tab: protocol.TabDreams, Draft: env.DraftDream},
		"dreams/dream-esp32":     {Tab: protocol.TabDreams, Team: "dream-esp32"},
		"work":                   {Tab: protocol.TabWork},
		"work/task-6f1c2a9e":     {Tab: protocol.TabWork, Task: "task-6f1c2a9e"},
		"routines":               {Tab: protocol.TabRoutines},
		"routines/new":           {Tab: protocol.TabRoutines, Draft: env.DraftRoutine},
		"routines/routine-b2":    {Tab: protocol.TabRoutines, Routine: "routine-b2"},
		"ledger":                 {Tab: protocol.TabActivity},
		"/teams/team-a1/work/":   {Tab: protocol.TabTeams, Team: "team-a1", View: env.TeamWork},
		"routines/new/team-mail": {Tab: protocol.TabRoutines, Draft: env.DraftRoutine, Team: "team-mail"},
	} {
		got, ok := TeamsRoute(route)
		if !ok || got != want {
			t.Errorf("route %q = %+v, %v; want %+v", route, got, ok, want)
		}
	}
	for _, route := range []string{"", "ask", "agent/agent-1", "projects/hyperion", "settings/teams", "activity", "oni/kura"} {
		if place, ok := TeamsRoute(route); ok {
			t.Errorf("route %q read as the Teams place %+v", route, place)
		}
	}
}

// The rail holds the five places and Settings; each page under a place is a
// tab of that place, reached in two presses at most.
func TestTheRailAndItsTabsReachEveryDestination(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	for _, name := range []string{"Chat", "Inbox", "Work", "Teams", "Oni", "Settings"} {
		if _, ok := stage.named(name); !ok {
			t.Errorf("the rail shows no %s", name)
		}
	}
	for _, check := range []struct{ place, tab, want string }{
		{"Work", "Projects", protocol.TabProjects},
		{"Work", "Index", protocol.TabIndex},
		{"Teams", "Routines", protocol.TabRoutines},
		{"Teams", "Dreams", protocol.TabDreams},
		{"Teams", "Ledger", protocol.TabActivity},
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
	stage.clickControl("Settings", semantic.Button)
	if stage.shell.router.Tab != protocol.TabSettings {
		t.Fatalf("Settings went to %q", stage.shell.router.Tab)
	}
}

func TestTheExampleChipSaysNoModelIsCalled(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.click("Example data")
	words := "These pages show sample data. No model is called and no tokens are used."
	if _, ok := stage.named(words); !ok {
		t.Fatalf("the Example chip opened nothing; there is: %v", stage.names())
	}
	stage.press(key.NameEscape, 0)
	if _, ok := stage.named(words); ok {
		t.Error("Escape left the Example popover open")
	}
}

func TestTeamSettingsUseModelsWithoutSeparateSignIn(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 1200))
	stage.open("teams/team-research/members")
	if _, ok := stage.named("Set every member's model"); !ok {
		t.Fatal("the team's members lack \"Set every member's model\"")
	}
	stage.open("teams/team-research/settings")
	stage.reveal("More options")
	stage.click("More options")
	want := map[string]bool{
		"Identity": true, "Tools and access": true, "Permissions": true, "Budget and limits": true,
		"Notifications": true, "Memory": true, "Skills": true,
	}
	at := f32.Pt(1100, 600)
	for range 24 {
		for name := range want {
			if _, ok := stage.named(name); ok {
				delete(want, name)
			}
		}
		if _, ok := stage.named("Sign-in for Teams"); ok {
			t.Fatal("the native team's settings still ask for a harness sign-in")
		}
		if len(want) == 0 {
			return
		}
		stage.queue(
			pointer.Event{Kind: pointer.Move, Position: at},
			pointer.Event{Kind: pointer.Scroll, Position: at, Scroll: f32.Pt(0, 320)},
		)
		stage.settle()
	}
	for name := range want {
		t.Errorf("the team settings lack %q", name)
	}
}

// a row on the Teams board shows its team beside the list; Open team opens its page, and Alt+Left comes back
func TestATeamRowShowsItsTeamAndOpensItsPage(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.open("teams")
	stage.click("News digest")
	stage.await("the detail shows the team", func() bool {
		_, ok := stage.named("Curator, Reader")
		return ok
	})
	if current := stage.shell.router.Current(); current.Team != "" {
		t.Fatalf("selecting a row opened %+v, want the board to stay", current)
	}
	stage.click("Open team")
	if current := stage.shell.router.Current(); current.Team != "team-news" || current.TeamView != env.TeamOverview {
		t.Fatalf("Open team went to %+v, want the News digest overview", current)
	}
	stage.press(key.NameLeftArrow, key.ModAlt)
	if current := stage.shell.router.Current(); current.Tab != protocol.TabTeams || current.Team != "" {
		t.Fatalf("Alt+Left went to %+v, want the Teams board", current)
	}
}
