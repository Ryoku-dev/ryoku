package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const canonicalStoreURL = "https://raw.githubusercontent.com/Ryoku-dev/ryostore/main"

func TestCanonicalStoreDefaults(t *testing.T) {
	setTransactionXDG(t)
	for _, key := range []string{"RYOSTORE_BASE", "RYOKU_EXTRAS_BASE", "RYOSTORE_REVAMPED_BASE"} {
		t.Setenv(key, "")
	}
	store := newCatalogCache()
	if store.base != canonicalStoreURL || store.fallback != "" {
		t.Errorf("catalogue base %q, fallback %q", store.base, store.fallback)
	}
	provider, ok := providerFor(browseProviders(providers()), "subshells")
	if !ok || provider.(shellItemProvider).cache.base != canonicalStoreURL {
		t.Errorf("subshell provider is not using the main catalogue")
	}
	// A fresh-looking snapshot or offline registry from either former store
	// must never mask the newly promoted main branch.
	parent := filepath.Join(xdgCacheHome(), "ryoku")
	for _, old := range []string{"ryostore", "ryostore-revamped"} {
		for _, name := range []string{"catalog.json", "seen-revision", "subshells/registry.json"} {
			writeShellTestFile(t, filepath.Join(parent, old, name), "stale", 0o644)
		}
	}
	if _, err := os.Stat(snapshotPath()); !os.IsNotExist(err) || readSeenRevision() != "" {
		t.Error("new catalogue reused a stale snapshot or seen revision")
	}
	if _, _, hit := store.readDisk("subshells/registry.json"); hit {
		t.Error("new catalogue reused an old registry")
	}
	if filepath.Dir(snapshotPath()) != store.dir || filepath.Dir(assetCacheDir()) != store.dir || filepath.Dir(seenRevisionPath()) != store.dir {
		t.Error("v2 catalogue state does not follow the selected store")
	}
	for _, category := range []string{"subshells", "barstyles", "profiles", "plugins"} {
		if source, _ := officialItemSource(Item{Category: category}); source != "ryostore" {
			t.Errorf("%s identified as %q", category, source)
		}
	}
}

func TestCanonicalStoreOverrides(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_REVAMPED_BASE", "")
	t.Setenv("RYOSTORE_BASE", "https://example.test/classic")
	t.Setenv("RYOKU_EXTRAS_BASE", "")
	path := filepath.Join(configHome(), "ryoku", "ryostore-revamped-base")
	writeShellTestFile(t, path, "https://raw.githubusercontent.com/ryoku-dev/ryostore-revamped/main/\n", 0o644)
	store := newCatalogCache()
	if store.base != canonicalStoreURL || store.fallback != "" {
		t.Errorf("retired official URL = %q, fallback %q", store.base, store.fallback)
	}
	writeShellTestFile(t, path, "https://example.test/custom/\n", 0o644)
	configured := newCatalogCache()
	if configured.base != "https://example.test/custom" || configured.fallback != canonicalStoreURL || configured.dir == store.dir {
		t.Errorf("configured store %q, fallback %q, cache %q", configured.base, configured.fallback, configured.dir)
	}
	t.Setenv("RYOSTORE_REVAMPED_BASE", "https://raw.githubusercontent.com/someone/ryostore-revamped/main/")
	explicit := newCatalogCache()
	if explicit.base != "https://raw.githubusercontent.com/someone/ryostore-revamped/main" || explicit.fallback != "" || explicit.dir == configured.dir {
		t.Errorf("explicit store %q, fallback %q, cache %q", explicit.base, explicit.fallback, explicit.dir)
	}
	if got := newCache().base; got != "https://example.test/classic" {
		t.Errorf("legacy override changed to %q", got)
	}
}

func TestOfficialSourceAliases(t *testing.T) {
	for _, id := range []string{"ryostore", "ryostore-revamped"} {
		t.Run(id, func(t *testing.T) {
			f := newShellFixture(t)
			if userSourceFlag(id) || validUserSourceID(id) {
				t.Fatalf("official alias %q may not become a user store", id)
			}
			f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
			args := []string{"subshells", "example", "--source", id}
			if err := runInstall(providers(), args); err != nil {
				t.Fatal(err)
			}
			if !receiptExists("", "subshells", "example") {
				t.Fatal("missing official receipt")
			}
			if err := runRemove(providers(), args); err != nil || receiptExists("", "subshells", "example") {
				t.Fatalf("remove via %s: %v", id, err)
			}
		})
	}
}

func TestOfficialURLsCannotBeAddedAsStores(t *testing.T) {
	setTransactionXDG(t)
	local := t.TempDir()
	t.Setenv("RYOSTORE_REVAMPED_BASE", local)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, address := range []string{
		canonicalStoreURL, "https://raw.githubusercontent.com/ryoku-dev/ryostore/main/",
		"https://raw.githubusercontent.com/ryoku-dev/ryostore/refs/heads/main",
		"https://raw.githubusercontent.com/Ryoku-dev/ryostore-revamped/main",
		"https://raw.githubusercontent.com/Ryoku-dev/ryostore/old", "file://" + local,
	} {
		if _, err := addSource(ctx, address, "second copy", time.Now()); err == nil || !strings.Contains(err.Error(), "official store") {
			t.Errorf("add %q returned %v", address, err)
		}
	}
}
