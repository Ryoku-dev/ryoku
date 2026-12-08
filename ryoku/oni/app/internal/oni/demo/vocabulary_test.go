package demo

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// A vocabulary is one set of words a page switches on. The pages are built
// against the demo and run against onid, so a word only the demo writes
// reaches a page branch the real daemon never takes, and a word only the
// daemon writes meets a page that has no branch for it.
type vocabulary struct {
	// words are the daemon's.
	words []string
	// from names the daemon's files that write the words, under ryoku/oni.
	// Empty when the wire package names every word as a constant, so the
	// compiler already keeps this table and the daemon together.
	from []string
	// also takes the words that are a shape instead of a fixed word.
	also func(string) bool
}

var (
	verdicts = []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny}
	classes  = []string{wire.ClassApps, wire.ClassBrowser, wire.ClassChat, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot}
	tiers    = []string{"free", "credits", "paid", "local"}
	speaks   = []string{"chat", "anthropic", "responses"}
	// what a Kura event says came of a use, and how the person or Kura decided it
	kuraOutcomes = []string{"ok", "denied", "locked", "cancelled", "timeout", "failed"}
	kuraVerdicts = []string{"allow", "grant", "bind", "admin", "created", "keyring", "passphrase", "recovery code"}
)

// kuraOutcome also takes what a use that went out came back with.
func kuraOutcome(word string) bool {
	for _, prefix := range []string{"status ", "exit "} {
		if rest, ok := strings.CutPrefix(word, prefix); ok {
			_, err := strconv.Atoi(rest)
			return err == nil
		}
	}
	return false
}

// choiceVerdict also takes the answer to a bot's question: its option's number.
func choiceVerdict(word string) bool {
	rest, ok := strings.CutPrefix(word, wire.VerdictChoice)
	n, err := strconv.Atoi(rest)
	return ok && err == nil && n >= 1 && n <= wire.BotOptionsMax
}

var vocabularies = map[string]vocabulary{
	"activity kind":         {words: []string{"ask", "context", "action", "tool", "use", "control", "model", "kura"}, from: []string{"internal/logbook/activity.go"}},
	"activity outcome":      {words: []string{"ok", "failed"}, from: []string{"internal/logbook/activity.go"}},
	"activity Kura outcome": {words: append(slices.Clone(kuraOutcomes), slices.Concat(verdicts, kuraVerdicts)...), from: []string{"internal/kura/keeper/decide.go", "internal/kura/keeper/admin.go", "internal/kura/keeper/vault.go"}, also: kuraOutcome},
	"error code": {words: []string{
		wire.CodeDisabled, wire.CodeLocked, wire.CodeDenied, wire.CodeNotFound, wire.CodeInvalid, wire.CodeBusy,
		wire.CodeUnavailable, wire.CodeTimeout, wire.CodeTooLarge, wire.CodeCancelled, wire.CodeUnsupported, wire.CodeInternal,
	}},
	"log command": {also: func(op string) bool { _, ok := wire.Ops[op]; return ok }},

	"harness connected":  {words: []string{wire.ConnectedNo, wire.ConnectedYes, wire.ConnectedConflict, wire.ConnectedPartial}},
	"harness wire state": {words: []string{wire.WireOff, wire.WireOn, wire.WireConflict, wire.WireUnsupported}},
	"harness file state": {words: []string{wire.FileIntact, wire.FileChanged, wire.FileMissing}},
	"harness driver":     {words: []string{"claude", "codex", "omp", "pi", "hermes", "generic"}, from: []string{"internal/harness/record.go"}},
	"harness ACP note": {words: []string{
		"claude-agent-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Claude Code over ACP.",
		"codex-acp comes with Ryoku but is missing. Update or reinstall Ryoku (ryoku update) to run Codex over ACP.",
		"Install pi-acp (npm install -g pi-acp) to run pi over ACP.",
	}, from: []string{"internal/harness/acp.go"}, also: func(note string) bool {
		// a program the record names itself has no hint of its own
		return strings.HasPrefix(note, "Install ") && strings.Contains(note, ", or put it on PATH, to run ") && strings.HasSuffix(note, " over ACP.")
	}},
	"browser problem": {words: []string{
		browserOff, browserNoBoth,
	}, from: []string{"internal/browser/manager.go"}},
	"harness models source": {words: []string{"acp", "command", "config", "none"}, from: []string{"internal/harness/driver.go"}},

	// a harness's sign-in is written as wire.ProviderLogin, not as a word
	"provider kind": {words: []string{"builtin", "custom", "local"}, from: []string{"internal/gate/providers.go"}, also: func(word string) bool { return word == wire.ProviderLogin }},
	"provider tier": {words: tiers, from: []string{"internal/gate/catalog/catalog.go"}},
	"provider auth": {words: []string{"none", "bearer", "header", "cloudflare"}, from: []string{"internal/gate/catalog/catalog.go"}, also: func(word string) bool {
		// a provider that takes its key in a header of its own names the header
		name, ok := strings.CutPrefix(word, "header:")
		return ok && name != ""
	}},
	"provider key state": {words: []string{"none", "stored", "missing", "locked", "unbound"}, from: []string{"internal/gate/catalog/catalog.go"}},
	"provider health": {words: []string{"found", "off", "stopped", "locked", "no key", "unbound", "resting", "ok"}, from: []string{"internal/gate/providers.go"}, also: func(word string) bool {
		// a sign-in's own states, which the daemon writes where it asks the harness
		return word == "signed out" || word == "not installed"
	}},
	// a sign-in is asked over ACP, which no endpoint speaks
	"protocol":     {words: speaks, from: []string{"internal/gate/proto/proto.go"}, also: func(word string) bool { return word == "acp" }},
	"limit span":   {words: []string{"minute", "day", "month"}, from: []string{"internal/gate/ledger/limits.go"}},
	"limit unit":   {words: []string{"requests", "tokens"}, from: []string{"internal/gate/ledger/limits.go"}},
	"limit source": {words: []string{"headers", "documented"}, from: []string{"internal/gate/ledger/limits.go"}},
	"model tier":   {words: tiers, from: []string{"internal/gate/catalog/catalog.go"}},
	"savers":       {words: []string{wire.SaversOff, wire.SaversSafe, wire.SaversStrong}},

	"shield level": {words: []string{wire.ShieldFull, wire.ShieldPartial, wire.ShieldNone}},

	"approval kind":   {words: []string{"tool", "use", "agent", "bot"}, from: []string{"internal/approve/broker.go"}},
	"approval class":  {words: classes},
	"approval risk":   {words: []string{"normal", "high"}, from: []string{"internal/approve/broker.go"}},
	"approval option": {words: verdicts, also: choiceVerdict},
	// the broker lists a grant under the class of tool it lets through
	"grant kind":  {words: classes},
	"grant scope": {words: []string{wire.VerdictSession, wire.VerdictAlways}},
	"rule class":  {words: classes},
	"rule mode":   {words: []string{wire.ModeAsk, wire.ModeAllow}},

	"Kura item kind":    {words: []string{"variable", "key", "login"}, from: []string{"internal/kura/store/items.go"}},
	"Kura binding kind": {words: []string{"host", "program", "window"}, from: []string{"internal/kura/store/bindings.go"}},
	"Kura binding mode": {words: []string{"allow", "ask"}, from: []string{"internal/kura/store/bindings.go"}},
	"Kura changed":      {words: []string{wire.KuraChangedOther, wire.KuraChangedOlder}},
	"Kura attach type":  {words: []string{"bearer", "header", "basic", "query", "cloudflare"}, from: []string{"internal/kura/store/bindings.go"}},
	"Kura grant kind":   {words: []string{"http", "run", "fill"}, from: []string{"internal/kura/keeper/decide.go"}},
	"Kura grant scope":  {words: []string{"session", "always"}, from: []string{"internal/kura/store/grants.go"}},
	"Kura event kind": {
		words: []string{"unlock", "http", "run", "fill", "reveal", "passphrase", "recovery", "autoUnlock", "options", "change"},
		from:  []string{"internal/kura/keeper/decide.go", "internal/kura/keeper/admin.go", "internal/kura/keeper/vault.go"},
	},
	"Kura event verdict": {words: append(slices.Clone(verdicts), kuraVerdicts...), from: []string{"internal/kura/keeper/decide.go", "internal/kura/keeper/admin.go", "internal/kura/keeper/vault.go"}},
	"Kura event outcome": {words: kuraOutcomes, from: []string{"internal/kura/keeper/decide.go", "internal/kura/keeper/admin.go", "internal/kura/keeper/vault.go"}, also: kuraOutcome},
}

// spoken gathers the words the demo sent, each with where it was seen.
type spoken map[string]map[string]string

func (s spoken) say(vocabulary, word, where string) {
	if s[vocabulary] == nil {
		s[vocabulary] = map[string]string{}
	}
	if _, seen := s[vocabulary][word]; !seen {
		s[vocabulary][word] = where
	}
}

// listen asks the demo for everything a page reads and notes each word of
// each vocabulary in the answers.
func listen(t *testing.T, s spoken, kuraOpen bool) {
	t.Helper()
	c := dial(t, wire.SideAdmin)
	ask := func(op string, args, into any) {
		t.Helper()
		if err := c.Call(bg, op, args, into); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
	}

	var status wire.Status
	ask(wire.OpStatus, wire.Empty{}, &status)
	s.say("shield level", status.Shield.Level, "status")
	s.say("savers", status.Gate.Savers, "status")

	var harnesses wire.HarnessListResult
	ask(wire.OpHarnessList, wire.Empty{}, &harnesses)
	for _, h := range harnesses.Harnesses {
		s.say("harness connected", h.Connected, "harness "+h.ID)
		s.say("harness wire state", h.WireState, "harness "+h.ID)
		s.say("harness driver", h.Driver, "harness "+h.ID)
		for _, f := range h.Files {
			s.say("harness file state", f.State, "harness "+h.ID+" file "+f.Path)
		}
		if h.AcpNote != "" {
			s.say("harness ACP note", h.AcpNote, "harness "+h.ID)
		}
		var models wire.HarnessModelsResult
		if err := c.Call(bg, wire.OpHarnessModels, wire.IDArgs{ID: h.ID}, &models); err == nil {
			s.say("harness models source", models.Source, "models of harness "+h.ID)
		} else {
			s.say("error code", wire.CodeOf(err), "models of harness "+h.ID)
		}
	}

	var browser wire.BrowserStatus
	ask(wire.OpBrowserStatus, wire.Empty{}, &browser)
	if browser.Problem != "" {
		s.say("browser problem", browser.Problem, "browser.status")
	}

	var gate wire.GateStatus
	ask(wire.OpGateStatus, wire.Empty{}, &gate)
	s.say("savers", gate.Savers, "gate.status")
	var providers wire.GateProvidersResult
	ask(wire.OpGateProviders, wire.Empty{}, &providers)
	for _, p := range providers.Providers {
		where := "provider " + p.ID
		s.say("provider kind", p.Kind, where)
		s.say("provider tier", p.Tier, where)
		s.say("provider auth", p.Auth, where)
		s.say("provider key state", p.KeyState, where)
		s.say("provider health", p.Health, where)
		s.say("protocol", p.Protocol, where)
		for _, l := range p.Limits {
			s.say("limit span", l.Span, where)
			s.say("limit unit", l.Unit, where)
			s.say("limit source", l.Source, where)
		}
	}
	for offset := 0; ; {
		var models wire.GateModelsResult
		ask(wire.OpGateModels, wire.GateModelsArgs{Limit: 500, Offset: offset}, &models)
		for _, m := range models.Models {
			s.say("model tier", m.Tier, "model "+m.ID)
		}
		offset += len(models.Models)
		if len(models.Models) == 0 || offset >= models.Total {
			break
		}
	}
	var requests wire.GateRequestsResult
	ask(wire.OpGateRequests, wire.GateRequestsArgs{Limit: 500}, &requests)
	for _, r := range requests.Rows {
		s.say("protocol", r.Protocol, "request "+r.ID)
	}

	for before := int64(0); ; {
		var page wire.ActivityListResult
		ask(wire.OpActivityList, wire.ActivityListArgs{Limit: 500, Before: before}, &page)
		for _, e := range page.Entries {
			where := "activity " + e.ID + " (" + e.Title + ")"
			s.say("activity kind", e.Kind, where)
			if e.Kind == kindKura {
				s.say("activity Kura outcome", e.Outcome, where)
			} else {
				s.say("activity outcome", e.Outcome, where)
			}
			if code := e.Fields["code"]; code != "" {
				s.say("error code", code, where)
			}
		}
		if !page.More || len(page.Entries) == 0 {
			break
		}
		before = page.Entries[len(page.Entries)-1].Time
	}
	var tail wire.LogTailResult
	ask(wire.OpLogTail, wire.LogTailArgs{N: 500}, &tail)
	for _, line := range tail.Lines {
		s.say("log command", line.Command, "log line")
	}

	var pending wire.ApprovalsListResult
	ask(wire.OpApprovalsList, wire.Empty{}, &pending)
	for _, a := range pending.Pending {
		where := "approval " + a.ID
		s.say("approval kind", a.Kind, where)
		s.say("approval risk", a.Risk, where)
		if a.Class != "" {
			s.say("approval class", a.Class, where)
		}
		for _, option := range a.Options {
			s.say("approval option", option, where)
		}
	}
	var grants wire.ApprovalsGrantsResult
	ask(wire.OpApprovalsGrants, wire.Empty{}, &grants)
	for _, g := range grants.Grants {
		s.say("grant kind", g.Kind, "grant "+g.ID+" ("+g.Subject+")")
		s.say("grant scope", g.Scope, "grant "+g.ID)
	}
	var rules wire.RulesGetResult
	ask(wire.OpRulesGet, wire.Empty{}, &rules)
	for class, mode := range rules.Tools {
		s.say("rule class", class, "rules")
		s.say("rule mode", mode, "rules")
	}
	var kuraState wire.KuraState
	ask(wire.OpKuraState, wire.Empty{}, &kuraState)
	if kuraState.Changed != "" {
		s.say("Kura changed", kuraState.Changed, "Kura state")
	}

	if !kuraOpen {
		return
	}
	k := unlocked(t)
	var items wire.KuraItemsResult
	if err := k.Call(bg, wire.OpKuraItems, wire.KuraItemsArgs{}, &items); err != nil {
		t.Fatal(err)
	}
	for _, it := range items.Items {
		s.say("Kura item kind", it.Kind, "item "+it.Name)
		for _, b := range it.Bindings {
			where := "a binding of " + it.Name
			s.say("Kura binding kind", b.Kind, where)
			s.say("Kura binding mode", b.Mode, where)
			if b.Attach.Type != "" {
				s.say("Kura attach type", b.Attach.Type, where)
			}
		}
	}
	var kuraGrants wire.KuraGrantsResult
	if err := k.Call(bg, wire.OpKuraGrants, wire.Empty{}, &kuraGrants); err != nil {
		t.Fatal(err)
	}
	for _, g := range kuraGrants.Grants {
		s.say("Kura grant kind", g.Kind, "Kura grant "+g.ID)
		s.say("Kura grant scope", g.Scope, "Kura grant "+g.ID)
	}
	for before := int64(0); ; {
		var page wire.KuraEventsResult
		if err := k.Call(bg, wire.OpKuraEvents, wire.EventsArgs{Limit: 500, Before: before}, &page); err != nil {
			t.Fatal(err)
		}
		for _, e := range page.Events {
			where := "Kura event " + e.Kind + " " + e.Item
			s.say("Kura event kind", e.Kind, where)
			s.say("Kura event verdict", e.Verdict, where)
			s.say("Kura event outcome", e.Outcome, where)
		}
		if len(page.Events) < 500 {
			break
		}
		before = page.Events[len(page.Events)-1].Time
	}
}

// stir makes the demo do what a session does, so the words it writes as it
// goes are heard too: every approval answered each way it can be, a use of
// Kura that is allowed and one that is refused, an ask, a tool call, a live
// request that fails and the changes a person makes.
func stir(t *testing.T, d *Daemon) {
	t.Helper()
	c := dial(t, wire.SideAdmin)
	unlocked(t)
	d.Happen(12)
	for range 4 {
		d.Arrive()
	}
	var pending wire.ApprovalsListResult
	if err := c.Call(bg, wire.OpApprovalsList, wire.Empty{}, &pending); err != nil {
		t.Fatal(err)
	}
	for i, a := range pending.Pending {
		// the first is denied whatever it offers; the rest take each answer in turn
		verdict := wire.VerdictDeny
		if i > 0 && len(a.Options) > 0 {
			verdict = a.Options[i%len(a.Options)]
		}
		if err := c.Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: a.ID, Verdict: verdict}, nil); err != nil {
			t.Fatalf("answer %s with %s: %v", a.ID, verdict, err)
		}
	}
	// what each of these answers is told by other tests; here only the
	// words they leave in the log and in Kura's record matter
	_ = run(c, wire.OpAsk, wire.Text{Text: "Why is the fan loud?"})
	_ = run(c, wire.OpTool, wire.ToolArgs{Argv: []string{"windows"}})
	_ = run(c, wire.OpAction, wire.ActionArgs{Action: []byte(`{"kind":"rewrite"}`)})
	_ = run(c, wire.OpUseHTTP, wire.UseHTTPArgs{Item: "ANTHROPIC_API_KEY", Method: "GET", URL: "https://api.anthropic.com/v1/models"})
	_ = run(c, wire.OpUseHTTP, wire.UseHTTPArgs{Item: "ANTHROPIC_API_KEY", Method: "GET", URL: "https://example.org/elsewhere"})
	_ = run(c, wire.OpUseRun, wire.UseRunArgs{Env: []wire.EnvRef{{Name: "DATABASE_URL", Item: "DATABASE_URL"}}, Argv: []string{"/usr/bin/psql", "-c", "select 1"}})
	_ = run(c, wire.OpUseRun, wire.UseRunArgs{Env: []wire.EnvRef{{Name: "DATABASE_URL", Item: "DATABASE_URL"}}, Argv: []string{"/usr/bin/env"}})
	_ = run(c, wire.OpUseFill, wire.UseFillArgs{Login: "GitHub", Field: wire.FieldBoth})
	_ = run(c, wire.OpHarnessConnect, wire.IDArgs{ID: "pi"})
	_ = run(c, wire.OpHarnessDisconnect, wire.IDArgs{ID: "claude"})
	_ = run(c, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingFullAccess, Value: []byte("true")})
	// live requests, one in ten of which the demo fails
	d.locked(func() {
		for range 60 {
			d.finish(d.pickFlow())
		}
	})
}

// TestTheDemoSpeaksOnlyTheDaemonsWords fails when the demo sends a word in
// a field a page switches on that onid never writes there.
func TestTheDemoSpeaksOnlyTheDaemonsWords(t *testing.T) {
	heard := spoken{}
	t.Run("a first run", func(t *testing.T) {
		startDemo(t, Options{Fresh: true})
		listen(t, heard, false)
	})
	t.Run("a machine in use", func(t *testing.T) {
		d := startDemo(t, Options{})
		listen(t, heard, false)
		stir(t, d)
		listen(t, heard, true)
	})
	for _, start := range []string{KuraOther, KuraOlder} {
		t.Run("a Kura file that "+start, func(t *testing.T) {
			startDemo(t, Options{Kura: start})
			listen(t, heard, false)
		})
	}
	names := make([]string, 0, len(heard))
	for name := range heard {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v, known := vocabularies[name]
		if !known {
			t.Fatalf("the test gathers %q and holds no vocabulary for it", name)
		}
		said := make([]string, 0, len(heard[name]))
		for word := range heard[name] {
			said = append(said, word)
		}
		sort.Strings(said)
		t.Logf("%s: %q", name, said)
		for word, where := range heard[name] {
			if slices.Contains(v.words, word) || (v.also != nil && v.also(word)) {
				continue
			}
			t.Errorf("%s: the demo says %q (%s); onid says one of %q", name, word, where, v.words)
		}
	}
	// a vocabulary nothing was heard of would pass whatever the demo says
	for name := range vocabularies {
		if len(heard[name]) == 0 {
			t.Errorf("%s: the demo was never heard to say a word of it, so this test does not cover it", name)
		}
	}
}

// TestTheDaemonStillWritesTheseWords keeps the table honest: every word it
// holds for a vocabulary the wire package does not name must be written, as
// a string, in the daemon's file the table points at. When the daemon
// changes a word, this fails and the table and the demo follow.
func TestTheDaemonStillWritesTheseWords(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(mod)), "module ryoku/oni\n") {
		t.Skip("the daemon's source is not beside the app, so its words cannot be read")
	}
	written := map[string]map[string]bool{}
	literals := func(file string) map[string]bool {
		if written[file] != nil {
			return written[file]
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, filepath.FromSlash(file)), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("read the daemon's %s: %v", file, err)
		}
		found := map[string]bool{}
		ast.Inspect(parsed, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					found[s] = true
				}
			}
			return true
		})
		written[file] = found
		return found
	}
	for name, v := range vocabularies {
		if len(v.from) == 0 {
			continue
		}
		for _, word := range v.words {
			if slices.Contains(verdicts, word) {
				// an approval answer is a wire constant wherever it is written
				continue
			}
			if !slices.ContainsFunc(v.from, func(file string) bool { return literals(file)[word] }) {
				t.Errorf("%s: %q is in this test's table and nowhere in the daemon's %s", name, word, strings.Join(v.from, ", "))
			}
		}
	}
}

// TestADeniedApprovalIsLoggedAsARefusal: onid logs the call a person denied
// as one that failed with the code denied and the broker's own sentence. A
// page tells a refusal from a fault by that code.
func TestADeniedApprovalIsLoggedAsARefusal(t *testing.T) {
	startDemo(t, Options{})
	c := dial(t, wire.SideAdmin)
	var pending wire.ApprovalsListResult
	if err := c.Call(bg, wire.OpApprovalsList, wire.Empty{}, &pending); err != nil {
		t.Fatal(err)
	}
	if len(pending.Pending) == 0 {
		t.Fatal("the demo has no approval waiting")
	}
	for _, a := range pending.Pending {
		var before wire.ActivityListResult
		if err := c.Call(bg, wire.OpActivityList, wire.ActivityListArgs{Limit: 500}, &before); err != nil {
			t.Fatal(err)
		}
		known := map[string]bool{}
		for _, e := range before.Entries {
			known[e.ID] = true
		}
		if err := c.Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: a.ID, Verdict: wire.VerdictDeny}, nil); err != nil {
			t.Fatal(err)
		}
		var after wire.ActivityListResult
		if err := c.Call(bg, wire.OpActivityList, wire.ActivityListArgs{Limit: 500}, &after); err != nil {
			t.Fatal(err)
		}
		refused := false
		for _, e := range after.Entries {
			if known[e.ID] || e.Fields["op"] == wire.OpApprovalsAnswer {
				continue
			}
			refused = true
			if e.Outcome != "failed" || e.Fields["code"] != wire.CodeDenied {
				t.Errorf("denying %q left %q with outcome %q and code %q; onid logs it failed with the code %s",
					a.Title, e.Title, e.Outcome, e.Fields["code"], wire.CodeDenied)
			}
			if told := e.Fields["error"]; strings.Contains(told, "ended as") {
				t.Errorf("denying %q left the made-up sentence %q", a.Title, told)
			}
		}
		if !refused {
			t.Errorf("denying %q left nothing in Activity for the call that was refused", a.Title)
		}
	}
}

// TestNoDemoFileWritesAnOutcomeOnidDoesNot reads the demo's own source: an
// outcome written between two parts of the demo is one edit from reaching a
// page, so it uses the daemon's words there too.
func TestNoDemoFileWritesAnOutcomeOnidDoesNot(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	// the log's two words are among Kura's
	allowed := kuraOutcomes
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			pair, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			key, isName := pair.Key.(*ast.Ident)
			lit, isText := pair.Value.(*ast.BasicLit)
			if !isName || key.Name != "Outcome" || !isText || lit.Kind != token.STRING {
				return true
			}
			word, _ := strconv.Unquote(lit.Value)
			if !slices.Contains(allowed, word) && !kuraOutcome(word) {
				t.Errorf("%s writes the outcome %q; onid writes one of %q", fset.Position(lit.Pos()), word, allowed)
			}
			return true
		})
	}
}
