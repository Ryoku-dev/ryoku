package harnesses

import (
	"fmt"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	iconPlay = kit.Icon(symbols.PlayArrow)
	iconStop = kit.Icon(symbols.Stop)
)

type testStep struct {
	text string
	// at is how far into the run the step was reported; it is read from
	// the frame that first shows the step.
	at      time.Duration
	stamped bool
	enter   anim.Tween
}

// testRun is one test of one harness, from the press to its answer.
type testRun struct {
	running bool
	stopped bool
	cancel  func()
	began   time.Time
	steps   []testStep
	result  wire.HarnessTestResult
	failure string
	took    widgets.Rolling
	reveal  anim.Tween
	shown   bool
}

type testView struct {
	runs        map[string]*testRun
	start, stop kit.Plaque
}

func (p *Page) startTest(env *pages.Env, id string) {
	v := &p.work.test
	if v.runs == nil {
		v.runs = map[string]*testRun{}
	}
	run := &testRun{running: true}
	v.runs[id] = run
	run.cancel = env.Conn.HarnessTest(id,
		func(step string) { run.steps = append(run.steps, testStep{text: step}) },
		func(result wire.HarnessTestResult, err error) {
			run.running = false
			switch {
			case run.stopped:
			case err != nil:
				run.failure = sentence(err)
			default:
				run.result = result
			}
		},
	)
}

func seconds(ms float64) string { return fmt.Sprintf("%.2f s", ms/1000) }

// layoutTest sends one tiny ask and shows it as it happens: each step the
// daemon reports, the time running, then the answer and how long it took.
func (p *Page) layoutTest(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.test
	run := v.runs[h.ID]
	if v.start.Clicked(gtx) && (run == nil || !run.running) {
		p.startTest(env, h.ID)
		run = v.runs[h.ID]
	}
	if v.stop.Clicked(gtx) && run != nil && run.running {
		run.running, run.stopped = false, true
		run.cancel()
	}

	var action layout.Widget
	if run != nil && run.running {
		v.stop.Kind, v.stop.Icon, v.stop.Label = kit.PlaqueTonal, iconStop, i18n.T("Stop the test")
		action = func(gtx layout.Context) layout.Dimensions { return v.stop.Layout(gtx, th) }
	} else {
		v.start.Kind, v.start.Icon, v.start.Label = kit.PlaqueTonal, iconPlay, i18n.T("Send a test ask")
		if run != nil {
			v.start.Label = i18n.T("Test again")
		}
		action = func(gtx layout.Context) layout.Dimensions { return v.start.Layout(gtx, th) }
	}
	// the plaque keeps its place: the run unfolds under it, so it never moves away from the pointer
	intro := prose(th, th.T.Body, th.R.Fg2, i18n.Tf("Oni asks %s for a one-word answer, the way an ask does, and shows what comes back and how long it took.", h.Name))
	if run == nil {
		return column(gtx, intro, gap(th.Sp.S3), action)
	}
	return column(gtx,
		intro, gap(th.Sp.S3), action, gap(th.Sp.S3),
		func(gtx layout.Context) layout.Dimensions { return run.layout(gtx, th) },
	)
}

// layout draws the run on a plate: the steps down the left with the moment
// each arrived, and the outcome under them.
func (r *testRun) layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if r.began.IsZero() {
		r.began = gtx.Now
	}
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S4)
	inner := max(0, width-2*pad)
	stampWidth := gtx.Dp(64)

	body, dims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = inner
		parts := make([]layout.Widget, 0, 2*len(r.steps)+4)
		for index := range r.steps {
			step := &r.steps[index]
			if !step.stamped {
				step.stamped, step.at = true, gtx.Now.Sub(r.began)
				step.enter = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
				step.enter.Set(gtx, 0)
				step.enter.Set(gtx, 1)
			}
			if index > 0 {
				parts = append(parts, gap(th.Sp.S2))
			}
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				arrived := step.enter.Value(gtx)
				defer paint.PushOpacity(gtx.Ops, arrived).Pop()
				defer op.Offset(image.Pt(0, int(float32(gtx.Dp(6))*(1-arrived)))).Push(gtx.Ops).Pop()
				stamp, stampDims := record(gtx, line(th, mono(th, 11), th.R.Fg2, seconds(float64(step.at.Milliseconds()))))
				text, textDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(0, inner-stampWidth)
					return kit.Label{Style: th.T.Detail, Color: th.R.Fg}.Layout(gtx, th, step.text)
				})
				height := max(stampDims.Size.Y, textDims.Size.Y)
				place(gtx, image.Pt(0, (gtx.Sp(th.T.Detail.Line)-stampDims.Size.Y)/2), stamp)
				place(gtx, image.Pt(stampWidth, 0), text)
				return layout.Dimensions{Size: image.Pt(inner, height)}
			})
		}
		if len(r.steps) > 0 {
			parts = append(parts, gap(th.Sp.S3))
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return r.layoutOutcome(gtx, th, stampWidth) })
		return column(gtx, parts...)
	})
	bounds := image.Rect(0, 0, width, dims.Size.Y+2*pad)
	cut := gtx.Dp(th.Cut.Small)
	kit.Fill(gtx, th, bounds, cut, th.R.Field)
	kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(1)), th.R.Edge)
	place(gtx, image.Pt(pad, pad), body)
	return layout.Dimensions{Size: bounds.Size()}
}

// layoutOutcome is the foot of the plate: the clock while the harness is
// asked, then the answer and its time in large figures, or why none came.
func (r *testRun) layoutOutcome(gtx layout.Context, th *theme.Theme, stampWidth int) layout.Dimensions {
	width := gtx.Constraints.Max.X
	switch {
	case r.running:
		// the clock is the only thing that moves while nothing else arrives: ten frames a second are enough for it
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
		elapsed := gtx.Now.Sub(r.began)
		clock, clockDims := record(gtx, line(th, mono(th, 11), th.R.Fg, fmt.Sprintf("%.1f s", elapsed.Seconds())))
		mark, markDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
		})
		height := max(clockDims.Size.Y, markDims.Size.Y)
		place(gtx, image.Pt(0, (height-clockDims.Size.Y)/2), clock)
		place(gtx, image.Pt(stampWidth, (height-markDims.Size.Y)/2), mark)
		return layout.Dimensions{Size: image.Pt(width, height)}
	case r.stopped:
		return prose(th, th.T.Detail, th.R.Fg2, i18n.T("Stopped before an answer came."))(gtx)
	case r.failure != "":
		return prose(th, th.T.Detail, th.R.Jasper, r.failure)(gtx)
	}

	// the outcome comes up once, when it lands
	r.reveal.Duration, r.reveal.Ease = th.Motion.Move, anim.EaseChisel
	if !r.shown {
		r.shown = true
		r.reveal.Set(gtx, 0)
	}
	r.reveal.Set(gtx, 1)
	arrived := r.reveal.Value(gtx)
	defer paint.PushOpacity(gtx.Ops, arrived).Pop()
	defer op.Offset(image.Pt(0, int(float32(gtx.Dp(6))*(1-arrived)))).Push(gtx.Ops).Pop()

	figure := func(label string, value layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return column(gtx, caps(th, th.R.Fg2, label), gap(th.Sp.S1), value)
		}
	}
	r.took.Value, r.took.Format = float64(r.result.Ms), seconds
	took := figure(i18n.T("Time"), func(gtx layout.Context) layout.Dimensions { return r.took.Layout(gtx, th) })
	if !r.result.OK {
		words := r.result.Text
		if words == "" {
			words = i18n.T("The harness gave no answer.")
		}
		return column(gtx, caps(th, th.R.Jasper, i18n.T("No answer")), gap(th.Sp.S1), prose(th, th.T.Detail, th.R.Fg, words))
	}
	share := max(0, width-gtx.Dp(th.Sp.S4)) / 2
	answer := figure(i18n.T("Answer"), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = share
		return line(th, mono(th, 21), th.R.Fg, r.result.Text)(gtx)
	})
	left, leftDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = share
		return answer(gtx)
	})
	right, rightDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = share
		return took(gtx)
	})
	place(gtx, image.Point{}, left)
	place(gtx, image.Pt(share+gtx.Dp(th.Sp.S4), 0), right)
	return layout.Dimensions{Size: image.Pt(width, max(leftDims.Size.Y, rightDims.Size.Y))}
}
