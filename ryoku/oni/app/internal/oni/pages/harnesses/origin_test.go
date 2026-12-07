package harnesses

import (
	"image"
	"testing"

	"gioui.org/io/semantic"
)

func centreOf(bounds image.Rectangle) image.Point {
	return image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
}

func TestTheDialogsGrowOutOfTheControlThatOpenedThem(t *testing.T) {
	s := newStage(t, stageOptions{})
	// a plaque in the list's head
	add := s.reach("Add a harness", semantic.Button)
	s.clickAt(centreOf(add.Desc.Bounds))
	if !s.page.add.dialog.Open {
		t.Fatal("the press did not open the dialog that adds a harness")
	}
	if got := s.page.add.dialog.Origin.Bounds; got != add.Desc.Bounds {
		t.Fatalf("the dialog grows out of %v, the plaque is at %v", got, add.Desc.Bounds)
	}
	s.click("Cancel", semantic.Button)

	// the model field in the work pane, which is no plaque
	field := s.reach("Model: Smart", semantic.Button)
	s.clickAt(centreOf(field.Desc.Bounds))
	if !s.page.picker.dialog.Open {
		t.Fatal("the press did not open the picker")
	}
	if got := s.page.picker.dialog.Origin.Bounds; got != field.Desc.Bounds {
		t.Fatalf("the picker grows out of %v, the field is at %v", got, field.Desc.Bounds)
	}
}

func TestAHarnessRemovedUnderItsQuestionLetsTheQuestionLeaveInPlace(t *testing.T) {
	s := newStage(t, stageOptions{})
	s.click("Pi", semantic.Button)
	remove := s.reach("Remove Pi", semantic.Button)
	s.clickAt(centreOf(remove.Desc.Bounds))
	if got := s.confirm.Dialog.Origin.Bounds; got != remove.Desc.Bounds {
		t.Fatalf("the question grows out of %v, the button is at %v", got, remove.Desc.Bounds)
	}
	s.click("Remove", semantic.Button)
	if got := s.confirm.Dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the question closes into %v, where the button was", got)
	}
}
