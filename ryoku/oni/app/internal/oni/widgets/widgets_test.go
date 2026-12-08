package widgets

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// bench draws one widget with a real input router and a clock of its own.
type bench struct {
	t      *testing.T
	theme  *theme.Theme
	router input.Router
	ops    op.Ops
	size   image.Point
	start  time.Time
	now    time.Time
	widget func(gtx layout.Context, th *theme.Theme) layout.Dimensions
}

func newBench(t *testing.T, moving bool, widget func(gtx layout.Context, th *theme.Theme) layout.Dimensions) *bench {
	t.Helper()
	b := &bench{t: t, theme: theme.New(palette.Signature(true)), size: image.Pt(600, 240), widget: widget}
	b.start = time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)
	b.now = b.start
	anim.SetReduce(!moving)
	t.Cleanup(func() { anim.SetReduce(false) })
	return b
}

func (b *bench) frame() {
	b.ops.Reset()
	gtx := layout.Context{
		Ops: &b.ops, Now: b.now, Source: b.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: b.size},
	}
	b.widget(gtx, b.theme)
	b.router.Frame(&b.ops)
}

// run draws every frame the widget asks for and returns how long it kept asking.
func (b *bench) run() time.Duration {
	b.t.Helper()
	began := b.now
	for range 2000 {
		at, wake := b.router.WakeupTime()
		if !wake {
			return b.now.Sub(began)
		}
		// a display's frame, not the instant the widget asked in
		b.now = b.now.Add(16 * time.Millisecond)
		if at.After(b.now) {
			b.now = at
		}
		b.frame()
	}
	b.t.Fatal("the widget never stopped asking for frames")
	return 0
}

func (b *bench) point(kind pointer.Kind, x, y float32) {
	b.router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, PointerID: 1, Position: f32.Pt(x, y), Time: b.now.Sub(b.start)})
	b.frame()
	b.frame()
}

func (b *bench) shows(words string) bool {
	for _, node := range b.router.AppendSemantics(nil) {
		if node.Desc.Label == words {
			return true
		}
	}
	return false
}

func (b *bench) words() []string {
	var words []string
	for _, node := range b.router.AppendSemantics(nil) {
		if node.Desc.Label != "" {
			words = append(words, node.Desc.Label)
		}
	}
	return words
}

func TestCompactWritesCountsAsAMeterDoes(t *testing.T) {
	for value, want := range map[float64]string{
		0: "0", 7: "7", 950: "950", 999.4: "999", 1000: "1k", 1249: "1.2k", 48_300: "48.3k", 480_000: "480k",
		3_400_000: "3.4M", 12_000_000: "12M", 2_600_000_000: "2.6B", -1500: "-1.5k",
	} {
		if got := Compact(value); got != want {
			t.Errorf("Compact(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestAnAxisEndsOnANumberWorthReading(t *testing.T) {
	for peak, want := range map[float64]float64{
		0: 1, 1: 1, 1.1: 2, 3: 5, 7: 10, 100: 100, 101: 200, 420: 500, 999: 1000, 0.03: 0.05,
	} {
		if got := ceiling(peak); got < want*.999 || got > want*1.001 {
			t.Errorf("ceiling(%v) = %v, want %v", peak, got, want)
		}
	}
}

func week() *Chart {
	return &Chart{
		Name: "Requests",
		Series: []Series{
			{Name: "Input", Values: []float64{10, 20, 30, 40, 50}},
			{Name: "Output", Values: []float64{1, 2, 3, 4, 5}},
		},
		Points: []string{"Mon", "Tue", "Wed", "Thu", "Fri"},
	}
}

func TestAChartReadsOutThePointUnderThePointer(t *testing.T) {
	for _, bars := range []bool{false, true} {
		chart := week()
		chart.Bars = bars
		b := newBench(t, false, chart.Layout)
		b.frame()
		if !b.shows("Total 165") || !b.shows("150") || !b.shows("15") {
			t.Fatalf("bars %v: at rest the legend does not total the window: %v", bars, b.words())
		}
		// the plot starts under the legend; areas put a point on each end, bars give each a slot
		x := float32(599) * 3 / 4
		if bars {
			x = 600/5*3 + 10
		}
		b.point(pointer.Move, x, 100)
		if !b.shows("Thu  44") || !b.shows("40") || !b.shows("4") {
			t.Fatalf("bars %v: over Thursday the legend reads %v", bars, b.words())
		}
		b.point(pointer.Move, 2, 100)
		if !b.shows("Mon  11") {
			t.Fatalf("bars %v: over Monday the legend reads %v", bars, b.words())
		}
		// off the plot, onto the legend above it
		b.point(pointer.Move, 300, 4)
		if !b.shows("Total 165") {
			t.Fatalf("bars %v: the read-out stays after the pointer left: %v", bars, b.words())
		}
	}
}

func TestAChartWithNothingCountedSaysSo(t *testing.T) {
	for name, chart := range map[string]*Chart{
		"no series":  {Name: "Requests"},
		"all zero":   {Name: "Requests", Series: []Series{{Name: "Input", Values: []float64{0, 0, 0}}}},
		"one sample": {Name: "Requests", Series: []Series{{Name: "Input", Values: []float64{4}}}},
	} {
		b := newBench(t, false, chart.Layout)
		b.frame()
		if !b.shows("Nothing was counted yet.") {
			t.Errorf("%s: the chart draws an empty plot without a word: %v", name, b.words())
		}
	}
}

func TestMotionPrintsInOnceAndThenTheWidgetIsStill(t *testing.T) {
	chart := week()
	bars := &BarList{Rows: []Bar{{Label: "cerebras", Value: "272", Share: .6}, {Label: "ollama", Value: "92", Share: .2}}}
	number := &Rolling{Value: 719}
	for name, widget := range map[string]func(gtx layout.Context, th *theme.Theme) layout.Dimensions{
		"chart": chart.Layout, "bar list": bars.Layout, "rolling number": number.Layout,
	} {
		b := newBench(t, true, widget)
		b.frame()
		moved := b.run()
		if moved <= 0 || moved > 2*time.Second {
			t.Errorf("%s: it asked for frames over %v when first shown", name, moved)
		}
		// later frames, as a hover elsewhere or a resize would cause, start nothing
		b.now = b.now.Add(time.Minute)
		b.frame()
		if again := b.run(); again != 0 {
			t.Errorf("%s: a redraw at rest set it moving for %v", name, again)
		}
	}
}

func TestARollingNumberCountsFromWhereItStood(t *testing.T) {
	number := &Rolling{Value: 400}
	b := newBench(t, true, number.Layout)
	b.frame()
	if !b.shows("0") {
		t.Fatalf("a number first shown starts at %v", b.words())
	}
	b.run()
	if !b.shows("400") {
		t.Fatalf("the count settled on %v", b.words())
	}
	number.Value = 1000
	b.frame()
	b.now = b.now.Add(64 * time.Millisecond)
	b.frame()
	if b.shows("400") || b.shows("1k") || b.shows("0") {
		t.Fatalf("a change neither left the old value nor is on its way: %v", b.words())
	}
	b.run()
	if !b.shows("1k") {
		t.Fatalf("the count settled on %v", b.words())
	}
}

func TestReducedMotionShowsTheValueAtOnce(t *testing.T) {
	number := &Rolling{Value: 400}
	b := newBench(t, false, number.Layout)
	b.frame()
	if !b.shows("400") {
		t.Fatalf("with motion reduced the number first shows %v", b.words())
	}
	if moved := b.run(); moved != 0 {
		t.Fatalf("with motion reduced the number still moved for %v", moved)
	}
}

func TestTheColumnBeginsWhereTheHeaderBeginsAndIsCapped(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	for stage, want := range map[int][2]int{
		1100: {32, 1036}, // the default window: the column fills the pane inside the header's inset
		800:  {32, 736},
		1600: {32, 1040}, // a wide window: the measure holds and the column still begins at the header's edge
		500:  {20, 460},  // a narrow pane keeps the narrow inset
		40:   {20, 0},
	} {
		if x, width := Column(gtx, stage, 0); x != want[0] || width != want[1] {
			t.Errorf("a %d stage puts the column at %d, %d wide; want %d, %d", stage, x, width, want[0], want[1])
		}
	}
}

func TestASheetLaysOutEveryPartSoTheFocusCanReachBelowTheFold(t *testing.T) {
	var sheet Sheet
	laid := make([]int, 12)
	parts := make([]layout.Widget, len(laid))
	for i := range parts {
		parts[i] = func(gtx layout.Context) layout.Dimensions {
			laid[i]++
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 100)}
		}
	}
	b := newBench(t, false, func(gtx layout.Context, th *theme.Theme) layout.Dimensions {
		return sheet.Layout(gtx, th, parts...)
	})
	b.frame()
	// twelve parts of 100 in a pane of 240: most are below the fold, and all were laid out
	for i, n := range laid {
		if n != 1 {
			t.Fatalf("part %d was laid out %d times in one frame", i, n)
		}
	}
	if sheet.list.Position.BeforeEnd != true {
		t.Fatal("a sheet taller than its pane does not scroll")
	}
}

func TestALanedListStandsWhereTheBareListWouldAndLeavesRoomOnItsLeft(t *testing.T) {
	var bare layout.List
	var laned List
	bare.Axis, laned.Axis = layout.Vertical, layout.Vertical
	var gave, got layout.Constraints
	row := func(seen *layout.Constraints) layout.ListElement {
		return func(gtx layout.Context, _ int) layout.Dimensions {
			*seen = gtx.Constraints
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 40)}
		}
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(300, 200))}
	want := bare.Layout(gtx, 3, row(&gave))
	have := Laned(gtx, &laned, 3, row(&got))
	if have != want {
		t.Fatalf("the laned list measures %+v, the bare one %+v", have, want)
	}
	if got.Max.X != gave.Max.X {
		t.Fatalf("a row of the laned list is %d wide, of the bare one %d", got.Max.X, gave.Max.X)
	}
}
