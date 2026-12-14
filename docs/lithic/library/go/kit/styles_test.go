package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// styleParts are the parts with a face of their own in each style, at rest.
func styleParts(th *theme.Theme) map[string]layout.Widget {
	plaque, icon := &Plaque{Label: "Apply", Icon: iconRestart}, &IconPlaque{Icon: iconRestart}
	toggle, slider := &Toggle{Value: true, Label: "On"}, &Slider{Max: 1, Value: .4}
	segmented, filters := &Segmented{Labels: []string{"Off", "Low", "High"}, Selected: 1}, &Filters{Labels: []string{"All", "On"}, Counts: []int{2, 0}}
	tabs := &Tabs{Labels: []string{"One", "Two"}}
	field, search, picker := &TextField{Label: "Name", Help: "Help"}, &Search{}, &Picker{}
	stepper, row, inSlab := &Stepper{Max: 9, Value: 3}, &SettingRow{Title: "Title", Detail: "Detail", First: true}, &SettingRow{Title: "Title", First: true, Last: true}
	press, plane := &Click{}, &PressPlane{}
	tablet, index := &Tablet{}, &SectionIndex{}
	control := func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th) }
	return map[string]layout.Widget{
		"plaque":    func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, th) },
		"icon":      func(gtx layout.Context) layout.Dimensions { return icon.Layout(gtx, th) },
		"toggle":    control,
		"slider":    func(gtx layout.Context) layout.Dimensions { return slider.Layout(gtx, th) },
		"segmented": func(gtx layout.Context) layout.Dimensions { return segmented.Layout(gtx, th) },
		"filters":   func(gtx layout.Context) layout.Dimensions { return filters.Layout(gtx, th) },
		"tabs":      func(gtx layout.Context) layout.Dimensions { return tabs.Layout(gtx, th) },
		"field":     func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th) },
		"search":    func(gtx layout.Context) layout.Dimensions { return search.Layout(gtx, th) },
		"picker": func(gtx layout.Context) layout.Dimensions {
			return picker.Layout(gtx, th, "Edge", []string{"Top", "Left"}, 0)
		},
		"stepper": func(gtx layout.Context) layout.Dimensions { return stepper.Layout(gtx, th) },
		"row":     func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th, control) },
		"slab rows": func(gtx layout.Context) layout.Dimensions {
			return SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions { return inSlab.Layout(gtx, th, control) })
		},
		"tablet": func(gtx layout.Context) layout.Dimensions {
			return tablet.Layout(gtx, th, TabletContent{Title: "nyx", Facts: "Arch", Progress: -1}, true, false)
		},
		"index": func(gtx layout.Context) layout.Dimensions {
			return index.Layout(gtx, th, []string{"One", "Two"}, 0, FrameExpanded)
		},
		"progress": func(gtx layout.Context) layout.Dimensions {
			return BladeProgress{Fraction: .4, Active: true}.Layout(gtx, th)
		},
		"press plane": func(gtx layout.Context) layout.Dimensions {
			return press.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				bounds := image.Rect(0, 0, gtx.Constraints.Max.X, 40)
				plane.Wash(gtx, th, press, bounds, th.Spec().Corner.Card, true)
				plane.Ring(gtx, th, press, bounds, th.Spec().Corner.Card)
				return layout.Dimensions{Size: bounds.Max}
			})
		},
		"idle":    func(gtx layout.Context) layout.Dimensions { return BladeProgress{Fraction: -1}.Layout(gtx, th) },
		"working": func(gtx layout.Context) layout.Dimensions { return Working{Size: 48}.Layout(gtx, th) },
	}
}

// Every part draws in every style at any width without leaving the room it was given, and asks
// for no frame once it rests.
func TestPartsRestInsideTheirRoomInEveryStyle(t *testing.T) {
	for style := range design.Style(4) {
		for name, part := range styleParts(designTheme(style)) {
			for _, width := range []int{1, 60, 180, 700} {
				var router input.Router
				now, at := time.Now(), time.Duration(0)
				for range 4 {
					var ops op.Ops
					gtx := layout.Context{Ops: &ops, Now: now.Add(at), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 600)}}
					if size := part(gtx).Size; size.X > width {
						t.Errorf("%v %s: %d wide in %d", style, name, size.X, width)
					}
					router.Frame(&ops)
					at += 3 * time.Second
				}
				if _, woke := router.WakeupTime(); woke {
					t.Errorf("%v %s: asks for frames at rest", style, name)
				}
			}
		}
	}
}

// Busy parts move, and stand still under reduced motion.
func TestBusyPartsHonourReducedMotion(t *testing.T) {
	defer anim.SetReduce(anim.Reduced())
	for style := range design.Style(4) {
		th := designTheme(style)
		for name, part := range map[string]layout.Widget{
			"progress": func(gtx layout.Context) layout.Dimensions {
				return BladeProgress{Fraction: -1, Active: true}.Layout(gtx, th)
			},
			"shapes": func(gtx layout.Context) layout.Dimensions { return Working{Active: true, Size: 48}.Layout(gtx, th) },
			"ring":   func(gtx layout.Context) layout.Dimensions { return Working{Active: true, Size: 16}.Layout(gtx, th) },
		} {
			for _, reduced := range []bool{false, true} {
				anim.SetReduce(reduced)
				var router input.Router
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(300, 100)}}
				part(gtx)
				router.Frame(&ops)
				if _, woke := router.WakeupTime(); woke == reduced {
					t.Errorf("%v %s: reduced %v, frames asked for %v", style, name, reduced, woke)
				}
			}
		}
	}
}

// A slab that holds setting rows is their group: it leaves its own plane out where the rows
// draw theirs, and keeps it when toned.
func TestSlabLeavesItsPlaneToItsRows(t *testing.T) {
	for _, style := range roundDesigns {
		th := designTheme(style)
		lay := func(tone palette.Tone) int {
			row := &SettingRow{Title: "Title", First: true, Last: true}
			gtx := shapeContext(new(op.Ops), 1)
			gtx.Constraints = layout.Constraints{Max: image.Pt(400, 400)}
			return TonedSlabContent(gtx, th, tone, func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th, nil) }).Size.Y
		}
		inset := int(th.Spec().Size.SlabInset)
		if plain, toned := lay(palette.Idle), lay(palette.Attention); toned-plain != 2*inset {
			t.Errorf("%v: a plain group is %d tall and a toned one %d, want %d between", style, plain, toned, 2*inset)
		}
	}
}
