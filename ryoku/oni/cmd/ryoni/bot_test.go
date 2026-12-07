package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// A bot's run reaches its verbs on the agent side with the words before
// "--" and the text after it, or on standard input; the person's bot verbs
// go to the admin side.
func TestBotVerbs(t *testing.T) {
	cwd := t.TempDir()
	agent := wire.BotAgentResult{OK: true, Next: "Reported. End your turn now."}
	for _, tc := range []verbCase{
		{args: []string{"bot", "report", "--quiet", "--", "Nothing", "new."}, side: wire.SideAgent, op: wire.OpBotAgent,
			want: wire.BotAgentArgs{Verb: "report", Args: []string{"--quiet"}, Text: "Nothing new."}, result: agent},
		{args: []string{"bot", "ask", "--option", "Yes", "--option", "No", "--", "-"}, stdin: "Ship it?", side: wire.SideAgent, op: wire.OpBotAgent,
			want: wire.BotAgentArgs{Verb: "ask", Args: []string{"--option", "Yes", "--option", "No"}, Text: "Ship it?"}, result: agent},
		{args: []string{"bot", "task", "set", "t-1", "--expected-version", "2", "--status", "done"}, side: wire.SideAgent, op: wire.OpBotAgent,
			want: wire.BotAgentArgs{Verb: "task", Args: []string{"set", "t-1", "--expected-version", "2", "--status", "done"}}, result: agent},
		{args: []string{"bot", "list"}, side: wire.SideAdmin, op: wire.OpBotList, want: wire.Empty{}, result: wire.BotListResult{Bots: []wire.BotSummary{}}},
		{args: []string{"bot", "new", "Morning", "brief", "--harness=omp", "--mode=auto"}, side: wire.SideAdmin, op: wire.OpBotCreate,
			want: wire.BotCreateArgs{Name: "Morning brief", Harness: "omp", Mode: "auto"}, result: wire.Bot{ID: "morning-brief"}},
		{args: []string{"bot", "set", "morning"}, stdin: `{"notify":"all"}`, side: wire.SideAdmin, op: wire.OpBotUpdate,
			want: map[string]any{"id": "morning", "notify": "all"}, result: wire.Bot{ID: "morning"}},
		{args: []string{"bot", "start", "morning", "--schedule=s-1", "--", "and", "the", "mail"}, side: wire.SideAdmin, op: wire.OpBotRun,
			want: wire.BotRunArgs{ID: "morning", Schedule: "s-1", Text: "and the mail"}, result: wire.BotRun{ID: "r-1"}},
		{args: []string{"bot", "runs", "morning", "--status=done", "--limit=5"}, side: wire.SideAdmin, op: wire.OpBotRuns,
			want: wire.BotRunsArgs{ID: "morning", Status: "done", Limit: 5}, result: wire.BotRunsResult{Runs: []wire.BotRun{}}},
		{args: []string{"bot", "schedule", "remove", "morning", "s-1"}, side: wire.SideAdmin, op: wire.OpBotScheduleDelete,
			want: wire.BotScheduleRef{ID: "morning", Schedule: "s-1"}, result: wire.Empty{}},
		{args: []string{"bot", "schedule", "preview", "0", "9", "*", "*", "1-5"}, side: wire.SideAdmin, op: wire.OpBotSchedulePreview,
			want: wire.BotPreviewArgs{When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * 1-5"}}, result: wire.BotPreview{Sentence: "Every weekday at 09:00"}},
		{args: []string{"bot", "accept", "c-1"}, side: wire.SideAdmin, op: wire.OpBotProposalAccept, want: wire.IDArgs{ID: "c-1"}, result: wire.BotCard{ID: "c-1"}},
		{args: []string{"bot", "present", "--title", "The site", "--file", "index.html", "--", "It", "is", "built."}, side: wire.SideAgent, op: wire.OpBotAgent,
			want: wire.BotAgentArgs{Verb: "present", Args: []string{"--title", "The site", "--file", "index.html"}, Text: "It is built."}, result: agent},
		{args: []string{"bot", "hire", "Painter", "--why", "drawings", "--", "-"}, stdin: "Draw the pages.", side: wire.SideAgent, op: wire.OpBotAgent,
			want: wire.BotAgentArgs{Verb: "hire", Args: []string{"Painter", "--why", "drawings"}, Text: "Draw the pages."}, result: agent},
		{args: []string{"bot", "clear", "morning"}, side: wire.SideAdmin, op: wire.OpBotTaskClear,
			want: wire.IDArgs{ID: "morning"}, result: wire.BotTaskClearResult{Removed: 2}},
		{args: []string{"bot", "stop", "morning", "r-1"}, side: wire.SideAdmin, op: wire.OpBotRunStop,
			want: wire.BotRunRef{ID: "morning", Run: "r-1"}, result: wire.BotRun{ID: "r-1"}},
		{args: []string{"bot", "settings"}, side: wire.SideAdmin, op: wire.OpBotSettings, want: wire.Empty{}, result: wire.BotSettings{}},
		{args: []string{"bot", "templates"}, side: wire.SideAdmin, op: wire.OpBotTemplates, want: wire.Empty{}, result: wire.BotTemplatesResult{}},
		{args: []string{"bot", "new", "--template=morning-brief"}, side: wire.SideAdmin, op: wire.OpBotCreate,
			want: wire.BotCreateArgs{Template: "morning-brief"}, result: wire.Bot{ID: "morning-brief"}},
		{args: []string{"bot", "memory", "add", "morning", "--", "The", "office", "opens", "at", "nine."}, side: wire.SideAdmin, op: wire.OpBotMemoryAdd,
			want: wire.BotMemoryArgs{ID: "morning", Text: "The office opens at nine."}, result: wire.BotMemoryResult{}},
		{args: []string{"bot", "memory", "undo", "morning", "m-1"}, side: wire.SideAdmin, op: wire.OpBotMemoryUndo,
			want: wire.BotMemoryUndoArgs{ID: "morning", Entry: "m-1"}, result: wire.BotMemoryResult{}},
		{args: []string{"bot", "skill", "add", "morning", "skills/tidy", "--name=tidy"}, side: wire.SideAdmin, op: wire.OpBotSkillAdd,
			want: wire.BotSkillAddArgs{ID: "morning", Dir: filepath.Join(cwd, "skills/tidy"), Name: "tidy"}, result: wire.BotSkill{Name: "tidy"}},
		{args: []string{"bot", "skill", "off", "morning", "tidy"}, side: wire.SideAdmin, op: wire.OpBotSkillSet,
			want: wire.BotSkillSetArgs{ID: "morning", Name: "tidy", Enabled: false}, result: wire.BotSkill{Name: "tidy"}},
		{args: []string{"bot", "grant", "revoke", "morning", "g-1"}, side: wire.SideAdmin, op: wire.OpBotGrantRevoke,
			want: wire.BotGrantRef{ID: "morning", Grant: "g-1"}, result: wire.Empty{}},
		{args: []string{"bot", "schedule", "secret", "morning", "s-1"}, side: wire.SideAdmin, op: wire.OpBotScheduleSecret,
			want: wire.BotScheduleRef{ID: "morning", Schedule: "s-1"}, result: wire.BotHookSecret{}},
		{args: []string{"bot", "dreams", "new", "--month-tokens=5000", "--", "A", "site", "for", "the", "bakery"}, side: wire.SideAdmin, op: wire.OpBotDreamCreate,
			want: wire.BotDreamCreateArgs{Statement: "A site for the bakery", MonthTokens: 5000}, result: wire.BotDreamResult{}},
		{args: []string{"bot", "dreams", "notes", "baker", "t-1", "--", "Make", "it", "blue."}, side: wire.SideAdmin, op: wire.OpBotDreamAnswer,
			want: wire.BotDreamAnswerArgs{ID: "baker", Task: "t-1", Verdict: wire.BotDreamNotes, Note: "Make it blue."}, result: wire.BotTask{}},
		{args: []string{"bot", "dreams", "accept", "baker", "t-1"}, side: wire.SideAdmin, op: wire.OpBotDreamAnswer,
			want: wire.BotDreamAnswerArgs{ID: "baker", Task: "t-1", Verdict: wire.BotDreamAccepted}, result: wire.BotTask{}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			t.Chdir(cwd)
			f := newFakeOni(t, answer(map[string]any{tc.op: tc.result}))
			code, _, stderr := ryoni(t, tc.stdin, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			seen := f.seen()
			if len(seen) != 1 || seen[0].side != tc.side || seen[0].req.Op != tc.op || !sameJSON(t, seen[0].req.Args, tc.want) {
				t.Fatalf("sent %+v", seen)
			}
		})
	}
}

// Inside a shielded session the agent verbs still reach onid; the person's
// are refused at once.
func TestBotVerbsInsideAShield(t *testing.T) {
	isolate(t)
	t.Setenv("ONI_SESSION", "oni-session-token")
	f := newFakeOniOn(t, answer(map[string]any{wire.OpBotAgent: wire.BotAgentResult{OK: true}}), wire.SideAgent)
	if code, _, stderr := ryoni(t, "", "bot", "remember", "--", "The", "disk", "is", "Atlas."); code != 0 {
		t.Fatalf("remember: exit %d, %q", code, stderr)
	}
	if code, _, stderr := ryoni(t, "", "bot", "list"); code != 1 || !strings.Contains(stderr, "only the agent commands work") {
		t.Fatalf("list inside a shield: exit %d, %q", code, stderr)
	}
	if len(f.seen()) != 1 {
		t.Fatalf("sent %+v", f.seen())
	}
}

// Settings set and pause --all read what every bot shares, change what
// they say and give the rest back as it was.
func TestBotSettingsVerbs(t *testing.T) {
	cwd := t.TempDir()
	current := wire.BotSettings{MaxRunning: 2, KeepDays: 30, Wake: true, Hidden: []string{"/home/x/Private"},
		Defaults: wire.BotDefaults{Mode: "ask", Notify: "needs", WarnPercent: 80, ApprovalHours: 24}}
	for _, tc := range []struct {
		args  []string
		stdin string
		want  func(*wire.BotSettings)
	}{
		{args: []string{"bot", "settings", "set"}, stdin: `{"maxRunning":3,"wake":false}`,
			want: func(s *wire.BotSettings) { s.MaxRunning, s.Wake = 3, false }},
		{args: []string{"bot", "pause", "--all"}, want: func(s *wire.BotSettings) { s.Paused = true }},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolate(t)
			t.Chdir(cwd)
			f := newFakeOni(t, answer(map[string]any{wire.OpBotSettings: current, wire.OpBotSettingsSet: current}))
			if code, _, stderr := ryoni(t, tc.stdin, tc.args...); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			want := current
			want.Hidden = slices.Clone(current.Hidden)
			tc.want(&want)
			seen := f.seen()
			if len(seen) != 2 || seen[0].req.Op != wire.OpBotSettings || seen[1].req.Op != wire.OpBotSettingsSet || !sameJSON(t, seen[1].req.Args, want) {
				t.Fatalf("sent %+v", seen)
			}
		})
	}
}
