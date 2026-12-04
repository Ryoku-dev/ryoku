package ui

import (
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func TestProviderMatchesHost(t *testing.T) {
	for _, d := range model.SupportedDistros() {
		for _, kind := range []model.ProviderKind{model.ProviderDNF, model.ProviderPacman, model.ProviderXBPS, model.ProviderNixConfig} {
			want := (kind == model.ProviderDNF && d == model.DistroFedora) || (kind == model.ProviderPacman && (d == model.DistroArch || d == model.DistroCachyOS)) || (kind == model.ProviderXBPS && d == model.DistroVoid) || (kind == model.ProviderNixConfig && d == model.DistroNixOS)
			if providerMatchesHost(d, kind) != want {
				t.Errorf("provider %s on %s", kind, d)
			}
		}
	}
}

func TestSoftwareBrowseIsOptInFlatpakOnly(t *testing.T) {
	for _, distro := range []model.Distro{model.DistroArch, model.DistroNixOS} {
		t.Run(string(distro), func(t *testing.T) {
			c, err := catalog.Load()
			if err != nil {
				t.Fatal(err)
			}
			items := []model.Application{
				{ID: "test:flatpak-scope", Name: "Scope Marker Flatpak", Variants: map[model.Distro][]model.Variant{distro: {{Kind: model.ProviderFlatpak, Package: "test.Flatpak"}}}},
				{ID: "test:nix-scope", Name: "Scope Marker Nix", Variants: map[model.Distro][]model.Variant{distro: {{Kind: model.ProviderNixProfile, Package: "test-nix"}}}},
				{ID: "test:native-scope", Name: "Scope Marker Native", Variants: map[model.Distro][]model.Variant{distro: {{Kind: model.ProviderPacman, Package: "test-native"}}}},
				{ID: "test:image-scope", Name: "Scope Marker AppImage", Variants: map[model.Distro][]model.Variant{distro: {{Kind: model.ProviderAppImage, Package: "test-image"}}}},
			}
			c.Merge(items)
			a := &App{state: &state.Store{}, catalog: c, selected: distro, source: sourceAll, category: "All", view: viewBrowse}
			a.query.SetText("Scope Marker")
			for _, enabled := range []bool{false, true, false} {
				a.state.Data.ShowFlatpakSearch = enabled
				a.invalidateDiscoverCache()
				a.ensureDiscoverCache()
				want := 0
				if enabled {
					want = 1
				}
				if a.discoverCount != want || len(a.discoverApps) != want {
					t.Fatalf("enabled=%v: got %d results", enabled, a.discoverCount)
				}
				if enabled && a.discoverApps[0].ID != items[0].ID {
					t.Fatalf("unexpected application: %s", a.discoverApps[0].ID)
				}
				for _, source := range []string{"nix-profile", "pacman", "appimage"} {
					a.source = source
					a.invalidateDiscoverCache()
					a.ensureDiscoverCache()
					if a.discoverCount != 0 {
						t.Fatalf("enabled=%v: hidden source %s returned results", enabled, source)
					}
				}
				a.source = sourceAll
			}
		})
	}
}
