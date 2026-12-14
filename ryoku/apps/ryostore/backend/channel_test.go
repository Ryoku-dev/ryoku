package main

import "testing"

// the machine running the tests may follow any channel
func init() { onUnstable = func() bool { return false } }

func TestUnstableMachinesReadTheUnstableStore(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_REVAMPED_BASE", "")
	stable := newCatalogCache()
	onUnstable = func() bool { return true }
	defer func() { onUnstable = func() bool { return false } }()

	store := newCatalogCache()
	if store.base != unstableCatalogBase || store.fallback != defaultCatalogBase {
		t.Errorf("base %q, fallback %q", store.base, store.fallback)
	}
	if store.dir == stable.dir {
		t.Error("the two branches share a cache")
	}
	if officialStoreName() != "Ryostore (unstable)" || !officialSourceURL(unstableCatalogBase) {
		t.Error("the unstable branch is not shown as the official store")
	}
	t.Setenv("RYOSTORE_REVAMPED_BASE", "https://example.test/mine")
	if got := catalogBase(); got != "https://example.test/mine" {
		t.Errorf("an override lost to the channel: %q", got)
	}
}
