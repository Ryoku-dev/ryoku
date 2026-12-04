package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var navigationIcons = func() map[string]*widget.Icon {
	out := map[string]*widget.Icon{}
	for name, data := range map[string][]byte{
		viewBrowse:   icons.ActionViewModule,
		viewRyostore: icons.ActionExtension, viewPreferences: icons.ActionSettings,
		viewInstalled: icons.ActionCheckCircle, viewUpdates: icons.ActionAutorenew,
		"search": icons.ActionSearch, "collapse": icons.NavigationChevronLeft, "expand": icons.NavigationChevronRight,
		"tree-open": icons.NavigationExpandMore, "tree-closed": icons.NavigationChevronRight,
	} {
		icon, err := widget.NewIcon(data)
		if err == nil {
			out[name] = icon
		}
	}
	return out
}()

func (a *App) navigation(gtx layout.Context, compact bool) layout.Dimensions {
	fill(gtx, shapeTheme.Planes().Side)
	return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.collapseButton.Clicked(gtx) {
					a.collapsed = !compact
					a.navigationExpanded = compact
				}
				height := gtx.Dp(40)
				gtx.Constraints.Min.Y = height
				gtx.Constraints.Max.Y = height
				if compact {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.navHeaderButton(gtx, "expand", "Expand navigation")
					})
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						size := gtx.Dp(20)
						gtx.Constraints.Min = image.Pt(size, size)
						gtx.Constraints.Max = gtx.Constraints.Min
						return widget.Image{Src: ryokuMark, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = 0
						return mediumLabel(a.theme, 11, "R Y O M A R K E T", colors.subtle).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.navHeaderButton(gtx, "collapse", "Collapse navigation")
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if compact {
					if a.searchButton.Clicked(gtx) {
						a.collapsed = false
						a.navigationExpanded = true
						if a.view != viewBrowse && a.view != viewRyostore {
							a.navigate(viewRyostore)
						}
						a.navSearchFocus = true
						gtx.Execute(op.InvalidateCmd{})
					}
					return a.railAction(gtx, &a.searchButton, "search", "Search", true, false)
				}
				if a.navSearchFocus {
					a.navSearchFocus = false
					if a.view == viewBrowse && a.applicationsAvailable() {
						a.query.Focus(gtx)
					} else {
						a.ryostoreView.query.Focus(gtx)
					}
				}
				gtx.Constraints.Min.Y = gtx.Dp(36)
				gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
				if a.view == viewBrowse && a.applicationsAvailable() {
					return a.searchBox(gtx)
				}
				return a.ryostoreView.query.Layout(gtx, shapeTheme)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.storeNavigation(gtx, compact)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.preferencesButton.Clicked(gtx) {
					a.navigate(viewPreferences)
				}
				return a.railAction(gtx, &a.preferencesButton, viewPreferences, "Preferences", compact, a.view == viewPreferences)
			}),
		)
	})
}

func (a *App) navHeaderButton(gtx layout.Context, id, name string) layout.Dimensions {
	hover := a.navMotion.Value(gtx, "hover:"+id, a.collapseButton.Hovered() || gtx.Focused(&a.collapseButton), 120*time.Millisecond, a.reducedMotion.Value)
	bg := blendColor(shapeTheme.Planes().Side, colors.bright, float64(hover)*0.06)
	size := gtx.Dp(30)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return a.collapseButton.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		return roundedBackground(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				iconSize := gtx.Dp(16)
				gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
				return navigationIcons[id].Layout(gtx, blendColor(colors.dim, colors.bright, float64(hover)))
			})
		})
	})
}

func (a *App) railAction(gtx layout.Context, click *widget.Clickable, id, name string, compact, selected bool) layout.Dimensions {
	hover := a.navMotion.Value(gtx, "hover:"+id, click.Hovered() || gtx.Focused(click), 120*time.Millisecond, a.reducedMotion.Value)
	active := a.navMotion.Value(gtx, "selected:"+id, selected, 240*time.Millisecond, a.reducedMotion.Value)
	bg := blendColor(shapeTheme.Planes().Side, desktop.Roles.Select(), float64(active))
	bg = blendColor(bg, colors.bright, float64(hover)*0.06)
	fg := blendColor(colors.subtle, desktop.Roles.OnContainer, float64(active))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return roundedBackground(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(34)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if compact {
					size := gtx.Dp(18)
					gtx.Constraints.Min = image.Pt(size, size)
					gtx.Constraints.Max = gtx.Constraints.Min
					return navigationIcons[id].Layout(gtx, fg)
				}
				defer op.Offset(image.Pt(gtx.Dp(unit.Dp(2*hover)), 0)).Push(gtx.Ops).Pop()
				number, title := "02", "P R E F E R E N C E S"
				switch id {
				case viewBrowse:
					number, title = "01", "A P P L I C A T I O N S"
				case viewInstalled:
					number, title = "", "Installed"
				case viewUpdates:
					number, title = "", "Updates"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(label(a.theme, 10, number, colors.dim).Layout),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, mediumLabel(a.theme, 11, title, fg).Layout),
				)
			})
		})
	})
}

func (a *App) shortcuts(gtx layout.Context) {
	if a.welcome {
		return
	}
	for {
		e, ok := gtx.Event(key.Filter{Name: "1", Required: key.ModCtrl}, key.Filter{Name: "2", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl | key.ModShift}, key.Filter{Name: key.NameReturn, Required: key.ModCtrl}, key.Filter{Name: ",", Required: key.ModCtrl}, key.Filter{Name: "\\", Required: key.ModCtrl}, key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt}, key.Filter{Name: key.NameRightArrow, Required: key.ModAlt})
		if !ok {
			break
		}
		event, ok := e.(key.Event)
		if !ok || event.State != key.Press {
			continue
		}
		switch event.Name {
		case "1":
			a.navigate(viewRyostore)
		case "2":
			if a.applicationsAvailable() {
				a.navigate(viewBrowse)
			}
		case key.NameReturn:
			if a.view == viewWelcome {
				a.advanceOnboarding()
			} else if a.view == viewBrowse {
				a.ensureDiscoverCache()
				if len(a.discoverApps) > 0 {
					a.openDetail(a.discoverApps[0])
				}
			}
		case "F":
			if a.view == viewBrowse && a.applicationsAvailable() {
				a.collapsed = false
				a.navigationExpanded = true
				a.query.Focus(gtx)
			} else {
				if a.view != viewRyostore {
					a.navigate(viewRyostore)
				}
				a.ryostoreView.selected = ""
				a.ryostoreView.showingSources = false
				a.collapsed = false
				a.navigationExpanded = true
				a.ryostoreView.closePreview()
				a.ryostoreView.query.Focus(gtx)
			}
		case ",":
			a.navigate(viewPreferences)
		case "\\":
			compact := a.collapsed || (!a.navigationExpanded && gtx.Constraints.Max.X < gtx.Dp(unit.Dp(1050)))
			a.collapsed = !compact
			a.navigationExpanded = compact
		case key.NameEscape:
			if a.view == viewRyostore && a.ryostoreView.previewFull {
				a.ryostoreView.closePreview()
				break
			}
			if a.view == viewWelcome {
				a.skipOnboarding()
			}
			a.sourcesOpen = false
			if a.selectedID != "" {
				a.selectedID = ""
				a.pending = nil
			}
		case key.NameLeftArrow:
			if a.selectedID != "" {
				a.galleryIndex = max(0, a.galleryIndex-1)
			}
		case key.NameRightArrow:
			if a.selectedID != "" {
				a.galleryIndex++
			}
		}
	}
}

func (a *App) navigationMotion(gtx layout.Context, content layout.Widget) layout.Dimensions {
	if a.reducedMotion.Value || a.motionStart.IsZero() {
		return content(gtx)
	}
	t := gtx.Now.Sub(a.motionStart).Seconds() / 0.28
	if t >= 1 {
		a.motionStart = time.Time{}
		return content(gtx)
	}
	if t < 0 {
		t = 0
	}
	// A critically damped entrance settles without an idle animation loop.
	y := int(12 * (1 + 12*t) * math.Exp(-12*t))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second / 60)})
	return content(gtx)
}
