package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func componentManifest(t *testing.T) ShellManifest {
	t.Helper()
	raw, err := json.Marshal(testShellManifest())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["componentsOnly"] = true
	fields["standaloneBar"] = true
	raw, _ = json.Marshal(fields)
	var shell ShellManifest
	if err := json.Unmarshal(raw, &shell); err != nil {
		t.Fatalf("component-only shell metadata: %v", err)
	}
	return shell
}

func TestUnifiedCatalogueHasOneShellCategory(t *testing.T) {
	seen := map[string]int{}
	for _, provider := range providers() {
		seen[provider.Category().ID]++
	}
	if seen["subshells"] != 1 || seen["barstyles"] != 0 || seen["profiles"] != 0 {
		t.Fatalf("duplicate or retired catalogue categories: %v", seen)
	}
}

func TestUnifiedComponentItemKeepsBarSelectionIndependent(t *testing.T) {
	shell := componentManifest(t)
	if err := validateShellManifest("subshells/thin-bar", shell); err != nil {
		t.Fatal(err)
	}
	if !shellItemActive("subshells", "thin-bar", shell, shellSelections{Subshell: "python", BarStyle: "thin-bar"}) {
		t.Fatal("component-only bar depends on an unrelated full subshell")
	}
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "thin-bar", shell, defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"subshell": "python", "barStyle": "thin-bar", "unrelated": "keep"})
	if err := applySubshellPreset("thin-bar"); err == nil {
		t.Fatal("component-only package was accepted as a full preset")
	}
	state := f.readConfig("shell.json")
	if state["subshell"] != "python" || state["unrelated"] != "keep" {
		t.Fatalf("full selections changed: %v", state)
	}
}

func TestUnifiedCatalogueMigratesEveryPackedLegacyBar(t *testing.T) {
	for _, id := range []string{"qsbar", "chroma", "ricelin", "dynamic-island", "karuma", "lumania", "orbit", "sukunabikona", "another-shell"} {
		t.Run(id, func(t *testing.T) {
			f, old := packedCategoryFixture(t, id)
			if err := migrateLegacyShellProducts(context.Background(), f.cache()); err != nil {
				t.Fatal(err)
			}
			if _, err := readReceipt("subshells", id); err != nil {
				t.Fatalf("unified receipt missing: %v", err)
			}
			if _, err := os.Stat(old); !os.IsNotExist(err) {
				t.Fatalf("old category payload remains: %v", err)
			}
			if f.readConfig("shell.json")["subshell"] != "python" {
				t.Fatal("migration applied a full preset")
			}
		})
	}
}

func TestUnifiedComponentActivitySurvivesUnlistedOfflineCatalogue(t *testing.T) {
	f := newShellFixture(t)
	shell := componentManifest(t)
	entry := f.addCatalogueItem("subshells", "thin-bar", shell, defaultShellFiles(), nil)
	if err := installProduct(context.Background(), f.cache(), "subshells", entry); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"subshell": "python", "barStyle": "thin-bar"})
	f.dropCatalogueItem("subshells", "thin-bar")
	items, _, err := newShellItemProvider("subshells", f.cache()).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID != "thin-bar" {
			continue
		}
		if item.Metadata["componentsOnly"] != true || item.Metadata["standaloneBar"] != true || !item.Active {
			t.Fatalf("offline component identity lost: %#v", item)
		}
		return
	}
	t.Fatal("installed component disappeared")
}

func TestUnifiedLegacyInstallStaysVisibleAndRemovable(t *testing.T) {
	f, old := packedCategoryFixture(t, "chroma")
	f.dropCatalogueItem("subshells", "chroma")
	items, _, err := newShellItemProvider("subshells", f.cache()).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID == "chroma" {
			found = item.Installed && item.Category == "subshells" && item.Metadata["componentsOnly"] == true
		}
	}
	if !found {
		t.Fatal("retained legacy receipt disappeared from the unified catalogue")
	}
	if err := runRemove(providers(), []string{"subshells", "chroma"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old install remains: %v", err)
	}
}

func TestUnifiedPreviousCustomSourceRevisionStaysReadable(t *testing.T) {
	_ = newShellFixture(t)
	if err := os.MkdirAll(filepath.Dir(storeRevisionPath()), 0755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"revision":1,"source":"acme","category":"barstyles","id":"chroma","version":"1.0.0","operation":"install"}`)
	if err := os.WriteFile(storeRevisionPath(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := currentStoreRevisionNumber(); err != nil {
		t.Fatal(err)
	}
}

func TestUnifiedDisabledCustomLegacyStoreRemainsReadableAndRemovable(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("barstyles", "old-custom", testShellManifest(), defaultShellFiles(), nil)
	cache := f.cache()
	address, err := normalizeSourceURL(cache.base)
	if err != nil {
		t.Fatal(err)
	}
	cache.source = configureSource(t, "acme", "Acme", address).ID
	if err := installProduct(context.Background(), cache, "barstyles", entry); err != nil {
		t.Fatal(err)
	}
	if err := writeSourcesConfig(sourcesConfig{Schema: 1, Sources: []storeSource{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := readSourceReceipt("acme", "barstyles", "old-custom"); err != nil {
		t.Fatal(err)
	}
	if countSourceReceipts("acme") != 1 {
		t.Fatal("legacy custom receipt was not counted")
	}
	provider := sourcedProvider{Provider: newShellItemProvider("subshells", f.cache())}
	items, _, err := provider.Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID == "old-custom" && item.Source == "acme" {
			found = item.Installed && item.Category == "subshells" && item.Metadata["componentsOnly"] == true
		}
	}
	if !found {
		t.Fatal("removed custom store's legacy install disappeared")
	}
	if err := runRemove(providers(), []string{"subshells", "old-custom"}); err != nil {
		t.Fatal(err)
	}
	if receiptExists("acme", "barstyles", "old-custom") {
		t.Fatal("legacy receipt remains")
	}
	if _, err := currentStoreRevisionNumber(); err != nil {
		t.Fatal(err)
	}
}

func TestUnifiedOfflineCustomComponentKeepsIndependentMetadata(t *testing.T) {
	f := newShellFixture(t)
	shell := componentManifest(t)
	shell.Provides["launcher"] = []ShellContribution{{ID: "custom-search", Name: "Custom", Entry: "qml/Scene.qml"}}
	entry := f.addCatalogueItem("subshells", "custom-bar", shell, defaultShellFiles(), nil)
	cache := f.cache()
	address, err := normalizeSourceURL(cache.base)
	if err != nil {
		t.Fatal(err)
	}
	cache.source = configureSource(t, "acme", "Acme", address).ID
	if err := installProduct(context.Background(), cache, "subshells", entry); err != nil {
		t.Fatal(err)
	}
	if err := writeSourcesConfig(sourcesConfig{Schema: 1, Sources: []storeSource{}}); err != nil {
		t.Fatal(err)
	}
	f.writeConfig("shell.json", map[string]any{"subshell": "python", "barStyle": "custom-bar"})
	items, _, err := (sourcedProvider{Provider: newShellItemProvider("subshells", f.cache())}).Load(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID != "custom-bar" || item.Source != "acme" {
			continue
		}
		if !item.Active || item.Metadata["componentsOnly"] != true || item.Metadata["standaloneBar"] != true || item.Settings == nil || item.Provides == nil || len((*item.Provides)["launcher"]) != 1 {
			t.Fatalf("offline custom component lost its receipt contract: %#v", item)
		}
		return
	}
	t.Fatal("offline canonical component missing")
}
