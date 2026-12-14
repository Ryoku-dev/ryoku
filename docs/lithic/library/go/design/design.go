// Package design names the design languages the Ryoku desktop draws in (shell.json
// theme.design) and says everything each one sets: For(style) is its Spec, generated from
// docs/<style>/style.json, and the one source every part draws from.
//
// The package imports nothing outside the standard library, so palette, theme and kit can
// all depend on it.
package design

// Style is one design language. The zero value is Lithic.
type Style uint8

const (
	Lithic Style = iota
	Material
	Adwaita
	Fluent
)

var names = [...]string{Lithic: "lithic", Material: "material", Adwaita: "adwaita", Fluent: "fluent"}

// Parse returns the style named as shell.json writes it ("lithic", "material", "adwaita",
// "fluent"). Any other name returns Lithic and false, as Lithic.qml falls back to lithic.
func Parse(name string) (Style, bool) {
	for index, known := range names {
		if name == known {
			return Style(index), true
		}
	}
	return Lithic, false
}

// String returns the name shell.json uses for s; an unknown value reads as "lithic".
func (s Style) String() string {
	if int(s) < len(names) {
		return names[s]
	}
	return names[Lithic]
}

// Profile is a style's corner and palette rule in short, kept for hosts that shape their own
// planes. Spec says everything.
type Profile struct {
	// Round is corner "round"; false is corner "cut".
	Round bool
	// Scale is the radius a round style gives its large cut, over that cut.
	Scale float32
	// Pill is 0: no style turns a shape into a pill by its size any more, its parts say so.
	Pill float32
	// Max is the largest radius a plane takes.
	Max float32
	// Desktop is palette "desktop": the style wears Material roles, the wallpaper's or Ryoku's.
	Desktop bool
}

// Profile returns the style's corner and palette rule; an unknown value is Lithic's.
func (s Style) Profile() Profile {
	spec := For(s)
	if !spec.Round {
		return Profile{Scale: 1, Max: 16, Desktop: spec.Desktop}
	}
	return Profile{
		Round: true, Scale: s.Corner(8, 999, 999) / 8, Max: spec.Steps[len(spec.Steps)-1][1], Desktop: spec.Desktop,
	}
}

// Corner is Lithic.cornerRadius, all lengths in dp: the corner a shape of this size and cut
// wears in s. Lithic, and any cut <= 0, return the cut itself (a cut length, or square). A
// round style reads its steps: the first that reaches the cut gives the radius, held to half
// the shorter side. The library's own parts name their corner instead (Spec.Corner, Part).
func (s Style) Corner(cut, width, height float32) float32 {
	spec := For(s)
	if !spec.Round || cut <= 0 {
		return cut
	}
	radius := spec.Steps[len(spec.Steps)-1][1]
	for _, step := range spec.Steps {
		if cut <= step[0] {
			radius = step[1]
			break
		}
	}
	return Part(radius, width, height)
}
