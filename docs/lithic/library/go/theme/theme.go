// Package theme turns Lithic tokens and palette roles into Gio values.
package theme

import (
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/fonts"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// TextStyle is one entry in the Lithic type scale.
type TextStyle struct {
	Face font.Font
	Size unit.Sp
	Line unit.Sp
}

// Type is the complete type scale of the style in use.
type Type struct {
	Name     TextStyle
	Sentence TextStyle
	Section  TextStyle
	Title    TextStyle
	Row      TextStyle
	Body     TextStyle
	Proof    TextStyle
	Label    TextStyle
	Detail   TextStyle
	Caption  TextStyle
	Group    TextStyle
	Mono     TextStyle
	MonoSm   TextStyle
}

// Cut is the shared 45 degree cut scale.
type Cut struct {
	Token       unit.Dp
	Small       unit.Dp
	Mid         unit.Dp
	Large       unit.Dp
	Notch       unit.Dp
	Menu        unit.Dp
	Overlay     unit.Dp
	Placard     unit.Dp
	Tooltip     unit.Dp
	ToggleTrack unit.Dp
	ToggleKnob  unit.Dp
	Segment     unit.Dp
}

// Space is the non-linear spacing run.
type Space struct {
	S1 unit.Dp
	S2 unit.Dp
	S3 unit.Dp
	S4 unit.Dp
	S5 unit.Dp
	S6 unit.Dp
}

// Motion carries every named Lithic duration.
type Motion struct {
	Press        time.Duration
	HoverIn      time.Duration
	HoverOut     time.Duration
	FocusIn      time.Duration
	FocusOut     time.Duration
	Select       time.Duration
	Field        time.Duration
	Notch        time.Duration
	Unfold       time.Duration
	Navigate     time.Duration
	MenuIn       time.Duration
	MenuOut      time.Duration
	DialogIn     time.Duration
	DialogOut    time.Duration
	TooltipIn    time.Duration
	TooltipDelay time.Duration
	PlacardIn    time.Duration
	PlacardLife  time.Duration
	Wheel        time.Duration
	Working      time.Duration
	Sweep        time.Duration

	// The Hub's working durations (ryoku/hub/quickshell/Singletons/Tone.qml:40-43):
	// Quick for interruptible feedback, Move for a plane or marker that travels,
	// HubUnfold for an outline opening (the Hub's unfold; Unfold keeps Lithic's 200)
	// and Stagger between the rows of one reveal. They keep their values under
	// reduced motion; anim's tweens snap instead, as Tone.qml's fall to 0.
	Quick     time.Duration
	Move      time.Duration
	HubUnfold time.Duration
	Stagger   time.Duration
	// RevealStagger spaces the groups of a page reveal; Highlight holds a found
	// row lit; CountUp runs a number up to its value.
	RevealStagger time.Duration
	Highlight     time.Duration
	CountUp       time.Duration
}

// Density changes row height without shrinking other controls.
type Density uint8

const (
	Comfortable Density = iota
	Compact
)

// Theme is the complete foundation needed by Gio components.
type Theme struct {
	R       palette.Roles
	T       Type
	Cut     Cut
	Sp      Space
	Motion  Motion
	Density Density
	Shaper  *text.Shaper
	// Design is the style the theme draws in; the zero value is Lithic. Reach another with In
	// (NewFor does), which brings that style's type and durations too: setting this field
	// alone keeps T and Motion as they were.
	Design design.Style
}

type config struct {
	shaper     *text.Shaper
	collection []font.FontFace
}

// Option customizes theme construction.
type Option func(*config)

// WithShaper supplies a caller-owned shaper.
func WithShaper(shaper *text.Shaper) Option {
	return func(config *config) { config.shaper = shaper }
}

// WithFontCollection adds faces beside Lithic's own while retaining system font lookup.
func WithFontCollection(collection []font.FontFace) Option {
	return func(config *config) { config.collection = collection }
}

// New creates a Lithic theme from palette roles; In wears another style.
func New(roles palette.Roles, options ...Option) *Theme {
	config := config{}
	for _, option := range options {
		option(&config)
	}
	if config.shaper == nil {
		config.shaper = NewShaper(config.collection)
	}
	return &Theme{
		R: roles, T: typeOf(design.For(design.Lithic)),
		Cut: Cut{
			Token: tokens.CutToken, Small: tokens.CutSmall, Mid: tokens.CutMid,
			Large: tokens.CutLarge, Notch: tokens.CutNotch, Menu: tokens.CutMenu,
			Overlay: tokens.CutOverlay, Placard: tokens.CutPlacard, Tooltip: tokens.CutTooltip,
			ToggleTrack: tokens.CutToggleTrack, ToggleKnob: tokens.CutToggleKnob, Segment: tokens.CutSegment,
		},
		Sp:     Space{S1: tokens.SpaceS1, S2: tokens.SpaceS2, S3: tokens.SpaceS3, S4: tokens.SpaceS4, S5: tokens.SpaceS5, S6: tokens.SpaceS6},
		Motion: motionOf(design.For(design.Lithic)),
		Shaper: config.shaper,
	}
}

// NewShaper creates a shaper with Lithic's embedded faces, an optional extra collection, and
// the system fonts for scripts those faces do not cover.
func NewShaper(collection []font.FontFace) *text.Shaper {
	return text.NewShaper(text.WithCollection(append(fonts.Collection(), collection...)))
}

// RowHeight returns the tablet height for the active density.
func (t *Theme) RowHeight() unit.Dp {
	if t.Density == Compact {
		return unit.Dp(t.Spec().Size.TabletHeightCompact)
	}
	return unit.Dp(t.Spec().Size.TabletHeight)
}

func motionOf(spec *design.Spec) Motion {
	m := &spec.Motion
	return Motion{
		Press: m.Press, HoverIn: m.HoverIn, HoverOut: m.HoverOut, FocusIn: m.FocusIn, FocusOut: m.FocusOut,
		Select: m.Select, Field: m.Field, Notch: m.Notch, Unfold: m.Unfold, Navigate: m.Navigate,
		MenuIn: m.MenuIn, MenuOut: m.MenuOut, DialogIn: m.DialogIn, DialogOut: m.DialogOut,
		TooltipIn: m.TooltipIn, TooltipDelay: m.TooltipDelay, PlacardIn: m.PlacardIn, PlacardLife: m.PlacardLife,
		Wheel: m.Wheel, Working: m.Working, Sweep: m.Sweep,
		Quick: 120 * time.Millisecond, Move: 240 * time.Millisecond,
		HubUnfold: 260 * time.Millisecond, Stagger: 18 * time.Millisecond,
		RevealStagger: m.RevealStagger, Highlight: m.Highlight, CountUp: m.CountUp,
	}
}

// scriptFamilies follow the named faces because Gio looks system fonts up without the text's
// script: past the named families it reaches only the CJK faces its sans-serif table lists, so
// Devanagari, Arabic, Thai and the rest drew as boxes. These are the families the distros'
// default fonts install (Padauk and Jomolhari on Fedora). One that is missing is skipped, and a
// face loads only when a letter needs it. Arabic UI comes first: plain Noto Sans Arabic is half
// again as tall and pushes a row's second line out of its row.
var scriptFamilies = []string{
	"Noto Sans Arabic UI", "Noto Sans Arabic", "Noto Sans Armenian", "Noto Sans Bengali", "Noto Sans Devanagari",
	"Noto Sans Ethiopic", "Noto Sans Georgian", "Noto Sans Gujarati", "Noto Sans Gurmukhi",
	"Noto Sans Hebrew", "Noto Sans Kannada", "Noto Sans Khmer", "Noto Sans Lao",
	"Noto Sans Malayalam", "Noto Sans Myanmar", "Padauk", "Noto Sans Oriya", "Noto Sans Sinhala",
	"Noto Sans Tamil", "Noto Sans Telugu", "Noto Sans Thai", "Noto Serif Tibetan", "Jomolhari",
}

func typeOf(spec *design.Spec) Type {
	style := func(from design.TypeStyle) TextStyle {
		families := tokens.FontSans
		generic := "sans-serif"
		if from.Family == "mono" {
			families = tokens.FontMono
			generic = "monospace"
		}
		list := append(append(append([]string(nil), families...), scriptFamilies...), generic)
		return TextStyle{
			Face: font.Font{Typeface: font.Typeface(strings.Join(list, ", ")), Weight: font.Weight(from.Weight - 400)},
			Size: unit.Sp(from.Size), Line: unit.Sp(from.Line),
		}
	}
	t := &spec.Type
	return Type{
		Name: style(t.Name), Sentence: style(t.Sentence), Section: style(t.Section), Title: style(t.Title),
		Row: style(t.Row), Body: style(t.Body), Proof: style(t.Proof), Label: style(t.Label), Detail: style(t.Detail),
		Caption: style(t.Caption), Group: style(t.Group), Mono: style(t.Mono), MonoSm: style(t.MonoSm),
	}
}
