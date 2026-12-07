package approvals

import (
	"slices"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/wire"
)

func TestEachNewKindOfApprovalIsTold(t *testing.T) {
	once, deny := []string{wire.VerdictOnce}, []string{wire.VerdictDeny}
	cases := []struct {
		name string
		a    wire.Approval
		want string
	}{
		{"a harness's permission", wire.Approval{Kind: "agent", Subject: "make"}, kindAgent},
		{"a plan", wire.Approval{Kind: "tool", Class: wire.ClassInput, Subject: "ryoni tool plan (2 steps, 4fa1c07b)", Options: allFour()}, kindPlan},
		{"a site of Oni's browser", wire.Approval{Kind: "tool", Class: wire.ClassBrowser, Subject: "docs.ryoku.dev", Options: allFour()}, kindSite},
		{"a page in the person's browser", wire.Approval{Kind: "tool", Class: wire.ClassBrowser, Subject: "ryoni tool browser show https://example.org", Options: allFour()}, kindPlain},
		{"a blocked shortcut", wire.Approval{Kind: "tool", Class: wire.ClassInput, Subject: "ryoni tool desktop key Super+L", Options: slices.Concat(once, deny)}, kindExplicit},
		{"a command", wire.Approval{Kind: "tool", Class: wire.ClassExec, Subject: "uptime", Options: []string{wire.VerdictOnce, wire.VerdictAlways, wire.VerdictDeny}}, kindPlain},
		{"a use of Kura", wire.Approval{Kind: "use", Subject: "GET api.example.org"}, kindPlain},
	}
	for _, c := range cases {
		if got := kindOf(c.a); got != c.want {
			t.Errorf("%s is %q, not %q", c.name, got, c.want)
		}
	}
}

func allFour() []string {
	return []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny}
}

func TestAPlanListsEveryStepAndTheNotesStayNotes(t *testing.T) {
	steps, rest := splitSteps([]string{"1. Read the window in zen.", "2. Click element 14 in zen.", "10. Press Ctrl+S in kitty.", "Each step reads the window again, and that text may be sent to the model."})
	if len(steps) != 3 || len(rest) != 1 {
		t.Fatalf("%d steps and %d notes: %q %q", len(steps), len(rest), steps, rest)
	}
}

func TestThePageShowsAPlanItsStepsAndAHarnessPermission(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassInput, Title: "Oni wants to run a plan of 2 steps in zen.", Subject: "ryoni tool plan (2 steps, 4fa1c07b)", Risk: "normal",
		Detail: []string{"1. Read the window in zen.", "2. Click element 14 in zen.", "Each step reads the window again, and that text may be sent to the model."},
	})
	s.await("the plan arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
	wants(s, "A plan, one answer for every step")
	wants(s, "1. Read the window in zen.")
	wants(s, "2. Click element 14 in zen.")

	s.demo.ArriveWith(wire.Approval{
		Kind: "agent", Title: "Oh My Pi wants to run a command.", Subject: "pnpm run build", Risk: "normal",
		Detail:  []string{"Run the build", "/home/ana/Work/ryoku-site"},
		Options: []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny},
	})
	s.await("the permission arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+2 })
	group := s.page.waiting.asks[s.seeded+1].name()
	s.reach("the permission", func() (node, bool) { return s.within(group, "Deny", semantic.Button) })
	wants(s, "A harness's permission")
	wants(s, "Oni does not judge a harness's own commands.")
}

// wants fails unless the words are on screen.
func wants(s *stage, words string) {
	s.t.Helper()
	s.settle()
	if !s.shows(words) {
		s.t.Fatalf("%q is not on screen; there is: %v", words, s.names())
	}
}
