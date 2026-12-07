package overview

import (
	"image/color"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
)

// TestRampKeepsNeighboursApart is the chart's key to read: in no look do two
// series that stand beside each other in the stack, or the lowest of them
// and the pane under it, come out as near tones. A pale accent under
// wallpaper colours in dark once gave two nearly equal light blues.
func TestRampKeepsNeighboursApart(t *testing.T) {
	for _, design := range []string{"lithic", "material", "adwaita", "fluent"} {
		for _, mode := range []string{"dark", "light"} {
			for _, colours := range []string{"ryoku", "wallpaper"} {
				t.Run(design+"-"+mode+"-"+colours, func(t *testing.T) {
					th := look.NewFor(look.Read(look.Choice{Mode: mode, Design: design, Colours: colours}), nil).Theme
					plane := th.Planes().Pane
					in := ramp(th, plane)
					for _, pair := range []struct {
						what string
						a, b color.NRGBA
						min  float64
					}{
						{"input and output", in.input, in.output, 1.6},
						{"output and cached read", in.output, in.cached, 1.6},
						{"cached read and the pane", in.cached, plane, 1.5},
						{"the hatch and the pane", in.hatch, plane, 2.8},
					} {
						if got := palette.ContrastRatio(pair.a, pair.b); got < pair.min {
							t.Errorf("%s stand at contrast %.2f, want at least %.1f", pair.what, got, pair.min)
						}
					}
				})
			}
		}
	}
}
