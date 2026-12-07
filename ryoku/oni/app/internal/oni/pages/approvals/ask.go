package approvals

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/wire"
)

// choice is one answer an approval offers.
type choice struct {
	verdict string
	plaque  kit.Plaque
}

// ask is one waiting approval: a group of rows that says what is asked, for
// whom and exactly what, with the answers it offers.
type ask struct {
	approval wire.Approval
	choices  []choice
	subject  command
	// rule is the way to the rule that makes this approval ask.
	rule link
	// sent is the answer on its way; problem the sentence a failed one left.
	sent    string
	problem string
	// open is 1 while the group stands and travels to 0 once it was answered.
	open anim.Tween
	gone bool
}

func newAsk(a wire.Approval) *ask {
	out := &ask{approval: a, choices: make([]choice, len(a.Options))}
	for i, verdict := range a.Options {
		out.choices[i].verdict = verdict
	}
	return out
}

// name is what a screen reader calls the group.
func (a *ask) name() string {
	return a.approval.Title + " " + a.approval.Subject
}

// labelled draws one row of the group: a small label in the gutter and its
// value beside it, the label centred on the value's first line.
func labelled(gtx layout.Context, th *theme.Theme, gutter int, label string, firstLine int, value layout.Widget) layout.Dimensions {
	width := gtx.Constraints.Max.X
	body, bodyDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(max(0, width-gutter), 0), Max: image.Pt(max(0, width-gutter), gtx.Constraints.Max.Y)}
		return value(gtx)
	})
	name, nameDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, gutter-gtx.Dp(th.Sp.S2))
		return caps(gtx, th, th.R.Fg2, label)
	})
	place(gtx, image.Pt(0, max(0, (firstLine-nameDims.Size.Y)/2)), name)
	place(gtx, image.Pt(gutter, 0), body)
	return layout.Dimensions{Size: image.Pt(width, max(bodyDims.Size.Y, nameDims.Size.Y))}
}

// layout draws the group at its full height. lead marks the oldest
// approval, whose "Allow once" is the page's one gold action; first is the
// group under the pane's head, which already keeps its distance. mode is
// how the rule for the approval's class stands, "" when it is not known;
// asker is who asked, named as every page names them.
func (a *ask) layout(gtx layout.Context, th *theme.Theme, zone *time.Location, mode, asker string, lead, first bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Sp.S4)
	gutter := gtx.Dp(92)
	if width < gtx.Dp(520) {
		gutter = gtx.Dp(68)
	}
	rowGap := gtx.Dp(th.Sp.S3)
	approval := a.approval
	risk, notes := riskWords(approval)
	if approval.Kind == "agent" && approval.Risk != "high" {
		// the harness's own command is not one Oni's names can judge
		risk = i18n.T("Oni does not judge a harness's own commands.")
	}
	tone := palette.Idle
	if approval.Risk == "high" {
		tone = palette.Attention
	}

	y := pad
	if first {
		y = gtx.Dp(th.Sp.S2)
	}
	when, whenDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
		return caps(gtx, th, th.R.Fg2, i18n.Tf("Asked %s", time.UnixMilli(approval.Created).In(zone).Format("15:04:05")))
	})
	titleDims := put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-whenDims.Size.X-gtx.Dp(th.Sp.S4))
		return prose(gtx, th, th.T.Row, th.R.Fg, approval.Title)
	})
	place(gtx, image.Pt(width-whenDims.Size.X, y+(gtx.Sp(th.T.Row.Line)-whenDims.Size.Y)/2), when)
	y += titleDims.Size.Y + rowGap

	kind := kindOf(approval)
	steps := []string(nil)
	if kind == kindPlan {
		steps, notes = splitSteps(notes)
	}
	if kind != kindPlain {
		notes = append([]string{kindNote(kind, asker)}, notes...)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return labelled(gtx, th, gutter, i18n.T("Kind"), gtx.Sp(th.T.Label.Line), func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.Label, th.R.Fg, kindWords(kind))
			})
		}).Size.Y + rowGap
	}

	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return labelled(gtx, th, gutter, i18n.T("For"), gtx.Sp(th.T.Label.Line), func(gtx layout.Context) layout.Dimensions {
			who, whoDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.Label, th.R.Fg, asker)
			})
			place(gtx, image.Point{}, who)
			at := whoDims.Size.X + gtx.Dp(th.Sp.S3)
			facts := put(gtx, image.Pt(at, (whoDims.Size.Y-gtx.Sp(mono(th, 10).Line))/2), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-at)
				return line(gtx, th, mono(th, 10), th.R.Fg2, requesterFacts(approval.Requester))
			})
			return layout.Dimensions{Size: image.Pt(at+facts.Size.X, whoDims.Size.Y)}
		})
	}).Size.Y + rowGap

	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return labelled(gtx, th, gutter, i18n.T("Exactly"), 2*gtx.Dp(10)+gtx.Sp(mono(th, 12).Line), func(gtx layout.Context) layout.Dimensions {
			return a.subject.layout(gtx, th, approval.Subject, tone)
		})
	}).Size.Y + rowGap

	if len(steps) > 0 {
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return labelled(gtx, th, gutter, i18n.T("Steps"), gtx.Sp(th.T.Detail.Line), func(gtx layout.Context) layout.Dimensions {
				parts := make([]layout.Widget, len(steps))
				for i, step := range steps {
					parts[i] = func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Detail, th.R.Fg, step) }
				}
				return stack(gtx, gtx.Dp(th.Sp.S1), parts...)
			})
		}).Size.Y + rowGap
	}

	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = width
		return labelled(gtx, th, gutter, i18n.T("Risk"), gtx.Sp(th.T.Detail.Line), func(gtx layout.Context) layout.Dimensions {
			ink := th.R.Fg2
			if tone != palette.Idle {
				ink = th.R.Fg
			}
			return prose(gtx, th, th.T.Detail, ink, risk)
		})
	}).Size.Y

	if len(notes) > 0 {
		y += rowGap
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return labelled(gtx, th, gutter, i18n.T("Note"), gtx.Sp(th.T.Detail.Line), func(gtx layout.Context) layout.Dimensions {
				parts := make([]layout.Widget, len(notes))
				for i, note := range notes {
					parts[i] = func(gtx layout.Context) layout.Dimensions { return prose(gtx, th, th.T.Detail, th.R.Fg, note) }
				}
				return stack(gtx, gtx.Dp(th.Sp.S1), parts...)
			})
		}).Size.Y
	}

	if approval.Class != "" {
		y += rowGap
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = width
			return labelled(gtx, th, gutter, i18n.T("Rule"), gtx.Sp(th.T.Detail.Line), func(gtx layout.Context) layout.Dimensions {
				return a.rule.layout(gtx, th, ruleWords(approval.Class, mode), i18n.T("Opens Rules, where this is set."))
			})
		}).Size.Y
	}

	y += gtx.Dp(th.Sp.S4)
	y += put(gtx, image.Pt(gutter, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-gutter)
		return a.layoutChoices(gtx, th, lead)
	}).Size.Y

	if a.problem != "" {
		y += gtx.Dp(th.Sp.S2)
		y += put(gtx, image.Pt(gutter, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-gutter)
			return prose(gtx, th, th.T.Detail, th.R.Jasper, a.problem)
		}).Size.Y
	}
	y += pad
	named(gtx, image.Rect(0, 0, width, y), a.name(), i18n.Tf("Asked by %s. %s", asker, risk))
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// layoutChoices sets the answers on one line, the ways to allow first and
// Deny at the far end, and wraps them when the group is too narrow.
func (a *ask) layoutChoices(gtx layout.Context, th *theme.Theme, lead bool) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gap := gtx.Dp(th.Sp.S2)
	busy := a.sent != "" || a.gone
	calls := make([]op.CallOp, len(a.choices))
	sizes := make([]image.Point, len(a.choices))
	total := 0
	for i := range a.choices {
		c := &a.choices[i]
		c.plaque.Label = verdictLabel(c.verdict)
		c.plaque.Kind = kit.PlaqueTonal
		if c.verdict == wire.VerdictOnce {
			// the oldest approval carries the page's one gold action; the later ones are outlined, so the difference reads as order
			c.plaque.Kind = kit.PlaqueLine
			if lead {
				c.plaque.Kind = kit.PlaqueGold
			}
		}
		c.plaque.Busy = a.sent == c.verdict && !a.gone
		control := gtx
		// the plaque whose answer is on its way keeps the live context, so its mark is drawn; the rest stand still
		if busy && !c.plaque.Busy {
			control = gtx.Disabled()
		}
		var dims layout.Dimensions
		calls[i], dims = record(control, func(gtx layout.Context) layout.Dimensions { return c.plaque.Layout(gtx, th) })
		sizes[i] = dims.Size
		total += dims.Size.X
	}
	total += gap * max(0, len(a.choices)-1)

	// on one line Deny stands apart at the far end; when they wrap they simply follow each other
	x, y, height := 0, 0, 0
	for i := range a.choices {
		if x > 0 && x+sizes[i].X > width {
			x, y = 0, y+height+gap
			height = 0
		}
		at := image.Pt(x, y)
		if total <= width && a.choices[i].verdict == wire.VerdictDeny && i == len(a.choices)-1 {
			at.X = width - sizes[i].X
		}
		place(gtx, at, calls[i])
		x += sizes[i].X + gap
		height = max(height, sizes[i].Y)
	}
	return layout.Dimensions{Size: image.Pt(width, y+height)}
}
