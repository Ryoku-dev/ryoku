package shell

import "testing"

func TestTheStateLineLeavesANarrowWindowAlone(t *testing.T) {
	// the line is on every page but the overview, so Activity shows it in a wide window
	shows := func(t *testing.T, width, height int) bool {
		s := newStage(t, Options{Route: "activity", Width: width, Height: height})
		s.frame()
		for _, node := range s.router.AppendSemantics(nil) {
			if node.Desc.Label == "Gate" && node.Desc.Description == ":4102" {
				return true
			}
		}
		return false
	}
	t.Run("wide", func(t *testing.T) {
		if !shows(t, 1180, 760) {
			t.Fatal("the wide window shows no state line")
		}
	})
	t.Run("narrow", func(t *testing.T) {
		if shows(t, MinWidth, MinHeight) {
			t.Fatal("the narrow window repeats what the pages say in its header")
		}
	})
}
