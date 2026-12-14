package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// The motion sheets hold real components at fixed moments: each row runs one
// component on a clock the sheet sets, acts on it at given times, and captures
// the frames it names, so a frame shows the motion as it stands at that time.

// motionStep is one frame of a row: act runs before it, and a label captures it
type motionStep struct {
	at    time.Duration
	act   func(router *input.Router)
	label string
}

// motionRow builds fresh state for one run and returns how to lay it out and its steps
type motionRow struct {
	name string
	make func(th *theme.Theme) (func(gtx layout.Context), []motionStep)
}

type motionScene struct {
	size   image.Point
	reduce bool
	rows   []motionRow
}

var motionScenes = map[string]func() motionScene{
	"dialog":   dialogMotion,
	"dropdown": dropdownMotion,
	"placard":  placardMotion,
	"glide":    glideMotion,
	"slider":   sliderMotion,
	"seal":     sealMotion,
	"blade":    bladeMotion,
	"reduced":  reducedMotion,
}

func motionNames() []string {
	names := make([]string, 0, len(motionScenes))
	for name := range motionScenes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// renderMotion writes the named sheet to path; "all" writes every sheet beside it
func renderMotion(path, name string, th *theme.Theme) error {
	if name == "all" {
		for _, each := range motionNames() {
			if err := renderMotion(strings.TrimSuffix(path, ".png")+"-"+each+".png", each, th); err != nil {
				return err
			}
		}
		return nil
	}
	build, ok := motionScenes[name]
	if !ok {
		return fmt.Errorf("motion %q is unavailable; motions: %s, all", name, strings.Join(motionNames(), ", "))
	}
	scene := build()
	anim.SetReduce(scene.reduce)
	defer anim.SetReduce(false)

	const caption, gap = 26, 12
	tile := image.Pt(scene.size.X, scene.size.Y+caption)
	window, err := headless.NewWindow(tile.X, tile.Y)
	if err != nil {
		return fmt.Errorf("create headless renderer: %w", err)
	}
	defer window.Release()
	type shot struct {
		row, column int
		frame       *image.RGBA
	}
	var shots []shot
	columns := 0
	start := time.Unix(1_000_000, 0)
	for rowIndex, row := range scene.rows {
		lay, steps := row.make(th)
		var router input.Router
		var ops op.Ops
		column := 0
		// lays the row out at at; the clock also runs display-rate frames between steps
		frameAt := func(at time.Duration, label string) {
			ops.Reset()
			gtx := layout.Context{
				Ops: &ops, Now: start.Add(at), Source: router.Source(),
				Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(tile),
			}
			paint.FillShape(gtx.Ops, th.Planes().Side, clip.Rect{Max: tile}.Op())
			labelContext := gtx
			labelContext.Constraints = layout.Constraints{Max: image.Pt(tile.X, caption)}
			offset := op.Offset(image.Pt(8, 4)).Push(gtx.Ops)
			kit.Text(th, th.T.Caption, th.R.Fg2, row.name+"  "+label)(labelContext)
			offset.Pop()
			sceneArea := op.Offset(image.Pt(0, caption)).Push(gtx.Ops)
			plane := clip.Rect{Max: scene.size}.Push(gtx.Ops)
			paint.FillShape(gtx.Ops, th.Planes().Pane, clip.Rect{Max: scene.size}.Op())
			sceneContext := gtx
			sceneContext.Constraints = layout.Exact(scene.size)
			lay(sceneContext)
			plane.Pop()
			sceneArea.Pop()
			router.Frame(&ops)
		}
		const display = 16 * time.Millisecond
		last := time.Duration(-1)
		for _, step := range steps {
			if last >= 0 {
				for between := last + display; between < step.at; between += display {
					frameAt(between, " ")
				}
			}
			last = step.at
			if step.act != nil {
				step.act(&router)
			}
			frameAt(step.at, step.label)
			if step.label == "" {
				continue
			}
			if err := window.Frame(&ops); err != nil {
				return fmt.Errorf("render frame: %w", err)
			}
			frame := image.NewRGBA(image.Rectangle{Max: tile})
			if err := window.Screenshot(frame); err != nil {
				return fmt.Errorf("capture frame: %w", err)
			}
			shots = append(shots, shot{rowIndex, column, frame})
			column++
		}
		columns = max(columns, column)
		start = start.Add(time.Hour)
	}
	sheet := image.NewRGBA(image.Rect(0, 0, columns*(tile.X+gap)+gap, len(scene.rows)*(tile.Y+gap)+gap))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(th.Planes().Side), image.Point{}, draw.Src)
	for _, s := range shots {
		at := image.Pt(gap+s.column*(tile.X+gap), gap+s.row*(tile.Y+gap))
		draw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(tile)}, s.frame, image.Point{}, draw.Src)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create PNG: %w", err)
	}
	if err := png.Encode(file, sheet); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode PNG: %w", err)
	}
	return file.Close()
}

// at lays w out with its origin at point
func at(gtx layout.Context, point image.Point, w layout.Widget) layout.Dimensions {
	offset := op.Offset(point).Push(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dimensions := w(gtx)
	offset.Pop()
	return dimensions
}

// shares turns shares of d, from base, into labelled capture steps
func shares(base, d time.Duration, values ...float64) []motionStep {
	steps := make([]motionStep, 0, len(values))
	for _, value := range values {
		steps = append(steps, motionStep{at: base + time.Duration(value*float64(d)), label: fmt.Sprintf("%.2f", value)})
	}
	return steps
}

func act(at time.Duration, do func()) motionStep {
	return motionStep{at: at, act: func(*input.Router) { do() }}
}

type dialogState struct {
	dialog         kit.Dialog
	origin         kit.DialogOrigin
	opener         kit.Plaque
	cancel, remove kit.Plaque
}

func newDialogState() *dialogState {
	return &dialogState{
		opener: kit.Plaque{Kind: kit.PlaqueGold, Label: "Remove scratch-arch"},
		cancel: kit.Plaque{Kind: kit.PlaqueQuiet, Label: "Keep it"},
		remove: kit.Plaque{Kind: kit.PlaqueDanger, Label: "Remove"},
	}
}

func (s *dialogState) layout(th *theme.Theme) func(gtx layout.Context) {
	s.dialog.Origin = &s.origin
	return func(gtx layout.Context) {
		place := image.Pt(34, gtx.Constraints.Max.Y-34-gtx.Dp(tokens.SizePlaqueHeight))
		at(gtx, place, func(gtx layout.Context) layout.Dimensions {
			return s.origin.Layout(gtx, place, gtx.Dp(th.Cut.Mid), th.R.Gold, func(gtx layout.Context) layout.Dimensions {
				return s.opener.Layout(gtx, th)
			})
		})
		body := kit.Text(th, th.T.Body, th.R.Fg2, "This removes the machine record from ally.")
		s.dialog.Layout(gtx, th, "Remove scratch-arch?", body,
			func(gtx layout.Context) layout.Dimensions { return s.cancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return s.remove.Layout(gtx, th) })
	}
}

func dialogMotion() motionScene {
	morph := tokens.MotionMorph
	open := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := newDialogState()
		steps := []motionStep{act(0, func() { s.dialog.Open = true })}
		steps = append(steps, shares(0, morph, 0, 0.12, 0.24, 0.4, 0.55, 0.7, 1)...)
		return s.layout(th), steps
	}
	closing := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := newDialogState()
		steps := []motionStep{act(0, func() { s.dialog.Open = true }), {at: time.Second}, act(2*time.Second, func() { s.dialog.Open = false })}
		steps = append(steps, shares(2*time.Second, morph, 0, 0.3, 0.45, 0.6, 0.76, 0.88, 1.01)...)
		return s.layout(th), steps
	}
	reversal := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := newDialogState()
		steps := []motionStep{act(0, func() { s.dialog.Open = true })}
		steps = append(steps, shares(0, morph, 0.2, 0.45)...)
		steps = append(steps, act(morph*45/100, func() { s.dialog.Open = false }))
		steps = append(steps, shares(0, morph, 0.55, 0.65, 0.75, 0.85, 0.95)...)
		return s.layout(th), steps
	}
	return motionScene{size: image.Pt(700, 420), rows: []motionRow{{"open", open}, {"close", closing}, {"shut mid-open", reversal}}}
}

type dropdownState struct {
	popover kit.Popover
	anchor  kit.Plaque
	menu    kit.Menu
	items   []kit.MenuItem
}

func dropdownRow(up bool, reverse bool) func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
	return func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := &dropdownState{
			anchor: kit.Plaque{Kind: kit.PlaqueTonal, Label: "Machine actions"},
			items: []kit.MenuItem{
				{Label: "Open ubuntu-24.04", Shortcut: "Enter"},
				{Label: "View activity", Checked: true},
				{Divider: true},
				{Label: "Stop scratch-arch", Danger: true},
			},
		}
		lay := func(gtx layout.Context) {
			size := gtx.Constraints.Max
			place := image.Pt(24, 16)
			if up {
				place.Y = size.Y - 16 - gtx.Dp(tokens.SizePlaqueHeight)
			}
			s.popover.Viewport = image.Rectangle{Min: place.Mul(-1), Max: size.Sub(place)}
			at(gtx, place, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max = size
				return s.popover.LayoutIn(gtx, th, func(gtx layout.Context) layout.Dimensions {
					return s.anchor.Layout(gtx, th)
				}, func(gtx layout.Context) layout.Dimensions {
					return s.menu.Layout(gtx, th, s.items)
				})
			})
		}
		in, out := tokens.MotionDropdownIn, tokens.MotionDropdownOut
		steps := []motionStep{act(0, func() { s.popover.Open = true })}
		if reverse {
			steps = append(steps, shares(0, in, 0.15, 0.3)...)
			steps = append(steps, act(in*3/10, func() { s.popover.Open = false }))
			steps = append(steps, shares(0, in, 0.36, 0.45, 0.6, 0.8, 1.2)...)
			return lay, steps
		}
		steps = append(steps, shares(0, in, 0.1, 0.25, 0.45, 0.7, 1)...)
		steps = append(steps, act(time.Second, func() { s.popover.Open = false }))
		steps = append(steps, shares(time.Second, out, 0.25, 0.5, 0.75, 0.95)...)
		return lay, steps
	}
}

func dropdownMotion() motionScene {
	return motionScene{size: image.Pt(330, 300), rows: []motionRow{
		{"down", dropdownRow(false, false)},
		{"up", dropdownRow(true, false)},
		{"shut mid-open", dropdownRow(false, true)},
	}}
}

func placardMotion() motionScene {
	row := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		var placard kit.Placard
		id := 0
		lay := func(gtx layout.Context) {
			if id == 0 {
				id = placard.Push(gtx.Now, "ubuntu-24.04 joined the fleet", "Undo")
			}
			placard.Layout(gtx, th)
		}
		in, out := tokens.MotionPlacardIn, tokens.MotionPlacardOut
		steps := shares(0, in, 0, 0.2, 0.45, 0.6, 0.72, 0.86, 1)
		steps = append(steps, act(time.Second, func() { placard.Dismiss(id) }))
		steps = append(steps, shares(time.Second, out, 0.2, 0.4, 0.6, 0.8, 0.95)...)
		return lay, steps
	}
	return motionScene{size: image.Pt(600, 110), rows: []motionRow{{"swell in, then curl out", row}}}
}

func glideTimes(base time.Duration, values ...int) []motionStep {
	steps := make([]motionStep, 0, len(values))
	for _, ms := range values {
		steps = append(steps, motionStep{at: base + time.Duration(ms)*time.Millisecond, label: fmt.Sprintf("%d ms", ms)})
	}
	return steps
}

func glideMotion() motionScene {
	segmented := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := &kit.Segmented{Labels: []string{"Light", "Standard", "Heavy"}}
		lay := func(gtx layout.Context) {
			at(gtx, image.Pt(16, 20), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X - 32
				return s.Layout(gtx, th)
			})
		}
		steps := []motionStep{{at: 0}, act(time.Second, func() { s.Selected = 2 })}
		return lay, append(steps, glideTimes(time.Second, 0, 40, 90, 140, 200, 280, 360, 460)...)
	}
	rows := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		var list kit.RowList
		selected := 0
		names := []string{"ally", "prowl", "mika-server", "scratch-arch", "fedora-43"}
		lay := func(gtx layout.Context) {
			at(gtx, image.Pt(16, 8), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X-32, gtx.Constraints.Max.Y-16))
				return list.Layout(gtx, th, len(names), selected, func(gtx layout.Context, index int) layout.Dimensions {
					height := gtx.Dp(36)
					gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
					ink := th.R.Fg
					return layout.Inset{Left: th.Sp.S3, Top: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Row, ink, names[index]))
				})
			})
		}
		steps := []motionStep{{at: 0}, act(time.Second, func() { selected = 3 })}
		return lay, append(steps, glideTimes(time.Second, 0, 40, 90, 140, 200, 280, 360, 460)...)
	}
	return motionScene{size: image.Pt(380, 210), rows: []motionRow{{"segmented", segmented}, {"row list", rows}}}
}

func sliderMotion() motionScene {
	row := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := &kit.Slider{Min: 0, Max: 100, Value: 10, Label: "Volume"}
		lay := func(gtx layout.Context) {
			at(gtx, image.Pt(30, 24), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = 300
				return s.Layout(gtx, th)
			})
		}
		// the scene sits below the caption, so pointer positions add it
		y := float32(24 + 26 + 16)
		press := func(x float32, kind pointer.Kind) func(router *input.Router) {
			return func(router *input.Router) {
				router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
			}
		}
		steps := []motionStep{
			{at: 0, label: "at rest"},
			{at: 500 * time.Millisecond, act: press(70, pointer.Press)},
			{at: 516 * time.Millisecond, act: press(180, pointer.Move)},
			{at: 532 * time.Millisecond, act: press(280, pointer.Move), label: "dragged"},
			{at: 548 * time.Millisecond, act: press(280, pointer.Release)},
		}
		return lay, append(steps, glideTimes(532*time.Millisecond, 40, 90, 160, 260, 420, 900)...)
	}
	return motionScene{size: image.Pt(360, 80), rows: []motionRow{{"user drag", row}}}
}

func sealMotion() motionScene {
	row := func(active bool) func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		return func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
			lay := func(gtx layout.Context) {
				at(gtx, image.Pt(40, 20), func(gtx layout.Context) layout.Dimensions {
					return kit.Working{Active: active, Size: 60}.Layout(gtx, th)
				})
				at(gtx, image.Pt(130, 36), func(gtx layout.Context) layout.Dimensions {
					plaque := kit.Plaque{Kind: kit.PlaqueGold, Label: "Saving", Busy: active}
					return plaque.Layout(gtx, th)
				})
			}
			// the seal's phase is the clock's place in its loop
			loop := tokens.MotionSeal
			base := time.Duration(1_000_000*int64(time.Second)) % loop
			steps := make([]motionStep, 0, 6)
			for _, share := range []float64{0, 0.17, 0.34, 0.5, 0.68, 0.84} {
				steps = append(steps, motionStep{at: loop - base + time.Duration(share*float64(loop)), label: fmt.Sprintf("%.2f", share)})
			}
			return lay, steps
		}
	}
	return motionScene{size: image.Pt(280, 100), rows: []motionRow{{"working", row(true)}, {"still", row(false)}}}
}

func bladeMotion() motionScene {
	row := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		motion := &kit.BladeMotion{}
		fraction := 0.2
		lay := func(gtx layout.Context) {
			at(gtx, image.Pt(20, 30), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = 320
				return kit.BladeProgress{Fraction: fraction, Active: true, Motion: motion}.Layout(gtx, th)
			})
		}
		flex := tokens.MotionBladeFlex
		steps := []motionStep{{at: 0, label: "0.2"}, act(time.Second, func() { fraction = 0.8 })}
		steps = append(steps, shares(time.Second, flex, 0, 0.15, 0.3, 0.5, 0.7, 1)...)
		steps = append(steps, act(2*time.Second, func() { fraction = 0 }), motionStep{at: 2 * time.Second, label: "reset"})
		return lay, steps
	}
	return motionScene{size: image.Pt(360, 70), rows: []motionRow{{"to 0.8", row}}}
}

func reducedMotion() motionScene {
	dialog := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		s := newDialogState()
		return s.layout(th), []motionStep{act(0, func() { s.dialog.Open = true }), {at: 0, label: "opened"}}
	}
	glide := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		lay, steps := glideMotion().rows[0].make(th)
		return lay, []motionStep{steps[0], steps[1], {at: time.Second, label: "chosen"}}
	}
	menu := func(th *theme.Theme) (func(gtx layout.Context), []motionStep) {
		lay, steps := dropdownRow(false, false)(th)
		return lay, []motionStep{steps[0], {at: 0, label: "opened"}}
	}
	return motionScene{size: image.Pt(700, 420), reduce: true, rows: []motionRow{{"dialog", dialog}, {"menu", menu}, {"segmented", glide}}}
}
