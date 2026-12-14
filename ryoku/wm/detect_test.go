package wm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LeafScriptsDir is the single definition of where a provider's bare-name
// scripts live; deploy.sh and the switch resolve them through it, so a wrong
// or empty path silently strands a compositor's display or workspace tools.
func TestLeafScriptsDir(t *testing.T) {
	if got, want := LeafScriptsDir(ProviderHyprland), "ryoku/hyprland/scripts"; got != want {
		t.Errorf("hyprland = %q, want %q", got, want)
	}
	if got, want := LeafScriptsDir(ProviderNiri), "ryoku/niri/scripts"; got != want {
		t.Errorf("niri = %q, want %q", got, want)
	}
	if got := LeafScriptsDir(""); got != "" {
		t.Errorf("empty name = %q, want empty", got)
	}
}

// SessionGap is the switch's honesty gate: a checkout box has every provider's
// binary and config tree, but only a session the greeter can actually boot is
// switchable. The gap must name the missing half, and a provider with both
// halves must report none.
func TestSessionGap(t *testing.T) {
	bin := t.TempDir()
	niri := filepath.Join(bin, "niri")
	if err := os.WriteFile(niri, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	entries := t.TempDir()
	if err := os.WriteFile(filepath.Join(entries, "niri.desktop"), []byte("[Desktop Entry]\nExec=niri\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := sessionEntryDirs
	t.Cleanup(func() { sessionEntryDirs = orig })
	sessionEntryDirs = func() []string { return []string{entries} }

	if got := SessionGap(ProviderNiri); got != "" {
		t.Errorf("installed compositor + entry = %q, want ready", got)
	}
	if got := SessionGap("nobody"); got != "compositor" {
		t.Errorf("unknown provider = %q, want compositor (no binary named)", got)
	}

	// The entry disappears: the greeter has nothing to offer.
	os.Remove(filepath.Join(entries, "niri.desktop"))
	if got := SessionGap(ProviderNiri); got != "entry" {
		t.Errorf("compositor without a session entry = %q, want entry", got)
	}

	// The compositor disappears: the entry would launch nothing.
	os.WriteFile(filepath.Join(entries, "niri.desktop"), []byte("[Desktop Entry]\n"), 0o644)
	t.Setenv("PATH", t.TempDir())
	if got := SessionGap(ProviderNiri); got != "compositor" {
		t.Errorf("entry without a compositor = %q, want compositor", got)
	}
}

func TestSessionOfferedByDistributionLauncher(t *testing.T) {
	for _, variant := range []struct{ provider, bin, launcher string }{
		{ProviderHyprland, "Hyprland", "start-hyprland"},
		{ProviderNiri, "niri", "niri-session"},
		{ProviderUmbriel, "umbriel", "start-umbriel"},
	} {
		t.Run(variant.provider, func(t *testing.T) {
			bin, entries := t.TempDir(), t.TempDir()
			t.Setenv("PATH", bin)
			orig := sessionEntryDirs
			t.Cleanup(func() { sessionEntryDirs = orig })
			sessionEntryDirs = func() []string { return []string{entries} }
			for _, name := range []string{variant.bin, variant.launcher} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			launcher := variant.launcher
			if variant.provider == ProviderHyprland {
				launcher = filepath.Join(bin, launcher)
			}
			body := "[Desktop Entry]\nName=Wayland\nExec=" + launcher + "\n"
			if err := os.WriteFile(filepath.Join(entries, "alternate.desktop"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if !SessionOffered(variant.provider, []string{entries}) || !SessionReady(variant.provider) {
				t.Fatalf("session rejected with entry %q", body)
			}
			state := t.TempDir()
			t.Setenv("RYOKU_GREETER_STATE_DIR", state)
			if err := PublishGreeterSession(variant.provider); err != nil {
				t.Fatal(err)
			}
			pick, _ := os.ReadFile(filepath.Join(state, "greeter-session"))
			if want := filepath.Join(entries, "alternate.desktop") + "\n"; string(pick) != want {
				t.Fatalf("greeter pick = %q, want %q", pick, want)
			}
			ClearGreeterSession()
			if pick, _ := os.ReadFile(filepath.Join(state, "greeter-session")); len(pick) != 0 {
				t.Fatalf("withdrawn greeter pick = %q", pick)
			}
			if err := os.Remove(filepath.Join(bin, variant.launcher)); err != nil {
				t.Fatal(err)
			}
			if got := SessionGap(variant.provider); got != "entry" {
				t.Fatalf("missing launcher: gap = %q, want entry", got)
			}
		})
	}
}

func TestProvidersOfferEveryKnownCompositor(t *testing.T) {
	if got := strings.Join(Providers(), ","); got != "hyprland,niri,umbriel" {
		t.Fatalf("Providers() = %s, want hyprland,niri,umbriel", got)
	}
	if got := strings.Join(AllProviders(), ","); got != strings.Join(Providers(), ",") {
		t.Fatalf("AllProviders() = %s diverges from the offer list", got)
	}
}

func TestConfigReadyRequiresEntryAndGeneratedIncludes(t *testing.T) {
	for _, name := range Providers() {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			dir := ConfigDir(name)
			if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
				t.Fatal(err)
			}
			entry := filepath.Join(home, ConfigEntry(name))
			if err := os.WriteFile(entry, []byte("entry"), 0o644); err != nil {
				t.Fatal(err)
			}
			optional := name == ProviderHyprland
			if ConfigReady(name, home) != optional {
				t.Fatal("static entry does not match this provider's include rules")
			}
			for _, rel := range ConfigSeeds(name) {
				if err := os.WriteFile(filepath.Join(home, rel), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if ConfigReady(name, home) != optional {
				t.Fatal("unexpected readiness without generated includes")
			}
			for _, rel := range GeneratedConfig(name) {
				if filepath.Dir(rel) == dir {
					if err := os.WriteFile(filepath.Join(home, rel), nil, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			if !ConfigReady(name, home) {
				t.Fatal("complete config refused without optional user_edits copies")
			}
			if err := os.Remove(entry); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(entry, 0o755); err != nil {
				t.Fatal(err)
			}
			if ConfigReady(name, home) {
				t.Fatal("directory accepted as config entry")
			}
		})
	}
}
