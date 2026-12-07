package chat

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/acp/acptest"
	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/harness/harnesstest"
	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/internal/system/assist"
	"ryoku/oni/wire"
)

// TestMain doubles as the chats' harness: the scripted ACP agent.
func TestMain(m *testing.M) {
	if os.Getenv("CHAT_TEST_AGENT") == "1" {
		a := &acptest.Agent{Dir: os.Getenv("ACPSTUB_DIR"), NoResume: os.Getenv("ACPSTUB_NO_RESUME") == "1", Fork: os.Getenv("ACPSTUB_FORK") == "1"}
		if err := a.Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// desk plays the person at the desktop: it records every approval shown
// and answers with what answer returns, "" leaving it waiting.
type desk struct {
	mu     sync.Mutex
	shown  []wire.Approval
	ended  []string
	answer func(wire.Approval) string
	b      *approve.Broker
}

func (d *desk) Show(a wire.Approval) error {
	d.mu.Lock()
	d.shown = append(d.shown, a)
	fn := d.answer
	d.mu.Unlock()
	if fn != nil {
		if v := fn(a); v != "" {
			go func() { _ = d.b.Answer(a.ID, v) }()
		}
	}
	return nil
}

func (d *desk) End(id string) {
	d.mu.Lock()
	d.ended = append(d.ended, id)
	d.mu.Unlock()
}

func (d *desk) seen() []wire.Approval {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]wire.Approval(nil), d.shown...)
}

type fixture struct {
	t        *testing.T
	host     *Host
	desk     *desk
	broker   *approve.Broker
	sessions *assist.Sessions
	dir      string
	work     string
	agentDir string
	oni      settings.Oni
	scrubbed []string
	mu       sync.Mutex
	events   chan wire.ChatEvent
	infos    chan wire.ChatInfo
	cancel   context.CancelFunc
}

// newFixture registers the scripted agent as harness "stub", unshielded,
// and opens a Host over it with a feed that records everything.
func newFixture(t *testing.T, env ...string) *fixture {
	t.Helper()
	home := harnesstest.Home(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, dir: filepath.Join(home, "chats"), work: filepath.Join(home, "work"), agentDir: filepath.Join(home, "agent")}
	off := false
	rec := harness.Record{ID: "stub", Name: "Stub", Command: self, Driver: harness.DriverGeneric, AcpCommand: self, Shield: &off,
		AcpEnv: append([]string{"CHAT_TEST_AGENT=1", "ACPSTUB_DIR=" + f.agentDir}, env...)}
	if _, err := harness.Add(rec); err != nil {
		t.Fatal(err)
	}
	f.oni = settings.Defaults()
	f.desk = &desk{}
	f.broker, err = approve.New(approve.Options{
		Presenter: f.desk, RulesPath: filepath.Join(home, "rules.json"),
		Resolved: func(a wire.Approval, verdict string, answered bool) { f.host.ApprovalResolved(a, verdict, answered) },
		Notify: func(topic string, data any) {
			if ev, ok := data.(wire.ApprovalsEvent); ok && f.host != nil {
				f.host.ApprovalsChanged(ev.Pending)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.desk.b = f.broker
	f.sessions = assist.NewSessions(assist.SessionDeps{})
	f.open()
	t.Cleanup(func() {
		f.close()
		f.sessions.CloseAll()
	})
	return f
}

func (f *fixture) settings() settings.Oni {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.oni
}

func (f *fixture) setSettings(fn func(*settings.Oni)) {
	f.mu.Lock()
	fn(&f.oni)
	f.mu.Unlock()
	f.host.SettingsChanged()
}

// open starts a Host and a feed over every chat.
func (f *fixture) open() {
	f.host = Open(Options{
		Sessions: f.sessions, Broker: f.broker, Dir: f.dir, Log: io.Discard,
		WorkDir:  func(id string) string { return filepath.Join(f.work, id, "work") },
		Settings: f.settings,
		Scrub: func(s string) string {
			f.mu.Lock()
			f.scrubbed = append(f.scrubbed, s)
			f.mu.Unlock()
			return strings.ReplaceAll(s, "kura-value-7", "[KURA_ITEM]")
		},
		CancelGrace: 3 * time.Second,
		IdleUnit:    50 * time.Millisecond,
	})
	f.events = make(chan wire.ChatEvent, 4096)
	f.infos = make(chan wire.ChatInfo, 4096)
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	go func() {
		_ = f.host.Feed(ctx, nil, func(event string, data any) error {
			switch event {
			case wire.EventChatEvent:
				f.events <- data.(wire.ChatEvent)
			case wire.EventChatInfo:
				f.infos <- data.(wire.ChatInfo)
			}
			return nil
		})
	}()
	// the feed registers before the first chat starts
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.host.mu.Lock()
		n := len(f.host.feeds)
		f.host.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fixture) close() {
	if f.cancel != nil {
		f.cancel()
	}
	f.host.Close()
}

// until reads the feed until cond holds for an event of chat id and
// returns every event of id read on the way.
func (f *fixture) until(id string, cond func(wire.ChatEvent) bool) []wire.ChatEvent {
	f.t.Helper()
	var seen []wire.ChatEvent
	timeout := time.After(30 * time.Second)
	for {
		select {
		case ev := <-f.events:
			if ev.Session != id {
				continue
			}
			seen = append(seen, ev)
			if cond(ev) {
				return seen
			}
		case <-timeout:
			f.t.Fatalf("timed out; events so far: %s", kinds(seen))
		}
	}
}

func kinds(evs []wire.ChatEvent) string {
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Kind+":"+string(ev.Data))
	}
	return strings.Join(out, "\n")
}

func isKind(kind string) func(wire.ChatEvent) bool {
	return func(ev wire.ChatEvent) bool { return ev.Kind == kind }
}

// waitState polls the chat until it is in state.
func (f *fixture) waitState(id, state string) wire.ChatInfo {
	f.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		c, err := f.host.get(id)
		if err != nil {
			f.t.Fatal(err)
		}
		info := c.snapshot()
		if info.State == state {
			return info
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("chat %s stayed %s (%s), want %s", id, info.State, info.Error, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *fixture) newChat(args wire.ChatNewArgs) wire.ChatInfo {
	f.t.Helper()
	if args.Harness == "" {
		args.Harness = "stub"
	}
	info, err := f.host.New(args)
	if err != nil {
		f.t.Fatal(err)
	}
	f.waitState(info.ID, wire.ChatIdle)
	return info
}

// turn sends text and returns the turn's events up to its end.
func (f *fixture) turn(id, text string) []wire.ChatEvent {
	f.t.Helper()
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: id, Text: text}); err != nil {
		f.t.Fatal(err)
	}
	return f.until(id, isKind(wire.ChatEvTurnEnd))
}

// said joins the text deltas of evs.
func said(evs []wire.ChatEvent) string {
	var b strings.Builder
	for _, ev := range evs {
		if ev.Kind == wire.ChatEvText {
			var d wire.ChatTextData
			_ = json.Unmarshal(ev.Data, &d)
			b.WriteString(d.Delta)
		}
	}
	return b.String()
}

func dataOf[T any](t *testing.T, ev wire.ChatEvent) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(ev.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func find(evs []wire.ChatEvent, kind string) []wire.ChatEvent {
	var out []wire.ChatEvent
	for _, ev := range evs {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

func TestChatStreamsATurnAndKeepsItsTranscript(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{Title: "First"})
	if !strings.HasPrefix(info.ID, "ask-") || info.Kind != wire.ChatKindAsk || info.Mode != wire.ChatModeAsk || info.Cwd != filepath.Join(f.work, info.ID, "work") {
		t.Fatalf("info %+v", info)
	}
	if _, err := os.Stat(filepath.Join(info.Cwd, "AGENTS.md")); err != nil {
		t.Fatal("an ask chat's folder has no persona")
	}
	evs := f.turn(info.ID, "hello   there")
	if got := said(evs); got != "You said: hello there." {
		t.Fatalf("said %q\n%s", got, kinds(evs))
	}
	end := dataOf[wire.ChatTurnEndData](t, evs[len(evs)-1])
	if end.Turn != 1 || end.Stop != wire.ChatStopEnd || end.Usage == nil || end.Usage.Output != 7 {
		t.Fatalf("turn end %+v", end)
	}
	for i := 1; i < len(evs); i++ {
		if evs[i].Seq != evs[i-1].Seq+1 {
			t.Fatalf("sequence jumps from %d to %d", evs[i-1].Seq, evs[i].Seq)
		}
	}
	got := f.waitState(info.ID, wire.ChatIdle)
	if got.Turns != 1 || !got.Unread || got.Preview != "You said: hello there." || got.Model != "stub/fast" || !got.Alive || got.TurnStarted != nil {
		t.Fatalf("summary %+v", got)
	}
	if _, err := f.host.Read(info.ID); err != nil {
		t.Fatal(err)
	}
	att, err := f.host.Attach(wire.ChatAttachArgs{ID: info.ID, Since: 0})
	if err != nil || att.Info.Unread || len(att.Events) != int(att.Info.LastSeq) || att.More {
		t.Fatalf("attach %+v %v", att.Info, err)
	}
	page, _ := f.host.Attach(wire.ChatAttachArgs{ID: info.ID, Since: 2, Limit: 2})
	if len(page.Events) != 2 || page.Events[0].Seq != 3 || !page.More {
		t.Fatalf("page %+v", page)
	}
	f.close()
	kept, err := readEvents(filepath.Join(f.dir, info.ID))
	if err != nil {
		t.Fatal(err)
	}
	texts := find(kept, wire.ChatEvText)
	if len(texts) != 1 || dataOf[wire.ChatTextData](t, texts[0]).Delta != "You said: hello there." || kept[len(kept)-1].Kind != wire.ChatEvTurnEnd {
		t.Fatalf("kept transcript merges deltas of one message into one line: %s", kinds(kept))
	}
	data, err := os.ReadFile(filepath.Join(f.dir, info.ID, "meta.json"))
	if err != nil || !strings.Contains(string(data), `"turn": 1`) {
		t.Fatalf("meta %s %v", data, err)
	}
	if st, _ := os.Stat(filepath.Join(f.dir, info.ID, "events.jsonl")); st.Mode().Perm() != 0o600 {
		t.Fatalf("transcript mode %v", st.Mode())
	}
}

func TestChatPermissionGoesToThePerson(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "run with permission"}); err != nil {
		t.Fatal(err)
	}
	evs := f.until(info.ID, isKind(wire.ChatEvPermission))
	perm := dataOf[wire.ChatPermissionData](t, evs[len(evs)-1])
	if perm.Kind != "execute" || perm.Input != "make test" || len(perm.Options) != 3 || perm.Call != "call-1" {
		t.Fatalf("permission %+v", perm)
	}
	f.waitState(info.ID, wire.ChatWaiting)
	// the same question is on the desktop, with a long wait
	var shown wire.Approval
	waitFor(t, func() bool {
		s := f.desk.seen()
		if len(s) == 1 {
			shown = s[0]
		}
		return len(s) == 1
	})
	if shown.Kind != approve.KindAgent || shown.Title != "Stub wants to run a command." || shown.Subject != "make test" ||
		shown.Expires-shown.Created != approve.AgentTTL.Milliseconds() || shown.Requester.Harness != "stub" || shown.Requester.Session == "" {
		t.Fatalf("approval %+v", shown)
	}
	if err := f.host.Permission(wire.ChatPermissionArgs{ID: info.ID, Request: perm.Request, Option: "nope"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown option: %v", err)
	}
	// answered in the chat with the exact option offered
	if err := f.host.Permission(wire.ChatPermissionArgs{ID: info.ID, Request: perm.Request, Option: "allow-always"}); err != nil {
		t.Fatal(err)
	}
	evs = f.until(info.ID, isKind(wire.ChatEvTurnEnd))
	res := dataOf[wire.ChatPermissionResolvedData](t, find(evs, wire.ChatEvPermissionResolved)[0])
	if res.Request != perm.Request || res.Option != "allow-always" || res.Outcome != wire.ChatOutcomeSelected || res.By != wire.ChatByUser {
		t.Fatalf("resolved %+v", res)
	}
	if !strings.Contains(said(evs), "allowed with allow-always") {
		t.Fatalf("the harness got %q", said(evs))
	}
	if err := f.host.Permission(wire.ChatPermissionArgs{ID: info.ID, Request: perm.Request, Option: "allow-once"}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("a second answer: %v", err)
	}
	// answered on the desktop: deny reaches the harness as its reject
	f.desk.mu.Lock()
	f.desk.answer = func(wire.Approval) string { return wire.VerdictDeny }
	f.desk.mu.Unlock()
	evs = f.turn(info.ID, "permission again")
	if !strings.Contains(said(evs), "not allowed: reject-once") {
		t.Fatalf("after a desktop deny the harness got %q", said(evs))
	}
	if got := f.waitState(info.ID, wire.ChatIdle); got.Pending != 0 {
		t.Fatalf("pending %d", got.Pending)
	}
}

func TestChatModesDecideWithoutAsking(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{Mode: wire.ChatModeReadOnly})
	evs := f.turn(info.ID, "permission please")
	res := dataOf[wire.ChatPermissionResolvedData](t, find(evs, wire.ChatEvPermissionResolved)[0])
	if res.By != wire.ChatByPolicy || res.Option != "reject-once" || len(find(evs, wire.ChatEvNotice)) != 1 {
		t.Fatalf("read-only: %+v\n%s", res, kinds(evs))
	}
	// reading inside the chat's folder needs no question in any mode
	evs = f.turn(info.ID, "read the note")
	if res := dataOf[wire.ChatPermissionResolvedData](t, find(evs, wire.ChatEvPermissionResolved)[0]); res.By != wire.ChatByPolicy || res.Option != "allow-once" {
		t.Fatalf("read: %+v", res)
	}
	if _, err := f.host.SetMode(info.ID, "yolo"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown mode: %v", err)
	}
	if got, err := f.host.SetMode(info.ID, wire.ChatModeAuto); err != nil || got.Mode != wire.ChatModeAuto {
		t.Fatalf("mode %+v %v", got, err)
	}
	evs = f.turn(info.ID, "permission now")
	if !strings.Contains(said(evs), "allowed with allow-once") || len(f.desk.seen()) != 0 {
		t.Fatalf("auto: %q, %d shown", said(evs), len(f.desk.seen()))
	}
}

func TestDecideAllowsOnlyOnePlainOniToolCall(t *testing.T) {
	call := func(kind, input string, locs ...string) (c acp.ToolCall) {
		c.Kind, c.RawInput = kind, json.RawMessage(input)
		for _, l := range locs {
			c.Locations = append(c.Locations, acp.Location{Path: l})
		}
		return c
	}
	for _, tc := range []struct {
		mode string
		call acp.ToolCall
		want decision
	}{
		{wire.ChatModeAsk, call("execute", `{"command":"ryoni tool exec /bin/ls"}`), allow},
		{wire.ChatModeAsk, call("execute", `{"command":"ryoni tool exec /bin/ls; rm -rf ~"}`), ask},
		{wire.ChatModeAsk, call("execute", `{"command":"ryoni tool x $(id)"}`), ask},
		{wire.ChatModeAsk, call("execute", `{"command":"ryoni tool x | sh"}`), ask},
		{wire.ChatModeAsk, call("execute", `{"command":"/tmp/ryoni tool x"}`), ask},
		{wire.ChatModeAsk, call("read", `{"path":"a/b.txt"}`), allow},
		{wire.ChatModeAsk, call("read", `{"path":"../x"}`), ask},
		{wire.ChatModeAsk, call("read", `{}`, "/w/a", "/etc/passwd"), ask},
		{wire.ChatModeAsk, call("search", `{}`, "/w"), allow},
		{wire.ChatModeAsk, call("fetch", `{"url":"https://x"}`), ask},
		{wire.ChatModeReadOnly, call("fetch", `{"url":"https://x"}`), allow},
		{wire.ChatModeReadOnly, call("edit", `{"path":"a"}`, "/w/a"), refuse},
		{wire.ChatModeReadOnly, call("execute", `{"command":"ryoni tool exec /bin/ls"}`), refuse},
		{wire.ChatModeAuto, call("delete", `{"path":"/etc"}`), allow},
	} {
		if got := decide(tc.mode, tc.call, "/w"); got != tc.want {
			t.Errorf("%s %s %s: got %d, want %d", tc.mode, tc.call.Kind, tc.call.RawInput, got, tc.want)
		}
	}
}

func TestChatCancelEndsTheTurnAndWithdrawsQuestions(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "be slow"}); err != nil {
		t.Fatal(err)
	}
	f.until(info.ID, isKind(wire.ChatEvText))
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "again"}); wire.CodeOf(err) != wire.CodeBusy {
		t.Fatalf("a prompt during a turn: %v", err)
	}
	if _, err := f.host.Cancel(info.ID); err != nil {
		t.Fatal(err)
	}
	evs := f.until(info.ID, isKind(wire.ChatEvTurnEnd))
	if end := dataOf[wire.ChatTurnEndData](t, evs[len(evs)-1]); end.Stop != wire.ChatStopCancelled {
		t.Fatalf("end %+v", end)
	}
	// a cancel while a question waits withdraws it everywhere
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "permission"}); err != nil {
		t.Fatal(err)
	}
	f.until(info.ID, isKind(wire.ChatEvPermission))
	waitFor(t, func() bool { return len(f.broker.Pending()) == 1 })
	if _, err := f.host.Cancel(info.ID); err != nil {
		t.Fatal(err)
	}
	evs = f.until(info.ID, isKind(wire.ChatEvTurnEnd))
	res := dataOf[wire.ChatPermissionResolvedData](t, find(evs, wire.ChatEvPermissionResolved)[0])
	if res.Outcome != wire.ChatOutcomeCancelled || len(f.broker.Pending()) != 0 {
		t.Fatalf("resolved %+v, pending %d", res, len(f.broker.Pending()))
	}
	if end := dataOf[wire.ChatTurnEndData](t, evs[len(evs)-1]); end.Stop != wire.ChatStopCancelled {
		t.Fatalf("end %+v", end)
	}
	f.waitState(info.ID, wire.ChatIdle)
}

func TestChatResumesAfterOnidRestarts(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  []string
	}{{"resume", nil}, {"load", []string{"ACPSTUB_NO_RESUME=1"}}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.env...)
			info := f.newChat(wire.ChatNewArgs{Model: "stub/slow"})
			f.waitState(info.ID, wire.ChatIdle)
			waitFor(t, func() bool { return f.host.chats[info.ID].snapshot().Model == "stub/slow" })
			f.turn(info.ID, "first words")
			f.close()
			if n := f.sessions.Len(); n != 0 {
				t.Fatalf("%d sessions outlived the host", n)
			}
			f.open()
			list, _ := f.host.List(wire.ChatListArgs{})
			if len(list.Sessions) != 1 || list.Sessions[0].State != wire.ChatStopped || list.Sessions[0].Alive {
				t.Fatalf("after restart %+v", list.Sessions)
			}
			evs := f.turn(info.ID, "remember")
			if got := said(evs); got != `earlier: ["first words"]` {
				t.Fatalf("the harness did not get its session back: %q\n%s", got, kinds(evs))
			}
			if strings.Contains(kinds(evs), "replayed") || len(find(evs, wire.ChatEvNotice)) != 0 {
				t.Fatalf("the reopened session's replay reached the chat:\n%s", kinds(evs))
			}
			att, _ := f.host.Attach(wire.ChatAttachArgs{ID: info.ID})
			if users := find(att.Events, wire.ChatEvUser); len(users) != 2 {
				t.Fatalf("transcript after restart:\n%s", kinds(att.Events))
			}
			if att.Info.Model != "stub/slow" {
				t.Fatalf("model %q", att.Info.Model)
			}
		})
	}
}

func TestChatStartsFreshWithARecapWhenTheHarnessLostItsSession(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	f.turn(info.ID, "first words")
	if _, err := f.host.Stop(info.ID); err != nil {
		t.Fatal(err)
	}
	f.waitState(info.ID, wire.ChatStopped)
	if err := os.RemoveAll(f.agentDir); err != nil {
		t.Fatal(err)
	}
	evs := f.turn(info.ID, "remember")
	notices := find(evs, wire.ChatEvNotice)
	if len(notices) != 1 || dataOf[wire.ChatNoticeData](t, notices[0]).Kind != wire.ChatNoticeFresh {
		t.Fatalf("notices:\n%s", kinds(evs))
	}
	got := said(evs)
	if got != "earlier: []" {
		t.Fatalf("a fresh session has no earlier prompts: %q", got)
	}
	// the recap went with the message
	data, _ := os.ReadFile(filepath.Join(f.agentDir, f.host.chats[info.ID].acpSession+".json"))
	if !strings.Contains(string(data), "Person: first words") || !strings.Contains(string(data), "You: You said: first words.") {
		t.Fatalf("the fresh session got %s", data)
	}
}

func TestTemporaryChatLeavesNothingOnDisk(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{Temporary: true})
	f.turn(info.ID, "hello")
	if entries, _ := os.ReadDir(f.dir); len(entries) != 0 {
		t.Fatalf("a temporary chat wrote %v", entries)
	}
	f.close()
	if _, err := os.Stat(filepath.Dir(info.Cwd)); !os.IsNotExist(err) {
		t.Fatalf("a temporary chat's folder outlived it: %v", err)
	}
	f.open()
	if list, _ := f.host.List(wire.ChatListArgs{}); len(list.Sessions) != 0 {
		t.Fatalf("a temporary chat came back: %+v", list.Sessions)
	}
}

func TestHistoryOffMakesChatsTemporary(t *testing.T) {
	f := newFixture(t)
	f.setSettings(func(o *settings.Oni) { o.Chat.History = false })
	info := f.newChat(wire.ChatNewArgs{})
	if !info.Temporary {
		t.Fatal("a chat with history off is kept")
	}
	f.turn(info.ID, "hello")
	if entries, _ := os.ReadDir(f.dir); len(entries) != 0 {
		t.Fatalf("wrote %v", entries)
	}
}

func TestTranscriptHasNoSecret(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	evs := f.turn(info.ID, "tell the secret")
	if !strings.Contains(said(evs), acptest.SecretText) {
		t.Fatalf("the person sees what the harness said: %q", said(evs))
	}
	f.turn(info.ID, "say kura-value-7 back")
	f.close()
	data, err := os.ReadFile(filepath.Join(f.dir, info.ID, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), acptest.SecretText) || strings.Contains(string(data), acptest.SecretText[10:]) || !strings.Contains(string(data), redact.Mark) {
		t.Fatalf("transcript keeps the secret:\n%s", data)
	}
	if strings.Contains(string(data), "kura-value-7") || !strings.Contains(string(data), "[KURA_ITEM]") {
		t.Fatalf("transcript was not scrubbed of Kura values:\n%s", data)
	}
}

func TestIdleChatStopsAndResumes(t *testing.T) {
	f := newFixture(t)
	f.setSettings(func(o *settings.Oni) { o.Chat.IdleStopMinutes = 2 })
	info := f.newChat(wire.ChatNewArgs{})
	f.waitState(info.ID, wire.ChatStopped)
	if n := f.sessions.Len(); n != 0 {
		t.Fatalf("an idle chat kept %d sessions", n)
	}
	evs := f.turn(info.ID, "hello")
	if said(evs) != "You said: hello." {
		t.Fatalf("after an idle stop %q", said(evs))
	}
	f.setSettings(func(o *settings.Oni) { o.Chat.IdleStopMinutes = 0 })
	f.waitState(info.ID, wire.ChatIdle)
	time.Sleep(300 * time.Millisecond)
	if got := f.host.chats[info.ID].snapshot(); got.State != wire.ChatIdle {
		t.Fatalf("idle stop off, state %s", got.State)
	}
}

func TestOniToolApprovalShowsInTheChat(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	c := f.host.chats[info.ID]
	c.mu.Lock()
	sid := c.sess.ID
	c.mu.Unlock()
	done := make(chan string, 1)
	go func() {
		v, _ := f.broker.Ask(context.Background(), approve.Request{Kind: approve.KindTool, Class: wire.ClassExec, Title: "Oni wants to run a program.",
			Subject: "/bin/echo hi", Key: "k", Requester: wire.Requester{Session: sid, Harness: "stub", Pid: 1}})
		done <- v
	}()
	evs := f.until(info.ID, isKind(wire.ChatEvPermission))
	perm := dataOf[wire.ChatPermissionData](t, evs[len(evs)-1])
	if !strings.HasPrefix(perm.Request, "a-") || perm.Kind != "execute" || perm.Input != "/bin/echo hi" || len(perm.Options) != 4 {
		t.Fatalf("mirrored %+v", perm)
	}
	f.waitState(info.ID, wire.ChatWaiting)
	if id, ok := f.host.ApprovalOf(info.ID, perm.Request); !ok || id != strings.TrimPrefix(perm.Request, "a-") {
		t.Fatalf("approval of the mirror %q %v", id, ok)
	}
	if err := f.host.Permission(wire.ChatPermissionArgs{ID: info.ID, Request: perm.Request, Option: wire.VerdictSession}); err != nil {
		t.Fatal(err)
	}
	if v := <-done; v != wire.VerdictSession {
		t.Fatalf("verdict %q", v)
	}
	evs = f.until(info.ID, isKind(wire.ChatEvPermissionResolved))
	if res := dataOf[wire.ChatPermissionResolvedData](t, evs[len(evs)-1]); res.Option != wire.VerdictSession || res.Outcome != wire.ChatOutcomeSelected {
		t.Fatalf("resolved %+v", res)
	}
	f.waitState(info.ID, wire.ChatIdle)
}

func TestDeleteRemovesTheChatAndItsFolders(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	f.turn(info.ID, "hello")
	if err := f.host.Delete(info.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		_, err := os.Stat(filepath.Join(f.dir, info.ID))
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(filepath.Dir(info.Cwd)); !os.IsNotExist(err) {
		t.Fatal("the ask chat's folder stayed")
	}
	if _, err := f.host.Attach(wire.ChatAttachArgs{ID: info.ID}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("attach after delete: %v", err)
	}
	if f.sessions.Len() != 0 {
		t.Fatal("the deleted chat's session stayed")
	}
}

func TestNewRefusesWhatCannotRun(t *testing.T) {
	f := newFixture(t)
	for _, args := range []wire.ChatNewArgs{
		{Harness: "stub", Kind: "team"},
		{Harness: "stub", Mode: "yolo"},
		{Harness: "stub", Kind: wire.ChatKindAgent, Cwd: "relative"},
		{Harness: "stub", Kind: wire.ChatKindAgent, Cwd: "/no/such/folder"},
		{Harness: "claude"},
		{Harness: "nobody"},
	} {
		if _, err := f.host.New(args); err == nil {
			t.Errorf("accepted %+v", args)
		}
	}
	dir := t.TempDir()
	info := f.newChat(wire.ChatNewArgs{Kind: wire.ChatKindAgent, Cwd: dir})
	if info.Cwd != dir || !strings.HasPrefix(info.ID, "agent-") {
		t.Fatalf("agent chat %+v", info)
	}
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "  "}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("empty prompt: %v", err)
	}
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "x", Images: []wire.ChatAttachment{{Path: filepath.Join(dir, "none.png")}}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("missing picture: %v", err)
	}
}

func TestPicturesReachAHarnessThatTakesThem(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	pic := filepath.Join(t.TempDir(), "p.png")
	if err := os.WriteFile(pic, []byte("\x89PNG\r\n\x1a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: "look", Images: []wire.ChatAttachment{{Path: pic}}}); err != nil {
		t.Fatal(err)
	}
	evs := f.until(info.ID, isKind(wire.ChatEvTurnEnd))
	if !strings.HasPrefix(said(evs), "1 pictures. ") {
		t.Fatalf("said %q", said(evs))
	}
	user := dataOf[wire.ChatUserData](t, find(evs, wire.ChatEvUser)[0])
	if len(user.Images) != 1 || user.Images[0].Mime != "image/png" {
		t.Fatalf("user %+v", user)
	}
}

func TestSetModelAndOptionsWhileRunningAndStopped(t *testing.T) {
	f := newFixture(t)
	info := f.newChat(wire.ChatNewArgs{})
	if _, err := f.host.SetModel(context.Background(), info.ID, "stub/slow"); err != nil {
		t.Fatal(err)
	}
	evs := f.until(info.ID, func(ev wire.ChatEvent) bool {
		return ev.Kind == wire.ChatEvModel && strings.Contains(string(ev.Data), `"current":"stub/slow"`)
	})
	if got := dataOf[wire.ChatChoiceData](t, evs[len(evs)-1]); got.Current != "stub/slow" || len(got.Options) != 2 {
		t.Fatalf("model %+v", got)
	}
	if _, err := f.host.SetOption(context.Background(), info.ID, "thinking", "extreme"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a value the option does not offer: %v", err)
	}
	if _, err := f.host.SetOption(context.Background(), info.ID, "nope", "x"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown option: %v", err)
	}
	if _, err := f.host.Stop(info.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host.SetModel(context.Background(), info.ID, "stub/fast"); err != nil {
		t.Fatal(err)
	}
	f.turn(info.ID, "hello")
	if got := f.host.chats[info.ID].snapshot().Model; got != "stub/fast" {
		t.Fatalf("a model chosen while stopped was not applied: %q", got)
	}
}

func TestFeedReportsAGapInsteadOfDroppingQuietly(t *testing.T) {
	fd := newFeed(nil)
	for range feedQueue + 5 {
		fd.push(feedItem{session: "a", event: wire.EventChatEvent})
	}
	fd.push(feedItem{session: "b", event: wire.EventChatEvent})
	items, gaps := fd.take()
	if len(gaps) != 1 || gaps[0] != "a" || len(items) != 6 {
		t.Fatalf("gaps %v, %d items", gaps, len(items))
	}
	only := newFeed([]string{"b"})
	if only.wants("a") || !only.wants("b") {
		t.Fatal("a feed follows chats it did not name")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
