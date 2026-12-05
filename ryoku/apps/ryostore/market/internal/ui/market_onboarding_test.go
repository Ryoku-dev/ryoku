package ui

import (
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/platform"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func setupFixture(t *testing.T, distro model.Distro) *App {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	a := &App{state: st, host: platform.Info{Distro: distro}}
	a.beginMarketSetup()
	return a
}

func TestMarketSetupDesktopOnlyPersistsAndBlocksSoftware(t *testing.T) {
	a := setupFixture(t, model.DistroNixOS)
	a.advanceMarketSetup()
	if a.welcome || a.view != viewRyostore || a.applicationsAvailable() || a.marketProviderAllowed(model.ProviderNixProfile) {
		t.Fatal("desktop choice leaked software")
	}
	a.navigate(viewBrowse)
	if a.view != viewRyostore {
		t.Fatal("software navigation bypassed choice")
	}
	st, err := state.Open()
	if err != nil || st.Data.SoftwareMode != "desktop" || !st.Data.WelcomeDone {
		t.Fatalf("not saved: %v", err)
	}
}

func TestMarketSetupNonNixOSFlatpakOnly(t *testing.T) {
	a := setupFixture(t, model.DistroArch)
	a.setupSoftware.Value = true
	a.advanceMarketSetup()
	if !a.welcome || a.welcomeStep != 1 || a.setupInstalling {
		t.Fatal("installer launched without consent")
	}
	a.finishMarketSetup("flatpak")
	if !a.applicationsAvailable() || !a.customisationsAvailable() || !a.marketProviderAllowed(model.ProviderFlatpak) || a.marketProviderAllowed(model.ProviderNixProfile) {
		t.Fatal("wrong provider scope")
	}
	a.navigate(viewBrowse)
	if a.view != viewBrowse {
		t.Fatal("software browser unavailable")
	}
}

func TestMarketSetupNixOSSkipsInstaller(t *testing.T) {
	a := setupFixture(t, model.DistroNixOS)
	a.setupSoftware.Value = true
	a.setupCustom.Value = false
	a.advanceMarketSetup()
	if a.welcome || a.setupInstalling || a.state.Data.SoftwareMode != "nix" || a.customisationsAvailable() || a.view != viewBrowse {
		t.Fatal("wrong NixOS setup route")
	}
}

func TestMarketSetupFailureKeepsChoiceOpen(t *testing.T) {
	a := setupFixture(t, model.DistroArch)
	a.setupSoftware.Value = true
	a.advanceMarketSetup()
	a.setupInstalling = true
	a.setupInstall = make(chan error, 1)
	a.setupInstall <- errSetupTest{}
	a.consumeSetupInstall()
	if !a.welcome || !a.statusBad || a.setupInstalling || a.state.Data.SoftwareMode != "" {
		t.Fatal("failed installer marked successful")
	}
}

type errSetupTest struct{}

func (errSetupTest) Error() string { return "test failure" }
