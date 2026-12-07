package models

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// head is the strip over the tabs: the Gate's switch, where it listens and
// on which port, and who is wired to it.
type head struct {
	power   kit.Toggle
	pending bool
	err     string
	copy    kit.IconPlaque
	edit    widgets.IconOpener

	flash  anim.Tween
	seen   bool
	wasOn  bool
	wasFor string

	port       kit.Dialog
	portField  kit.TextField
	portSave   kit.Plaque
	portCancel kit.Plaque
	portErr    string
	portBusy   bool
	portNeed   need
}

// stripHeight is the head strip's height in dp.
const stripHeight = 68

// foldedStripHeight is the strip's height in dp when it is folded to one line.
const foldedStripHeight = 44

// folded reports a head too narrow for the strip's four cells with a name
// over each: it keeps one line, and the wired harnesses move into the note.
func folded(gtx layout.Context, width int) bool { return width < gtx.Dp(880) }

// submitted reports a Return in a single-line editor.
func submitted(gtx layout.Context, editor *widget.Editor) bool {
	editor.Submit = true
	hit := false
	for {
		event, ok := editor.Update(gtx)
		if !ok {
			return hit
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			hit = true
		}
	}
}

func (h *head) Layout(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, g := env.Th, env.Snap.Gate
	if !h.pending {
		h.power.Value = g.On
	}
	h.updatePort(gtx, env)
	wiredSaid := false
	return column(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions { return h.strip(gtx, env) },
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, h.err) },
		func(gtx layout.Context) layout.Dimensions {
			note, ink := i18n.T("While the Gate is on, connected harnesses send their model requests through it."), th.R.Fg2
			switch {
			case g.On && g.BindError != "":
				note, ink = i18n.Tf("The Gate is on, but it could not take port %d: %s Choose another port.", g.Port, g.BindError), th.R.Stone(palette.Attention)
			case env.Snap.Loaded && g.Providers == 0:
				// the Gate's own words for this state, then what to do about it from here
				note, ink = i18n.T("No model provider is switched on. Turn on one found on this machine, or add a key for a hosted one, in the list below."), th.R.Stone(palette.Attention)
			case !g.On:
				note = i18n.T("The Gate is off, so every harness talks to its own provider. What is set below is kept for when it is on.")
			case folded(gtx, gtx.Constraints.Max.X):
				// the strip has no cell for them here, and the hint is the one sentence a short window can spare
				note, wiredSaid = i18n.T("No harness is wired to the Gate yet."), true
				if len(g.Wired) > 0 {
					note = i18n.Tf("Wired to the Gate: %s.", strings.Join(g.Wired, ", "))
				}
			}
			return wrap(gtx, th, th.T.Detail, ink, note)
		},
		func(gtx layout.Context) layout.Dimensions {
			// when the first line says something else, the wired harnesses get this line of their own
			if wiredSaid || len(g.Wired) == 0 || !folded(gtx, gtx.Constraints.Max.X) {
				return layout.Dimensions{}
			}
			return wrap(gtx, th, th.T.Detail, th.R.Fg2, i18n.Tf("Wired to the Gate: %s.", strings.Join(g.Wired, ", ")))
		},
	)
}

func (h *head) strip(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, g := env.Th, env.Snap.Gate
	width := gtx.Constraints.Max.X
	compact := folded(gtx, width)
	height := gtx.Dp(stripHeight)
	if compact {
		height = gtx.Dp(foldedStripHeight)
	}
	bounds := image.Rect(0, 0, width, height)
	cardSurface(gtx, th, bounds)

	pad := gtx.Dp(th.Sp.S3)
	gateWidth, portWidth, wiredWidth := gtx.Dp(184), gtx.Dp(128), 0
	if compact {
		gateWidth, portWidth = gtx.Dp(208), gtx.Dp(112)
	} else {
		wiredWidth = gtx.Dp(232)
	}
	if width < gtx.Dp(560) {
		gateWidth, portWidth = gtx.Dp(176), gtx.Dp(104)
	}
	endpointWidth := max(0, width-gateWidth-portWidth-wiredWidth)

	state := i18n.T("Off")
	switch {
	case g.On && g.BindError != "":
		state = i18n.T("Port taken")
	case g.On && g.Listening:
		state = i18n.T("Listening")
	case g.On:
		state = i18n.T("Starting")
	}
	if h.pending {
		state = i18n.T("Switching")
	}

	// the switch's cell is lit once when the Gate changes state, then it is still
	h.flash.Duration, h.flash.Ease = 3*th.Motion.Move, anim.EaseChisel
	if !h.seen {
		h.flash.Set(gtx, 0)
		h.seen, h.wasOn, h.wasFor = true, g.On, state
	}
	if g.On != h.wasOn {
		h.flash = anim.Tween{Duration: 3 * th.Motion.Move, Ease: anim.EaseChisel}
		h.flash.Set(gtx, 1)
		h.flash.Set(gtx, 0)
		h.wasOn = g.On
	}
	if lit := h.flash.Value(gtx); lit > 0 {
		cut := gtx.Dp(th.Cut.Mid)
		kit.FillCorners(gtx, th, image.Rect(0, 0, gateWidth, height), cut, 0, 0, cut, palette.WithAlpha(th.R.Select(), lit))
	}

	cell := func(x, cellWidth int, label string, value layout.Widget, action layout.Widget) {
		if x > 0 {
			hair(gtx, th, image.Rect(x, pad, x+px(gtx), height-pad))
		}
		top, row := 0, height
		if !compact {
			labelCall, labelDims := rec(gtx, func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, label) })
			at(gtx, image.Pt(x+pad, pad), labelCall)
			row = height - pad - labelDims.Size.Y - gtx.Dp(6) - gtx.Dp(11)
			top = pad + labelDims.Size.Y + gtx.Dp(6)
		}
		room := cellWidth - 2*pad
		if action != nil {
			free := gtx
			free.Constraints.Min = image.Point{}
			actionCall, actionDims := rec(free, action)
			at(gtx, image.Pt(x+cellWidth-pad-actionDims.Size.X, top+(row-actionDims.Size.Y)/2), actionCall)
			room -= actionDims.Size.X + gtx.Dp(th.Sp.S2)
		}
		valueGtx := gtx
		valueGtx.Constraints = layout.Constraints{Max: image.Pt(max(0, room), height)}
		valueCall, valueDims := rec(valueGtx, value)
		at(gtx, image.Pt(x+pad, top+(row-valueDims.Size.Y)/2), valueCall)
	}

	// a folded strip has no room for a name over each value, so the state stands at the end of the switch's cell
	var stateTag layout.Widget
	if compact {
		stateTag = func(gtx layout.Context) layout.Dimensions { return caps(gtx, th, th.R.Fg2, state) }
	}
	cell(0, gateWidth, state, func(gtx layout.Context) layout.Dimensions {
		h.power.Label = i18n.T("Gate")
		return h.power.Layout(gtx, th)
	}, stateTag)
	if h.power.Changed() {
		h.setOn(env, h.power.Value)
	}

	endpoint, endpointInk := g.Endpoint, th.R.Fg
	if endpoint == "" || !g.Listening {
		endpoint, endpointInk = i18n.T("Not listening"), th.R.Fg3
	}
	h.copy.Kind, h.copy.Small, h.copy.Icon, h.copy.Description = kit.PlaqueQuiet, true, iconCopy, i18n.T("Copy the endpoint")
	if h.copy.Clicked(gtx) && g.Endpoint != "" {
		copyText(gtx, g.Endpoint)
		env.Toast(i18n.T("The Gate's endpoint is on the clipboard."))
	}
	cell(gateWidth, endpointWidth, i18n.T("Endpoint"), func(gtx layout.Context) layout.Dimensions {
		dims := line(gtx, th, mono(th, 13), endpointInk, endpoint)
		named(gtx, image.Rectangle{Max: dims.Size}, i18n.T("Endpoint"), endpoint)
		return dims
	}, func(gtx layout.Context) layout.Dimensions {
		if g.Endpoint == "" {
			gtx = gtx.Disabled()
		}
		return h.copy.Layout(gtx, th)
	})

	h.edit.Kind, h.edit.Small, h.edit.Icon, h.edit.Description = kit.PlaqueQuiet, true, iconEdit, i18n.T("Change the port")
	if h.edit.Clicked(gtx) {
		h.openPort(gtx, g.Port)
	}
	cell(gateWidth+endpointWidth, portWidth, i18n.T("Port"), func(gtx layout.Context) layout.Dimensions {
		dims := line(gtx, th, mono(th, 13), th.R.Fg, strconv.Itoa(g.Port))
		named(gtx, image.Rectangle{Max: dims.Size}, i18n.T("Port"), strconv.Itoa(g.Port))
		return dims
	}, func(gtx layout.Context) layout.Dimensions { return h.edit.Layout(gtx, th) })

	if !compact {
		wired, ink := strings.Join(g.Wired, "  "), th.R.Fg
		if len(g.Wired) == 0 {
			wired, ink = i18n.T("No harness"), th.R.Fg3
		}
		cell(gateWidth+endpointWidth+portWidth, wiredWidth, i18n.T("Wired harnesses"), func(gtx layout.Context) layout.Dimensions {
			dims := line(gtx, th, mono(th, 12), ink, wired)
			named(gtx, image.Rectangle{Max: dims.Size}, i18n.T("Wired harnesses"), wired)
			return dims
		}, nil)
	}
	return layout.Dimensions{Size: bounds.Size()}
}

// setOn follows the switch. The press is kept until the daemon answers, so
// a second one cannot cross it.
func (h *head) setOn(env *pages.Env, on bool) {
	if h.pending {
		h.power.Value = !on
		return
	}
	h.pending, h.err = true, ""
	env.Conn.GateSet(wire.GateSetArgs{On: &on}, func(err error) {
		h.pending = false
		if err != nil {
			h.err = sentence(err)
		}
	})
}

func (h *head) openPort(gtx layout.Context, port int) {
	h.portField.SetText(strconv.Itoa(port))
	h.portErr, h.portBusy = "", false
	h.portNeed.reset()
	h.port.Open, h.port.Opener = true, &h.edit.Clickable
	widgets.Grow(gtx, &h.port, h.edit.Anchor())
	h.portField.Focus(gtx)
}

// updatePort runs the port dialog: its presses, and the window's overlay.
func (h *head) updatePort(gtx layout.Context, env *pages.Env) {
	th := env.Th
	save := h.portSave.Clicked(gtx) || submitted(gtx, &h.portField.Editor)
	if h.portCancel.Clicked(gtx) {
		h.port.Dismiss(gtx)
	}
	port, err := strconv.Atoi(strings.TrimSpace(h.portField.Text()))
	missing := ""
	if err != nil || port < 1024 || port > 65535 {
		missing = i18n.T("A port is a number from 1024 to 65535.")
	}
	if save && h.port.Open && !h.portBusy {
		switch {
		case h.portNeed.holds(gtx, missing, h.portField.Focus):
		case port == env.Snap.Gate.Port:
			h.port.Dismiss(gtx)
		default:
			h.portBusy, h.portErr = true, ""
			env.Conn.GateSet(wire.GateSetArgs{Port: &port}, func(err error) {
				h.portBusy = false
				if err != nil {
					h.portErr = sentence(err)
					return
				}
				h.port.Open = false
			})
		}
	}
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		h.portField.Label, h.portField.Mono, h.portField.Error = i18n.T("Port"), true, h.portErr
		h.portCancel.Kind, h.portCancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		h.portSave.Kind, h.portSave.Label, h.portSave.Busy = widgets.Primary(missing == ""), i18n.T("Save port"), h.portBusy
		return h.port.Layout(gtx, th, i18n.T("The Gate's port"),
			func(gtx layout.Context) layout.Dimensions {
				return column(gtx, th.Sp.S4,
					func(gtx layout.Context) layout.Dimensions {
						return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("The Gate listens on this port on this machine only. Harnesses wired to it are wired again to the new port."))
					},
					func(gtx layout.Context) layout.Dimensions { return h.portField.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return wanted(gtx, th, h.portNeed.said(missing)) },
				)
			},
			func(gtx layout.Context) layout.Dimensions { return h.portCancel.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &h.portSave) },
		)
	})
}

// dialogBody is the shared shape of a dialog's content: parts one under
// another with the kit's gap.
func dialogBody(gtx layout.Context, th *theme.Theme, parts ...layout.Widget) layout.Dimensions {
	return column(gtx, th.Sp.S4, parts...)
}
