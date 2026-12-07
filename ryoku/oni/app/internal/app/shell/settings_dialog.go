package shell

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

func (s *uiShell) workspacePlace() Place {
	r := s.router
	if r.Tab != protocol.TabSettings {
		return r.Current()
	}
	for i := r.historyAt - 1; i >= 0; i-- {
		if place := r.history[i]; place.Tab != protocol.TabSettings {
			return place
		}
	}
	return Place{Tab: protocol.TabAsk}
}

func (s *uiShell) dismissSettings(gtx layout.Context) {
	r := s.router
	for i := r.historyAt - 1; i >= 0; i-- {
		if place := r.history[i]; place.Tab != protocol.TabSettings {
			// The workspace remained mounted, so don't reopen its document or reset its composer.
			r.historyAt = i
			r.Tab, r.Session = place.Tab, place.Session
			r.invalidateNow()
			s.restoreWorkspaceFocus(gtx, place.Tab)
			return
		}
	}
	r.Replace(Place{Tab: protocol.TabAsk})
	s.restoreWorkspaceFocus(gtx, protocol.TabAsk)
}

func (s *uiShell) restoreWorkspaceFocus(gtx layout.Context, tab string) {
	if homed, ok := s.page(tab).(env.Homed); ok {
		gtx.Execute(key.FocusCmd{Tag: homed.FocusHome()})
	}
}

const (
	settingsMaxWidth     = 1280
	settingsMaxHeight    = 960
	settingsHeaderHeight = 48
	settingsSidebarWidth = 240
	settingsWideMinWidth = 800
)

// Window insets follow the reference's full-size dialog, not the confirmation-dialog padding.
func settingsWindowInset(gtx layout.Context) unit.Dp {
	if gtx.Constraints.Max.X >= gtx.Dp(1024) && gtx.Constraints.Max.Y >= gtx.Dp(768) {
		return 40
	}
	return 24
}

func (s *uiShell) layoutSettings(gtx layout.Context, e *env.Env) bool {
	open := s.router.Tab == protocol.TabSettings
	dialog := &s.settingsDialog
	dialog.Open = open
	inset := settingsWindowInset(gtx)
	dialog.Width = min(settingsMaxWidth, gtx.Metric.PxToDp(gtx.Constraints.Max.X)-2*inset)
	height := min(gtx.Dp(settingsMaxHeight), max(0, gtx.Constraints.Max.Y-2*gtx.Dp(inset)))
	if s.settingsChild {
		gtx = gtx.Disabled()
	}
	th := e.Theme.Theme
	dialog.Layout(gtx, th, "", func(gtx layout.Context) layout.Dimensions {
		// The panel runs to the dialog's edges: it reaches back over the
		// dialog's padding, keeps to its cut and draws the hairline again on top.
		padding := gtx.Dp(tokens.SizeDialogPadding)
		inner := image.Pt(gtx.Constraints.Max.X, min(gtx.Constraints.Max.Y, max(0, height-2*padding)))
		bounds := image.Rect(0, 0, inner.X+2*padding, inner.Y+2*padding)
		cut := gtx.Dp(th.Cut.Large)
		offset := op.Offset(image.Pt(-padding, -padding)).Push(gtx.Ops)
		area := clip.Outline{Path: kit.Shape(gtx, th, bounds, cut, cut, cut, cut)}.Op().Push(gtx.Ops)
		panel := gtx
		panel.Constraints = layout.Exact(bounds.Max)
		s.settingsPanel(panel, e)
		area.Pop()
		kit.Stroke(gtx, th, bounds, cut, max(1, gtx.Dp(tokens.SizeHairline)), th.R.Vein)
		offset.Pop()
		return layout.Dimensions{Size: inner}
	})
	if open && !dialog.Open {
		s.dismissSettings(gtx)
	}
	return dialog.Open
}

func (s *uiShell) settingsPanel(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	size := gtx.Constraints.Max
	planes := th.Planes()
	hairline := max(1, gtx.Dp(1))
	wide := size.X >= gtx.Dp(settingsWideMinWidth)
	left := 0
	look.FillRect(gtx, image.Rectangle{Max: size}, planes.Pane)
	s.settings.ListShown(wide)
	if wide {
		left = gtx.Dp(settingsSidebarWidth)
		look.FillRect(gtx, image.Rect(0, 0, left, size.Y), th.R.Stone3)
		look.FillRect(gtx, image.Rect(left-hairline, 0, left, size.Y), th.R.Vein)
		look.Place(gtx, image.Rect(0, 0, left-hairline, size.Y), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: th.Sp.S3, Right: th.Sp.S3, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.settings.List(gtx, e).Dimensions
			})
		})
	}
	top := min(gtx.Dp(settingsHeaderHeight), size.Y)
	look.Place(gtx, image.Rect(left, 0, size.X, top), func(gtx layout.Context) layout.Dimensions {
		return s.settingsHeader(gtx, th, wide)
	})
	look.FillRect(gtx, image.Rect(left, top-hairline, size.X, top), th.R.Vein)
	look.Place(gtx, image.Rect(left, top, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.settings.Content(gtx, e)
	})
	return layout.Dimensions{Size: size}
}

func (s *uiShell) settingsHeader(gtx layout.Context, th *look.Theme, wide bool) layout.Dimensions {
	close := &s.settingsClose
	close.Kind, close.Small, close.Icon, close.Description = kit.PlaqueQuiet, true, look.Icon.Close, i18n.T("Close settings")
	if close.Clicked(gtx) {
		s.settingsDialog.Dismiss(gtx)
	}
	return layout.Inset{Left: th.Sp.S4, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Body, th.R.Fg2, i18n.T("Settings"))),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if !wide {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return layout.Inset{Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.RawText(th.Theme, th.T.Body, th.R.Fg3, "/")),
						layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
						layout.Flexed(1, kit.RawText(th.Theme, th.T.Row, th.R.Fg, s.settings.SectionTitle())),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return close.Layout(gtx, th.Theme) }),
		)
	})
}
