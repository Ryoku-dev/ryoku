package prompt

import (
	"image"
	"math"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// kuraMark is Kura's sign: the kanji for a storehouse, set in type.
const kuraMark = "蔵"

// shake is how long a refused field moves.
const shake = 360 * time.Millisecond

// view is the prompt's one screen.
type view struct {
	session *Session
	field   kit.TextField
	primary kit.Plaque
	bind    kit.Plaque
	deny    kit.Plaque
	cancel  kit.Plaque

	focused  bool
	refusals int
	shook    time.Time
	missing  bool
}

func newView(session *Session) *view {
	v := &view{session: session}
	v.field.Secret = true
	v.field.Submit = true
	return v
}

// primaryLabel words the main action for the question asked.
func primaryLabel(request Request) string {
	switch request.Kind {
	case KindUnlock:
		return i18n.T("Unlock")
	case KindReveal:
		return i18n.T("Show it")
	case KindSetup:
		return i18n.T("Set the passphrase")
	}
	return i18n.T("Allow once")
}

func offers(request Request, choice string) bool {
	for _, offered := range request.Choices {
		if offered == choice {
			return true
		}
	}
	return false
}

// submit sends what is typed with a choice, or says the field is empty.
func (v *view) submit(choice string) {
	passphrase := v.field.Text()
	if passphrase == "" {
		v.missing = true
		return
	}
	v.missing = false
	v.session.Submit(passphrase, choice)
	// the editor is the only other place the passphrase lives
	v.field.SetText("")
}

// Layout draws the prompt and acts on its controls.
func (v *view) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	request, state := v.session.Request(), v.session.State()
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, th.Planes().Side, clip.Rect{Max: size}.Op())

	// while the keeper checks an answer, and once it is over, nothing takes a key or a press
	live := gtx
	if state.Waiting || state.Outcome != Open {
		live = gtx.Disabled()
	}
	choice := ""
	if offers(request, ChoiceOnce) {
		choice = ChoiceOnce
	}
	for {
		event, ok := v.field.Update(live)
		if !ok {
			break
		}
		if _, submitted := event.(widget.SubmitEvent); submitted {
			v.submit(choice)
		}
	}
	if v.primary.Clicked(live) {
		v.submit(choice)
	}
	if v.bind.Clicked(live) {
		v.submit(ChoiceBind)
	}
	if v.deny.Clicked(live) {
		v.session.Deny()
	}
	if v.cancel.Clicked(live) {
		v.session.Cancel()
	}
	for {
		raw, ok := live.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if pressed, ok := raw.(key.Event); ok && pressed.State == key.Press {
			v.session.Cancel()
		}
	}
	if state.Refusals != v.refusals {
		v.refusals, v.shook = state.Refusals, gtx.Now
		v.field.SetText("")
		v.field.Focus(gtx)
	}
	if !v.focused {
		v.focused = true
		v.field.Focus(gtx)
	}

	inset := gtx.Dp(th.Sp.S1)
	pane := image.Rectangle{Min: image.Pt(inset, inset), Max: size.Sub(image.Pt(inset, inset))}
	offset := op.Offset(pane.Min).Push(gtx.Ops)
	defer offset.Pop()
	gtx.Constraints = layout.Exact(pane.Size())
	return kit.Pane{Kind: kit.PanePage}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			controls := func(gtx layout.Context) layout.Context {
				if !live.Enabled() {
					return gtx.Disabled()
				}
				return gtx
			}
			// one block, centred: a plain unlock is short and a full approval fills the window
			return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceSides}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, th, request) }),
				layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layoutSubject(gtx, th, request) }),
				layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutField(controls(gtx), th, request, state) }),
				layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutActions(controls(gtx), th, request, state) }),
			)
		})
	})
}

// layoutHead is the mark, the question and its explanation.
func (v *view) layoutHead(gtx layout.Context, th *theme.Theme, request Request) layout.Dimensions {
	return layout.Flex{Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(36)
			bounds := image.Rectangle{Max: image.Pt(side, side)}
			kit.Fill(gtx, th, bounds, int(float32(side)*tokens.SizeBrandCutRatio+.5), th.R.Sel)
			macro := op.Record(gtx.Ops)
			measure := gtx
			measure.Constraints = layout.Constraints{Max: image.Pt(2*side, 2*side)}
			glyph := unit.Sp(gtx.Metric.PxToSp(side) * .56)
			material := op.Record(gtx.Ops)
			paint.ColorOp{Color: th.R.OnSel}.Add(gtx.Ops)
			drawn := widget.Label{MaxLines: 1}.Layout(measure, th.Shaper, th.T.Mono.Face, glyph, kuraMark, material.Stop())
			call := macro.Stop()
			at := op.Offset(image.Pt((side-drawn.Size.X)/2, (side-drawn.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			at.Pop()
			return layout.Dimensions{Size: bounds.Max}
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Title, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, request.Title)
				}),
			}
			// the window is small: the first two lines of the keeper's explanation, two rows each at most
			for _, text := range request.Lines[:min(len(request.Lines), 2)] {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, text)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}),
	)
}

// layoutSubject names who asks, for what and where it would go, exactly as
// the keeper gave them.
func layoutSubject(gtx layout.Context, th *theme.Theme, request Request) layout.Dimensions {
	rows := [][2]string{
		{i18n.T("Asked by"), request.Requester}, {i18n.T("Item"), request.Item}, {i18n.T("Target"), request.Target},
	}
	var children []layout.FlexChild
	for _, row := range rows {
		if row[1] == "" {
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(84)
					return kit.LayoutSpacedCaps(gtx, th, th.T.MonoSm, th.R.Fg2, 1.2, row[0])
				}),
				layout.Flexed(1, kit.Text(th, th.T.Mono, th.R.Fg, row[1])),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutField is the passphrase field with the keeper's refusal under it.
// A refusal shakes the field once; reduced motion leaves it still.
func (v *view) layoutField(gtx layout.Context, th *theme.Theme, request Request, state State) layout.Dimensions {
	v.field.Label = i18n.T("Passphrase")
	v.field.Help = ""
	if request.Attempt > 1 || state.Refusals > 0 {
		v.field.Help = i18n.Tf("Attempt %d.", request.Attempt+state.Refusals)
	}
	switch {
	case v.missing:
		v.field.Error = i18n.T("Type the passphrase first.")
	case state.Message != "" && state.Left == 1:
		v.field.Error = i18n.Tf("%s One try is left.", state.Message)
	case state.Message != "" && state.Left > 1:
		v.field.Error = i18n.Tf("%s %d tries are left.", state.Message, state.Left)
	default:
		v.field.Error = state.Message
	}
	shift := 0
	if !v.shook.IsZero() && !anim.Reduced() {
		if elapsed := gtx.Now.Sub(v.shook); elapsed < shake {
			progress := float64(elapsed) / float64(shake)
			shift = int(float64(gtx.Dp(6)) * math.Sin(progress*6*math.Pi) * (1 - progress))
			gtx.Execute(op.InvalidateCmd{})
		} else {
			v.shook = time.Time{}
		}
	}
	offset := op.Offset(image.Pt(shift, 0)).Push(gtx.Ops)
	defer offset.Pop()
	return v.field.Layout(gtx, th)
}

// layoutActions is the row of answers: the one gold action first, Cancel last.
func (v *view) layoutActions(gtx layout.Context, th *theme.Theme, request Request, state State) layout.Dimensions {
	v.primary.Kind, v.primary.Label, v.primary.Busy = kit.PlaqueGold, primaryLabel(request), state.Waiting
	v.bind.Kind, v.bind.Label = kit.PlaqueLine, i18n.T("Allow and bind")
	v.deny.Kind, v.deny.Label = kit.PlaqueLine, i18n.T("Deny")
	v.cancel.Kind, v.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.primary.Layout(gtx, th) }),
	}
	add := func(plaque *kit.Plaque) {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: unit.Dp(tokens.SizePlaqueGap)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return plaque.Layout(gtx, th) }),
		)
	}
	if offers(request, ChoiceBind) {
		add(&v.bind)
	}
	if offers(request, ChoiceDeny) {
		add(&v.deny)
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.cancel.Layout(gtx, th) }))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
