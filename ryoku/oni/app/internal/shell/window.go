package shell

import (
	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// runWindow is the window's event loop. It returns when the window closes.
func (r *runtime) runWindow(options Options) error {
	shell := newShell(r, ParseRoute(options.Route))
	window := new(gioapp.Window)
	creation := []gioapp.Option{
		gioapp.Title(i18n.T("Oni")), gioapp.Decorated(false),
		gioapp.Size(unit.Dp(options.Width), unit.Dp(options.Height)),
		gioapp.MinSize(MinWidth, MinHeight), gioapp.MaxSize(1048576, 1048576),
	}
	window.Option(creation...)
	shell.windowAction = func(action system.Action) { window.Perform(action) }
	redraw := &redrawer{window: window}
	defer r.hub.Add(redraw.ask)()

	// a later launch asks this window to show a place and come forward
	opens := make(chan string, 4)
	if options.Opens != nil {
		go func() {
			for route := range options.Opens {
				select {
				case opens <- route:
					redraw.ask()
				case <-r.ctx.Done():
					return
				}
			}
		}()
	}

	var operations op.Ops
	reissued := false
	for {
		switch event := window.Event().(type) {
		case gioapp.ConfigEvent:
			// the sheet's small life at rest runs only in the focused window
			kit.SetFocused(event.Config.Focused)
			if event.Config.Mode == gioapp.Minimized {
				shell.Hide()
			}
			// Gio pads the first map with a fallback title bar; sending the sizes again after the first configure clears it
			if !reissued {
				reissued = true
				window.Option(creation...)
			}
		case gioapp.FrameEvent:
			redraw.frame()
			if shell.takeOpens(opens) {
				window.Perform(system.ActionRaise)
			}
			gtx := gioapp.NewContext(&operations, event)
			shell.Frame(gtx)
			event.Frame(&operations)
		case gioapp.DestroyEvent:
			shell.Hide()
			return event.Err
		}
	}
}
