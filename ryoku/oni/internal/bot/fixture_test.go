package bot

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/acp/acptest"
	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/chat"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// TestMain doubles as the bots' harness: the scripted ACP agent.
func TestMain(m *testing.M) {
	if os.Getenv("BOT_TEST_AGENT") == "1" {
		a := &acptest.Agent{Dir: os.Getenv("ACPSTUB_DIR")}
		if err := a.Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// clock is the bots' wall clock, moved by the test.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

type fixture struct {
	t        *testing.T
	home     string
	clock    *fakeClock
	broker   *approve.Broker
	sessions *assist.Sessions
	host     *chat.Host
	bots     *Bots
	kura     bool

	mu      sync.Mutex
	wakes   []time.Time
	notices []string
	events  []wire.BotsEvent
	prechk  func(command string) error
	trig    []Triggers
	grants  *fakeGrants
	gone    []string
}

// newFixture registers the scripted agent as harness "stub", unshielded,
// and opens a chat host and the bots over it.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := harnesstest.Home(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	off := false
	rec := harness.Record{ID: "stub", Name: "Stub", Command: self, Driver: harness.DriverGeneric, AcpCommand: self, Shield: &off,
		AcpEnv: []string{"BOT_TEST_AGENT=1", "ACPSTUB_DIR=" + filepath.Join(home, "agent")}}
	if _, err := harness.Add(rec); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, home: home, clock: &fakeClock{now: time.Date(2026, 12, 7, 8, 59, 0, 0, time.Local)}}
	f.broker, err = approve.New(approve.Options{
		RulesPath: filepath.Join(home, "rules.json"), Now: f.clock.Now,
		Resolved: func(a wire.Approval, verdict string, answered bool) {
			if f.bots != nil {
				f.bots.ApprovalResolved(a, verdict, answered)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.sessions = assist.NewSessions(assist.SessionDeps{})
	oni := settings.Defaults()
	f.host = chat.Open(chat.Options{
		Sessions: f.sessions, Broker: f.broker, Dir: filepath.Join(home, "chats"), Log: io.Discard,
		Settings: func() settings.Oni { return oni }, CancelGrace: 3 * time.Second,
	})
	f.open()
	t.Cleanup(func() {
		f.bots.Close()
		f.host.Close()
		f.sessions.CloseAll()
	})
	return f
}

// open opens the bots, as a starting onid does.
func (f *fixture) open() {
	if f.grants == nil {
		f.grants = &fakeGrants{}
	}
	f.bots = Open(Options{
		Chats: f.host, Broker: f.broker, Sessions: f.sessions, Now: f.clock.Now, Log: io.Discard,
		DreamsHome: filepath.Join(f.home, "Dreams"), Grants: f.grants,
		Triggers: func(t Triggers) {
			f.mu.Lock()
			f.trig = append(f.trig, t)
			f.mu.Unlock()
		},
		Forgotten: func(id string) {
			f.mu.Lock()
			f.gone = append(f.gone, id)
			f.mu.Unlock()
		},
		Changed: func(ev wire.BotsEvent) {
			f.mu.Lock()
			f.events = append(f.events, ev)
			f.mu.Unlock()
		},
		Wake: func(at time.Time) {
			f.mu.Lock()
			f.wakes = append(f.wakes, at)
			f.mu.Unlock()
		},
		Notice: func(level, title, body string) {
			f.mu.Lock()
			f.notices = append(f.notices, title)
			f.mu.Unlock()
		},
		KuraLocked: func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.kura
		},
		Precheck: func(ctx context.Context, rec wire.Bot, p chat.BotProfile, command string) error {
			f.mu.Lock()
			fn := f.prechk
			f.mu.Unlock()
			if fn == nil {
				return nil
			}
			return fn(command)
		},
	})
	f.host.SetBots(f.bots)
}

func (f *fixture) lastWake() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.wakes) == 0 {
		return time.Time{}
	}
	return f.wakes[len(f.wakes)-1]
}

// bot makes a bot on the stub harness.
func (f *fixture) bot(name string) wire.Bot {
	f.t.Helper()
	rec, err := f.bots.Create(wire.BotCreateArgs{Name: name, Harness: "stub", Soul: "I keep " + name + " tidy.\n"})
	if err != nil {
		f.t.Fatal(err)
	}
	return rec
}

// daily adds a schedule at 09:00 every day.
func (f *fixture) daily(id, brief string, edit ...func(*wire.BotSchedule)) wire.BotSchedule {
	f.t.Helper()
	s := wire.BotSchedule{Title: "Morning", Brief: brief, When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * *"}, Enabled: true}
	for _, fn := range edit {
		fn(&s)
	}
	got, err := f.bots.PutSchedule(id, s, true)
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

// waitRun waits until bot id has a run that ok accepts.
func (f *fixture) waitRun(id string, ok func(wire.BotRun) bool) wire.BotRun {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := f.bots.Runs(wire.BotRunsArgs{ID: id})
		if err != nil {
			f.t.Fatal(err)
		}
		for _, r := range res.Runs {
			if ok(r) {
				// a run's file is written before the rest of its ending
				// (task, cards, schedule), all under the lock
				f.bots.mu.Lock()
				f.bots.mu.Unlock() //nolint:staticcheck // waits out the ending
				return r
			}
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("timed out waiting for a run; runs: %+v", res.Runs)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func status(s string) func(wire.BotRun) bool {
	return func(r wire.BotRun) bool { return r.Status == s }
}

// waitApproval waits for a waiting bot approval.
func (f *fixture) waitApproval() wire.Approval {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		for _, a := range f.broker.Pending() {
			if a.Kind == approve.KindBot {
				return a
			}
		}
		if time.Now().After(deadline) {
			f.t.Fatal("timed out waiting for a bot approval")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitSession waits until chat id's harness runs and returns its session.
func (f *fixture) waitSession(id string) string {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if s := f.host.SessionOf(id); s != "" {
			return s
		}
		if time.Now().After(deadline) {
			f.t.Fatal("timed out waiting for the run's harness")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (f *fixture) cards(kind string) []wire.BotCard {
	var out []wire.BotCard
	for _, c := range f.bots.Inbox().Cards {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

func (f *fixture) noticed(title string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.notices, title)
}

// onTheHour reports a wake for a fire on the hour: at most a minute late,
// the spread each schedule gets.
func onTheHour(got, want time.Time) bool {
	return !got.Before(want) && !got.After(want.Add(wire.BotJitterMax))
}

// lastTriggers is what the shell was last told to watch.
func (f *fixture) lastTriggers() Triggers {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.trig) == 0 {
		return Triggers{}
	}
	return f.trig[len(f.trig)-1]
}

// prompts are every prompt the scripted agent took, in every session.
func (f *fixture) prompts() string {
	entries, _ := os.ReadDir(filepath.Join(f.home, "agent"))
	var sb strings.Builder
	for _, e := range entries {
		var s struct {
			Prompts []string `json:"prompts"`
		}
		if data, err := os.ReadFile(filepath.Join(f.home, "agent", e.Name())); err == nil && json.Unmarshal(data, &s) == nil {
			sb.WriteString(strings.Join(s.Prompts, "\n---\n"))
		}
	}
	return sb.String()
}

// waitFor waits until ok holds.
func (f *fixture) waitFor(what string, ok func() bool) {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			f.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// release lets a turn that holds till go end.
func (f *fixture) release() {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.home, "agent", "go"), nil, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// fakeGrants is Kura's side of the bots' grants.
type fakeGrants struct {
	mu     sync.Mutex
	grants []wire.KuraGrant
}

func (g *fakeGrants) Grants(_ context.Context, requester string) (wire.BotGrantsResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := wire.BotGrantsResult{}
	for _, x := range g.grants {
		if x.Requester == requester {
			out.Grants = append(out.Grants, x)
		}
	}
	return out, nil
}

func (g *fakeGrants) RevokeGrant(_ context.Context, requester, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, x := range g.grants {
		if x.ID == id && x.Requester == requester {
			g.grants = slices.Delete(g.grants, i, i+1)
			return nil
		}
	}
	return wire.NewError(wire.CodeNotFound, "There is no such grant.")
}
