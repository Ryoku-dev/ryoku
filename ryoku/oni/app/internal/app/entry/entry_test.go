package entry

import (
	"path/filepath"
	"testing"
	"time"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/shell"
	"ryoku/oni/app/internal/oni/launch"
	"ryoku/oni/app/internal/protocol"
)

// target is the place a launch with these flags opens.
func target(route, open, session, project, view, worktree string) shell.Target {
	return shell.ParseRoute(Place(route, open, session, project, view, worktree))
}

func TestProjectFlagsOpenTheProject(t *testing.T) {
	got := target("agent/agent-working", "", "agent-other", "hyperion", "changes", "/tmp/hyperion/settings-panel")
	if got.Tab != protocol.TabProjects || got.Session != "" || got.Project != "hyperion" || got.WorkTab != "changes" || got.Worktree != "/tmp/hyperion/settings-panel" {
		t.Fatalf("project launch = %#v", got)
	}
	got = target(protocol.TabAsk, "", "", "hyperion", "", "")
	if got.Tab != protocol.TabProjects || got.WorkTab != env.ViewOverview {
		t.Fatalf("default project launch = %#v", got)
	}
	got = target("work/task-6f1c2a9e", "", "", "hyperion", "", "")
	if got.Tab != protocol.TabProjects || got.Bots.Task != "" {
		t.Fatalf("a named project kept the Teams place: %#v", got)
	}
}

func TestRoutesOfRyonisDestinations(t *testing.T) {
	for route, want := range map[string]shell.Target{
		"projects/hyperion/changes/settings-panel": {Tab: protocol.TabProjects, Project: "hyperion", WorkTab: "changes", Worktree: "settings-panel"},
		"settings/agent":            {Tab: protocol.TabSettings, SettingsSection: "agent"},
		"learning/decisions":        {Tab: protocol.TabLearning, SettingsSection: "decisions"},
		"agent/agent-working":       {Tab: protocol.TabAgent, Session: "agent-working"},
		"agents":                    {Tab: protocol.TabAgent},
		"ask/new":                   {Tab: protocol.TabAsk},
		"index/collections/reading": {Tab: protocol.TabIndex, Session: "collections/reading"},
	} {
		if got := target(route, "", "", "", "", ""); got != want {
			t.Errorf("route %q = %#v, want %#v", route, got, want)
		}
	}
	if got := target("learning", "", "", "", "skills", ""); got.Tab != protocol.TabLearning || got.SettingsSection != "skills" {
		t.Fatalf("learning --view = %#v", got)
	}
	if got := target("settings/ask", "", "", "", "features", ""); got.Tab != protocol.TabSettings || got.SettingsSection != "features" || got.WorkTab != "" {
		t.Fatalf("an explicit view over a settings route = %#v", got)
	}
}

func TestASessionNamedAloneOpensInItsOwnDestination(t *testing.T) {
	for _, check := range []struct{ route, session, want string }{
		{session: "agent-20261110-171755-5b30", want: protocol.TabAgent},
		{session: "ask-20261110-094200-a17c", want: protocol.TabAsk},
		{route: "ask", session: "agent-20261110-171755-5b30", want: protocol.TabAsk},
		{route: "agent", want: protocol.TabAgent},
		{want: ""},
	} {
		if got := target(check.route, "", check.session, "", "", "").Tab; got != check.want {
			t.Errorf("route %q session %q opens %q, want %q", check.route, check.session, got, check.want)
		}
	}
}

// The Teams routes it replaced open the Bots destination; work still opens
// the Work place's projects.
func TestOldTeamsRoutesOpenTheBots(t *testing.T) {
	got := target("teams/mail-desk/mind", "", "", "", "", "")
	if got.Tab != env.TabBots || got.Bots.Bot != "mail-desk" || got.Bots.View != env.BotMind {
		t.Fatalf("team route = %#v", got)
	}
	for route, tab := range map[string]string{"routines": env.TabSchedules, "ledger": env.TabRuns, "dreams": env.TabBots, "bots": env.TabBots} {
		if got := target(route, "", "", "", "", ""); got.Tab != tab || got.Bots.Tab != tab {
			t.Errorf("route %q = %#v, want the %s tab", route, got, tab)
		}
	}
	if got := target("work/task-6f1c2a9e", "", "", "", "", ""); got.Tab != protocol.TabProjects {
		t.Fatalf("work route = %#v", got)
	}
	if got := target("runs/mail-desk/run-1", "", "", "", "", ""); got.Bots.Bot != "mail-desk" || got.Bots.Run != "run-1" {
		t.Fatalf("run route = %#v", got)
	}
}

func TestOniRoutesOpenTheOniArea(t *testing.T) {
	for _, check := range []struct{ route, open, want string }{
		{route: "oni", want: ""},
		{route: "oni/kura/keys/new", want: "kura/keys/new"},
		{route: "/oni/models/usage/", want: "models/usage"},
		{route: "kura", want: "kura"},
		{route: "activity", want: "activity"},
		{route: "approvals/grants", want: "approvals/grants"},
		{route: "oni/widgets", want: "widgets"},
		{open: "kura", want: "kura"},
		{open: "kura/logins", want: "kura/logins"},
		{open: "oni/models", want: "models"},
		{route: "ask", open: "knowledge", want: "knowledge"},
	} {
		got := target(check.route, check.open, "", "", "", "")
		if got.Tab != env.TabOni || got.Oni != check.want {
			t.Errorf("route %q open %q = %#v, want the Oni area at %q", check.route, check.open, got, check.want)
		}
	}
	if got := target("", "", "", "", "", ""); got != (shell.Target{}) {
		t.Fatalf("no route named a place: %#v", got)
	}
}

func TestASecondLaunchHandsItsRouteToTheWindowAndExits(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	first, primary, err := launch.Acquire("")
	if err != nil || !primary {
		t.Fatalf("the first launch is not the instance: primary %v, %v", primary, err)
	}
	defer first.Close()
	code, err := Run([]string{"--open", "kura"})
	if code != 0 || err != nil {
		t.Fatalf("the second launch: code %d, %v", code, err)
	}
	select {
	case route := <-first.Routes():
		if got := shell.ParseRoute(route); got.Tab != env.TabOni || got.Oni != "kura" {
			t.Fatalf("the window was handed %q", route)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the window was handed nothing")
	}
}

func TestALiveWindowRefusesAPinnedLook(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if code, err := Run([]string{"--design", "material"}); code != 2 || err == nil {
		t.Fatalf("a pinned look for the window: code %d, %v", code, err)
	}
}
