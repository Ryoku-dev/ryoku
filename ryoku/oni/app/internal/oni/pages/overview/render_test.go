package overview

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/oni/look"
	"ryoku/oni/wire"
)

// TestRenderStates writes the board's states to PNG files for review. It
// runs only when ONI_OVERVIEW_RENDERS names a directory: the states need a
// pointer, an unlocked Kura or a Gate switched off, which a still render of
// the app cannot be asked for.
func TestRenderStates(t *testing.T) {
	dir := os.Getenv("ONI_OVERVIEW_RENDERS")
	if dir == "" {
		t.Skip("set ONI_OVERVIEW_RENDERS to a directory to write the renders")
	}
	looks := map[string]look.Choice{
		"lithic-dark":   {Mode: "dark", Design: "lithic", Colours: "ryoku"},
		"lithic-light":  {Mode: "light", Design: "lithic", Colours: "ryoku"},
		"material-dark": {Mode: "dark", Design: "material", Colours: "wallpaper"},
		"adwaita-dark":  {Mode: "dark", Design: "adwaita", Colours: "wallpaper"},
		"fluent-dark":   {Mode: "dark", Design: "fluent", Colours: "wallpaper"},
		// light in every design: where grey would stand on light grey
		"material-light": {Mode: "light", Design: "material", Colours: "wallpaper"},
		"adwaita-light":  {Mode: "light", Design: "adwaita", Colours: "wallpaper"},
		"fluent-light":   {Mode: "light", Design: "fluent", Colours: "wallpaper"},
	}
	unlock := func(s *stage) {
		s.store.KuraUnlock(demo.Passphrase, "", nil)
		s.await("Kura unlocks", func() bool { return !s.store.Snapshot().Kura.Locked })
	}
	clear := func(s *stage) {
		for _, approval := range s.store.Snapshot().Pending {
			s.store.ApprovalsAnswer(approval.ID, wire.VerdictDeny, nil)
		}
		s.await("the approvals are answered", func() bool { return len(s.store.Snapshot().Pending) == 0 })
	}
	foot := func(s *stage) { s.wheel(image.Pt(s.size.X/2, s.size.Y/2), 4000) }
	states := []struct {
		name string
		// every look renders these; the rest are for the two Lithic looks
		everywhere bool
		// still takes the first frame after set, before the daemon's answers land
		still bool
		// fresh starts the demo as a first run finds Oni
		fresh bool
		size  image.Point
		set   func(s *stage)
	}{
		{name: "all-on", everywhere: true, set: func(s *stage) { unlock(s); clear(s) }},
		{name: "all-on-foot", everywhere: true, set: func(s *stage) { unlock(s); clear(s); foot(s) }},
		{name: "kura-locked", everywhere: true, set: clear},
		{name: "approval-pending", set: func(s *stage) { unlock(s); foot(s) }},
		{name: "gate-off", everywhere: true, set: func(s *stage) {
			unlock(s)
			clear(s)
			off := false
			s.store.GateSet(wire.GateSetArgs{On: &off}, nil)
			s.await("the Gate switches off", func() bool { return !s.store.Snapshot().Gate.On })
		}},
		{name: "chart-hover", set: func(s *stage) {
			unlock(s)
			clear(s)
			plot, _ := s.control("Tokens over time", semantic.Unknown)
			at := centre(plot.Desc.Bounds)
			s.moveTo(image.Pt(plot.Desc.Bounds.Min.X+plot.Desc.Bounds.Dx()*5/8, at.Y))
		}},
		{name: "seven-days", set: func(s *stage) {
			unlock(s)
			clear(s)
			s.click("7 days", semantic.Button)
			s.await("the week is read", func() bool { return s.page.usage.now.span == 1 })
		}},
		{name: "thirty-days-keys", set: func(s *stage) {
			unlock(s)
			clear(s)
			s.click("30 days", semantic.Button)
			s.await("the month is read", func() bool { return s.page.usage.now.span == 2 })
			plot, _ := s.control("Tokens over time", semantic.Unknown)
			s.clickAt(centre(plot.Desc.Bounds))
			s.moveTo(image.Pt(4, 4))
			for range 6 {
				s.press(key.NameLeftArrow)
			}
		}},
		{name: "ledger-failed", set: func(s *stage) {
			unlock(s)
			clear(s)
			s.demo.FailGate(wire.OpGateUsage, "The ledger is busy.")
			s.click("7 days", semantic.Button)
			s.await("the read fails", func() bool { return s.page.usage.problem != "" })
		}},
		// the reading thrown away, so the frame before its answer is the one taken
		{name: "loading", still: true, set: func(s *stage) { unlock(s); clear(s); s.settle(); s.page.usage = usage{} }},
		{name: "first-run", everywhere: true, fresh: true, set: func(s *stage) {}},
		{name: "first-run-narrow", fresh: true, size: image.Pt(680, 494), set: func(s *stage) {}},
		{name: "narrow", size: image.Pt(680, 494), set: func(s *stage) { unlock(s) }},
		{name: "narrow-foot", size: image.Pt(680, 494), set: func(s *stage) { unlock(s); foot(s) }},
	}
	for lookName, choice := range looks {
		for _, state := range states {
			if !state.everywhere && choice.Design != "lithic" {
				continue
			}
			t.Run(state.name+"-"+lookName, func(t *testing.T) {
				s := newStage(t, stageOptions{look: choice, size: state.size, fresh: state.fresh})
				state.set(s)
				if !state.still {
					s.settle()
				}
				s.snapshot(filepath.Join(dir, "overview-"+state.name+"-"+lookName+".png"))
			})
		}
	}
}
