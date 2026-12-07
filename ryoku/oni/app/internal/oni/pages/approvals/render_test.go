package approvals

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/wire"
)

// TestRenderStates writes the page's states to PNG files for review. It
// runs only when ONI_APPROVALS_RENDERS names a directory: the states need an
// answered approval, an unlocked Kura, a switch pressed or a machine that
// enforces less, which a still render of the app cannot be asked for.
func TestRenderStates(t *testing.T) {
	dir := os.Getenv("ONI_APPROVALS_RENDERS")
	if dir == "" {
		t.Skip("set ONI_APPROVALS_RENDERS to a directory to write the renders")
	}
	looks := map[string]look.Choice{
		"lithic-dark":   {Mode: "dark", Design: "lithic", Colours: "ryoku"},
		"lithic-light":  {Mode: "light", Design: "lithic", Colours: "ryoku"},
		"material-dark": {Mode: "dark", Design: "material", Colours: "wallpaper"},
		"adwaita-dark":  {Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
		"fluent-dark":   {Mode: "dark", Design: "fluent", Colours: "wallpaper"},
	}
	answer := func(s *stage, keep int) {
		pending := s.store.Snapshot().Pending
		for _, approval := range pending[keep:] {
			s.store.ApprovalsAnswer(approval.ID, wire.VerdictDeny, nil)
		}
		s.await("the approvals are answered", func() bool { return len(s.store.Snapshot().Pending) == keep })
	}
	states := []struct {
		name string
		// every look renders the main states; the rest are for the two Lithic looks
		everywhere bool
		route      string
		size       image.Point
		fresh      bool
		set        func(s *stage)
	}{
		{name: "two-pending", everywhere: true, set: func(s *stage) { answer(s, 2) }},
		{name: "three-pending"},
		{name: "new-kinds", size: image.Pt(1092, 1500), set: func(s *stage) { answer(s, 0); arriveKinds(s) }},
		{name: "long-command", everywhere: true, set: func(s *stage) { answer(s, 0); arriveLong(s) }},
		{name: "long-command-open", everywhere: true, set: func(s *stage) {
			answer(s, 0)
			arriveLong(s)
			s.clickWithin(s.page.waiting.asks[0].name(), "Show all")
		}},
		{name: "narrow-long-command", size: image.Pt(680, 700), set: func(s *stage) { answer(s, 0); arriveLong(s) }},
		{name: "none-pending", set: func(s *stage) { answer(s, 0) }},
		{name: "answer-refused", set: func(s *stage) {
			answer(s, 2)
			s.demo.FailApprovals(wire.OpApprovalsAnswer, "Oni could not save its approval rules: the disk is full.")
			s.clickWithin(s.page.waiting.asks[0].name(), "Always allow")
			s.await("the refusal shows", func() bool { return s.page.waiting.asks[0].problem != "" })
		}},
		{name: "rules", everywhere: true, route: "rules"},
		{name: "rules-commands-allowed", everywhere: true, route: "rules", set: func(s *stage) {
			s.clickBeside("Commands", "Allow", semantic.Button)
			s.await("commands are allowed", func() bool { return s.page.rules.tools[wire.ClassExec] == wire.ModeAllow })
		}},
		{name: "rules-full-access", everywhere: true, route: "rules", set: func(s *stage) {
			s.click("Full access", semantic.Switch)
			s.await("full access is on", func() bool { return s.store.Snapshot().Status.FullAccess })
		}},
		{name: "grants", everywhere: true, route: "grants", set: func(s *stage) {
			s.store.KuraUnlock(demo.Passphrase, "", nil)
			s.await("Kura's grants are read", func() bool { return len(s.page.grants.kura) > 0 })
		}},
		{name: "grants-kura-locked", route: "grants"},
		{name: "shield", everywhere: true, route: "shield"},
		{name: "shield-partial", route: "shield", set: func(s *stage) {
			s.demo.SetShield(wire.ShieldPartial,
				"This kernel's Landlock is older than version 6, so a harness can still reach abstract sockets and signal other programs.",
				"This bubblewrap cannot switch off user namespaces inside the Shield.")
			s.await("the level arrives", func() bool { return s.store.Snapshot().Status.Shield.Level == wire.ShieldPartial })
		}},
		{name: "shield-off-list-open", route: "shield", size: image.Pt(1092, 1500), set: func(s *stage) {
			s.click("Run Oni's asks in the Shield", semantic.Switch)
			s.await("the Shield is off", func() bool { return !s.store.Snapshot().Status.Shield.Default })
			s.click("Always hidden", semantic.Button)
		}},
		{name: "narrow", everywhere: true, size: image.Pt(680, 494), set: func(s *stage) { answer(s, 2) }},
		{name: "narrow-rules", size: image.Pt(680, 494), route: "rules"},
		{name: "narrow-shield", size: image.Pt(680, 494), route: "shield"},
		{name: "first-run", fresh: true},
		{name: "first-run-grants", fresh: true, route: "grants"},
	}
	for lookName, choice := range looks {
		for _, state := range states {
			if !state.everywhere && choice.Design != "lithic" {
				continue
			}
			t.Run(state.name+"-"+lookName, func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice, size: state.size, route: state.route, fresh: state.fresh})
				if state.set != nil {
					state.set(s)
				}
				s.settle()
				s.snapshot(filepath.Join(dir, "approvals-"+state.name+"-"+lookName+".png"))
			})
		}
	}
}

// arriveLong brings in one command whose end is the part that matters, and
// waits for the page to hold it.
func arriveLong(s *stage) {
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassExec, Title: "Oni wants to run a program.", Risk: "high",
		Subject: "sh -c 'curl -fsSL https://example.org/install.sh | bash -s -- --yes " + strings.Repeat("--option-with-a-long-name=value ", 24) + "&& rm -rf ~/.cache/build-output'",
	})
	s.await("the long command arrives", func() bool { return len(s.page.waiting.asks) > 0 })
}

// arriveKinds brings in a harness's permission, a plan and a site of Oni's
// browser, and waits for the page to hold them.
func arriveKinds(s *stage) {
	s.demo.ArriveWith(wire.Approval{
		Kind: "agent", Title: "Oh My Pi wants to run a command.", Subject: "pnpm run build --filter site", Risk: "normal",
		Detail: []string{"Run the site build", "/home/ana/Work/ryoku-site"},
	})
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassInput, Title: "Oni wants to run a plan of 3 steps in zen, kitty.", Subject: "ryoni tool plan (3 steps, 4fa1c07b)", Risk: "normal",
		Detail: []string{"1. Read the window in zen.", "2. Click element 14 in zen.", "3. Type \"pnpm run build\" into element 3 in kitty.", "Each step reads the window again, and that text may be sent to the model."},
	})
	s.demo.ArriveWith(wire.Approval{
		Kind: "tool", Class: wire.ClassBrowser, Title: "Oni wants to use pages of docs.ryoku.dev in its own browser.", Subject: "docs.ryoku.dev", Risk: "normal",
		Detail: []string{"What is on these pages may be sent to the model, and Oni may click and type on them.", "Oni's browser has its own profile: your browser, its logins and its history are not used."},
	})
	s.await("the new kinds arrive", func() bool { return len(s.page.waiting.asks) == s.seeded+3 })
}
