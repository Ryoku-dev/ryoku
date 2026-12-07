package settings

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/desktop"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
)

// the look is the desktop's: Rashin names what it wears and leads to Ryoku Settings › Style, only the zoom is its own
type appearancePanel struct {
	style kit.Plaque
	zoom  kit.Stepper
}

// the style the window wears now, in a few words: its design, its colours, light or dark
func styleSummary(th *look.Theme) string {
	desk := th.Desktop
	style := i18n.T("Lithic")
	switch desk.Design {
	case design.Material:
		style = i18n.T("Material")
	case design.Adwaita:
		style = i18n.T("Adwaita")
	case design.Fluent:
		style = i18n.T("Fluent")
	}
	colours := i18n.T("Ryoku colours")
	if desk.Colours == palette.Wallpaper {
		colours = i18n.T("wallpaper colours")
	}
	mode := i18n.T("light")
	if th.R.Dark {
		mode = i18n.T("dark")
	}
	return look.Clauses(style, colours, mode)
}

func (p *Page) layoutAppearance(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	a := &p.appearance
	a.style.Kind, a.style.Small, a.style.Label, a.style.Icon = kit.PlaqueQuiet, true, i18n.T("Open Style"), look.Icon.OpenInNew
	if a.style.Clicked(gtx) && e.Desktop.Launch != nil {
		request := desktop.LaunchRequest{Name: "ryoku-shell", Args: []string{"hub", "open", "style"}, Front: image.Pt(1100, 820)}
		e.Desktop.Launch(request, func(err error) {
			if err != nil {
				e.Notify(i18n.T("Could not open Ryoku Settings"))
			}
		})
	}
	a.zoom.Value, a.zoom.Min, a.zoom.Max, a.zoom.Step, a.zoom.Unit = e.Zoom, state.MinZoom, state.MaxZoom, state.ZoomStep, i18n.T("%")
	rows := []look.Setting{
		{
			Title:   i18n.T("Style"),
			Detail:  i18n.Tf("%s, set for every Ryoku app in Ryoku Settings", styleSummary(th)),
			Control: func(gtx layout.Context) layout.Dimensions { return a.style.Layout(gtx, th.Theme) },
		},
		{
			Title:   i18n.T("Zoom"),
			Detail:  i18n.T("Ctrl + and Ctrl - change it anywhere, Ctrl 0 sets it back"),
			Changed: p.changed.zoom,
			Reset:   func() { e.SetZoom(state.DefaultZoom) },
			Control: func(gtx layout.Context) layout.Dimensions {
				dimensions := a.zoom.Layout(gtx, th.Theme)
				if a.zoom.Changed() {
					e.SetZoom(a.zoom.Value)
				}
				return dimensions
			},
		},
	}
	return group(th, i18n.T("Look"), "", rows, nil)(gtx)
}
