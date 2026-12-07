package models

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var saverLevels = []string{wire.SaversOff, wire.SaversSafe, wire.SaversStrong}

// saversTab is the Savers tab: how hard Oni trims tool results before a
// model reads them, and what that kept out of the last seven days.
type saversTab struct {
	level   kit.Segmented
	pending bool
	err     string
	lit     [3]anim.Tween
	scroll  scroller

	bars    dayBars
	total   widgets.Rolling
	retry   kit.Plaque
	loaded  bool
	loading bool
	failed  string
	read    time.Time
	days    []string
	ticks   []string
	saved   []float64
	sum     int64
	sent    int64
}

func saverNames() []string { return []string{i18n.T("Off"), i18n.T("Safe"), i18n.T("Strong")} }

func saverWords(level string) string {
	switch level {
	case wire.SaversSafe:
		return i18n.T("Oni takes terminal colour codes and overwritten progress lines out of tool results, and leaves out a result that repeats an earlier one word for word.")
	case wire.SaversStrong:
		return i18n.T("As Safe, and a long tool result is cut to its start and its end, with runs of alike lines folded into one. The model can ask Oni for the whole original.")
	}
	return i18n.T("Tool results reach the model exactly as the harness sent them.")
}

// want reads the last seven days when they were never read or the read is
// a minute old; it runs only while the tab is drawn, so nothing polls.
func (t *saversTab) want(env *pages.Env) {
	now := env.Now()
	if t.loading || t.failed != "" || t.loaded && now.Sub(t.read) < time.Minute {
		return
	}
	t.loading = true
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	from := day.AddDate(0, 0, -6)
	env.Conn.GateUsage(wire.GateUsageArgs{From: from.Unix(), To: now.Unix(), Bucket: "day", Group: "none"}, func(result wire.GateUsageResult, err error) {
		t.loading, t.read = false, now
		if err != nil {
			// a refresh that fails leaves the figures already shown in place
			if !t.loaded {
				t.failed = sentence(err)
			}
			return
		}
		t.days, t.ticks, t.saved = t.days[:0], t.ticks[:0], t.saved[:0]
		for index, start := range result.Buckets {
			moment := time.UnixMilli(start).In(now.Location())
			t.days = append(t.days, moment.Format("Monday 2 January"))
			t.ticks = append(t.ticks, moment.Format("Mon"))
			value := 0.0
			for _, series := range result.Series {
				if index < len(series.Saved) {
					value += float64(series.Saved[index])
				}
			}
			t.saved = append(t.saved, value)
		}
		t.sum, t.sent = result.Totals.Saved, result.Totals.Input
		t.loaded, t.failed = true, ""
	})
}

func (t *saversTab) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	size := gtx.Constraints.Max
	t.want(env)
	current := max(0, slices.Index(saverLevels, env.Snap.Gate.Savers))
	if !t.pending {
		t.level.Selected = current
	}

	level := func(gtx layout.Context) layout.Dimensions {
		return card(gtx, th, func(gtx layout.Context) layout.Dimensions {
			parts := []layout.Widget{
				func(gtx layout.Context) layout.Dimensions {
					return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.T("Tool results are most of what an agent sends a model. The savers trim them before they leave, the same way every turn, so a provider's prompt cache keeps matching."))
				},
				func(gtx layout.Context) layout.Dimensions {
					t.level.Labels = saverNames()
					gtx.Constraints.Min.X = 0
					dims := t.level.Layout(gtx, th)
					if index, ok := t.level.Changed(); ok {
						t.set(env, index, current)
					}
					return dims
				},
				func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, t.err) },
			}
			// every level says what it does; the chosen one is the one in full ink
			for index, id := range saverLevels {
				parts = append(parts, func(gtx layout.Context) layout.Dimensions {
					t.lit[index].Duration, t.lit[index].Ease = th.Motion.Select, anim.EaseChisel
					on := float32(0)
					if index == t.level.Selected {
						on = 1
					}
					t.lit[index].Set(gtx, on)
					share := t.lit[index].Value(gtx)
					label, labelDims := rec(gtx, func(gtx layout.Context) layout.Dimensions {
						return caps(gtx, th, palette.Mix(th.R.Fg2, th.R.Fg, share), saverNames()[index])
					})
					at(gtx, image.Pt(0, gtx.Dp(3)), label)
					indent := gtx.Dp(72)
					body := gtx
					body.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-indent), gtx.Constraints.Max.Y)}
					dims := offsetBy(body, image.Pt(indent, 0), func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Detail, palette.Mix(th.R.Fg2, th.R.Fg, share), saverWords(id))
					})
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(dims.Size.Y, labelDims.Size.Y))}
				})
			}
			return sectionHead(gtx, th, i18n.T("Level"), 1, 2, func(gtx layout.Context) layout.Dimensions {
				return column(gtx, th.Sp.S3, parts...)
			})
		})
	}
	saved := func(gtx layout.Context) layout.Dimensions {
		return card(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return sectionHead(gtx, th, i18n.T("Saved, last 7 days"), 2, 2, func(gtx layout.Context) layout.Dimensions {
				return t.figures(gtx, env)
			})
		})
	}
	if size.X >= gtx.Dp(820) {
		// the levels stand beside what they did, and the chart takes the height the page has
		gap := gtx.Dp(th.Sp.S3)
		left := (size.X - gap) * 40 / 100
		t.bars.Tall = unit.Dp(min(300, max(96, int(float32(size.Y)/gtx.Metric.PxPerDp)-232)))
		sized(gtx, image.Rect(0, 0, left, size.Y), func(gtx layout.Context) layout.Dimensions { return level(gtx) })
		sized(gtx, image.Rect(left+gap, 0, size.X, size.Y), func(gtx layout.Context) layout.Dimensions { return saved(gtx) })
		return layout.Dimensions{Size: size}
	}
	t.bars.Tall = 120
	return t.scroll.Layout(gtx, th, th.Sp.S3, level, saved)
}

func (t *saversTab) set(env *pages.Env, index, current int) {
	if t.pending {
		t.level.Selected = current
		return
	}
	t.pending, t.err = true, ""
	level := saverLevels[index]
	env.Conn.GateSet(wire.GateSetArgs{Savers: &level}, func(err error) {
		t.pending = false
		if err != nil {
			t.err = sentence(err)
		}
	})
}

func (t *saversTab) figures(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	switch {
	case !t.loaded && t.failed != "":
		t.retry.Kind, t.retry.Small, t.retry.Icon, t.retry.Label = kit.PlaqueTonal, true, iconRefresh, i18n.T("Read again")
		if t.retry.Clicked(gtx) {
			t.failed = ""
		}
		return column(gtx, th.Sp.S3,
			func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, t.failed) },
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return t.retry.Layout(gtx, th)
			},
		)
	case !t.loaded:
		gtx.Constraints.Max.Y = gtx.Dp(180)
		return kit.Skeleton{Active: true, Rows: 3}.Layout(gtx, th)
	case t.sum == 0:
		words := i18n.T("Nothing was saved in the last seven days.")
		if env.Snap.Gate.Savers == wire.SaversOff {
			words = i18n.T("The savers are off, so nothing was saved in the last seven days.")
		}
		return wrap(gtx, th, th.T.Body, th.R.Fg2, words)
	}
	t.total.Value, t.total.Style = float64(t.sum), mono(th, 28)
	under := ""
	if t.sent > 0 {
		under = i18n.Tf("About %s%% of the %s tokens that would have been sent.", widgets.Compact(float64(t.sum)*100/float64(t.sent+t.sum)), widgets.Compact(float64(t.sent+t.sum)))
	}
	// the day under the pointer takes the line's place while it is there
	if day, ok := t.bars.Pointed(); ok && day < len(t.days) {
		under = i18n.Tf("%s: about %s tokens.", t.days[day], widgets.Compact(t.saved[day]))
	}
	return column(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			dims := column(gtx, th.Sp.S1,
				func(gtx layout.Context) layout.Dimensions {
					number, numberDims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return t.total.Layout(gtx, th) })
					at(gtx, image.Point{}, number)
					label, labelDims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, i18n.T("Tokens, estimate")) })
					at(gtx, image.Pt(numberDims.Size.X+gtx.Dp(th.Sp.S2), numberDims.Size.Y-labelDims.Size.Y-gtx.Dp(5)), label)
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, numberDims.Size.Y)}
				},
				func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Detail, th.R.Fg2, under) },
			)
			named(gtx, image.Rectangle{Max: dims.Size}, i18n.T("Estimated tokens saved in the last seven days"), widgets.Compact(float64(t.sum)))
			return dims
		},
		func(gtx layout.Context) layout.Dimensions { return t.bars.Layout(gtx, th, t.ticks, t.days, t.saved) },
		func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("An estimate: Oni counts one token for every four bytes the savers took out."))
		},
	)
}

// dayBars is a small chart of one value a day: a bar each over its weekday,
// the day under the pointer in full ink. It grows once when it is first
// shown and is still afterwards.
type dayBars struct {
	// Tall is the plot's height; zero means 88.
	Tall unit.Dp

	grow    anim.Tween
	shown   bool
	inside  bool
	pointer float32
	hover   []anim.Tween
	pointed int
}

// Pointed reports the day under the pointer.
func (b *dayBars) Pointed() (int, bool) { return b.pointed, b.inside }

func (b *dayBars) Layout(gtx layout.Context, th *theme.Theme, ticks, days []string, values []float64) layout.Dimensions {
	width := gtx.Constraints.Max.X
	plot := gtx.Dp(88)
	if b.Tall > 0 {
		plot = gtx.Dp(b.Tall)
	}
	// each bar carries its figure over it and its weekday under it
	top := gtx.Sp(th.T.MonoSm.Line) + gtx.Dp(4)
	tickHeight := gtx.Sp(th.T.MonoSm.Line) + gtx.Dp(6)
	size := image.Pt(width, top+plot+tickHeight)
	count := len(values)
	if count == 0 {
		return layout.Dimensions{Size: size}
	}
	for {
		raw, ok := gtx.Event(pointer.Filter{Target: b, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if moved, ok := raw.(pointer.Event); ok {
			b.inside = moved.Kind != pointer.Leave && moved.Kind != pointer.Cancel
			b.pointer = moved.Position.X
		}
	}
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, b)
	area.Pop()

	if !b.shown {
		b.shown = true
		b.grow = anim.Tween{Duration: 2 * th.Motion.Move, Ease: anim.EaseOutCubic}
		b.grow.Set(gtx, 0)
		b.grow.Set(gtx, 1)
	}
	grown := b.grow.Value(gtx)
	for len(b.hover) < count {
		b.hover = append(b.hover, anim.Tween{})
	}
	peak := 1.0
	for _, value := range values {
		peak = max(peak, value)
	}
	gap := gtx.Dp(6)
	slot := float32(width+gap) / float32(count)
	b.pointed = min(count-1, max(0, int(b.pointer/slot)))
	plane := th.Planes().Card
	base := top + plot
	var said []string
	for index, value := range values {
		x0 := int(float32(index) * slot)
		x1 := int(float32(index+1)*slot) - gap
		lit := ease(gtx, th, &b.hover[index], b.inside && index == b.pointed)
		ink := palette.Mix(th.R.Fg2, th.R.Fg, lit)
		height := int(float64(plot) * value / peak * float64(grown))
		if value > 0 {
			height = max(height, px(gtx))
		}
		kit.Fill(gtx, th, image.Rect(x0, base-height, x1, base), 0, palette.Mix(palette.Mix(plane, th.R.Fg, .40), th.R.Fg, lit))
		centred := func(y int, text string) {
			call, dims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.MonoSm, ink, text) })
			at(gtx, image.Pt(x0+(x1-x0-dims.Size.X)/2, y), call)
		}
		centred(base-height-top, widgets.Compact(value))
		if index < len(ticks) {
			centred(base+gtx.Dp(6), strings.ToUpper(ticks[index]))
		}
		if index < len(days) {
			said = append(said, days[index]+" "+widgets.Compact(value))
		}
	}
	hair(gtx, th, image.Rect(0, base, width, base+px(gtx)))
	named(gtx, image.Rectangle{Max: size}, i18n.T("Estimated tokens saved each day"), strings.Join(said, ", "))
	return layout.Dimensions{Size: size}
}
