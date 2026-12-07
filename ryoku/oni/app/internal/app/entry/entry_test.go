package entry

import (
	"testing"

	"ryoku/oni/app/internal/protocol"
)

func TestApplyLaunchTargetOpensProject(t *testing.T) {
	target := applyLaunchTarget(
		parseRouteTarget("agent/agent-working"),
		protocol.TabSettings,
		"agent-other",
		"hyperion",
		"changes",
		"/tmp/hyperion/settings-panel",
	)
	if target.tab != protocol.TabProjects || target.session != "" || target.project != "hyperion" || target.workTab != "changes" || target.worktree != "/tmp/hyperion/settings-panel" {
		t.Fatalf("project launch target = %#v", target)
	}

	target = applyLaunchTarget(parseRouteTarget(protocol.TabAsk), "", "", "hyperion", "", "")
	if target.tab != protocol.TabProjects || target.workTab != "overview" {
		t.Fatalf("default project launch target = %#v", target)
	}
}

func TestParseRouteTargetSupportsWorkAndSettings(t *testing.T) {
	work := parseRouteTarget("projects/hyperion/changes/settings-panel")
	if work.tab != protocol.TabProjects || work.project != "hyperion" || work.workTab != "changes" || work.worktree != "settings-panel" {
		t.Fatalf("work route = %#v", work)
	}
	settings := parseRouteTarget("settings/agent")
	if settings.tab != protocol.TabSettings || settings.settingsSection != "agent" {
		t.Fatalf("settings route = %#v", settings)
	}
	learning := parseRouteTarget("learning/decisions")
	if learning.tab != protocol.TabLearning || learning.settingsSection != "decisions" {
		t.Fatalf("learning route = %#v", learning)
	}
	learning = applyLaunchTarget(parseRouteTarget("learning"), "", "", "", "skills", "")
	if learning.tab != protocol.TabLearning || learning.settingsSection != "skills" {
		t.Fatalf("learning --view target = %#v", learning)
	}
	learning = applyLaunchTarget(parseRouteTarget("settings/providers"), protocol.TabLearning, "", "", "", "")
	if learning.settingsSection != "" {
		t.Fatalf("Learning inherited Settings section: %#v", learning)
	}
	agent := parseRouteTarget("agent/agent-working")
	if agent.tab != protocol.TabAgent || agent.session != "agent-working" {
		t.Fatalf("agent route = %#v", agent)
	}
}

func TestCollectionRoutesReachStartup(t *testing.T) {
	for _, id := range []string{"saved", "reading"} {
		target := launchTarget("index/collections/"+id, "", "", "", "", "")
		if target.tab != protocol.TabIndex || target.session != "collections/"+id {
			t.Fatalf("collection startup target: %#v", target)
		}
	}
}

func TestParseRouteTargetSupportsNewAskAndAgentBoard(t *testing.T) {
	newAsk := parseRouteTarget("ask/new")
	if newAsk.tab != protocol.TabAsk || newAsk.session != "" {
		t.Fatalf("new ask route = %#v", newAsk)
	}
	board := parseRouteTarget("agent")
	if board.tab != protocol.TabAgent || board.session != "" {
		t.Fatalf("agent board route = %#v", board)
	}
}

func TestASessionNamedAloneOpensInItsOwnTab(t *testing.T) {
	for _, check := range []struct {
		route, tab, session, want string
	}{
		{session: "agent-20261110-171755-5b30", want: protocol.TabAgent},
		{session: "ask-20261110-094200-a17c", want: protocol.TabAsk},
		{session: "agent-20261110-171755-5b30", tab: protocol.TabAsk, want: protocol.TabAsk},
		{route: "agent", want: protocol.TabAgent},
		{want: ""},
	} {
		if got := launchTarget(check.route, check.tab, check.session, "", "", "").tab; got != check.want {
			t.Errorf("route %q tab %q session %q opens tab %q, want %q", check.route, check.tab, check.session, got, check.want)
		}
	}
}

func TestTeamsRoutesOpenTheirPlace(t *testing.T) {
	target := launchTarget("teams/team-research/spend", "", "", "", "", "")
	if target.tab != protocol.TabTeams || target.teams.Team != "team-research" || target.teams.View != "spend" {
		t.Fatalf("team route = %#v", target)
	}
	task := launchTarget("work/task-6f1c2a9e", "", "", "", "", "")
	if task.tab != protocol.TabWork || task.teams.Task != "task-6f1c2a9e" {
		t.Fatalf("work route = %#v, want the task", task)
	}
	if inbox := launchTarget("inbox", "", "", "", "", ""); inbox.tab != protocol.TabInbox {
		t.Fatalf("inbox route = %#v", inbox)
	}
	if project := launchTarget("work/task-6f1c2a9e", "", "", "hyperion", "", ""); project.tab != protocol.TabProjects || project.teams.Task != "" {
		t.Fatalf("a named project kept the Teams place: %#v", project)
	}
}

func TestFeaturesSettingsRouteReachesStartup(t *testing.T) {
	for _, check := range []struct {
		name, route, tab, view string
	}{
		{name: "demo route", route: "settings/features"},
		{name: "open flags", tab: protocol.TabSettings, view: "features"},
		{name: "explicit view overrides route", route: "settings/ask", tab: protocol.TabSettings, view: "features"},
	} {
		t.Run(check.name, func(t *testing.T) {
			target := launchTarget(check.route, check.tab, "", "", check.view, "")
			if target.tab != protocol.TabSettings || target.settingsSection != "features" || target.workTab != "" {
				t.Fatalf("startup target = %#v, want settings/features", target)
			}
		})
	}
}
