package ui

import (
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryomarket/internal/model"
)

func (a *App) preferences(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			sections := []layout.Widget{
				func(gtx layout.Context) layout.Dimensions {
					return a.settingsGroup(gtx, "Marketplace setup", func(gtx layout.Context) layout.Dimensions {
						click := a.storeNavButton("setup:reset")
						if click.Clicked(gtx) && !a.busy && !a.scanBusy && !a.catalogLoading && (a.ryostoreView == nil || !a.ryostoreView.busy) {
							a.beginMarketSetup()
						}
						return button(a.theme, click, "Change marketplace choices", false).Layout(gtx)
					})
				},
				func(gtx layout.Context) layout.Dimensions {
					return a.settingsGroup(gtx, "Appearance", label(a.theme, unit.Sp(12), "RyoMarket follows your Ryoku desktop appearance. Change the design and colours in Settings.", colors.subtle).Layout)
				},
				func(gtx layout.Context) layout.Dimensions {
					if !a.nixMarket() {
						return layout.Dimensions{}
					}
					return a.settingsGroup(gtx, "Optional Flatpak catalogue", func(gtx layout.Context) layout.Dimensions {
						a.flatpakSearch.Label = "Show Flatpak apps"
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(label(a.theme, unit.Sp(12), "Browse and search Flathub separately from the Ryoku store.", colors.subtle).Layout),
							layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dims := a.flatpakSearch.Layout(gtx, shapeTheme)
								if a.flatpakSearch.Changed() {
									a.setFlatpakSearch(a.flatpakSearch.Value)
								}
								return dims
							}),
						)
					})
				},
				func(gtx layout.Context) layout.Dimensions {
					if !a.applicationsAvailable() {
						return layout.Dimensions{}
					}
					return a.settingsGroup(gtx, "Installation", a.providerPreferences)
				},
			}
			return a.detailScroll.Layout(gtx, &a.detailList, len(sections), func(gtx layout.Context, index int) layout.Dimensions { return sections[index](gtx) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.saveAppearanceButton.Clicked(gtx) {
				a.saveAppearance()
			}
			return layout.Inset{Top: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, label(a.theme, unit.Sp(12), choose(a.statusBad, a.status, "Choose your preferred installation method."), chooseColor(a.statusBad, colors.bad, colors.subtle)).Layout),
					layout.Rigid(button(a.theme, &a.saveAppearanceButton, "Save preferences", true).Layout),
				)
			})
		}),
	)
}

func (a *App) settingsGroup(gtx layout.Context, title string, content layout.Widget) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return roundedBackground(gtx, colors.surface2, unit.Dp(9), func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(heading(a.theme, unit.Sp(18), title, colors.bright).Layout), layout.Rigid(layout.Spacer{Height: unit.Dp(15)}.Layout), layout.Rigid(content),
				)
			})
		})
	})
}

func (a *App) updatePreferenceSelection(gtx layout.Context, kinds []model.ProviderKind) {
	for _, kind := range kinds {
		key := string(kind)
		click := a.preferenceButtons[key]
		if click != nil && click.Clicked(gtx) && a.preferenceAvailable(kind) {
			a.preference.Value = key
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (a *App) providerPreferences(gtx layout.Context) layout.Dimensions {
	if a.preferenceButtons == nil {
		a.preferenceButtons = map[string]*widget.Clickable{}
	}
	kinds := []model.ProviderKind{"", model.ProviderNixFlake, model.ProviderFlatpak, model.ProviderNixConfig, model.ProviderNixProfile, model.ProviderAppImage}
	a.updatePreferenceSelection(gtx, kinds)
	cols := 2
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(label(a.theme, unit.Sp(13), "Preferred method when supported by the application.", colors.subtle).Layout),
		layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for row := 0; row < (len(kinds)+cols-1)/cols; row++ {
				row := row
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild
					for col := 0; col < cols; col++ {
						col := col
						index := row*cols + col
						children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if index >= len(kinds) {
								return layout.Dimensions{}
							}
							kind := kinds[index]
							key := string(kind)
							click := a.preferenceButtons[key]
							if click == nil {
								click = new(widget.Clickable)
								a.preferenceButtons[key] = click
							}
							available := a.preferenceAvailable(kind)
							if !available {
								gtx = gtx.Disabled()
							}
							border := colors.line
							selected := a.preference.Value == key
							if selected || gtx.Focused(click) {
								border = colors.accent
							}
							text := methodDescription(kind)
							if !available {
								text = "Not available on this system."
							}
							return layout.Inset{Right: choose(col < cols-1, unit.Dp(10), unit.Dp(0)), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									semantic.LabelOp(methodName(kind) + ". " + text).Add(gtx.Ops)
									semantic.SelectedOp(selected).Add(gtx.Ops)
									semantic.EnabledOp(available).Add(gtx.Ops)
									return outlinedBackground(gtx, border, unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
										return roundedBackground(gtx, colors.surface, unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
											return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
													layout.Rigid(heading(a.theme, unit.Sp(13), methodName(kind), chooseColor(selected, colors.accent, colors.bright)).Layout),
													layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
													layout.Rigid(label(a.theme, unit.Sp(12), text, colors.subtle).Layout),
												)
											})
										})
									})
								})
							})
						}))
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
	)
}

func (a *App) saveAppearance() {
	previous := a.state.Data
	a.state.Data.PreferredProvider = model.ProviderKind(a.preference.Value)
	a.state.Data.WelcomeDone = true
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return
	}
	a.status, a.statusBad = "Preferences saved.", false
	if a.welcome {
		a.welcome = false
		a.navigate(viewRyostore)
	}
}

func (a *App) skipOnboarding() {
	previous := a.state.Data.WelcomeDone
	a.state.Data.WelcomeDone = true
	if err := a.state.Save(); err != nil {
		a.state.Data.WelcomeDone = previous
		a.status, a.statusBad = err.Error(), true
		return
	}
	a.welcome = false
	a.preference.Value = string(a.state.Data.PreferredProvider)
	a.navigate(viewRyostore)
}

func (a *App) advanceOnboarding() {
	a.advanceMarketSetup()
}
