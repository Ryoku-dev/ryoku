// Package gallery shows every widget of the app with fixed data, so each
// can be rendered and reviewed in any design. A route opens it; the rail
// does not list it.
package gallery

import (
	"fmt"
	"math"

	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
)

// ID is the route that opens the gallery.
const ID = "widgets"

var icon = kit.Icon(symbols.Tune)

// Page is the widgets gallery.
type Page struct {
	sheet   widgets.Sheet
	areas   widgets.Chart
	bars    widgets.Chart
	ranking widgets.BarList
	plaques [3]widgets.StatePlaque
	count   widgets.Rolling
	action  kit.Plaque
}

// New makes the gallery with its data.
func New() *Page {
	p := &Page{}
	day := func(scale, shift float64) []float64 {
		values := make([]float64, 24)
		for hour := range values {
			work := math.Exp(-math.Pow(float64(hour)-10.5-shift, 2)/9) + .9*math.Exp(-math.Pow(float64(hour)-15.5-shift, 2)/7)
			values[hour] = math.Round(scale * (work + .04))
		}
		return values
	}
	hours := make([]string, 24)
	for hour := range hours {
		hours[hour] = fmt.Sprintf("%02d:00", hour)
	}
	p.areas = widgets.Chart{
		Name: i18n.T("Requests by provider over one day"),
		Series: []widgets.Series{
			{Name: "anthropic", Values: day(34, 0)}, {Name: "cerebras", Values: day(26, .6)}, {Name: "ollama-local", Values: day(9, -1)},
		},
		Points: hours,
		Ticks:  []widgets.Tick{{At: 0, Label: "00"}, {At: 6, Label: "06"}, {At: 12, Label: "12"}, {At: 18, Label: "18"}, {At: 23, Label: "23"}},
		Band:   &widgets.Band{From: 21, To: 23},
	}
	week := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	ticks := make([]widgets.Tick, len(week))
	for i, name := range week {
		ticks[i] = widgets.Tick{At: i, Label: name}
	}
	p.bars = widgets.Chart{
		Name: i18n.T("Tokens by day over two weeks"), Bars: true, Height: 120,
		Series: []widgets.Series{
			{Name: i18n.T("Input"), Values: []float64{410, 520, 480, 610, 590, 140, 90, 450, 560, 530, 640, 600, 160, 70}},
			{Name: i18n.T("Output"), Values: []float64{38, 51, 44, 62, 57, 12, 9, 41, 55, 49, 66, 58, 15, 6}},
		},
		Points: week, Ticks: ticks, Band: &widgets.Band{From: 12, To: 13},
		Format: func(v float64) string { return widgets.Compact(v * 1000) },
	}
	p.ranking.Rows = []widgets.Bar{
		{Label: "anthropic/claude-sonnet-4-5", Value: "1.9M", Share: .46},
		{Label: "cerebras/qwen-3-coder-480b", Value: "1.1M", Share: .27},
		{Label: "cerebras/gpt-oss-120b", Value: "640k", Share: .15},
		{Label: "ollama-local/qwen2.5-coder:14b", Value: "310k", Share: .08},
		{Label: "google/gemini-2.5-flash", Value: "170k", Share: .04},
	}
	p.plaques = [3]widgets.StatePlaque{
		{Icon: kit.Icon(symbols.SmartToy), Label: i18n.T("Harness"), Value: "omp"},
		{Icon: kit.Icon(symbols.DeviceHub), Label: i18n.T("Gate"), Value: "127.0.0.1:4102", Tone: palette.Alive},
		{Icon: kit.Icon(symbols.Lock), Label: i18n.T("Kura"), Value: i18n.T("Locked"), Tone: palette.Attention},
	}
	p.count.Value = 48213
	p.action = kit.Plaque{Kind: kit.PlaqueLine, Label: i18n.T("Add a provider")}
	return p
}

func (*Page) ID() string         { return ID }
func (*Page) Title() string      { return i18n.T("Widgets") }
func (*Page) Icon() *widget.Icon { return icon }
func (*Page) Route(string)       {}

// Layout shows each widget under its name.
func (p *Page) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	slab := func(body layout.Widget) layout.Widget { return widgets.Slab(th, body) }
	return p.sheet.Layout(gtx, th,
		widgets.Group(th, i18n.T("Time series, stacked areas with a hatched band"), slab(func(gtx layout.Context) layout.Dimensions {
			return p.areas.Layout(gtx, th)
		})),
		widgets.Group(th, i18n.T("Time series, stacked bars"), slab(func(gtx layout.Context) layout.Dimensions {
			return p.bars.Layout(gtx, th)
		})),
		widgets.Group(th, i18n.T("State plaques"), func(gtx layout.Context) layout.Dimensions {
			return widgets.Columns(gtx, th,
				func(gtx layout.Context) layout.Dimensions { return p.plaques[0].Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return p.plaques[1].Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return p.plaques[2].Layout(gtx, th) },
			)
		}),
		widgets.Group(th, i18n.T("Bar list, rolling number and sparkline"), func(gtx layout.Context) layout.Dimensions {
			return widgets.Columns(gtx, th,
				slab(func(gtx layout.Context) layout.Dimensions { return p.ranking.Layout(gtx, th) }),
				slab(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.SpacedCaps(th, th.T.MonoSm, th.R.Fg3, 1.2, i18n.T("Requests this month"))),
						layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.count.Layout(gtx, th) }),
						layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return widgets.Sparkline{Values: p.areas.Series[0].Values, Height: 40, Live: true}.Layout(gtx, th)
						}),
						layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return widgets.Chip{Text: i18n.T("Free")}.Layout(gtx, th) }),
								layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return widgets.Chip{Text: i18n.T("Connected"), Tone: palette.Alive}.Layout(gtx, th)
								}),
								layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return widgets.Chip{Text: i18n.T("Asks first"), Tone: palette.Attention}.Layout(gtx, th)
								}),
								layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return widgets.Chip{Text: i18n.T("Failing"), Tone: palette.Failed}.Layout(gtx, th)
								}),
							)
						}),
					)
				}),
			)
		}),
		widgets.Group(th, i18n.T("Timeline rows and a facts block"), func(gtx layout.Context) layout.Dimensions {
			return widgets.Columns(gtx, th,
				slab(func(gtx layout.Context) layout.Dimensions {
					rows := []widgets.TimelineRow{
						{Time: "14:28", Title: i18n.T("Ask"), Detail: i18n.T("Why is the fan loud right now?"), Meta: "2.14s", First: true},
						{Time: "14:21", Title: i18n.T("Failed over"), Detail: "groq/llama-3.3-70b-versatile", Meta: "310ms", Tone: palette.Attention},
						{Time: "13:32", Title: i18n.T("Run a command"), Detail: "rm -rf ~/.cache/ryoku", Meta: i18n.T("denied"), Tone: palette.Failed, Last: true},
					}
					children := make([]layout.FlexChild, len(rows))
					for i, row := range rows {
						children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.Layout(gtx, th) })
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				}),
				slab(widgets.Facts(th, []widgets.Fact{
					{Label: i18n.T("Endpoint"), Value: "http://127.0.0.1:4102", Mono: true},
					{Label: i18n.T("Token savers"), Value: "safe", Mono: true},
					{Label: i18n.T("Keys"), Value: i18n.T("Kura holds the provider keys.")},
				})),
			)
		}),
		widgets.Group(th, i18n.T("Empty state"), slab(func(gtx layout.Context) layout.Dimensions {
			return widgets.Empty{
				Icon: kit.Icon(symbols.DeviceHub), Title: i18n.T("No provider is switched on"),
				Body: i18n.T("Add a provider key or a local model, and the Gate can answer."), Action: &p.action,
			}.Layout(gtx, th)
		})),
	)
}
