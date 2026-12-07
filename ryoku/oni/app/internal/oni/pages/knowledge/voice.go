package knowledge

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// settleFor is how long the switch keeps the value the daemon agreed to
// while its status has not said so yet. The answer and the status travel on
// two connections, so the status may be a moment behind.
const settleFor = 2 * time.Second

// voice is the voice command: its switch and the keys that start it.
type voice struct {
	toggle kit.Toggle
	// pending is true from a press on the switch until the daemon answered.
	pending bool
	failed  string
	// agreed marks an answer that arrived since the last frame; holding
	// keeps want on the switch until the status follows or until passes.
	agreed  bool
	holding bool
	want    bool
	until   time.Time
}

// set follows the switch. The press is kept until the daemon answers, so a
// second one cannot cross it.
func (v *voice) set(env *pages.Env, on bool) {
	v.pending, v.failed = true, ""
	env.Conn.SettingsPatch(wire.SettingVoiceCommand, on, func(err error) {
		v.pending = false
		if err != nil {
			v.failed = sentence(err)
			return
		}
		v.agreed, v.want = true, on
	})
}

func (v *voice) Layout(gtx layout.Context, env *pages.Env, n int) layout.Dimensions {
	th := env.Th
	on := env.Snap.Status.VoiceCommand
	if v.agreed {
		v.agreed, v.holding, v.until = false, true, gtx.Now.Add(settleFor)
	}
	if v.holding {
		if on == v.want || !gtx.Now.Before(v.until) {
			v.holding = false
		} else {
			gtx.Execute(op.InvalidateCmd{At: v.until})
		}
	}
	if !v.pending && !v.holding {
		v.toggle.Value = on
	}

	return section(gtx, th, i18n.T("Voice"), n,
		func(gtx layout.Context) layout.Dimensions {
			v.toggle.Label = i18n.T("Voice command")
			control := gtx
			if v.pending {
				control = gtx.Disabled()
			}
			switchCall, switchDims := record(control, func(gtx layout.Context) layout.Dimensions { return v.toggle.Layout(gtx, th) })
			if v.toggle.Changed() {
				v.set(env, v.toggle.Value)
			}
			height := switchDims.Size.Y
			place(gtx, image.Pt(0, 0), switchCall)
			if v.pending {
				put(gtx, image.Pt(switchDims.Size.X+gtx.Dp(th.Sp.S3), (height-gtx.Dp(14))/2), func(gtx layout.Context) layout.Dimensions {
					return kit.Working{Active: true, Size: 14}.Layout(gtx, th)
				})
			}
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
		},
		func(gtx layout.Context) layout.Dimensions {
			// the keys are fixed, not a choice, so they are a statement and not a
			// control: a label and its value, as the code index says where Prowl
			// is. Plates would read as buttons in every design. They are set back
			// while the command is off.
			ink := th.R.Fg
			if !v.toggle.Value {
				ink = th.R.Fg2
			}
			hold, holdDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return caps(gtx, th, th.R.Fg2, i18n.T("Hold"))
			})
			keys, keysDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
				return line(gtx, th, th.T.MonoSm, ink, i18n.T("Alt + Ctrl"))
			})
			height := max(holdDims.Size.Y, keysDims.Size.Y)
			place(gtx, image.Pt(0, (height-holdDims.Size.Y)/2), hold)
			x := holdDims.Size.X + gtx.Dp(6)
			place(gtx, image.Pt(x, (height-keysDims.Size.Y)/2), keys)
			named(gtx, image.Rect(0, 0, x+keysDims.Size.X, height), i18n.T("Shortcut"), i18n.T("Hold Alt and Ctrl"))
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
		},
		func(gtx layout.Context) layout.Dimensions {
			said := i18n.T("Say what you want, then let go. Oni runs what it heard as an ask.")
			if !v.toggle.Value {
				said = i18n.T("While this is off, holding Alt and Ctrl does nothing for Oni.")
			}
			return prose(gtx, th, th.T.Detail, th.R.Fg2, said)
		},
		func(gtx layout.Context) layout.Dimensions {
			if v.failed == "" {
				return layout.Dimensions{}
			}
			return prose(gtx, th, th.T.Detail, th.R.Stone(palette.Failed), v.failed)
		},
	)
}
