package theme

import (
	"image"
	"io"
	"log"
	"os"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"golang.org/x/image/math/fixed"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

func testTheme(style design.Style) *Theme {
	t := New(palette.Signature(true), WithShaper(text.NewShaper()))
	t.Design = style
	return t
}

func TestNewDrawsLithic(t *testing.T) {
	if testTheme(design.Lithic).Design != design.Lithic || New(palette.Signature(true), WithShaper(text.NewShaper())).Design != design.Lithic {
		t.Fatal("a theme from New does not draw in Lithic")
	}
}

func TestCornerConvertsThroughTheMetric(t *testing.T) {
	for _, test := range []struct {
		style  design.Style
		scale  float32
		cut    int
		bounds image.Rectangle
		want   int
	}{
		// Lithic fits the cut to the shape: 8 dp is 5 on a control of 40 and 11 on a panel, at any scale
		{design.Lithic, 1, 8, image.Rect(0, 0, 120, 40), 5},
		{design.Lithic, 2, 16, image.Rect(0, 0, 240, 80), 10},
		{design.Lithic, 1, 8, image.Rect(0, 0, 400, 300), 12},
		{design.Material, 1, 0, image.Rect(0, 0, 120, 40), 0},
		// plaque, 40 dp tall, cut 8 dp: 12 / 12 / 8 dp by the styles' steps
		{design.Material, 1, 8, image.Rect(0, 0, 120, 40), 12},
		{design.Adwaita, 1, 8, image.Rect(0, 0, 120, 40), 12},
		{design.Fluent, 1, 8, image.Rect(0, 0, 120, 40), 8},
		{design.Material, 1.75, 14, image.Rect(0, 0, 210, 70), 21},
		{design.Fluent, 1.75, 14, image.Rect(0, 0, 210, 70), 14},
		// never past half the shorter side
		{design.Material, 1.75, 14, image.Rect(0, 0, 70, 20), 10},
		// a sheet's cut 16 dp at 2x
		{design.Material, 2, 32, image.Rect(0, 0, 800, 600), 56},
		{design.Adwaita, 2, 32, image.Rect(0, 0, 800, 600), 36},
		{design.Fluent, 2, 32, image.Rect(0, 0, 800, 600), 16},
	} {
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: test.scale, PxPerSp: test.scale}}
		if got := testTheme(test.style).Corner(gtx, test.cut, test.bounds); got != test.want {
			t.Errorf("%s at %.2f, cut %d on %v: corner = %d, want %d", test.style, test.scale, test.cut, test.bounds.Size(), got, test.want)
		}
	}
}

func TestPlanesFollowTheDesign(t *testing.T) {
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		th := testTheme(style)
		if th.Planes() != th.R.Planes(style) {
			t.Errorf("%s planes differ from the roles'", style)
		}
	}
}

func TestNewForCarriesTheDesktop(t *testing.T) {
	defer anim.SetReduce(anim.Reduced())
	roles := palette.Signature(false)
	d := palette.Desktop{Design: design.Fluent, ReduceMotion: true, Roles: roles}
	th := NewFor(d, WithShaper(text.NewShaper()))
	if th.Design != design.Fluent || th.R != roles || !anim.Reduced() {
		t.Fatalf("NewFor = design %v, reduced %v", th.Design, anim.Reduced())
	}
	d.ReduceMotion = false
	NewFor(d, WithShaper(text.NewShaper()))
	if anim.Reduced() {
		t.Fatal("NewFor left motion reduced")
	}
}

func TestMotionCarriesTheHubDurations(t *testing.T) {
	m := testTheme(design.Lithic).Motion
	for name, pair := range map[string][2]time.Duration{
		"Quick":         {m.Quick, 120 * time.Millisecond},
		"Move":          {m.Move, 240 * time.Millisecond},
		"HubUnfold":     {m.HubUnfold, 260 * time.Millisecond},
		"Stagger":       {m.Stagger, 18 * time.Millisecond},
		"RevealStagger": {m.RevealStagger, 40 * time.Millisecond},
		"Highlight":     {m.Highlight, 1600 * time.Millisecond},
		"CountUp":       {m.CountUp, 640 * time.Millisecond},
		// existing names keep Lithic's values
		"Unfold":   {m.Unfold, 200 * time.Millisecond},
		"Navigate": {m.Navigate, 200 * time.Millisecond},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %v, want %v", name, pair[0], pair[1])
		}
	}
}

// Another style brings its own type and durations, and Lithic's are what New gives.
func TestInWearsTheWholeStyle(t *testing.T) {
	base := testTheme(design.Lithic)
	if again := base.In(design.Lithic, base.R); again.T != base.T || again.Motion != base.Motion {
		t.Error("Lithic's type or motion is not New's")
	}
	for _, style := range []design.Style{design.Material, design.Adwaita, design.Fluent} {
		th, spec := base.In(style, base.R), design.For(style)
		if th.T.Label.Size != unit.Sp(spec.Type.Label.Size) || th.Motion.HoverIn != spec.Motion.HoverIn || th.Spec() != spec {
			t.Errorf("%s does not bring its type and motion", style)
		}
	}
	if base.Design != design.Lithic {
		t.Error("In changed the theme it copied")
	}
}

// A share of a role lands over the plane where an sRGB blend does; a whole role is itself.
func TestPaintSolvesShares(t *testing.T) {
	th := testTheme(design.Adwaita)
	if got := th.Paint("sel", th.R.Ground); got != th.R.Sel {
		t.Errorf("sel = %v, want the role", got)
	}
	if got, want := th.Paint("fg@0.1", th.R.Ground), palette.SRGBAlpha(th.R.Fg, th.R.Ground, 0.1); got != want {
		t.Errorf("fg@0.1 = %v, want %v", got, want)
	}
	if got := th.Paint("none", th.R.Ground); got.A != 0 {
		t.Errorf("none = %v", got)
	}
}

// Gio looks system fonts up without the text's script, so lyrics in Hindi drew as boxes even
// with a Devanagari font installed. A script this machine has no font for is skipped.
func TestTypeReachesSystemFontsForOtherScripts(t *testing.T) {
	cache, _ := os.UserCacheDir()
	installed := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	if err := installed.UseSystemFonts(cache); err != nil {
		t.Skipf("no system fonts: %v", err)
	}
	shaper := NewShaper(nil)
	theme := New(palette.Signature(true), WithShaper(shaper))
	for _, line := range []struct {
		script language.Script
		text   string
	}{
		{language.Devanagari, "प्यार करा ता फिर प्यार"}, {language.Bengali, "আমার সোনার বাংলা"},
		{language.Tamil, "தமிழ் பாடல்"}, {language.Arabic, "مرحبا بالعالم"}, {language.Hebrew, "שלום עולם"},
		{language.Thai, "สวัสดีครับ"}, {language.Cyrillic, "Привет мир"}, {language.Greek, "Γειά σου κόσμε"},
		{language.Hangul, "안녕하세요"}, {language.Han, "你好世界"},
	} {
		letter := []rune(line.text)[0]
		installed.SetScript(line.script)
		if face := installed.ResolveFace(letter); face == nil {
			continue
		} else if _, ok := face.NominalGlyph(letter); !ok {
			t.Logf("no %s font installed", line.script)
			continue
		}
		for name, style := range map[string]TextStyle{"Body": theme.T.Body, "Title": theme.T.Title, "Mono": theme.T.Mono} {
			shaper.LayoutString(text.Parameters{Font: style.Face, PxPerEm: fixed.I(16), MaxWidth: 1 << 20}, line.text)
			for glyph, ok := shaper.NextGlyph(); ok; glyph, ok = shaper.NextGlyph() {
				if uint64(glyph.ID)&(1<<32-1) == 0 {
					t.Errorf("%s text in %s draws boxes", line.script, name)
					break
				}
			}
		}
	}
}
