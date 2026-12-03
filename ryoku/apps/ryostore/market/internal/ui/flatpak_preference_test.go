package ui

import (
	"context"
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/metadata"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/service"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func TestFlatpakPreferenceFiltersCachedAndCuratedApps(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	item := model.Application{ID: "flathub:preference-test", Name: "Preference Test Flatpak", Categories: []string{"Test"}, Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderFlatpak, Package: "test.Preference"}}}}
	c.Merge([]model.Application{item})
	a := &App{state: st, catalog: c, service: service.New(c), selected: model.DistroArch, source: "flatpak", category: "All", view: viewBrowse, catalogCh: make(chan catalogResult, 2)}
	a.query.SetText("Preference Test Flatpak")
	a.ensureDiscoverCache()
	if a.discoverCount != 0 || len(a.curatedApps([]string{item.ID})) != 0 {
		t.Fatal("disabled Flatpak appeared in browsing or discovery")
	}
	started := make(chan struct{})
	a.flatpakFetch = func(ctx context.Context) ([]metadata.FlathubSearchApp, int, error) {
		close(started)
		<-ctx.Done()
		return nil, 0, ctx.Err()
	}
	a.setFlatpakSearch(true)
	<-started
	restoredEnabled, err := state.Open()
	if err != nil || !restoredEnabled.Data.ShowFlatpakSearch {
		t.Fatal("enabled preference not persisted", err)
	}
	a.source = "flatpak"
	a.ensureDiscoverCache()
	if a.discoverCount == 0 || len(a.curatedApps([]string{item.ID})) != 1 {
		t.Fatal("enabled cached Flatpak was not visible")
	}
	a.status, a.statusBad = "Flathub catalogue unavailable: offline", true
	a.setFlatpakSearch(false)
	a.ensureDiscoverCache()
	if a.source != sourceAll || len(a.curatedApps([]string{item.ID})) != 0 {
		t.Fatal("disabling did not immediately hide Flatpak")
	}
	if a.status != "" || a.statusBad {
		t.Fatal("disabling retained a stale Flathub error")
	}
	if _, ok := c.App(item.ID); !ok {
		t.Fatal("disabling removed the cached application needed for installed management")
	}
	restored, err := state.Open()
	if err != nil || restored.Data.ShowFlatpakSearch {
		t.Fatal("disabled preference not persisted", err)
	}
	<-a.catalogCh
}

func TestFlatpakStaleResponseCannotMergeOrFinishNewRequest(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := &App{state: st, catalog: c, service: service.New(c), selected: model.DistroArch, source: sourceAll, category: "All", catalogCh: make(chan catalogResult, 2)}
	a.flatpakFetch = func(ctx context.Context) ([]metadata.FlathubSearchApp, int, error) {
		<-ctx.Done()
		return nil, 0, ctx.Err()
	}
	a.setFlatpakSearch(true)
	old := a.flatpakGeneration
	a.setFlatpakSearch(false)
	a.setFlatpakSearch(true)
	item := model.Application{ID: "flathub:stale-test", Name: "Stale Test", Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderFlatpak, Package: "test.Stale"}}}}
	a.consumeCatalogResult(catalogResult{source: "Flathub", generation: old, apps: []model.Application{item}, total: 1})
	if _, ok := c.App(item.ID); ok || !a.flatpakPending || a.catalogPending != 1 {
		t.Fatal("stale response affected current catalogue request")
	}
	a.setFlatpakSearch(false)
	<-a.catalogCh
	<-a.catalogCh
}

func TestStartupDoesNotRefreshSoftwareWithoutOptIn(t *testing.T) {
	for _, distro := range []model.Distro{model.DistroArch, model.DistroNixOS} {
		t.Run(string(distro), func(t *testing.T) {
			a := &App{
				state: &state.Store{}, selected: distro,
				flatpakFetch: func(context.Context) ([]metadata.FlathubSearchApp, int, error) {
					t.Error("started Flatpak fetch without opt-in")
					return nil, 0, nil
				},
				catalogCh: make(chan catalogResult, 1),
			}
			a.startCatalogRefresh()
			a.startFlatpakRefresh()
			if a.flatpakPending || a.catalogPending != 0 || a.catalogLoading {
				t.Fatal("software catalogue refresh started without opt-in")
			}
		})
	}
}
