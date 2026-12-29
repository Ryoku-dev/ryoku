package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/op"
)

func withWords(t *testing.T, words func(string) string) {
	previous := Words
	t.Cleanup(func() { Words = previous })
	Words = words
}

func TestWord(t *testing.T) {
	withWords(t, nil)
	if got := word("Changed"); got != "Changed" {
		t.Errorf("Words nil gave %q, want English", got)
	}
	withWords(t, func(english string) string {
		if english == "Changed" {
			return "Modifié"
		}
		return ""
	})
	if got := word("Changed"); got != "Modifié" {
		t.Errorf("the translator gave %q, want Modifié", got)
	}
	if got := word("Cancel"); got != "Cancel" {
		t.Errorf("an empty answer gave %q, want English", got)
	}
}

func TestWordf(t *testing.T) {
	withWords(t, func(english string) string { return english })
	if got := wordf("Reset %s", "Wallpaper %s at 50%"); got != "Reset Wallpaper %s at 50%" {
		t.Errorf("a value with percent signs gave %q", got)
	}
	withWords(t, func(english string) string {
		if english == "Reset %s" {
			return "Reiniciar"
		}
		return english
	})
	if got := wordf("Reset %s", "Brillo"); got != "Reset Brillo" {
		t.Errorf("a translation without %%s gave %q, want the English format", got)
	}
}

// TestRailHomeIsTranslated: the rail's Home button reaches a11y under the
// translated name, not the English one.
func TestRailHomeIsTranslated(t *testing.T) {
	withWords(t, func(english string) string {
		if english == "Home" {
			return "Inicio"
		}
		return english
	})
	th := partsTh()
	var router input.Router
	var ops op.Ops
	gtx := partsFrame(&router, &ops, time.Unix(1000, 0), image.Pt(88, 600))
	destinations := []RailDestination{{Label: "Fleet"}, {Label: "Activity"}, {Label: "Settings"}}
	var rail Rail
	rail.Layout(gtx, th, destinations, 0, FrameExpanded)
	router.Frame(&ops)
	translated, english := false, false
	for _, node := range router.AppendSemantics(nil) {
		translated = translated || node.Desc.Label == "Inicio"
		english = english || node.Desc.Label == "Home"
	}
	if !translated || english {
		t.Errorf("Home reads Inicio %v, Home %v", translated, english)
	}
}
