package harnesses

import (
	"image"
	"testing"

	"gioui.org/io/semantic"
)

func TestARowSaysItsStateInWordsNotOnlyInIcons(t *testing.T) {
	s := newStage(t, stageOptions{})
	for _, row := range []struct{ name, state string }{
		{"Oh My Pi", "Connected and wired"},
		{"Codex", "Gate entry changed by hand"},
		{"Pi", "Partly connected"},
		{"Hermes", "Not installed"},
	} {
		node, ok := s.control(row.name, semantic.Button)
		if !ok {
			t.Fatalf("no row is called %q", row.name)
		}
		if node.Desc.Description != row.state {
			t.Errorf("the row of %s is described as %q, not %q", row.name, node.Desc.Description, row.state)
		}
	}
	s.want("Shielded")
	s.want("Not wired")
}

func TestAFirstRunInANarrowWindowSaysWhatToDoAboveTheList(t *testing.T) {
	narrow := image.Pt(760, 560)
	s := newStage(t, stageOptions{fresh: true, size: narrow})
	s.want("Nothing is connected yet. Pick a harness to connect it to Oni.")
	if node, ok := s.control("Oh My Pi", semantic.Button); !ok || node.Desc.Selected {
		t.Fatal("a list that shows no detail marks a row as the one shown")
	}
	s.click("Start with Oh My Pi", semantic.Button)
	s.settle()
	s.want("All harnesses")
	s.want("Connect Oh My Pi first: without Oni's skill it does not know Oni's tools.")
	if s.shows("Nothing is connected yet.") {
		t.Fatal("the first step is still said over the detail it led to")
	}

	// beside the detail, the same words are the detail's own: no line over the list
	wide := newStage(t, stageOptions{fresh: true})
	if wide.shows("Nothing is connected yet.") {
		t.Fatal("a window with room for the detail also says the first step over the list")
	}
	if node, ok := wide.control("Oh My Pi", semantic.Button); !ok || !node.Desc.Selected {
		t.Fatal("beside its detail the first row is not marked as the one shown")
	}
}

func TestAWaitingPlaqueTakesTheReaderToWhatItWaitsFor(t *testing.T) {
	s := newStage(t, stageOptions{fresh: true})
	s.reach("Use this harness for Oni", semantic.Button)
	s.click("Use this harness for Oni", semantic.Button)
	s.settle()
	if !s.router.Source().Focused(&s.page.work.connection.connect.Clickable) {
		t.Fatal("pressing a plaque that waits for Connect did not move the keyboard to Connect")
	}
	if got := s.status().Harness.ID; got != "" {
		t.Fatalf("a waiting plaque handed Oni to %q", got)
	}
}
