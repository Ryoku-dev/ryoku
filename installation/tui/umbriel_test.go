package main

import (
	"slices"
	"testing"

	"ryoku-installerplan"
)

// Umbriel is part of the Ryoku family: every ISO's wizard, offline and online,
// offers it for every target it installs.
func TestEveryEditionOffersUmbriel(t *testing.T) {
	t.Setenv("RYOKU_REPO", "../..")
	for _, variant := range []string{"plain", variantCachyOS, variantVoid, variantNixOS} {
		ids := installerChoicesForVariant(variant).AvailableIDs(installerplan.Compositor)
		if !slices.Contains(ids, "umbriel") {
			t.Errorf("the %s wizard does not offer Umbriel: %v", variant, ids)
		}
	}
}
