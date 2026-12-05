package ui

import (
	"context"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/metadata"
	"github.com/Ryoku-dev/ryomarket/internal/model"
)

func (a *App) nixMarket() bool {
	if a.state != nil && a.state.Data.SoftwareMode != "" {
		return a.state.Data.SoftwareMode == "nix" && catalog.NixAvailable()
	}
	return a.host.Distro == model.DistroNixOS
}
func (a *App) applicationsAvailable() bool {
	if a.state != nil && a.state.Data.SoftwareMode != "" {
		return a.state.Data.SoftwareMode != "desktop"
	}
	return a.nixMarket() || (a.state != nil && a.state.Data.ShowFlatpakSearch)
}

func (a *App) marketTabs(gtx layout.Context) layout.Dimensions {
	if !a.applicationsAvailable() || !a.customisationsAvailable() {
		return layout.Dimensions{}
	}
	apps := a.view == viewBrowse || a.view == viewDiscover || a.view == viewInstalled || a.view == viewUpdates
	desktopTab := a.storeNavButton("market-tab:desktop")
	appsTab := a.storeNavButton("market-tab:apps")
	if desktopTab.Clicked(gtx) && a.view != viewRyostore {
		a.navigate(viewRyostore)
		gtx.Execute(op.InvalidateCmd{})
	}
	if appsTab.Clicked(gtx) && !apps {
		a.navigate(viewBrowse)
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(button(a.theme, desktopTab, "Desktop", a.view == viewRyostore).Layout),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(button(a.theme, appsTab, "Applications", apps).Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
		)
	})
}

func (a *App) startNixCatalogRefresh() {
	if !a.nixMarket() || !a.applicationsAvailable() {
		return
	}
	if !a.nativePending && catalog.NixAvailable() {
		a.nativePending = true
		a.catalogPending++
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			apps, err := catalog.NixApplications(ctx)
			a.catalogCh <- catalogResult{source: "Nixpkgs", apps: apps, total: len(apps), err: err}
			if a.win != nil {
				a.win.Invalidate()
			}
		}()
	}
	if a.host.Distro == model.DistroNixOS && !a.portablePending {
		a.portablePending = true
		a.catalogPending++
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
			defer cancel()
			items, err := (metadata.AppImageClient{}).All(ctx)
			var apps []model.Application
			if err == nil {
				apps = catalog.AppImageApplications(items)
				_ = catalog.SaveAppImageCache(apps)
			}
			a.catalogCh <- catalogResult{source: "AppImage", apps: apps, total: len(apps), err: err}
			if a.win != nil {
				a.win.Invalidate()
			}
		}()
	}
	a.catalogLoading = a.catalogPending > 0
}
