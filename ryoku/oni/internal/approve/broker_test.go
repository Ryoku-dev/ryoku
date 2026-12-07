package approve

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

type screen struct {
	shown chan wire.Approval
	mu    sync.Mutex
	ended []string
}

func newScreen() *screen { return &screen{shown: make(chan wire.Approval, 64)} }

func (s *screen) Show(a wire.Approval) error { s.shown <- a; return nil }

func (s *screen) End(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = append(s.ended, id)
}

func (s *screen) endedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ended...)
}

func (s *screen) next(t *testing.T) wire.Approval {
	t.Helper()
	select {
	case a := <-s.shown:
		return a
	case <-time.After(5 * time.Second):
		t.Fatal("no approval was shown")
		return wire.Approval{}
	}
}

type result struct {
	verdict string
	err     error
}

func newBroker(t *testing.T, sc *screen, full *bool) (*Broker, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "oni", "rules.json")
	o := Options{Presenter: sc, RulesPath: path}
	if full != nil {
		o.Settings = func() bool { return *full }
	}
	b, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return b, path
}

func toolRequest(key, session string) Request {
	return Request{
		Kind:      KindTool,
		Class:     wire.ClassExec,
		Title:     "Run a command.",
		Subject:   `"ls" "-l"`,
		Key:       key,
		Requester: wire.Requester{Session: session, Harness: "claude", Pid: 42},
	}
}

func ask(b *Broker, ctx context.Context, r Request) chan result {
	out := make(chan result, 1)
	go func() {
		v, err := b.Ask(ctx, r)
		out <- result{v, err}
	}()
	return out
}

func wait(t *testing.T, ch chan result) result {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("Ask did not return")
		return result{}
	}
}

// askAndAnswer runs one tool request through the screen and answers it.
func askAndAnswer(t *testing.T, b *Broker, sc *screen, r Request, verdict string) string {
	t.Helper()
	ch := ask(b, context.Background(), r)
	a := sc.next(t)
	if err := b.Answer(a.ID, verdict); err != nil {
		t.Fatal(err)
	}
	res := wait(t, ch)
	if res.err != nil {
		t.Fatal(res.err)
	}
	return res.verdict
}

// granted reports whether r goes ahead without being shown.
func granted(t *testing.T, b *Broker, sc *screen, r Request) bool {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := ask(b, ctx, r)
	select {
	case res := <-ch:
		return res.verdict == wire.VerdictOnce && res.err == nil
	case a := <-sc.shown:
		cancel()
		if res := wait(t, ch); res.verdict != wire.VerdictDeny {
			t.Fatalf("a cancelled approval gave %q", res.verdict)
		}
		if b.Answer(a.ID, wire.VerdictOnce) == nil {
			t.Fatal("a cancelled approval still took an answer")
		}
		return false
	}
}

func TestFullAccessGoesAheadWithoutAsking(t *testing.T) {
	sc := newScreen()
	full := true
	b, _ := newBroker(t, sc, &full)
	if !granted(t, b, sc, toolRequest("k", "s")) {
		t.Fatal("full access still asked")
	}
	full = false
	if granted(t, b, sc, toolRequest("k", "s")) {
		t.Fatal("turning full access off did not bring the question back")
	}
}

func TestAllowedClassGoesAheadOnlyForThatClass(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	if err := b.SetRule(wire.ClassExec, wire.ModeAllow); err != nil {
		t.Fatal(err)
	}
	if !granted(t, b, sc, toolRequest("k", "s")) {
		t.Fatal("an allowed class still asked")
	}
	other := toolRequest("k", "s")
	other.Class = wire.ClassInput
	if granted(t, b, sc, other) {
		t.Fatal("allowing exec also allowed input")
	}
}

func TestOnceLeavesNoGrant(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	if v := askAndAnswer(t, b, sc, toolRequest("k", "s"), wire.VerdictOnce); v != wire.VerdictOnce {
		t.Fatalf("verdict %q", v)
	}
	if granted(t, b, sc, toolRequest("k", "s")) {
		t.Fatal("a once answer was remembered")
	}
}

func TestSessionGrantCoversItsSessionAndKeyUntilTheSessionEnds(t *testing.T) {
	sc := newScreen()
	b, path := newBroker(t, sc, nil)
	askAndAnswer(t, b, sc, toolRequest("k", "s1"), wire.VerdictSession)
	if !granted(t, b, sc, toolRequest("k", "s1")) {
		t.Fatal("a session grant did not cover the same key in the same session")
	}
	if granted(t, b, sc, toolRequest("k", "s2")) {
		t.Fatal("a session grant covered another session")
	}
	if granted(t, b, sc, toolRequest("other", "s1")) {
		t.Fatal("a session grant covered another key")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a session grant was written to disk")
	}
	b.EndSession("s1")
	if granted(t, b, sc, toolRequest("k", "s1")) {
		t.Fatal("a session grant outlived its session")
	}
}

// A caller outside a session is not offered "for this session", and that
// answer is refused for it; inside a session it is offered.
func TestSessionAnswerIsOfferedOnlyInsideASession(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	ch := ask(b, context.Background(), toolRequest("k", ""))
	a := sc.next(t)
	want := []string{wire.VerdictOnce, wire.VerdictAlways, wire.VerdictDeny}
	if len(a.Options) != len(want) {
		t.Fatalf("options outside a session: %q", a.Options)
	}
	for i, v := range want {
		if a.Options[i] != v {
			t.Fatalf("options outside a session: %q", a.Options)
		}
	}
	if err := b.Answer(a.ID, wire.VerdictSession); err == nil {
		t.Fatal("an answer that was not offered was taken")
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, ch); res.err != nil || res.verdict != wire.VerdictOnce {
		t.Fatalf("answer %q, %v", res.verdict, res.err)
	}
	if granted(t, b, sc, toolRequest("k", "")) {
		t.Fatal("a once answer was remembered")
	}

	inside := ask(b, context.Background(), toolRequest("k", "s1"))
	shown := sc.next(t)
	if len(shown.Options) != 4 || shown.Options[1] != wire.VerdictSession {
		t.Fatalf("options inside a session: %q", shown.Options)
	}
	if err := b.Answer(shown.ID, wire.VerdictDeny); err != nil {
		t.Fatal(err)
	}
	wait(t, inside)
}

func TestAlwaysSurvivesRestartAndCanBeRevoked(t *testing.T) {
	sc := newScreen()
	b, path := newBroker(t, sc, nil)
	askAndAnswer(t, b, sc, toolRequest("k", "s1"), wire.VerdictAlways)

	again, err := New(Options{Presenter: sc, RulesPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if !granted(t, again, sc, toolRequest("k", "another session")) {
		t.Fatal("an always grant did not survive a restart")
	}
	grants := again.Grants()
	if len(grants) != 1 || grants[0].Scope != wire.VerdictAlways || grants[0].Kind != wire.ClassExec || grants[0].Subject != `"ls" "-l"` {
		t.Fatalf("grants %+v", grants)
	}
	if err := again.Revoke(grants[0].ID); err != nil {
		t.Fatal(err)
	}
	third, err := New(Options{Presenter: sc, RulesPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if granted(t, third, sc, toolRequest("k", "s1")) {
		t.Fatal("a revoked grant still applied after a restart")
	}
	if err := third.Revoke(grants[0].ID); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("revoking twice: %v", err)
	}
}

func TestRevokeSessionGrant(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	askAndAnswer(t, b, sc, toolRequest("k", "s1"), wire.VerdictSession)
	grants := b.Grants()
	if len(grants) != 1 || grants[0].Scope != wire.VerdictSession {
		t.Fatalf("grants %+v", grants)
	}
	if err := b.Revoke(grants[0].ID); err != nil {
		t.Fatal(err)
	}
	if granted(t, b, sc, toolRequest("k", "s1")) {
		t.Fatal("a revoked session grant still applied")
	}
}

func TestExpiryDenies(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	b.ttl = 30 * time.Millisecond
	ch := ask(b, context.Background(), toolRequest("k", "s"))
	a := sc.next(t)
	res := wait(t, ch)
	if res.verdict != wire.VerdictDeny || res.err != nil {
		t.Fatalf("expiry gave %+v", res)
	}
	if len(b.Pending()) != 0 {
		t.Fatal("an expired approval is still waiting")
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("answering an expired approval: %v", err)
	}
	if ended := sc.endedIDs(); len(ended) != 1 || ended[0] != a.ID {
		t.Fatalf("the desktop was told to end %v", ended)
	}
}

func TestApprovalTimes(t *testing.T) {
	sc := newScreen()
	at := time.UnixMilli(1_700_000_000_123)
	b, err := New(Options{Presenter: sc, RulesPath: filepath.Join(t.TempDir(), "rules.json"), Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := ask(b, ctx, toolRequest("k", "s"))
	a := sc.next(t)
	cancel()
	wait(t, ch)
	if a.Created != at.UnixMilli() || a.Expires != at.Add(TTL).UnixMilli() {
		t.Fatalf("created %d expires %d", a.Created, a.Expires)
	}
	if len(a.ID) != 32 || a.Risk != RiskNormal || a.Requester.Harness != "claude" {
		t.Fatalf("approval %+v", a)
	}
}

func TestCancelDenies(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	ctx, cancel := context.WithCancel(context.Background())
	ch := ask(b, ctx, toolRequest("k", "s"))
	sc.next(t)
	cancel()
	if res := wait(t, ch); res.verdict != wire.VerdictDeny || res.err != nil {
		t.Fatalf("cancel gave %+v", res)
	}
	if len(b.Pending()) != 0 {
		t.Fatal("a cancelled approval is still waiting")
	}
}

func TestAnswerUnknownAndFinished(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	if err := b.Answer("0123456789abcdef0123456789abcdef", wire.VerdictOnce); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("unknown id: %v", err)
	}
	ch := ask(b, context.Background(), toolRequest("k", "s"))
	a := sc.next(t)
	if err := b.Answer(a.ID, wire.VerdictDeny); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, ch); res.verdict != wire.VerdictDeny {
		t.Fatalf("verdict %q", res.verdict)
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("second answer: %v", err)
	}
}

func TestVerdictOutsideOptionsIsRefused(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	r := toolRequest("k", "s")
	r.Options = []string{wire.VerdictOnce}
	ch := ask(b, context.Background(), r)
	a := sc.next(t)
	if len(a.Options) != 2 || a.Options[0] != wire.VerdictOnce || a.Options[1] != wire.VerdictDeny {
		t.Fatalf("options %v: deny must always be offered", a.Options)
	}
	for _, v := range []string{wire.VerdictAlways, "yes", ""} {
		if err := b.Answer(a.ID, v); wire.CodeOf(err) != wire.CodeInvalid {
			t.Fatalf("answer %q: %v", v, err)
		}
	}
	if len(b.Grants()) != 0 {
		t.Fatal("a refused answer left a grant")
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, ch); res.verdict != wire.VerdictOnce {
		t.Fatalf("verdict %q", res.verdict)
	}
}

func TestUseAlwaysAsksAndKeepsNothing(t *testing.T) {
	sc := newScreen()
	full := true
	b, path := newBroker(t, sc, &full)
	if err := b.SetRule(wire.ClassExec, wire.ModeAllow); err != nil {
		t.Fatal(err)
	}
	r := Request{Kind: KindUse, Title: "Use GITHUB_TOKEN for api.github.com.", Key: "k", Requester: wire.Requester{Session: "s"}}
	for range 2 {
		if v := askAndAnswer(t, b, sc, r, wire.VerdictAlways); v != wire.VerdictAlways {
			t.Fatalf("verdict %q", v)
		}
	}
	if len(b.Grants()) != 0 {
		t.Fatal("a use answer left a grant in the broker")
	}
	var file ruleFile
	data, _ := os.ReadFile(path)
	if err := json.Unmarshal(data, &file); err != nil || len(file.Grants) != 0 {
		t.Fatalf("rules file %s", data)
	}
}

func TestInvalidRequests(t *testing.T) {
	b, _ := newBroker(t, newScreen(), nil)
	bad := []Request{
		{Kind: "other", Title: "x"},
		{Kind: KindTool, Class: "files", Title: "x"},
		{Kind: KindTool, Class: wire.ClassExec},
		{Kind: KindTool, Class: wire.ClassExec, Title: "x", Risk: "low"},
		{Kind: KindTool, Class: wire.ClassExec, Title: "x", Options: []string{"maybe"}},
	}
	for _, r := range bad {
		v, err := b.Ask(context.Background(), r)
		if wire.CodeOf(err) != wire.CodeInvalid || v != wire.VerdictDeny {
			t.Fatalf("%+v gave %q, %v", r, v, err)
		}
	}
}

func TestRulesPersistAtomicallyWithPrivateMode(t *testing.T) {
	b, path := newBroker(t, newScreen(), nil)
	if err := b.SetRule(wire.ClassScreenshot, wire.ModeAllow); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("rules file mode %o", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files left beside the rules: %v", entries)
	}
	again, err := New(Options{RulesPath: path})
	if err != nil {
		t.Fatal(err)
	}
	rules := again.Rules()
	if rules[wire.ClassScreenshot] != wire.ModeAllow || rules[wire.ClassExec] != wire.ModeAsk || len(rules) != len(Classes) {
		t.Fatalf("rules after restart %v", rules)
	}
	if err := b.SetRule("files", wire.ModeAllow); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("unknown class: %v", err)
	}
	if err := b.SetRule(wire.ClassExec, "sometimes"); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("unknown mode: %v", err)
	}
}

func TestUnreadableRulesAskForEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(path, []byte(`{"tools":{"exec":"allow"`), 0o600); err != nil {
		t.Fatal(err)
	}
	sc := newScreen()
	b, err := New(Options{Presenter: sc, RulesPath: path})
	if err == nil {
		t.Fatal("a broken rules file gave no error")
	}
	if granted(t, b, sc, toolRequest("k", "s")) {
		t.Fatal("a broken rules file allowed a class")
	}
	data, _ := os.ReadFile(path)
	if string(data) != `{"tools":{"exec":"allow"` {
		t.Fatal("the broken rules file was rewritten before any change")
	}
}

func TestNotifyFiresOnEveryChange(t *testing.T) {
	sc := newScreen()
	var mu sync.Mutex
	var sizes []int
	b, err := New(Options{
		Presenter: sc,
		RulesPath: filepath.Join(t.TempDir(), "rules.json"),
		Notify: func(topic string, data any) {
			if topic != wire.TopicApprovals {
				t.Errorf("topic %q", topic)
			}
			mu.Lock()
			sizes = append(sizes, len(data.(wire.ApprovalsEvent).Pending))
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := ask(b, context.Background(), toolRequest("a", "s"))
	a := sc.next(t)
	ctx, cancel := context.WithCancel(context.Background())
	second := ask(b, ctx, toolRequest("b", "s"))
	sc.next(t)
	cancel()
	wait(t, second)
	if err := b.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	wait(t, first)
	mu.Lock()
	defer mu.Unlock()
	want := []int{1, 2, 1, 0}
	if len(sizes) != len(want) {
		t.Fatalf("notifications %v, want %v", sizes, want)
	}
	for i := range want {
		if sizes[i] != want[i] {
			t.Fatalf("notifications %v, want %v", sizes, want)
		}
	}
}

func TestConcurrentAsksAndAnswers(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	const n = 40
	results := make([]chan result, n)
	for i := range n {
		r := toolRequest(string(rune('A'+i)), "s")
		results[i] = ask(b, context.Background(), r)
	}
	var wg sync.WaitGroup
	for range n {
		a := sc.next(t)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = b.Answer(a.ID, wire.VerdictSession)
		}()
		go func() {
			defer wg.Done()
			_ = b.Pending()
			_ = b.Grants()
		}()
	}
	wg.Wait()
	for _, ch := range results {
		if res := wait(t, ch); res.verdict != wire.VerdictSession {
			t.Fatalf("verdict %q", res.verdict)
		}
	}
	if len(b.Pending()) != 0 || len(b.Grants()) != n {
		t.Fatalf("%d waiting, %d grants", len(b.Pending()), len(b.Grants()))
	}
}

func TestAnswerRacesExpiry(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	b.ttl = time.Millisecond
	for range 50 {
		ch := ask(b, context.Background(), toolRequest("k", "s"))
		a := sc.next(t)
		answerErr := b.Answer(a.ID, wire.VerdictAlways)
		res := wait(t, ch)
		switch {
		case answerErr == nil && res.verdict != wire.VerdictAlways:
			t.Fatalf("accepted answer lost: %q", res.verdict)
		case answerErr != nil && res.verdict != wire.VerdictDeny:
			t.Fatalf("refused answer still decided: %q", res.verdict)
		}
		for _, g := range b.Grants() {
			if err := b.Revoke(g.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAuthorize(t *testing.T) {
	sc := newScreen()
	b, _ := newBroker(t, sc, nil)
	who := wire.Requester{Session: "s"}
	done := make(chan error, 1)
	go func() {
		done <- b.Authorize(context.Background(), wire.ClassExec, "Run a command.", `"rm"`, nil, RiskHigh, "k", who, false)
	}()
	a := sc.next(t)
	if a.Risk != RiskHigh {
		t.Fatalf("risk %q", a.Risk)
	}
	_ = b.Answer(a.ID, wire.VerdictDeny)
	if err := <-done; wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("deny gave %v", err)
	}
	go func() {
		done <- b.Authorize(context.Background(), wire.ClassExec, "Run a command.", `"ls"`, nil, "", "k2", who, false)
	}()
	_ = b.Answer(sc.next(t).ID, wire.VerdictOnce)
	if err := <-done; err != nil {
		t.Fatalf("once gave %v", err)
	}
}

func agentRequest(session string) Request {
	return Request{
		Kind:      KindAgent,
		Title:     "omp asks to run a command.",
		Subject:   "make test",
		Options:   []string{wire.VerdictOnce, wire.VerdictAlways},
		TTL:       AgentTTL,
		Requester: wire.Requester{Session: session, Harness: "omp", Pid: 7},
	}
}

func TestAgentApprovalWaitsLongAndLeavesNoGrant(t *testing.T) {
	sc := newScreen()
	full := true
	b, _ := newBroker(t, sc, &full)
	opened := make(chan wire.Approval, 1)
	r := agentRequest("s1")
	r.Opened = func(a wire.Approval) { opened <- a }
	out := make(chan struct {
		verdict  string
		answered bool
	}, 1)
	go func() {
		v, ok, err := b.Wait(context.Background(), r)
		if err != nil {
			t.Error(err)
		}
		out <- struct {
			verdict  string
			answered bool
		}{v, ok}
	}()
	a := sc.next(t)
	if got := <-opened; got.ID != a.ID {
		t.Fatalf("opened %q, shown %q", got.ID, a.ID)
	}
	// full access does not answer a harness's own question
	if a.Kind != KindAgent || a.Class != "" || !sameStrings(a.Options, []string{wire.VerdictOnce, wire.VerdictAlways, wire.VerdictDeny}) ||
		a.Expires-a.Created != AgentTTL.Milliseconds() {
		t.Fatalf("approval %+v", a)
	}
	if err := b.Answer(a.ID, wire.VerdictAlways); err != nil {
		t.Fatal(err)
	}
	got := <-out
	if got.verdict != wire.VerdictAlways || !got.answered || len(b.Grants()) != 0 {
		t.Fatalf("verdict %+v, grants %v", got, b.Grants())
	}
	r.Class = wire.ClassExec
	if _, _, err := b.Wait(context.Background(), r); err == nil {
		t.Fatal("an agent approval with a tool class was accepted")
	}
}

func TestWaitTellsExpiryFromDenial(t *testing.T) {
	sc := newScreen()
	var mu sync.Mutex
	var resolved []string
	b, err := New(Options{Presenter: sc, RulesPath: filepath.Join(t.TempDir(), "rules.json"), Resolved: func(a wire.Approval, verdict string, answered bool) {
		mu.Lock()
		resolved = append(resolved, a.Kind+":"+verdict+":"+map[bool]string{true: "answered", false: "silent"}[answered])
		mu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	r := agentRequest("s1")
	r.TTL = 30 * time.Millisecond
	v, answered, err := b.Wait(context.Background(), r)
	if err != nil || v != wire.VerdictDeny || answered {
		t.Fatalf("expired: %q %v %v", v, answered, err)
	}
	sc.next(t)
	done := make(chan bool, 1)
	go func() {
		_, answered, _ := b.Wait(context.Background(), agentRequest("s1"))
		done <- answered
	}()
	a := sc.next(t)
	if err := b.Answer(a.ID, wire.VerdictDeny); err != nil {
		t.Fatal(err)
	}
	if !<-done {
		t.Fatal("a deny answer counts as silence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _, answered, _ := b.Wait(ctx, agentRequest("s1")); done <- answered }()
	sc.next(t)
	cancel()
	if <-done {
		t.Fatal("a cancelled wait counts as answered")
	}
	mu.Lock()
	defer mu.Unlock()
	if !sameStrings(resolved, []string{"agent:deny:silent", "agent:deny:answered", "agent:deny:silent"}) {
		t.Fatalf("resolved %q", resolved)
	}
}

func TestExplicitApprovalIgnoresStandingPermissions(t *testing.T) {
	sc := newScreen()
	full := true
	b, _ := newBroker(t, sc, &full)
	if err := b.SetRule(wire.ClassInput, wire.ModeAllow); err != nil {
		t.Fatal(err)
	}
	r := toolRequest("k-explicit", "s1")
	r.Class, r.Explicit = wire.ClassInput, true
	ch := ask(b, context.Background(), r)
	a := sc.next(t)
	if !sameStrings(a.Options, []string{wire.VerdictOnce, wire.VerdictDeny}) {
		t.Fatalf("options %q", a.Options)
	}
	if err := b.Answer(a.ID, wire.VerdictAlways); err == nil {
		t.Fatal("an explicit approval took an always answer")
	}
	if err := b.Answer(a.ID, wire.VerdictOnce); err != nil {
		t.Fatal(err)
	}
	if res := wait(t, ch); res.verdict != wire.VerdictOnce {
		t.Fatalf("verdict %+v", res)
	}
	if len(b.Grants()) != 0 {
		t.Fatalf("grants %v", b.Grants())
	}
	// the same key asks again: an explicit answer covers one action
	ch = ask(b, context.Background(), r)
	a = sc.next(t)
	_ = b.Answer(a.ID, wire.VerdictDeny)
	if res := wait(t, ch); res.verdict != wire.VerdictDeny {
		t.Fatalf("second verdict %+v", res)
	}
}

func TestAuthorizeExplicit(t *testing.T) {
	sc := newScreen()
	full := true
	b, _ := newBroker(t, sc, &full)
	who := wire.Requester{Session: "s", Pid: 9}
	done := make(chan error, 1)
	go func() {
		done <- b.Authorize(context.Background(), wire.ClassInput, "Press a blocked shortcut.", "ctrl+alt+delete", nil, RiskHigh, "k", who, true)
	}()
	a := sc.next(t)
	if err := b.Answer(a.ID, wire.VerdictDeny); err != nil {
		t.Fatal(err)
	}
	if err := <-done; wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("authorize: %v", err)
	}
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
