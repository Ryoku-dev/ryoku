package control

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/internal/paths"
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

// onid tells the shell what to watch for event schedules, and a webhook
// call or a change the shell passes on starts the schedule's run; a
// payload file outside onid's hooks folder is refused.
func TestBotEventsReachTheBots(t *testing.T) {
	home(t, nil)
	r := start(t, nil)
	if tr := r.shell.next(t, "triggers"); tr["port"] != nil || len(tr["hooks"].([]any)) != 0 || len(tr["events"].([]any)) != 0 {
		t.Fatalf("first triggers with no bots = %v", tr)
	}
	admin := dial(t, wire.SideAdmin)
	var rec wire.Bot
	if err := do(t, admin, wire.OpBotCreate, wire.BotCreateArgs{Name: "Hooked", Harness: "claude"}, &rec); err != nil {
		t.Fatal(err)
	}
	var hook wire.BotSchedule
	sched := wire.BotSchedule{Title: "Deploys", Brief: "Say what was deployed.", Enabled: true,
		When: wire.BotWhen{Kind: wire.BotWhenEvent, Event: &wire.BotEvent{Source: wire.BotEventWebhook}}}
	if err := do(t, admin, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: rec.ID, Schedule: sched}, &hook); err != nil {
		t.Fatal(err)
	}
	e := hook.When.Event
	tr := r.shell.next(t, "triggers")
	hooks, _ := tr["hooks"].([]any)
	if tr["port"] != float64(wire.BotHookPort) || len(hooks) != 1 || hooks[0].(map[string]any)["hash"] != e.SecretHash || e.Secret == "" {
		t.Fatalf("triggers = %v for %+v", tr, e)
	}
	run, err := paths.Runtime()
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "hook-x")
	if err := os.WriteFile(outside, []byte("from elsewhere"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.shell.send(t, map[string]any{"t": "hook", "id": e.Hook, "file": outside})
	if err := os.MkdirAll(filepath.Join(run, "hooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(run, "hooks", "hook-1")
	if err := os.WriteFile(payload, []byte("v2 is out"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.shell.send(t, map[string]any{"t": "hook", "id": e.Hook, "file": payload})
	runs := waitRuns(t, admin, rec.ID, 1)
	if runs[0].Trigger != wire.BotTriggerEvent || runs[0].Event != wire.BotEventWebhook {
		t.Fatalf("run = %+v", runs[0])
	}
	if _, err := os.Stat(payload); !os.IsNotExist(err) {
		t.Fatalf("the payload file was kept: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("a file outside the hooks folder was touched: %v", err)
	}

	usb := wire.BotSchedule{Title: "Stick", Brief: "Back up the stick.", Enabled: true,
		When: wire.BotWhen{Kind: wire.BotWhenEvent, Event: &wire.BotEvent{Source: wire.BotEventUSB, On: wire.BotOnAdded}}}
	var other wire.Bot
	if err := do(t, admin, wire.OpBotCreate, wire.BotCreateArgs{Name: "Backup", Harness: "claude"}, &other); err != nil {
		t.Fatal(err)
	}
	if err := do(t, admin, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: other.ID, Schedule: usb}, nil); err != nil {
		t.Fatal(err)
	}
	if tr := r.shell.next(t, "triggers"); len(tr["events"].([]any)) != 1 {
		t.Fatalf("triggers with a usb schedule = %v", tr)
	}
	r.shell.send(t, map[string]any{"t": "event", "source": "usb", "change": "added", "data": `{"device":"1-2"}`})
	if runs := waitRuns(t, admin, other.ID, 1); runs[0].Event != "usb added" {
		t.Fatalf("usb run = %+v", runs[0])
	}

	var tpl wire.BotTemplatesResult
	if err := do(t, admin, wire.OpBotTemplates, wire.Empty{}, &tpl); err != nil || len(tpl.Templates) != 8 {
		t.Fatalf("templates = %d, %v", len(tpl.Templates), err)
	}
	var grants wire.BotGrantsResult
	if err := do(t, admin, wire.OpBotGrants, wire.IDArgs{ID: rec.ID}, &grants); err != nil || len(grants.Grants) != 0 {
		t.Fatalf("grants without a Kura = %+v, %v", grants, err)
	}
}

// waitRuns waits until bot id has n runs.
func waitRuns(t *testing.T, admin *client.Conn, id string, n int) []wire.BotRun {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var runs wire.BotRunsResult
		if err := do(t, admin, wire.OpBotRuns, wire.BotRunsArgs{ID: id}, &runs); err != nil {
			t.Fatal(err)
		}
		if len(runs.Runs) >= n {
			return runs.Runs
		}
		if time.Now().After(deadline) {
			t.Fatalf("bot %s has runs %+v, want %d", id, runs.Runs, n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
