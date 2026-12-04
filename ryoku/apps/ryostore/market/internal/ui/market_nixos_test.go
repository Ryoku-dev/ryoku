package ui

import (
	"slices"
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/platform"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func TestNixOSMarketIncludesNativeSourcesWithFlatpakDisabled(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	d := model.DistroNixOS
	c.Merge([]model.Application{
		{ID: "test:native-market", Name: "NativeMarketMarker", Variants: map[model.Distro][]model.Variant{d: {{Kind: model.ProviderNixProfile, Package: "native-marker"}}}},
		{ID: "test:flatpak-market", Name: "NativeMarketMarker Flatpak", Variants: map[model.Distro][]model.Variant{d: {{Kind: model.ProviderFlatpak, Package: "test.Marker"}}}},
	})
	a := &App{host: platform.Info{Distro: d}, selected: d, state: &state.Store{}, catalog: c, source: sourceAll, category: "All", view: viewBrowse}
	if !a.applicationsAvailable() || !slices.Contains(a.browseProviders(), model.ProviderNixProfile) || slices.Contains(a.browseProviders(), model.ProviderFlatpak) {
		t.Fatal("incorrect provider scope")
	}
	a.query.SetText("NativeMarketMarker")
	a.ensureDiscoverCache()
	if a.discoverCount != 1 || len(a.discoverApps) != 1 || a.discoverApps[0].ID != "test:native-market" {
		t.Fatalf("unexpected catalogue: %#v", a.discoverApps)
	}
	a.state.Data.ShowFlatpakSearch = true
	a.invalidateDiscoverCache()
	a.ensureDiscoverCache()
	if a.discoverCount != 2 {
		t.Fatalf("missing opt-in Flatpak: %d", a.discoverCount)
	}
}
