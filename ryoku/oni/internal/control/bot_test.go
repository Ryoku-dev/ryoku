package control

import (
	"testing"

	"ryoku/oni/wire"
)

// onid tells the shell when its bots next need it: on the link as it
// starts, and again when a schedule changes; a fire from the shell is
// taken. Making and changing bots is the person's alone.
func TestBotsWakeTheShellAndStayThePersons(t *testing.T) {
	home(t, nil)
	r := start(t, nil)
	if w := r.shell.next(t, "wake"); w["at"] != float64(0) {
		t.Fatalf("first wake with no bots = %v", w)
	}
	admin := dial(t, wire.SideAdmin)
	var rec wire.Bot
	if err := do(t, admin, wire.OpBotCreate, wire.BotCreateArgs{Name: "Morning", Harness: "claude"}, &rec); err != nil {
		t.Fatal(err)
	}
	sched := wire.BotSchedule{Title: "Brief", Brief: "Say what is on today.", When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * *"}, Enabled: true}
	var got wire.BotSchedule
	if err := do(t, admin, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: rec.ID, Schedule: sched}, &got); err != nil {
		t.Fatal(err)
	}
	if got.NextRun == nil {
		t.Fatalf("schedule = %+v", got)
	}
	w := r.shell.next(t, "wake")
	if at, _ := w["at"].(float64); int64(at) != got.NextRun.UnixMilli() {
		t.Fatalf("wake = %v, want %d", w, got.NextRun.UnixMilli())
	}
	r.shell.send(t, map[string]any{"t": "fire"})
	var runs wire.BotRunsResult
	if err := do(t, admin, wire.OpBotRuns, wire.BotRunsArgs{}, &runs); err != nil || len(runs.Runs) != 0 {
		t.Fatalf("runs after a fire with nothing due = %+v, %v", runs, err)
	}

	// a harness session reaches neither the person's ops nor a bot's verbs
	_, token := session(t, admin)
	admin.SetSession(token)
	wantCode(t, do(t, admin, wire.OpBotCreate, wire.BotCreateArgs{Name: "Sneaky", Harness: "claude"}, nil), wire.CodeDenied)
	agent := dial(t, wire.SideAgent)
	agent.SetSession(token)
	wantCode(t, do(t, agent, wire.OpBotAgent, wire.BotAgentArgs{Verb: "task", Args: []string{"list"}}, nil), wire.CodeDenied)
	plain := dial(t, wire.SideAgent)
	wantCode(t, do(t, plain, wire.OpBotAgent, wire.BotAgentArgs{Verb: "remember", Text: "x"}, nil), wire.CodeDenied)
	admin.SetSession("")
	var list wire.BotListResult
	if err := do(t, admin, wire.OpBotList, wire.Empty{}, &list); err != nil || len(list.Bots) != 1 {
		t.Fatalf("bots = %+v, %v", list, err)
	}
}
