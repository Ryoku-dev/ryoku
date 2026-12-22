// ryoku-tab-style prints four RGB colours and a corner for a native window tab.
package main

import (
	"fmt"
	"image/color"
	"os"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

func main() {
	if _, err := fmt.Fprintln(os.Stdout, tabStyle(palette.ReadDesktop())); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func tabStyle(d palette.Desktop) string {
	s, r := design.For(d.Design), d.Roles
	base := over(r.Stone3, r.Ground)
	// The compositor paints a full plate instead of a moving tab mark.
	selected := over(r.Paint(s.Paint.ButtonTonal), base)
	label := r.Paint(s.Paint.ButtonTonalInk)
	// The floors for text in docs/lithic/palette.md, "Contrast targets".
	floor := 4.6
	if d.Look.Contrast == palette.High {
		floor = 5
	}
	muted := readable(r.Paint(s.Paint.TabInk), base, floor)
	if d.Look.Contrast == palette.High {
		muted = readable(r.Fg, base, floor)
		selected, label = muted, base
	} else if selected == base {
		// A monochrome scheme can give the plate and the track the same colour.
		selected = palette.Mix(base, muted, s.Alpha.HoverInk)
	}
	return fmt.Sprintf("%s %s %s %s %.0f", rgb(selected), rgb(base),
		rgb(readable(label, selected, floor)), rgb(muted), s.Corner.Tab)
}

func over(ink, base color.NRGBA) color.NRGBA {
	out := palette.Mix(base, ink, float32(ink.A)/255)
	out.A = 255
	return out
}

func readable(ink, base color.NRGBA, floor float64) color.NRGBA {
	ink = over(ink, base)
	if palette.ContrastRatio(ink, base) < floor {
		return palette.InkOn(base)
	}
	return ink
}

func rgb(c color.NRGBA) string {
	return fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)
}
