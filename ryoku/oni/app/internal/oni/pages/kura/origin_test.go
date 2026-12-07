package kura

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
)

// buttonPart finds the button whose name or description starts with words.
func (s *stage) buttonPart(words string) input.SemanticNode {
	s.t.Helper()
	for _, node := range s.router.AppendSemantics(nil) {
		if node.Desc.Class == semantic.Button && (strings.HasPrefix(node.Desc.Label, words) || strings.HasPrefix(node.Desc.Description, words)) {
			return node
		}
	}
	s.t.Fatalf("no button starts with %q", words)
	return input.SemanticNode{}
}

func TestKurasDialogsGrowOutOfTheControlThatOpenedThem(t *testing.T) {
	s := newStage(t, stageOptions{growing: true})
	s.unlock()
	s.button("Keys")
	s.button("CEREBRAS_API_KEY")
	press := func(node input.SemanticNode) {
		s.clickAt(image.Pt((node.Desc.Bounds.Min.X+node.Desc.Bounds.Max.X)/2, (node.Desc.Bounds.Min.Y+node.Desc.Bounds.Max.Y)/2))
	}

	add, _ := s.control("Add a place", semantic.Button)
	press(add)
	if !s.page.bind.dialog.Open || s.page.bind.dialog.Origin.Bounds != add.Desc.Bounds {
		t.Fatalf("the dialog that adds a place grows out of %v, the plaque is at %v", s.page.bind.dialog.Origin.Bounds, add.Desc.Bounds)
	}
	s.button("Cancel")

	// an icon plaque on a row
	edit := s.buttonPart("Change ")
	press(edit)
	if !s.page.bind.dialog.Open || s.page.bind.dialog.Origin.Bounds != edit.Desc.Bounds {
		t.Fatalf("the dialog that changes a place grows out of %v, the icon is at %v", s.page.bind.dialog.Origin.Bounds, edit.Desc.Bounds)
	}
	s.button("Cancel")

	// the passphrase question that stands before a reveal
	reveal, _ := s.control("Reveal", semantic.Button)
	press(reveal)
	if !s.page.ask.dialog.Open || s.page.ask.dialog.Origin.Bounds != reveal.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the plaque is at %v", s.page.ask.dialog.Origin.Bounds, reveal.Desc.Bounds)
	}
}

func TestAConfirmFromAnIconOnARowGrowsOutOfTheIcon(t *testing.T) {
	s := newStage(t, stageOptions{growing: true})
	s.unlock()
	s.button("Keys")
	s.button("CEREBRAS_API_KEY")
	remove := s.buttonPart("Unbind ")
	s.clickAt(image.Pt((remove.Desc.Bounds.Min.X+remove.Desc.Bounds.Max.X)/2, (remove.Desc.Bounds.Min.Y+remove.Desc.Bounds.Max.Y)/2))
	if got := s.confirm.Dialog.Origin.Bounds; got != remove.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the icon is at %v", got, remove.Desc.Bounds)
	}
}
