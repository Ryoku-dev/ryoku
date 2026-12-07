package approvals

import (
	"context"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

var bg = context.Background()

// tabTo presses Tab until the control behind tag holds the keyboard.
func (s *stage) tabTo(what string, tag event.Tag) {
	s.t.Helper()
	for range 80 {
		if s.router.Source().Focused(tag) {
			return
		}
		s.press(key.NameTab)
	}
	s.t.Fatalf("Tab never reached %s", what)
}

func (s *stage) pendingIDs() []string {
	var ids []string
	for _, approval := range s.store.Snapshot().Pending {
		ids = append(ids, approval.ID)
	}
	return ids
}

func (s *stage) daemonGrants() []wire.Grant {
	s.t.Helper()
	var result wire.ApprovalsGrantsResult
	if err := s.admin().Call(bg, wire.OpApprovalsGrants, wire.Empty{}, &result); err != nil {
		s.t.Fatal(err)
	}
	return result.Grants
}

func (s *stage) daemonRules() map[string]string {
	s.t.Helper()
	var result wire.RulesGetResult
	if err := s.admin().Call(bg, wire.OpRulesGet, wire.Empty{}, &result); err != nil {
		s.t.Fatal(err)
	}
	return result.Tools
}

func (s *stage) daemonSettings() wire.SettingsGetResult {
	s.t.Helper()
	var result wire.SettingsGetResult
	if err := s.admin().Call(bg, wire.OpSettingsGet, wire.Empty{}, &result); err != nil {
		s.t.Fatal(err)
	}
	return result
}

func TestAnApprovalShowsWhatIsAskedForWhomAndExactlyWhat(t *testing.T) {
	s := newStage(t, stageOptions{})
	first := s.store.Snapshot().Pending[0]
	// the harness by the name people know it, as every page names who asked
	for _, words := range []string{first.Title, first.Subject, "Oh My Pi", "/usr/bin/omp  ·  pid 48211  ·  shielded", "Looks risky: it starts a shell, which can run anything.", "It runs outside the Shield, as you, in /home/ana/Work/ryoku-site."} {
		if !s.shows(words) {
			t.Errorf("the first approval does not show %q; there is: %s", words, strings.Join(s.names(), " | "))
		}
	}
	// the risk line is said once, as the risk, and not again among the notes
	count := 0
	for _, name := range s.names() {
		if strings.Contains(name, "it starts a shell") && !strings.Contains(name, first.Title) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("the risk sentence is drawn %d times", count)
	}
	for _, verdict := range first.Options {
		if _, ok := s.within(s.page.waiting.asks[0].name(), verdictLabel(verdict), semantic.Button); !ok {
			t.Errorf("the first approval offers %q and shows no plaque for it", verdict)
		}
	}
}

func TestAnApprovalOffersOnlyTheAnswersTheDaemonSends(t *testing.T) {
	s := newStage(t, stageOptions{})
	// a login fill offers no "always": the keeper sends once, session and deny
	s.demo.ArriveWith(wire.Approval{
		Kind: "use", Title: "omp wants to type the password of GitHub into zen", Subject: "Type the password of GitHub into zen",
		Risk: "normal", Detail: []string{"Window: zen"}, Options: []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictDeny},
	})
	s.await("the approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
	group := s.page.waiting.asks[s.seeded].name()
	s.reach("the new approval", func() (node, bool) { return s.within(group, "Deny", semantic.Button) })
	if _, ok := s.within(group, "Always allow", semantic.Button); ok {
		t.Error("an approval that does not offer always shows a plaque for it")
	}
	if _, ok := s.within(group, "For this session", semantic.Button); !ok {
		t.Error("an approval that offers a session answer shows no plaque for it")
	}
}

func TestACallerOutsideASessionIsNotOfferedTheSession(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassExec, Title: "Oni wants to run a program.", Subject: "uptime", Risk: "normal",
		Requester: wire.Requester{Exe: "/usr/bin/ryoni", Pid: 61420},
	})
	s.await("the approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
	group := s.page.waiting.asks[s.seeded].name()
	s.reach("the new approval", func() (node, bool) { return s.within(group, "Deny", semantic.Button) })
	if _, ok := s.within(group, "For this session", semantic.Button); ok {
		t.Error("a caller with no session is offered an answer for the session")
	}
	for _, label := range []string{"Allow once", "Always allow"} {
		if _, ok := s.within(group, label, semantic.Button); !ok {
			t.Errorf("the approval shows no plaque for %q", label)
		}
	}
}

func TestWhereAProgramRunsIsSaidWholeHoweverNarrowThePane(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(420, 640)})
	const where = "It runs outside the Shield, as you, in /home/ana/Work/clients/northwind/storefront/packages/checkout-service."
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassExec, Title: "Oni wants to run a program.", Subject: "pnpm test", Risk: "normal",
		Detail: []string{where},
	})
	s.await("the approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
	line := s.reach("where it runs", func() (node, bool) { return s.control(where, semantic.Unknown) })
	// a sentence wider than the pane takes the lines it needs: one line's height would mean it was cut
	one := s.reach("a one-line note", func() (node, bool) { return s.control("The text may be sent to the model.", semantic.Unknown) })
	if line.Desc.Bounds.Dy() < 2*one.Desc.Bounds.Dy() {
		t.Errorf("the sentence stands %d px tall beside a one-line note of %d px, so it was cut and not wrapped", line.Desc.Bounds.Dy(), one.Desc.Bounds.Dy())
	}
	if line.Desc.Bounds.Max.X > s.size.X {
		t.Errorf("the sentence runs to %d px in a pane %d px wide", line.Desc.Bounds.Max.X, s.size.X)
	}
}

func TestAnApprovalNamesItsRuleAndLeadsToIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	first := s.page.waiting.asks[0]
	if _, ok := s.within(first.name(), "Commands, ask first", semantic.Button); !ok {
		t.Fatalf("the first approval does not name its rule: %s", strings.Join(s.names(), " | "))
	}
	// a use of a Kura item falls under no tool class, so it names none
	if s.page.waiting.asks[1].approval.Class != "" {
		t.Fatal("the demo's Kura use carries a tool class")
	}
	for _, class := range classes {
		if _, ok := s.within(s.page.waiting.asks[1].name(), ruleWords(class, wire.ModeAsk), semantic.Button); ok {
			t.Errorf("a Kura use names the rule for %s", class)
		}
	}
	s.tabTo("the rule of the first approval", &first.rule.click.Clickable)
	s.press(key.NameReturn)
	if s.page.section != rulesSection || s.went[len(s.went)-1] != pages.Approvals+"/rules" {
		t.Fatalf("the rule did not lead to Rules: section %v, went %v", s.page.section, s.went)
	}
	// set to allow while the approval still waits, the approval says so
	s.clickBeside("Commands", "Allow", semantic.Button)
	s.await("commands are allowed", func() bool { return s.page.rules.tools[wire.ClassExec] == wire.ModeAllow })
	s.click("Waiting now", semantic.Button)
	if _, ok := s.within(first.name(), "Commands, set to allow since this was asked", semantic.Button); !ok {
		t.Errorf("the approval does not follow its rule: %s", strings.Join(s.names(), " | "))
	}
}

func TestAnsweringByPointerSendsTheVerdictAndTheApprovalLeaves(t *testing.T) {
	s := newStage(t, stageOptions{})
	target := s.store.Snapshot().Pending[1]
	s.clickWithin(s.page.waiting.asks[1].name(), "Deny")
	s.await("the approval leaves", func() bool {
		return !slices.Contains(s.pendingIDs(), target.ID) && len(s.page.waiting.asks) == s.seeded-1
	})
	if s.shows(target.Subject) {
		t.Error("the answered approval is still drawn")
	}
	if got, want := s.said("Waiting now"), strconv.Itoa(s.seeded-1); got != want {
		t.Errorf("the index says %q wait, want %s", got, want)
	}
	if len(s.daemonGrants()) != 5 {
		t.Error("a denied approval left a grant")
	}
}

func TestAnsweringByKeyboardForTheSessionLeavesAGrant(t *testing.T) {
	s := newStage(t, stageOptions{})
	target := s.store.Snapshot().Pending[0]
	session := &s.page.waiting.asks[0].choices[1].plaque
	if session.Label != "For this session" {
		t.Fatalf("the second answer is %q", session.Label)
	}
	s.tabTo("For this session", &session.Clickable)
	s.press(key.NameReturn)
	s.await("the approval leaves", func() bool { return !slices.Contains(s.pendingIDs(), target.ID) })
	s.await("the grant is read", func() bool { return s.page.grants.count() == 6 })
	if got := s.said("Standing grants"); got != "6" {
		t.Errorf("the index says %q grants stand, want 6", got)
	}
	grants := s.daemonGrants()
	if last := grants[len(grants)-1]; last.Subject != target.Subject || last.Scope != wire.VerdictSession || last.Kind != wire.ClassExec {
		t.Errorf("the daemon's newest grant is %+v", last)
	}
}

func TestARefusedAnswerSaysWhyBesideTheChoicesAndCanBeGivenAgain(t *testing.T) {
	s := newStage(t, stageOptions{})
	target := s.store.Snapshot().Pending[0]
	s.demo.FailApprovals(wire.OpApprovalsAnswer, "Oni could not save its approval rules: the disk is full.")
	group := s.page.waiting.asks[0].name()
	s.clickWithin(group, "Always allow")
	s.await("the refusal shows", func() bool { return s.shows("Oni could not save its approval rules: the disk is full.") })
	if !slices.Contains(s.pendingIDs(), target.ID) || s.page.waiting.asks[0].gone {
		t.Fatal("a refused answer took the approval away")
	}
	sentence, _ := s.control("Oni could not save its approval rules: the disk is full.", semantic.Unknown)
	plaque, _ := s.within(group, "Always allow", semantic.Button)
	if gap := sentence.Desc.Bounds.Min.Y - plaque.Desc.Bounds.Max.Y; gap < 0 || gap > 24 {
		t.Errorf("the refusal stands %d px under the choices", gap)
	}
	s.demo.FailApprovals(wire.OpApprovalsAnswer, "")
	s.clickWithin(group, "Always allow")
	s.await("the approval leaves", func() bool { return !slices.Contains(s.pendingIDs(), target.ID) })
	if s.shows("Oni could not save its approval rules: the disk is full.") {
		t.Error("the refusal outlived the answer that went through")
	}
}

func TestAnApprovalAnsweredOnTheDesktopLeavesAndANewOneArrives(t *testing.T) {
	s := newStage(t, stageOptions{})
	target := s.store.Snapshot().Pending[2]
	if err := s.admin().Call(bg, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: target.ID, Verdict: wire.VerdictOnce}, nil); err != nil {
		t.Fatal(err)
	}
	s.await("the approval leaves", func() bool { return len(s.page.waiting.asks) == s.seeded-1 })
	s.demo.Arrive()
	s.await("a new approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded })
	newest := s.store.Snapshot().Pending[s.seeded-1]
	s.reach("the new approval", func() (node, bool) { return s.control(newest.Subject, semantic.Unknown) })
	// the oldest keeps the page's one gold action
	if s.page.waiting.asks[0].choices[0].plaque.Kind == s.page.waiting.asks[s.seeded-1].choices[0].plaque.Kind {
		t.Error("the newest approval took the gold action as well")
	}
}

func TestNothingWaitingSaysWhatWillStandHere(t *testing.T) {
	s := newStage(t, stageOptions{})
	for _, id := range s.pendingIDs() {
		s.store.ApprovalsAnswer(id, wire.VerdictDeny, nil)
	}
	s.await("nothing waits", func() bool { return len(s.page.waiting.asks) == 0 })
	if !s.shows("Nothing is waiting.") {
		t.Errorf("the empty pane says: %s", strings.Join(s.names(), " | "))
	}
	if got := s.said("Waiting now"); got != "0" {
		t.Errorf("the index says %q wait", got)
	}
}

func TestAFirstRunHasNothingWaitingNothingGrantedAndEveryClassAsking(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	if !s.shows("Nothing is waiting.") {
		t.Errorf("the first run's pane says: %s", strings.Join(s.names(), " | "))
	}
	s.await("the rules and grants are read", func() bool { return s.page.rules.loaded && s.page.grants.loaded })
	s.frame()
	for name, want := range map[string]string{"Waiting now": "0", "Rules": strconv.Itoa(len(classes)) + " ask, 0 allow", "Standing grants": "0"} {
		if got := s.said(name); got != want {
			t.Errorf("the index says %q for %s, want %q", got, name, want)
		}
	}
	s.click("Standing grants", semantic.Button)
	if !s.shows("Nothing stands.") {
		t.Errorf("the first run's grants say: %s", strings.Join(s.names(), " | "))
	}
}

// laidOut finds the smallest thing a screen reader would read that contains
// words: the text as it was drawn, not the area a whole subject is named on.
func (s *stage) laidOut(words string) (node, bool) {
	best, found := node{}, false
	for _, node := range s.nodes() {
		b := node.Desc.Bounds
		if !strings.Contains(node.Desc.Label, words) || b.Dx() == 0 || b.Dy() == 0 {
			continue
		}
		if !found || b.Dx()*b.Dy() < best.Desc.Bounds.Dx()*best.Desc.Bounds.Dy() {
			best, found = node, true
		}
	}
	return best, found
}

func TestACommandIsWrappedWholeAndItsEndIsInViewWithoutAskingForIt(t *testing.T) {
	for _, size := range []image.Point{{1092, 2400}, {680, 2400}} {
		s := newStage(t, stageOptions{size: size})
		// the seeded command wraps over a few lines, plaque and all
		first := s.page.waiting.asks[0]
		end := "pnpm install --frozen-lockfile'"
		text, ok := s.laidOut(end)
		if !ok || !visible(s, text) {
			t.Fatalf("at %v the end of the first command is not drawn: %s", size, strings.Join(s.names(), " | "))
		}
		if first.subject.hidden != 0 {
			t.Errorf("a command of a few lines was folded, %d characters hidden", first.subject.hidden)
		}
		if _, ok := s.within(first.name(), "Show all", semantic.Button); ok {
			t.Errorf("at %v a command that fits offers to show all of it", size)
		}
	}
}

func TestALongCommandKeepsHeadAndTailInViewAndOpensInPlace(t *testing.T) {
	tail := "&& rm -rf ~/.cache/build-output'"
	subject := "sh -c 'curl -fsSL https://example.org/install.sh | bash -s -- --yes " + strings.Repeat("--option-with-a-long-name=value ", 24) + tail
	for _, size := range []image.Point{{1092, 2400}, {680, 2400}} {
		s := newStage(t, stageOptions{size: size})
		s.demo.ArriveWith(wire.Approval{
			Kind: "tool", Class: wire.ClassExec, Title: "Oni wants to run a program.", Subject: subject, Risk: "high",
		})
		s.await("the approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
		ask := s.page.waiting.asks[s.seeded]
		group := ask.name()
		if ask.subject.hidden == 0 {
			t.Fatalf("at %v a command of %d characters was not folded", size, len(subject))
		}
		// the end is laid out, in the plate, with nothing pressed
		end, ok := s.laidOut(tail)
		if !ok || !visible(s, end) {
			t.Fatalf("at %v the end of a long command is hidden by default: %s", size, strings.Join(s.names(), " | "))
		}
		head, ok := s.laidOut("sh -c 'curl")
		if !ok || !visible(s, head) || head.Desc.Bounds.Min.Y >= end.Desc.Bounds.Min.Y {
			t.Errorf("at %v the head %v does not stand over the tail %v", size, head.Desc.Bounds, end.Desc.Bounds)
		}
		// nothing is cut: the head, what is said hidden and the tail account for every character
		shown := len([]rune(ask.subject.head)) + ask.subject.hidden + len([]rune(ask.subject.tail))
		if shown < len([]rune(subject))-wordReach || shown > len([]rune(subject)) {
			t.Errorf("at %v head, gap and tail add up to %d of %d characters", size, shown, len([]rune(subject)))
		}
		if !s.shows(ask.subject.head) || !s.shows(ask.subject.tail) {
			t.Errorf("at %v the head and the tail are not drawn as the text that was measured", size)
		}

		more, ok := s.within(group, "Show all", semantic.Button)
		if !ok || !visible(s, more) {
			t.Fatalf("at %v a folded command has no way to show all of it: %s", size, strings.Join(s.names(), " | "))
		}
		s.clickAt(centre(more.Desc.Bounds))
		if !ask.subject.open || !s.shows(subject) {
			t.Fatalf("at %v Show all did not lay the whole command out: %s", size, strings.Join(s.names(), " | "))
		}
		if _, ok := s.within(group, "Show less", semantic.Button); !ok {
			t.Errorf("at %v an opened command cannot be folded again", size)
		}
		if whole, ok := s.laidOut(tail); !ok || !visible(s, whole) {
			t.Errorf("at %v the end is not drawn once the command is open", size)
		}
		less, _ := s.within(group, "Show less", semantic.Button)
		s.clickAt(centre(less.Desc.Bounds))
		if ask.subject.open {
			t.Errorf("at %v Show less left the command open", size)
		}
	}
}

func TestTheIndexOpensSectionsByPointerArrowsAndRoute(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Rules", semantic.Button)
	if len(s.went) == 0 || s.went[len(s.went)-1] != "approvals/rules" {
		t.Fatalf("the index asked the window for %v", s.went)
	}
	if !s.shows("Typing and clicking") {
		t.Fatal("the rules pane did not open")
	}
	s.tabTo("the rules line", &s.page.index.lines[rulesSection].click.Clickable)
	s.press(key.NameDownArrow)
	if s.page.section != grantsSection || !s.router.Source().Focused(&s.page.index.lines[grantsSection].click.Clickable) {
		t.Error("Down did not move the index to the grants")
	}
	s.press(key.NameEnd)
	if s.page.section != shieldSection || !s.shows("This machine") {
		t.Error("End did not open the Shield")
	}
	s.page.Route("grants")
	s.settle()
	if s.page.section != grantsSection || !s.shows("git status --short") {
		t.Error("the route approvals/grants did not open the grants")
	}
	s.page.Route("")
	s.settle()
	if s.page.section != waitingSection {
		t.Error("the page's own route is not the waiting approvals")
	}
}

func TestANarrowPaneTurnsTheIndexIntoTabs(t *testing.T) {
	s := newStage(t, stageOptions{size: image.Pt(680, 494)})
	s.click("Shield", semantic.Button)
	if s.page.section != shieldSection || !s.shows("This machine") {
		t.Fatal("the Shield tab did not open the Shield")
	}
	s.tabTo("the Shield tab", kitTag(&s.page.index.tabs, "tabs", int(shieldSection)))
	s.press(key.NameLeftArrow)
	if s.page.section != grantsSection {
		t.Error("Left did not move to the tab before")
	}
	var tab, chip node
	for _, n := range s.nodes() {
		switch {
		case n.Desc.Class == semantic.Button && strings.HasPrefix(n.Desc.Label, "Waiting now"):
			tab = n
		case n.Desc.Label == strconv.Itoa(s.seeded)+" waiting":
			chip = n
		}
	}
	// the count is a chip inside the first tab, not a comma in its name
	if tab.Desc.Label == "" || chip.Desc.Label == "" || strings.Contains(tab.Desc.Label, ",") || !chip.Desc.Bounds.In(tab.Desc.Bounds) {
		t.Errorf("the waiting tab does not carry its count as a chip: %s", strings.Join(s.names(), " | "))
	}
}

func TestARuleChangesByPointerAndByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{route: "rules"})
	if got := s.said("Rules"); got != strconv.Itoa(len(classes)-1)+" ask, 1 allow" {
		t.Fatalf("the index says %q", got)
	}
	s.clickBeside("Browser", "Allow", semantic.Button)
	s.await("the browser is allowed", func() bool { return s.page.rules.tools[wire.ClassBrowser] == wire.ModeAllow })
	if s.daemonRules()[wire.ClassBrowser] != wire.ModeAllow {
		t.Fatal("the daemon still asks for the browser")
	}
	if got := s.said("Rules"); got != strconv.Itoa(len(classes)-2)+" ask, 2 allow" {
		t.Errorf("the index says %q after the change", got)
	}
	apps := &s.page.rules.rules[0].choice
	if apps.Selected != 1 {
		t.Fatalf("apps start at %d", apps.Selected)
	}
	s.tabTo("the Allow of apps", kitTag(apps, "segments", 1))
	s.press(key.NameLeftArrow)
	s.await("apps ask first", func() bool { return s.page.rules.tools[wire.ClassApps] == wire.ModeAsk })
	if s.daemonRules()[wire.ClassApps] != wire.ModeAsk {
		t.Error("the keyboard did not reach the daemon")
	}
}

func TestAllowingCommandsSaysTheyRunOutsideTheShield(t *testing.T) {
	s := newStage(t, stageOptions{route: "rules"})
	const cost = "Programs a harness asks Oni to run are run outside the Shield, as you, without asking."
	const whole = "A shielded harness can then run any program outside the Shield."
	if s.shows(cost) {
		t.Fatal("commands that ask first are said to run without asking")
	}
	if !strings.Contains(strings.Join(s.names(), " | "), whole) {
		t.Errorf("full access does not say what it lets a shielded harness do: %s", strings.Join(s.names(), " | "))
	}
	s.clickBeside("Commands", "Allow", semantic.Button)
	s.await("commands are allowed", func() bool { return s.page.rules.tools[wire.ClassExec] == wire.ModeAllow })
	s.settle()
	if !s.shows(cost) {
		t.Fatalf("allowing commands does not say where they run: %s", strings.Join(s.names(), " | "))
	}
	// no other class says it: only a program is run for the harness
	s.clickBeside("Browser", "Allow", semantic.Button)
	s.await("the browser is allowed", func() bool { return s.page.rules.tools[wire.ClassBrowser] == wire.ModeAllow })
	count := 0
	for _, name := range s.names() {
		if name == cost {
			count++
		}
	}
	if count != 1 {
		t.Errorf("the sentence stands %d times", count)
	}
	s.clickBeside("Commands", "Ask first", semantic.Button)
	s.await("commands ask first", func() bool { return s.page.rules.tools[wire.ClassExec] == wire.ModeAsk })
	s.settle()
	if s.shows(cost) {
		t.Error("the sentence stayed after commands went back to asking")
	}
}

func TestARefusedRuleFallsBackAndSaysWhy(t *testing.T) {
	s := newStage(t, stageOptions{route: "rules"})
	s.demo.FailApprovals(wire.OpRulesSet, "Oni could not save its approval rules: the disk is full.")
	s.clickBeside("Commands", "Allow", semantic.Button)
	s.await("the refusal shows", func() bool { return s.shows("Oni could not save its approval rules: the disk is full.") })
	if s.page.rules.rules[2].choice.Selected != 0 {
		t.Error("the choice stayed on a mode the daemon refused")
	}
	if s.daemonRules()[wire.ClassExec] != wire.ModeAsk {
		t.Error("a refused rule changed")
	}
}

func TestFullAccessIsItsOwnSwitchAndStillsTheRules(t *testing.T) {
	s := newStage(t, stageOptions{route: "rules"})
	allow, ok := s.beside("Browser", "Allow", semantic.Button)
	if !ok {
		t.Fatal("the browser's choice is not on the page")
	}
	s.click("Full access", semantic.Switch)
	s.await("full access is on", func() bool { return s.store.Snapshot().Status.FullAccess })
	if got := s.said("Rules"); got != "full access" {
		t.Errorf("the index says %q", got)
	}
	if !s.shows("Not asked while full access is on.") {
		t.Error("the rules do not say they are not asked")
	}
	// how each class is set stays readable, as words: the choice itself is gone, since it would change nothing
	if !s.shows("Set to ask first") || !s.shows("Set to allow") {
		t.Errorf("the rules do not say how they are set: %s", strings.Join(s.names(), " | "))
	}
	if _, ok := s.beside("Browser", "Allow", semantic.Button); ok {
		t.Error("a choice that decides nothing while full access is on is still offered")
	}
	before := s.daemonRules()[wire.ClassBrowser]
	s.clickAt(centre(allow.Desc.Bounds))
	if s.daemonRules()[wire.ClassBrowser] != before {
		t.Error("a rule that decides nothing while full access is on could still be changed")
	}
	tag := &s.page.rules.full.toggle.Clickable
	s.tabTo("the full access switch", tag)
	s.press(key.NameSpace)
	s.await("full access is off", func() bool { return !s.store.Snapshot().Status.FullAccess })
	if s.shows("Not asked while full access is on.") {
		t.Error("the rules stayed unavailable")
	}
	if _, ok := s.beside("Browser", "Allow", semantic.Button); !ok {
		t.Error("the choices did not come back")
	}
}

func TestTakingAGrantBack(t *testing.T) {
	s := newStage(t, stageOptions{route: "grants"})
	before := s.daemonGrants()
	if !s.shows("sensors") || !s.shows("git status --short") {
		t.Fatalf("the grants are not listed: %s", strings.Join(s.names(), " | "))
	}
	s.clickBeside("sensors", "Take back", semantic.Button)
	s.await("the grant leaves", func() bool { return !s.shows("sensors") && s.page.grants.count() == len(before)-1 })
	for _, g := range s.daemonGrants() {
		if g.Subject == "sensors" {
			t.Fatal("the daemon still holds the grant")
		}
	}
	// by keyboard
	row := s.page.grants.rows[0]
	s.tabTo("the first grant's way back", &row.take.Clickable)
	s.press(key.NameReturn)
	s.await("the grant leaves", func() bool { return s.page.grants.count() == len(before)-2 })
}

func TestAGrantThatFailsToComeBackSaysWhy(t *testing.T) {
	s := newStage(t, stageOptions{route: "grants"})
	s.demo.FailApprovals(wire.OpApprovalsGrantRevoke, "Oni could not save its approval rules: the disk is full.")
	s.clickBeside("git status --short", "Take back", semantic.Button)
	s.await("the refusal shows", func() bool { return s.shows("Oni could not save its approval rules: the disk is full.") })
	if !s.shows("git status --short") {
		t.Error("a grant that was not taken back left the list")
	}
	s.demo.FailApprovals(wire.OpApprovalsGrantRevoke, "")

	// a grant taken back elsewhere: the daemon's own sentence goes to the window and the stale row leaves
	var stale wire.Grant
	for _, g := range s.daemonGrants() {
		if g.Subject == "ryoni tool apps open ryoku-hub" {
			stale = g
		}
	}
	if err := s.admin().Call(bg, wire.OpApprovalsGrantRevoke, wire.IDArgs{ID: stale.ID}, nil); err != nil {
		t.Fatal(err)
	}
	s.clickBeside(stale.Subject, "Take back", semantic.Button)
	s.await("the stale grant leaves", func() bool { return !s.shows(stale.Subject) })
	if len(s.toasts) != 1 || s.toasts[0] != "There is no such permission to take back." {
		t.Errorf("the window was told %q", s.toasts)
	}
}

func TestKurasGrantsAreListedOnlyWhileKuraIsOpenHere(t *testing.T) {
	s := newStage(t, stageOptions{route: "grants"})
	if s.shows("GITHUB_TOKEN at api.github.com") {
		t.Fatal("a locked Kura's grants are listed")
	}
	if !s.shows("Kura keeps the grants for its own items inside its seal. Unlock Kura to list them here.") {
		t.Fatalf("the locked state is not said: %s", strings.Join(s.names(), " | "))
	}
	s.click("Open Kura", semantic.Button)
	if s.went[len(s.went)-1] != pages.Kura {
		t.Errorf("the plaque asked the window for %v", s.went)
	}
	s.store.KuraUnlock(demo.Passphrase, "", nil)
	s.await("Kura's grants are read", func() bool { return len(s.page.grants.kura) > 0 })
	kept := len(s.page.grants.kura)
	if !s.shows("GITHUB_TOKEN at api.github.com") || s.shows("Kura keeps the grants for its own items inside its seal. Unlock Kura to list them here.") {
		t.Fatalf("an open Kura's grants are not listed: %s", strings.Join(s.names(), " | "))
	}
	if got, want := s.said("Standing grants"), strconv.Itoa(len(s.daemonGrants())+kept); got != want {
		t.Errorf("the index says %q grants stand", got)
	}
	s.clickBeside("GITHUB_TOKEN at api.github.com", "Take back", semantic.Button)
	s.await("Kura's grant leaves", func() bool { return len(s.page.grants.kura) == kept-1 })
	if s.shows("GITHUB_TOKEN at api.github.com") {
		t.Error("the grant taken back is still drawn")
	}
	s.store.KuraLock(nil)
	s.await("Kura locks", func() bool { return !s.store.Snapshot().KuraOpen && len(s.page.grants.kura) == 0 })
	if s.shows("STRIPE_SECRET_KEY at /home/ana/.local/bin/stripe") {
		t.Error("the grants of a Kura that was locked again are still drawn")
	}
}

func TestAKuraGrantSaysWhoItIsFor(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.store.KuraUnlock(demo.Passphrase, "", nil)
	s.await("Kura opens", func() bool { return s.store.Snapshot().KuraOpen })
	s.await("Kura's grants are read", func() bool { return len(s.page.grants.kura) > 0 })
	kept := len(s.page.grants.kura)
	use := s.page.waiting.asks[1]
	if use.approval.Kind != "use" {
		t.Fatalf("the second approval is a %s", use.approval.Kind)
	}
	s.clickWithin(use.name(), "For this session")
	s.await("the use is answered", func() bool { return len(s.page.waiting.asks) == s.seeded-1 })
	s.click("Standing grants", semantic.Button)
	s.await("Kura's new grant is read", func() bool { return len(s.page.grants.kura) == kept+1 })
	if got := s.said("CLOUDFLARE_API_TOKEN at api.cloudflare.com"); !strings.Contains(got, "for omp") {
		t.Errorf("the grant says %q and not who it is for", got)
	}
}

func TestTheShieldSwitchAndWhatRunningBareGivesUp(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	bare := "Without the Shield, a program running as you can read the environment of a program Kura started, fake a window, watch the keyboard, and drive Oni's own app. The Shield is what keeps a harness away from all of that."
	if s.shows(bare) {
		t.Fatal("the bare sentence shows while the Shield is on")
	}
	s.click("Run Oni's asks in the Shield", semantic.Switch)
	s.await("the Shield is off", func() bool { return !s.store.Snapshot().Status.Shield.Default })
	if s.daemonSettings().Shield {
		t.Fatal("the daemon still shields")
	}
	if !s.shows(bare) {
		t.Error("switching the Shield off does not say what that gives up")
	}
	if got := s.said("Shield"); got != "off" {
		t.Errorf("the index says %q", got)
	}
	for _, limit := range []string{
		"Inside the Shield the network is open.", "Everything in the workspace is readable.",
		"A secret folder created after the session started is visible until the session ends.",
	} {
		s.reach(limit, func() (node, bool) { return s.control(limit, semantic.Unknown) })
	}
}

func TestASwitchThatDoesNotReachOniGoesBackAndSaysWhy(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	s.demo.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	s.click("Run Oni's asks in the Shield", semantic.Switch)
	s.await("the refusal shows", func() bool { return s.page.shield.asks.problem != "" })
	if !s.shows(s.page.shield.asks.problem) {
		t.Errorf("the refusal %q is not on the page", s.page.shield.asks.problem)
	}
	if !s.page.shield.asks.toggle.Value {
		t.Error("the switch stayed off though the change never arrived")
	}
}

func TestARefusedShieldSwitchGoesBackWithTheDaemonsSentence(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	const refusal = "Oni could not write its settings: the disk is full."
	s.demo.FailSystem(wire.OpSettingsPatch, refusal)
	s.click("Run Oni's asks in the Shield", semantic.Switch)
	s.await("the refusal shows", func() bool { return s.shows(refusal) })
	if !s.page.shield.asks.toggle.Value || !s.store.Snapshot().Status.Shield.Default || !s.daemonSettings().Shield {
		t.Error("the switch stayed off after the daemon refused")
	}
	s.demo.FailSystem(wire.OpSettingsPatch, "")
	s.click("Run Oni's asks in the Shield", semantic.Switch)
	s.await("the Shield is off", func() bool { return !s.store.Snapshot().Status.Shield.Default })
	if s.shows(refusal) {
		t.Error("the refusal stayed after the change went through")
	}
}

func TestTheShieldLevelIsSaidWithItsReasons(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	if got := s.said("Shield level"); got != "full" {
		t.Fatalf("the level reads %q", got)
	}
	reason := "This kernel's Landlock is older than version 6, so a harness can still reach abstract sockets and signal other programs."
	s.demo.SetShield(wire.ShieldPartial, reason)
	s.await("the level arrives", func() bool { return s.said("Shield level") == "partial" })
	if !s.shows(reason) || !s.shows("This machine enforces the Shield in part.") {
		t.Errorf("a partial Shield does not say why: %s", strings.Join(s.names(), " | "))
	}
	if got := s.said("Shield"); got != "partial" {
		t.Errorf("the index says %q", got)
	}
	s.demo.SetShield(wire.ShieldNone, "bubblewrap is not installed.")
	s.await("the level arrives", func() bool { return s.said("Shield level") == "none" })
	if !s.shows("This machine cannot enforce the Shield, so a shielded ask is refused rather than run open.") {
		t.Error("a machine without the Shield does not say asks are refused")
	}
}

func TestHiddenPathsAreAddedByKeyboardAndRemoved(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	field := &s.page.shield.hide.field
	editor := s.reach("the path field", func() (node, bool) { return s.control("Another path to hide", semantic.Editor) })
	s.clickAt(centre(editor.Desc.Bounds))
	s.typeText("Documents/Private")
	s.press(key.NameReturn)
	if !s.shows("Give a full path, or one in your home folder that starts with ~/.") {
		t.Fatalf("a path that is not full is not refused: %s", strings.Join(s.names(), " | "))
	}
	if len(s.daemonSettings().ShieldHide) != 2 {
		t.Fatal("a path the page refused reached the daemon")
	}
	field.SetText("")
	s.typeText(" ~/Documents/Private/ ")
	s.press(key.NameReturn)
	s.await("the path is saved", func() bool { return slices.Contains(s.daemonSettings().ShieldHide, "~/Documents/Private") })
	if !s.shows("~/Documents/Private") || field.Text() != "" {
		t.Error("the added path is not listed, or the field kept it")
	}
	s.typeText("~/Documents/Private")
	s.click("Hide this path", semantic.Button)
	if !s.shows("That path is already hidden.") {
		t.Error("a path already hidden is not refused")
	}

	remove := s.reach("the way out of a path", func() (node, bool) { return s.control("Stop hiding ~/Documents/Tax", semantic.Button) })
	s.clickAt(centre(remove.Desc.Bounds))
	s.await("the path is removed", func() bool { return !slices.Contains(s.daemonSettings().ShieldHide, "~/Documents/Tax") })
	if s.shows("~/Documents/Tax") {
		t.Error("the removed path is still listed")
	}
	if got := s.daemonSettings().ShieldHide; !slices.Equal(got, []string{"~/.config/rclone", "~/Documents/Private"}) {
		t.Errorf("the daemon hides %v", got)
	}
}

func TestAPathChangeThatDoesNotReachOniIsTakenBackWithItsSentence(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	remove := s.reach("the way out of a path", func() (node, bool) { return s.control("Stop hiding ~/Documents/Tax", semantic.Button) })
	s.demo.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	s.clickAt(centre(remove.Desc.Bounds))
	s.await("the refusal shows", func() bool { return s.page.shield.hide.problem != "" })
	if !s.shows(s.page.shield.hide.problem) || !s.shows("~/Documents/Tax") {
		t.Errorf("a removal that never arrived is not taken back with its sentence: %s", strings.Join(s.names(), " | "))
	}
}

func TestARefusedPathIsTakenBackWithTheDaemonsSentence(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	const refusal = "Oni could not write its settings: the disk is full."
	s.demo.FailSystem(wire.OpSettingsPatch, refusal)
	remove := s.reach("the way out of a path", func() (node, bool) { return s.control("Stop hiding ~/Documents/Tax", semantic.Button) })
	s.clickAt(centre(remove.Desc.Bounds))
	s.await("the refusal shows", func() bool { return s.shows(refusal) })
	s.settle()
	if !s.shows("~/Documents/Tax") || !slices.Contains(s.daemonSettings().ShieldHide, "~/Documents/Tax") {
		t.Errorf("a path the daemon still hides left the list: %s", strings.Join(s.names(), " | "))
	}
}

func TestTheAlwaysHiddenListIsTheDaemonsAndCannotBeChanged(t *testing.T) {
	s := newStage(t, stageOptions{route: "shield"})
	hidden := s.store.Snapshot().Status.Shield.Hidden
	if len(hidden) == 0 {
		t.Fatal("the demo's Shield reports no always-hidden paths")
	}
	if s.shows(hidden[0].Why) {
		t.Fatal("the list is open before anyone asked")
	}
	s.tabTo("the always hidden row", &s.page.shield.alwaysRow.Row.Clickable)
	s.press(key.NameReturn)
	s.reach("the list", func() (node, bool) { return s.control(hidden[0].Why, semantic.Unknown) })
	for _, p := range hidden[0].Paths {
		if !s.shows(p) {
			t.Errorf("the open list does not name %s: %s", p, strings.Join(s.names(), " | "))
		}
	}
	for _, n := range s.nodes() {
		if strings.HasPrefix(n.Desc.Description, "Stop hiding "+hidden[0].Paths[0]) {
			t.Error("the Shield's own list offers to remove a path")
		}
	}

	// the list follows what the daemon reports, group for group
	s.demo.SetShieldHidden([]wire.ShieldHidden{{Why: "Only this.", Paths: []string{"~/.only"}}})
	s.await("the new list arrives", func() bool { return len(s.store.Snapshot().Status.Shield.Hidden) == 1 })
	if !s.shows("Only this.") || !s.shows("~/.only") || s.shows(hidden[0].Why) {
		t.Errorf("the list is not the daemon's: %s", strings.Join(s.names(), " | "))
	}
	// a daemon that reports none leaves nothing to open and says so
	s.demo.SetShieldHidden(nil)
	s.await("the list empties", func() bool { return len(s.store.Snapshot().Status.Shield.Hidden) == 0 })
	s.settle()
	if s.shows("Only this.") || !s.shows("Oni did not say which paths the Shield always hides.") {
		t.Errorf("an unreported list is not said: %s", strings.Join(s.names(), " | "))
	}
}

func TestThePageReadsAgainWhenTheDaemonComesBack(t *testing.T) {
	s := newStage(t, stageOptions{route: "rules"})
	// changed elsewhere: no topic carries the rules, so the page still shows the old mode
	if err := s.admin().Call(bg, wire.OpRulesSet, wire.RulesSetArgs{Class: wire.ClassInput, Mode: wire.ModeAllow}, nil); err != nil {
		t.Fatal(err)
	}
	s.demo.Crash()
	s.await("the link is lost", func() bool { return s.store.Snapshot().Phase == conn.Lost })
	if !s.shows("Typing and clicking") {
		t.Fatal("a lost link took the rules off the page")
	}
	if err := s.demo.TurnOn(bg); err != nil {
		t.Fatal(err)
	}
	s.await("the rules are read again", func() bool { return s.page.rules.tools[wire.ClassInput] == wire.ModeAllow })
	if s.page.rules.rules[3].choice.Selected != 1 {
		t.Error("the choice does not show the mode the daemon holds")
	}
}
