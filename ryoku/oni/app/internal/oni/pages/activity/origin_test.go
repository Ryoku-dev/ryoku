package activity

import (
	"image"
	"testing"

	"gioui.org/io/semantic"
)

func TestTheRawLogGrowsOutOfThePlaqueThatOpenedIt(t *testing.T) {
	s := newStage(t, stageOptions{})
	node, ok := s.control("Open the raw log", semantic.Button)
	if !ok {
		t.Fatal("the foot has no way to the raw log")
	}
	b := node.Desc.Bounds
	s.clickAt(image.Pt((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2))
	if !s.page.tail.dialog.Open {
		t.Fatal("the press did not open the raw log")
	}
	if got := s.page.tail.dialog.Origin.Bounds; got != b {
		t.Fatalf("the sheet grows out of %v, the plaque is at %v", got, b)
	}
}

func TestTheRawLogOpenedByARouteRisesInPlace(t *testing.T) {
	s := newStage(t, stageOptions{route: "log"})
	if !s.page.tail.dialog.Open {
		t.Fatal("the route did not open the raw log")
	}
	if got := s.page.tail.dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("a route opened the sheet and it grows out of %v", got)
	}
}
