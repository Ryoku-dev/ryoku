package design

import (
	"math"
	"testing"
)

func TestStylesParse(t *testing.T) {
	for style, name := range names {
		if got := Style(style).String(); got != name {
			t.Errorf("String() = %q, want %q", got, name)
		}
		parsed, ok := Parse(name)
		if !ok || parsed != Style(style) {
			t.Errorf("Parse(%q) = %v, %v", name, parsed, ok)
		}
		round := Style(style) != Lithic
		if got := Style(style).Profile(); got.Round != round || got.Desktop != round || For(Style(style)).Look.Layer != round {
			t.Errorf("%s profile = %+v", name, got)
		}
	}
	var zero Style
	if zero != Lithic {
		t.Fatal("the zero style is not Lithic")
	}
	for _, name := range []string{"", "Material", "cupertino", " lithic"} {
		if style, ok := Parse(name); ok || style != Lithic {
			t.Errorf("Parse(%q) = %v, %v; want lithic, false", name, style, ok)
		}
	}
	if Style(9).String() != "lithic" || Style(9).Profile() != Lithic.Profile() {
		t.Error("an unknown style does not read as Lithic")
	}
}

// TestCornerReadsTheSteps pins Lithic.cornerRadius on the steps of each style file.
func TestCornerReadsTheSteps(t *testing.T) {
	for _, test := range []struct {
		shape                       string
		cut, width, height          float32
		lithic, material, adw, flnt float32
	}{
		{"badge", 3, 40, 22, 3, 4, 6, 4},
		{"segment", 5, 80, 28, 4, 8, 9, 4},
		{"plaque", 8, 120, 40, 4, 12, 12, 8},
		{"pressed plaque", 12, 120, 40, 4, 16, 18, 8},
		{"sheet", 16, 400, 300, 16, 28, 18, 8},
		{"held to half the shorter side", 8, 80, 10, 4, 5, 5, 5},
		{"square", 0, 100, 100, 0, 0, 0, 0},
		{"negative cut", -2, 100, 100, -2, -2, -2, -2},
		{"zero size", 8, 0, 0, 0, 0, 0, 0},
	} {
		for _, want := range []struct {
			style  Style
			radius float32
		}{{Lithic, test.lithic}, {Material, test.material}, {Adwaita, test.adw}, {Fluent, test.flnt}} {
			got := want.style.Corner(test.cut, test.width, test.height)
			if math.Abs(float64(got-want.radius)) > 1e-4 {
				t.Errorf("%s in %s: corner = %v, want %v", test.shape, want.style, got, want.radius)
			}
		}
	}
}

// TestCutSizeFitsTheShape pins the rule every stack shares (Lithic.cutSize, --l-cut in the web).
func TestCutSizeFitsTheShape(t *testing.T) {
	for _, test := range []struct{ cut, side, want float32 }{
		{8, 32, 4}, {8, 48, 4.5}, {8, 64, 8}, {8, 320, 12}, {8, 2000, 14}, {16, 320, 16},
		{3, 20, 3}, {5, 28, 4}, {12, 10, 4}, {16, 64, 4}, {12, 48, 4}, {0, 100, 0}, {-2, 100, 0},
	} {
		for _, got := range []float32{CutSize(test.cut, test.side, 4000), CutSize(test.cut, 4000, test.side)} {
			if math.Abs(float64(got-test.want)) > 1e-4 {
				t.Errorf("CutSize(%v) on a shape %v deep = %v, want %v", test.cut, test.side, got, test.want)
			}
		}
	}
}

func TestPaintReadsHalvesAndAlpha(t *testing.T) {
	for _, test := range []struct {
		paint string
		dark  bool
		role  string
		alpha float32
	}{
		{"sel", true, "sel", 1},
		{"none", true, "", 0},
		{"fg@0.1", false, "fg", 0.1},
		{"stone4|ground", true, "stone4", 1},
		{"stone4|ground", false, "ground", 1},
		{"fg@0.2|stone4", true, "fg", 0.2},
		{"fg@0.2|none", false, "", 0},
	} {
		if role, alpha := Paint(test.paint, test.dark); role != test.role || alpha != test.alpha {
			t.Errorf("Paint(%q, %v) = %q, %v; want %q, %v", test.paint, test.dark, role, alpha, test.role, test.alpha)
		}
	}
}
