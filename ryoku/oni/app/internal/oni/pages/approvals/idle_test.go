package approvals

import (
	"testing"
	"time"

	"gioui.org/io/semantic"

	"ryoku/oni/wire"
)

// rest asserts that the page, having had a second to finish what it was
// doing, asks for no frame in the half minute after it.
func (s *stage) rest(what string) {
	s.t.Helper()
	if frames := s.idleFrames(time.Second, 30*time.Second); frames != 0 {
		s.t.Errorf("%s: the page asked for %d frames in thirty seconds at rest", what, frames)
	}
}

func TestEverySectionIsStillAtRest(t *testing.T) {
	// motion on: a clock left running would hide behind reduced motion
	s := newStage(t, stageOptions{moving: true})
	for index, route := range routes {
		s.page.Route(route)
		s.frame()
		s.settle()
		s.rest(section(index).title())
	}
}

func TestMotionEndsAfterEveryChange(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	s.rest("three approvals waiting")

	s.demo.Arrive()
	s.await("an approval arrives", func() bool { return len(s.page.waiting.asks) == s.seeded+1 })
	s.rest("after an approval slid in")

	s.clickWithin(s.page.waiting.asks[1].name(), "Deny")
	s.await("the approval has closed", func() bool { return len(s.page.waiting.asks) == s.seeded })
	s.rest("after an approval left")

	s.click("Rules", semantic.Button)
	s.rest("after the rules rose")
	s.clickBeside("Browser", "Allow", semantic.Button)
	s.await("the rule is set", func() bool { return s.page.rules.tools[wire.ClassBrowser] == wire.ModeAllow })
	s.rest("after a rule changed")
	s.click("Full access", semantic.Switch)
	s.await("full access is on", func() bool { return s.store.Snapshot().Status.FullAccess })
	s.rest("after full access lit")

	s.click("Standing grants", semantic.Button)
	s.clickBeside("sensors", "Take back", semantic.Button)
	s.await("the grant has closed", func() bool { return len(s.page.grants.rows) == 4 })
	s.rest("after a grant left")

	s.click("Shield", semantic.Button)
	s.click("Run Oni's asks in the Shield", semantic.Switch)
	s.await("the Shield is off", func() bool { return !s.store.Snapshot().Status.Shield.Default })
	s.demo.SetShield(wire.ShieldPartial, "This bubblewrap cannot switch off user namespaces inside the Shield.")
	s.await("the level arrives", func() bool { return s.said("Shield level") == "partial" })
	s.click("Always hidden", semantic.Button)
	s.rest("after the Shield's switch, level and list moved")
}

func TestAnArrivingApprovalOpensOverTimeAndALeavingOneCloses(t *testing.T) {
	s := newStage(t, stageOptions{moving: true})
	s.demo.Arrive()
	deadline := time.Now().Add(5 * time.Second)
	for len(s.page.waiting.asks) < s.seeded+1 {
		if time.Now().After(deadline) {
			t.Fatal("the approval never arrived")
		}
		time.Sleep(2 * time.Millisecond)
		s.frame()
	}
	arrived := s.page.waiting.asks[s.seeded]
	if open := arrived.open.Value(s.gtx()); open >= 1 {
		t.Fatalf("a new approval stands whole at once (open %v) instead of opening", open)
	}
	s.run(time.Second)
	if open := arrived.open.Value(s.gtx()); open != 1 {
		t.Errorf("a second later the approval is open by %v", open)
	}
	s.store.ApprovalsAnswer(arrived.approval.ID, wire.VerdictDeny, nil)
	for !arrived.gone {
		if time.Now().After(deadline) {
			t.Fatal("the answered approval never began to leave")
		}
		time.Sleep(2 * time.Millisecond)
		s.frame()
	}
	if len(s.page.waiting.asks) != s.seeded+1 {
		t.Fatal("an answered approval vanished at once instead of closing")
	}
	s.run(time.Second)
	if len(s.page.waiting.asks) != s.seeded {
		t.Errorf("a second later %d groups stand", len(s.page.waiting.asks))
	}
}
