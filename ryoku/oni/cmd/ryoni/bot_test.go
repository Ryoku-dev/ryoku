package main

import (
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
