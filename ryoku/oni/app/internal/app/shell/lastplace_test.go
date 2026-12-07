package shell

import (
	"ryoku/oni/app/internal/app/env"
	"testing"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

func TestTheWindowReopensOnTheWorkItHadOpen(t *testing.T) {
	session := lastPlace(Place{Tab: protocol.TabAgent, Session: "agent-1"})
	if resumed := resume(Options{Preferences: state.AppPreferences{Last: session}}); resumed.Route != protocol.TabAgent || resumed.Session != "agent-1" {
		t.Fatalf("reopened at %+v, want the agent session", resumed)
	}
	project := lastPlace(Place{Tab: protocol.TabProjects, Project: "hyperion", ProjectView: "changes", Worktree: "/work/tree"})
	resumed := resume(Options{Preferences: state.AppPreferences{Last: project}})
	if resumed.Project != "hyperion" || resumed.WorkTab != "changes" || resumed.Worktree != "/work/tree" {
		t.Fatalf("reopened at %+v, want the project's changes", resumed)
	}
}

func TestAQuestionIsNotComeBackTo(t *testing.T) {
	asked := lastPlace(Place{Tab: protocol.TabAsk, Session: "ask-1"})
	if resumed := resume(Options{Preferences: state.AppPreferences{Last: asked}}); resumed.Route != "" || resumed.Session != "" {
		t.Fatalf("the app reopened on an old question: %+v", resumed)
	}
}

func TestALaunchThatNamesAPlaceGoesThere(t *testing.T) {
	last := lastPlace(Place{Tab: protocol.TabAgent, Session: "agent-1"})
	asked := Options{Route: protocol.TabSettings, SettingsSection: "about", Preferences: state.AppPreferences{Last: last}}
	if resumed := resume(asked); resumed.Route != protocol.TabSettings || resumed.Session != "" {
		t.Fatalf("a launch for Settings went to %+v", resumed)
	}
}

func TestTheWindowReopensOnABotsPlace(t *testing.T) {
	bot := lastPlace(Place{Tab: env.TabBots, Bot: "mail-desk", BotView: env.BotMind})
	resumed := resume(Options{Preferences: state.AppPreferences{Last: bot}})
	if resumed.Bots.Tab != env.TabBots || resumed.Bots.Bot != "mail-desk" || resumed.Bots.View != env.BotMind || resumed.Session != "" {
		t.Fatalf("reopened at %+v, want the bot's mind", resumed)
	}
	draft := lastPlace(Place{Tab: env.TabSchedules, Draft: env.DraftSchedule, Bot: "mail-desk"})
	if draft.Tab != env.TabSchedules || draft.Bot != "" {
		t.Fatalf("a draft was kept to come back to: %+v", draft)
	}
}
