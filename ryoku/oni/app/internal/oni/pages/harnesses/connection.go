package harnesses

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

type connectionView struct {
	connect, disconnect, check kit.Plaque
}

// layoutConnection is whether the harness is on this machine, what Oni put
// into it, and the plaques that put it there or take it out.
func (p *Page) layoutConnection(gtx layout.Context, env *pages.Env, h wire.Harness) layout.Dimensions {
	th, v := env.Th, &p.work.connection
	link, check := p.reg.slot(h.ID, slotLink), p.reg.slot(h.ID, slotCheck)
	// a plaque drawn waiting still hears a press: it takes the reader to what has to happen first
	if v.connect.Clicked(gtx) {
		if h.Installed {
			p.send(env.Conn, h.ID, slotLink, wire.OpHarnessConnect, wire.IDArgs{ID: h.ID}, nil)
		} else {
			gtx.Execute(key.FocusCmd{Tag: &v.check.Clickable})
		}
	}
	if v.disconnect.Clicked(gtx) {
		p.send(env.Conn, h.ID, slotLink, wire.OpHarnessDisconnect, wire.IDArgs{ID: h.ID}, nil)
	}
	if v.check.Clicked(gtx) {
		p.check(env.Conn, h.ID)
	}

	installed := i18n.Tf("Version %s", h.Version)
	switch {
	case !h.Installed:
		installed = i18n.T("Not found on this machine")
	case h.Version == "":
		installed = i18n.T("Found, version unknown")
	}
	rows := []fact{
		{i18n.T("Installed"), line(th, th.T.Body, th.R.Fg, installed)},
		{i18n.T("Command"), line(th, mono(th, 12), th.R.Fg, h.Command)},
	}
	switch paths := files(h); {
	case len(h.Files) > 0:
		rows = append(rows, fact{i18n.T("Oni's files"), func(gtx layout.Context) layout.Dimensions { return fileStates(gtx, th, h.Files) }})
	case len(paths) > 0:
		// nothing is installed yet: where connecting would write, from the record
		rows = append(rows, fact{i18n.T("Oni's files"), func(gtx layout.Context) layout.Dimensions {
			parts := make([]layout.Widget, 0, len(paths)+2)
			for _, path := range paths {
				parts = append(parts, line(th, mono(th, 12), th.R.Fg2, path))
			}
			parts = append(parts, gap(4), line(th, th.T.Detail, th.R.Fg2, i18n.T("Not written yet.")))
			return column(gtx, parts...)
		}})
	}

	// the daemon's note is the step still open: a plugin to enable, files to write again
	var note layout.Widget
	if h.Note != "" && connectedLevel(h) == levelWarn {
		note = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S3), callout(th, palette.Attention, h.Note))
		}
	}

	var actions []layout.Widget
	connected := h.Connected != wire.ConnectedNo
	if h.Connected != wire.ConnectedYes {
		v.connect.Kind, v.connect.Label, v.connect.Busy = widgets.Primary(h.Installed), i18n.T("Connect"), link.busy
		if connected {
			v.connect.Kind, v.connect.Label = kit.PlaqueTonal, i18n.T("Connect again")
		}
		actions = append(actions, func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &v.connect) })
	}
	if connected {
		v.disconnect.Kind, v.disconnect.Label, v.disconnect.Busy = kit.PlaqueTonal, i18n.T("Disconnect"), link.busy
		actions = append(actions, func(gtx layout.Context) layout.Dimensions { return v.disconnect.Layout(gtx, th) })
	}
	v.check.Kind, v.check.Icon, v.check.Label, v.check.Busy = kit.PlaqueQuiet, iconRefresh, i18n.T("Check again"), check.busy
	actions = append(actions, func(gtx layout.Context) layout.Dimensions { return v.check.Layout(gtx, th) })

	var hint layout.Widget
	if !h.Installed {
		hint = func(gtx layout.Context) layout.Dimensions {
			return column(gtx, gap(th.Sp.S2), prose(th, th.T.Detail, th.R.Fg2,
				i18n.Tf("Install %s so that the command above is on PATH, then check again.", h.Name)))
		}
	}
	return column(gtx,
		facts(th, rows...), note, gap(th.Sp.S3),
		beside(th.Sp.S2, actions...), hint,
		fault(th, link.failure), fault(th, check.failure),
	)
}

// fileStates lists what connecting installed. A file as Oni wrote it needs
// no word of its own: when every one is, a single line says so, and a state
// stands beside a file only where it differs. The states share one column,
// so the eye runs down it and stops at the one that needs a look.
func fileStates(gtx layout.Context, th *theme.Theme, list []wire.HarnessFile) layout.Dimensions {
	width := gtx.Constraints.Max.X
	type row struct {
		path, state         op.CallOp
		pathSize, stateSize image.Point
		differs             bool
	}
	rows := make([]row, len(list))
	widestState, differing := 0, 0
	for index, file := range list {
		words, look := fileWords(file.State)
		if !look {
			continue
		}
		state, stateDims := record(gtx, caps(th, th.R.Stone(palette.Attention), words))
		widestState = max(widestState, stateDims.Size.X)
		rows[index].state, rows[index].stateSize, rows[index].differs = state, stateDims.Size, true
		differing++
	}
	between := 0
	if differing > 0 {
		between = gtx.Dp(th.Sp.S4)
	}
	widest := 0
	for index, file := range list {
		path, pathDims := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-widestState-between)
			return line(th, mono(th, 12), th.R.Fg, file.Path)(gtx)
		})
		widest = max(widest, pathDims.Size.X)
		rows[index].path, rows[index].pathSize = path, pathDims.Size
	}
	y := 0
	for index, r := range rows {
		if index > 0 {
			y += gtx.Dp(6)
		}
		height := max(r.pathSize.Y, r.stateSize.Y)
		place(gtx, image.Pt(0, y+(height-r.pathSize.Y)/2), r.path)
		if r.differs {
			place(gtx, image.Pt(widest+between, y+(height-r.stateSize.Y)/2), r.state)
		}
		y += height
	}
	if differing == 0 {
		y += gtx.Dp(6)
		note, noteDims := record(gtx, line(th, th.T.Detail, th.R.Fg2, i18n.T("Everything here is as Oni wrote it.")))
		place(gtx, image.Pt(0, y), note)
		y += noteDims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}
