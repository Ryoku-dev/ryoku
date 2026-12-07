package shell

import (
	"testing"

	"gioui.org/io/semantic"
)

func TestTheFramesQuestionGrowsOutOfTheButtonThatAskedItAndLeavesWithoutIt(t *testing.T) {
	s := newStage(t, Options{Route: "knowledge"})
	node, ok := s.control("Clear", semantic.Button)
	if !ok {
		t.Fatalf("the Knowledge page has no Clear button; there is: %v", s.names())
	}
	s.click("Clear", semantic.Button)
	dialog := &s.shell.confirm.Dialog
	if !dialog.Open {
		t.Fatal("the press asked nothing")
	}
	if got := dialog.Origin.Bounds; got != node.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the button is at %v", got, node.Desc.Bounds)
	}
	// confirming removes the list, and the button with it
	s.click("Clear the asks", semantic.Button)
	if got := dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the question closes into %v, where the button was", got)
	}
}
