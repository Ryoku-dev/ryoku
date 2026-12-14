package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// riceStore writes a Store holding one rice, the way ryostore's build does.
func riceStore(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sum := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	var files []map[string]any
	for _, file := range []struct {
		name, body string
		install    bool
	}{{"preview.webp", "desktop", true}, {"rice.json", `{"slug":"demo"}`, true}, {"screenshots/1.webp", "shot", false}, {"wall.webp", "wall", true}} {
		writeShellTestFile(t, filepath.Join(root, "rices", "demo", file.name), file.body, 0o644)
		files = append(files, map[string]any{"source": file.name, "destination": file.name, "sha256": sum([]byte(file.body)), "size": len(file.body), "mode": "0644", "install": file.install})
	}
	manifest, err := json.Marshal(map[string]any{"schema": 1, "id": "demo", "version": "1.0.0", "category": "rices", "destination": "ryoku/rices/demo", "files": files})
	if err != nil {
		t.Fatal(err)
	}
	writeShellTestFile(t, filepath.Join(root, "rices", "demo", "manifest.json"), string(manifest), 0o644)
	registry, err := json.Marshal(map[string]any{"schema": 1, "rices": []map[string]any{{
		"id": "demo", "name": "Demo", "version": "1.0.0", "author": "someone", "summary": "A quiet look", "description": "A quiet look",
		"path": "rices/demo", "manifest": "manifest.json", "manifestSha256": sum(manifest), "preview": "preview.webp", "screenshots": []string{"screenshots/1.webp"},
		"accent": "#9dcbfb", "surface": "#101418", "tags": []string{"lithic"}, "upstream": "https://github.com/someone", "official": false,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	writeShellTestFile(t, filepath.Join(root, "rices", "registry.json"), string(registry), 0o644)
	return root
}

func TestRiceFromTheStore(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_REVAMPED_BASE", riceStore(t))
	ctx := context.Background()
	p := newRiceProvider(newCatalogCache())
	dst := filepath.Join(configHome(), "ryoku", "rices", "demo")

	writeShellTestFile(t, filepath.Join(dst, "rice.json"), "mine", 0o644)
	if err := p.Install(ctx, "demo"); err == nil || !strings.Contains(err.Error(), "already have a rice") {
		t.Fatalf("installed over the reader's own rice: %v", err)
	}
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	if err := p.Install(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "wall.webp")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "screenshots")); !os.IsNotExist(err) {
		t.Error("the Store's pictures were installed")
	}
	writeShellTestFile(t, p.activePath, "demo\n", 0o644)
	items, _, err := p.Load(ctx, true)
	if err != nil || len(items) != 1 || !items[0].Installed || !items[0].Active {
		t.Fatalf("items %+v, %v", items, err)
	}
	writeShellTestFile(t, filepath.Join(dst, "rice.json"), "edited", 0o644)
	if err := p.Install(ctx, "demo"); err == nil || !strings.Contains(err.Error(), "you changed demo") {
		t.Fatalf("replaced the reader's edits: %v", err)
	}
	if err := runRemove([]Provider{p}, []string{"rices", "demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Error("removal left the rice")
	}
}

func TestStoreWithoutRicesShowsNone(t *testing.T) {
	setTransactionXDG(t)
	t.Setenv("RYOSTORE_REVAMPED_BASE", t.TempDir())
	items, state, err := newRiceProvider(newCatalogCache()).Load(context.Background(), true)
	if err != nil || state.Offline || len(items) != 0 {
		t.Fatalf("items %v, state %+v, %v", items, state, err)
	}
}
