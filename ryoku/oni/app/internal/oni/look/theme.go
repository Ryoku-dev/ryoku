// Package look is the theme the Oni app wears: the desktop's own, followed
// live, with a fixed reading for renders and tests.
package look

import (
	"gioui.org/text"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	libtheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Theme is the Lithic theme in the look the desktop asks for, with the
// reading it was built from.
type Theme struct {
	*libtheme.Theme
	Desktop palette.Desktop
}

// New builds the theme for a reading. A nil shaper loads Lithic's faces;
// pass the current shaper to keep them.
func New(d palette.Desktop, shaper *text.Shaper) *Theme {
	var options []libtheme.Option
	if shaper != nil {
		options = append(options, libtheme.WithShaper(shaper))
	}
	return &Theme{Theme: libtheme.NewFor(d, options...), Desktop: d}
}

// Wear puts on a new reading in place, on the same shaper so no face loads
// again. Call it on the window's goroutine before a frame reads the theme.
func (t *Theme) Wear(d palette.Desktop) {
	t.Theme, t.Desktop = libtheme.NewFor(d, libtheme.WithShaper(t.Shaper)), d
}
