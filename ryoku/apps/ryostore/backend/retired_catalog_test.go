package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetiredReceiptRemainsRemovable(t *testing.T) {
	setTransactionXDG(t)
	dst, relative, err := sourceProductDestination("", "rices", "old-look")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("owned")
	if err := os.WriteFile(filepath.Join(dst, "look.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	receipt := Receipt{Source: "", Category: "rices", ID: "old-look", Version: "1.0.0", Destination: relative,
		Files: []ReceiptFile{{Source: "look.json", Destination: "look.json", SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Mode: "0644", Size: int64(len(data))}}}
	if err := writeReceipt(receipt); err != nil {
		t.Fatal(err)
	}
	if err := runRemove(nil, []string{"rices", "old-look"}); err != nil {
		t.Fatal(err)
	}
	if owners := productOwners("rices", "old-look"); len(owners) != 0 {
		t.Fatalf("receipt remains: %v", owners)
	}
	if _, err := os.Stat(filepath.Join(dst, "look.json")); !os.IsNotExist(err) {
		t.Fatalf("owned file remains: %v", err)
	}
}

func TestHyperionCatalogRetiresObsoleteOfferings(t *testing.T) {
	retired := map[string]bool{
		"rices": true, "ryotunes-skins": true, "decors": true,
		"launcher-images": true, "bundles": true, "flatpak": true,
		"omarchy-plugins": true, "profiles": true, "barstyles": true,
	}
	seen := map[string]bool{}
	for _, provider := range providers() {
		id := provider.Category().ID
		if retired[id] {
			t.Errorf("retired catalogue %q is still offered", id)
		}
		seen[id] = true
	}
	for _, id := range []string{"subshells", "colorschemes", "lockscreens", "fastfetch", "fastfetch-emblems", "plugins"} {
		if !seen[id] {
			t.Errorf("retained catalogue %q is missing", id)
		}
	}
}

func TestRetiredInternalInstallersCannotFetch(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_BASE", t.TempDir())
	for _, kind := range []string{"installer", "bundle"} {
		if err := runInternal([]string{kind, "old-tool"}); err == nil || !strings.Contains(err.Error(), "retired") {
			t.Errorf("internal %s returned %v, want retirement refusal", kind, err)
		}
	}
}

func TestHyperionRetiredRoutesRejectNewNavigation(t *testing.T) {
	for _, section := range []string{"rices", "ryotunes-skins", "decors", "launcher-images", "bundles", "flatpak", "apps", "ryoku-apps", "omarchy-plugins"} {
		if storeSection(section) {
			t.Errorf("retired route %q remains open", section)
		}
	}
	if !storeSection("decor") || !storeSection("fastfetch") || !storeSection("fastfetch-emblems") {
		t.Fatal("Fastfetch and the Decor collection must remain reachable")
	}
}

func TestRetiredBarInstallCannotReachAnySource(t *testing.T) {
	p := fakeProvider{category: Category{ID: "barstyles"}}
	for _, id := range []string{"nacre", "obi", "sumi"} {
		for _, source := range []string{"", "--source=friend"} {
			args := []string{"barstyles", id}
			if source != "" {
				args = append(args, "--source", "friend")
			}
			err := runInstall([]Provider{p}, args)
			if err == nil || !strings.Contains(err.Error(), "retired") {
				t.Errorf("install %s %s returned %v; want a retirement refusal", id, source, err)
			}
		}
	}
}

func TestRetiredShellTransactionsCannotInstall(t *testing.T) {
	for _, id := range []string{"nacre", "obi", "sumi"} {
		for _, operation := range []string{"install", "migrate", "local"} {
			t.Run(id+"/"+operation, func(t *testing.T) {
				f := newShellFixture(t)
				entry := f.addCatalogueItem("barstyles", id, testShellManifest(), defaultShellFiles(), nil)
				ctx := context.Background()
				var err error
				switch operation {
				case "install":
					err = installProduct(ctx, f.cache(), "barstyles", entry)
				case "migrate":
					err = migrateProduct(ctx, f.cache(), "barstyles", entry)
				case "local":
					manifest, loadErr := loadProductManifest(ctx, f.cache(), "barstyles", entry)
					if loadErr != nil {
						t.Fatal(loadErr)
					}
					err = installProductFrom(ctx, nil, "barstyles", entry, &localProductSource{root: filepath.Join(f.catalogue, entry.Path), manifest: manifest})
				}
				if err == nil || !strings.Contains(err.Error(), "retired") {
					t.Errorf("%s accepted retired bar: %v", operation, err)
				}
				destination, _, err := productDestination("barstyles", id)
				if err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{receiptPath("barstyles", id), destination, storeRevisionPath()} {
					if _, err := os.Lstat(path); !os.IsNotExist(err) {
						t.Errorf("retired transaction wrote %s: %v", path, err)
					}
				}
			})
		}
	}
}

func TestRetiredBarReceiptRemainsRemovable(t *testing.T) {
	for _, id := range []string{"nacre", "obi", "sumi"} {
		t.Run(id, func(t *testing.T) {
			f := newShellFixture(t)
			old := writeLegacyInstall(t, id)
			f.writeConfig("shell.json", map[string]any{"barStyle": id})
			if err := runRemove([]Provider{newShellItemProvider("barstyles", f.cache())}, []string{"barstyles", id}); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{receiptPath("barstyles", id), old} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("retired removal left %s: %v", path, err)
				}
			}
			if state := f.readConfig("shell.json"); state["barStyle"] != "orpheus" {
				t.Errorf("retired removal did not fall back: %v", state)
			}
		})
	}
}
