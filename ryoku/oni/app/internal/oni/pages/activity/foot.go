package activity

import (
	"image"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// foot is the log's own setting under the timeline: whether lines keep
// text, what that means, and the way to the log as it was written.
type foot struct {
	keep kit.Toggle
	raw  widgets.Opener

	// want is the value on its way to the daemon. sending is true until the
	// daemon answered, and settling until its status says the same.
	want              bool
	sending, settling bool
	problem           string
}

// shown is where the switch stands: where the reader put it while the
// change is on its way, and where the daemon says it is otherwise.
func (f *foot) shown(env *pages.Env) bool {
	if f.settling && env.Snap.Status.LogText == f.want {
		f.settling = false
	}
	if f.sending || f.settling {
		return f.want
	}
	return env.Snap.Status.LogText
}

// set sends the reader's choice and keeps the switch there until the
// daemon has followed or refused.
func (f *foot) set(env *pages.Env, on bool) {
	f.want, f.sending, f.settling, f.problem = on, true, false, ""
	env.Conn.SettingsPatch(wire.SettingLogText, on, func(err error) {
		f.sending = false
		if err != nil {
			f.problem = i18n.Tf("The log setting did not change. %s", err.Error())
			return
		}
		f.settling = true
		env.Conn.Refresh()
	})
}

// layout draws the foot across the width it is given and reports whether
// the raw log was asked for.
func (f *foot) layout(gtx layout.Context, env *pages.Env) (layout.Dimensions, bool) {
	th := env.Th
	width := gtx.Constraints.Max.X
	on := f.shown(env)
	fill(gtx, image.Rect(0, 0, width, 1), th.R.Vein)
	top := gtx.Dp(th.Sp.S3)

	f.raw.Kind, f.raw.Small, f.raw.Icon, f.raw.Label = kit.PlaqueTonal, true, iconRaw, i18n.T("Open the raw log")
	asked := f.raw.Clicked(gtx)

	f.keep.Label, f.keep.Value = i18n.T("Keep text of tool calls and asks in the log"), on
	switchGtx := gtx
	if f.sending {
		// held while the change is on its way, so a second press cannot cross it
		switchGtx = gtx.Disabled()
	}
	toggle, toggleDims := record(switchGtx, func(gtx layout.Context) layout.Dimensions { return f.keep.Layout(gtx, th) })
	if f.keep.Changed() {
		f.set(env, f.keep.Value)
	}
	button, buttonDims := record(gtx, func(gtx layout.Context) layout.Dimensions { return f.raw.Layout(gtx, th) })

	// the switch and the plaque stand in one row; each is centred in the taller, so neither sits closer to the rule
	rowHeight := max(toggleDims.Size.Y, buttonDims.Size.Y)
	place(gtx, image.Pt(0, top+(rowHeight-toggleDims.Size.Y)/2), toggle)
	if f.sending {
		put(gtx, image.Pt(toggleDims.Size.X+gtx.Dp(th.Sp.S3), top+(rowHeight-gtx.Dp(16))/2), func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 16}.Layout(gtx, th)
		})
	}
	says := i18n.T("Kept: short snippets of tool calls, asks and errors, with secrets redacted. Never kept: selected text, pictures, what is typed for you and anything stored in Kura.")
	if !on {
		says = i18n.T("New lines keep facts only: what ran, who asked, how it ended and how long it took. Lines written while text was on keep it until they are seven days old.")
	}
	// a narrow stage has little height to give: the note is one line there, and the whole sentence stays in the wide one
	textWidth := min(width, gtx.Dp(760))
	if width < gtx.Dp(narrowBelow) {
		textWidth = width
		says = i18n.T("Kept: short snippets, secrets redacted. Never kept: selected text, pictures, typing, Kura.")
		if !on {
			says = i18n.T("New lines keep facts only. Older lines keep their text until they are seven days old.")
		}
	}
	// the sentence stands under the row of the switch and the plaque, so it may run under both
	y := top + rowHeight + gtx.Dp(th.Sp.S2)
	y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = textWidth
		return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 3}.Layout(gtx, th, says)
	}).Size.Y
	if f.problem != "" {
		y += gtx.Dp(th.Sp.S1)
		y += put(gtx, image.Pt(0, y), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = textWidth
			return kit.Label{Style: th.T.Detail, Color: toneInk(th, palette.Failed), MaxLines: 3}.Layout(gtx, th, f.problem)
		}).Size.Y
	}
	place(gtx, image.Pt(width-buttonDims.Size.X, top+(rowHeight-buttonDims.Size.Y)/2), button)
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(th.Sp.S4))}, asked
}
