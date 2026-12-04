package ui

import (
	"fmt"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/platform"
	"github.com/Ryoku-dev/ryomarket/internal/service"
)

func (a *App) customisationsAvailable() bool {
	return a.state == nil || !a.state.Data.HideCustomisations
}

func (a *App) marketProviderAllowed(kind model.ProviderKind) bool {
	if a.state == nil || a.state.Data.SoftwareMode == "" {
		return true
	}
	switch a.state.Data.SoftwareMode {
	case "desktop":
		return false
	case "flatpak":
		return kind == model.ProviderFlatpak
	default:
		if kind == model.ProviderFlatpak {
			return a.state.Data.ShowFlatpakSearch
		}
		return slices.Contains(a.browseProviders(), kind)
	}
}

func (a *App) softwareNavRow(gtx layout.Context, compact bool, view, title string) layout.Dimensions {
	click := a.storeNavButton(view)
	if click.Clicked(gtx) {
		a.navigate(view)
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.railAction(gtx, click, view, title, compact, a.view == view)
}

func (a *App) beginMarketSetup() {
	a.welcome, a.view, a.welcomeStep = true, viewWelcome, 0
	a.setupCustom.Label = "Ryoku customisations"
	a.setupSoftware.Label = "Downloading Software"
	a.setupCustom.Value = !a.state.Data.HideCustomisations
	a.setupSoftware.Value = a.state.Data.SoftwareMode != "" && a.state.Data.SoftwareMode != "desktop"
	a.status, a.statusBad = "", false
}

func (a *App) finishMarketSetup(mode string) {
	previous := a.state.Data
	a.state.Data.SoftwareMode = mode
	a.state.Data.HideCustomisations = !a.setupCustom.Value
	a.state.Data.WelcomeDone = true
	a.state.Data.ShowFlatpakSearch = mode == "flatpak" || (mode == "nix" && previous.ShowFlatpakSearch)
	if mode == "flatpak" {
		a.state.Data.PreferredProvider = model.ProviderFlatpak
	}
	if mode == "nix" && a.host.Distro != model.DistroNixOS {
		a.state.Data.PreferredProvider = model.ProviderNixProfile
	}
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return
	}
	a.welcome = false
	a.flatpakSearch.Value = a.state.Data.ShowFlatpakSearch
	a.preference.Value = string(a.state.Data.PreferredProvider)
	a.status, a.statusBad = "", false
	a.softwareStarted = false
	a.variantSelection = nil
	a.variantSelection = make(map[string]int)
	a.installed, a.updates, a.installedApps, a.updateApps = nil, nil, nil, nil
	if a.catalog != nil {
		if mode == "nix" {
			if apps, ok := catalog.LoadNixCache(); ok {
				a.mergeCatalog(apps)
			}
			if a.host.Distro == model.DistroNixOS {
				if apps, ok := catalog.LoadAppImageCache(); ok {
					a.mergeCatalog(apps)
				}
			}
			a.service = service.New(a.catalog)
		}
		if a.state.Data.ShowFlatpakSearch {
			if apps, _, ok := catalog.LoadFlathubCache(); ok {
				a.mergeCatalog(apps)
			}
		}
		a.catalogEpoch++
		a.invalidateDiscoverCache()
		a.refreshCatalogStats()
	}
	section := a.setupSection
	a.setupSection = ""
	if !a.customisationsAvailable() || (section == "applications" && mode != "desktop") {
		a.navigate(viewBrowse)
	} else {
		if a.ryostoreView != nil {
			a.ryostoreView.Open(section)
		}
		a.navigate(viewRyostore)
	}
	if a.win != nil && mode != "desktop" {
		a.startCatalogRefresh()
		a.startScan(false)
	}
}

func (a *App) advanceMarketSetup() {
	if a.setupInstalling || (!a.setupCustom.Value && !a.setupSoftware.Value) {
		return
	}
	if !a.setupSoftware.Value {
		a.finishMarketSetup("desktop")
		return
	}
	if a.host.Distro == model.DistroNixOS {
		a.finishMarketSetup("nix")
		return
	}
	a.welcomeStep = 1
}

func (a *App) installMarketNix() {
	if a.setupInstalling {
		return
	}
	a.setupInstalling = true
	a.status, a.statusBad = "", false
	a.setupInstall = make(chan error, 1)
	result := a.setupInstall
	go func() {
		result <- platform.EnsureNix()
		if a.win != nil {
			a.win.Invalidate()
		}
	}()
}

func (a *App) consumeSetupInstall() {
	if !a.setupInstalling {
		return
	}
	select {
	case err := <-a.setupInstall:
		a.setupInstalling = false
		if err != nil {
			a.status, a.statusBad = err.Error(), true
			return
		}
		a.finishMarketSetup("nix")
	default:
	}
}

func (a *App) setupChoice(gtx layout.Context, custom bool) layout.Dimensions {
	toggle := &a.setupSoftware
	description := "Browse and install applications from supported software sources."
	if custom {
		toggle = &a.setupCustom
		description = "Discover bars, subshells, app launchers and colour themes."
	}
	border := colors.line
	if toggle.Value {
		border = colors.accent
	}
	return outlinedBackground(gtx, border, 8, func(gtx layout.Context) layout.Dimensions {
		return roundedBackground(gtx, colors.surface2, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(18).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, shapeTheme) }),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(label(a.theme, unit.Sp(13), description, colors.subtle).Layout),
				)
			})
		})
	})
}

func (a *App) onboarding(gtx layout.Context) layout.Dimensions {
	return layout.UniformInset(32).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.brand(gtx, false) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(700))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					rows := []layout.FlexChild{
						layout.Rigid(label(a.theme, 12, fmt.Sprintf("SETUP   0%d", a.welcomeStep+1), colors.accent).Layout),
						layout.Rigid(layout.Spacer{Height: 12}.Layout),
						layout.Rigid(heading(a.theme, 32, "Welcome to RyoMarket", colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: 16}.Layout),
					}
					if a.welcomeStep == 0 {
						rows = append(rows,
							layout.Rigid(label(a.theme, 18, "What would you like to use RyoMarket for?", colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 24}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.setupChoice(gtx, true) }),
							layout.Rigid(layout.Spacer{Height: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.setupChoice(gtx, false) }),
							layout.Rigid(layout.Spacer{Height: 20}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								enabled := a.setupCustom.Value || a.setupSoftware.Value
								if a.welcomeContinue.Clicked(gtx) && enabled {
									a.advanceMarketSetup()
									gtx.Execute(op.InvalidateCmd{})
								}
								if !enabled {
									gtx = gtx.Disabled()
								}
								return layout.E.Layout(gtx, button(a.theme, &a.welcomeContinue, "Continue", true).Layout)
							}),
						)
					} else {
						existing := catalog.NixAvailable()
						question := "RyoMarket detected your OS isn't NixOS. Would you like to install the Nix package manager to get access to over 50,000 applications and flakes in RyoMarket?"
						if existing {
							question = "RyoMarket detected an existing Nix installation. Would you like to use it to access over 50,000 applications and flakes?"
						}
						rows = append(rows,
							layout.Rigid(label(a.theme, 18, question, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 18}.Layout),
							layout.Rigid(label(a.theme, 13, "Nix installs software without replacing your operating system. The official installer may open a terminal to request administrator approval. You can also continue with Flatpak only.", colors.subtle).Layout),
							layout.Rigid(layout.Spacer{Height: 22}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								yes := a.storeNavButton("setup:nix")
								no := a.storeNavButton("setup:flatpak")
								if !a.setupInstalling {
									if yes.Clicked(gtx) {
										a.installMarketNix()
									}
									if no.Clicked(gtx) {
										a.finishMarketSetup("flatpak")
									}
									if a.welcomeBack.Clicked(gtx) {
										a.welcomeStep = 0
										a.statusBad = false
									}
								} else {
									gtx = gtx.Disabled()
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(button(a.theme, &a.welcomeBack, "Back", false).Layout),
									layout.Flexed(1, layout.Spacer{}.Layout),
									layout.Rigid(button(a.theme, no, "Flatpak only", false).Layout),
									layout.Rigid(layout.Spacer{Width: 8}.Layout),
									layout.Rigid(button(a.theme, yes, choose(existing, "Use Nix", "Install Nix"), true).Layout),
								)
							}),
						)
					}
					if a.setupInstalling {
						rows = append(rows, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(label(a.theme, 13, "Installing or checking Nix. Follow the installer terminal if prompted.", colors.subtle).Layout))
					}
					if a.statusBad {
						rows = append(rows, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(label(a.theme, 13, a.status, colors.bad).Layout))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			}),
		)
	})
}
