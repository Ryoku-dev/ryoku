package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
)

func TestStoreInstallProgressAndFailure(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "ryostore")
	args := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$STORE_TEST_ARGS\"\necho 'RYOSTORE-PROGRESS download 4 10' >&2\necho 'verification failed' >&2\nexit 1\n"
	if err := os.WriteFile(program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORE_TEST_ARGS", args)
	v := NewRyostoreView(ryostore.New(program), nil)
	err := v.runInstall(context.Background(), ryostore.Item{Name: "Shell", Category: "subshells", ID: "example", Source: "third-party"}, false, false)
	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("failure lost: %v", err)
	}
	select {
	case p := <-v.progress:
		if p.item != "Shell" || p.stage != "download" || p.done != 4 || p.total != 10 {
			t.Fatalf("unexpected progress: %#v", p)
		}
	default:
		t.Fatal("no progress delivered")
	}
	data, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "install\nsubshells\nexample\n--source\nthird-party\n" {
		t.Fatalf("arguments: %q", got)
	}
}

func TestStorePreviewGroupsPreserveComponentScreenshots(t *testing.T) {
	item := ryostore.Item{Screenshots: []string{"overview"}, Previews: []ryostore.ComponentPreview{{Name: "Bar", Screenshots: []string{"one", "two"}}, {Kind: "dock", Screenshots: []string{"three"}}}}
	groups := storePreviewGroups(item)
	if len(groups) != 3 || groups[0].images[0] != "overview" || groups[1].name != "Bar" || groups[1].images[1] != "two" || groups[2].name != "dock" {
		t.Fatalf("groups: %#v", groups)
	}
	groups = storePreviewGroups(ryostore.Item{ArtRaw: "original", Art: "processed"})
	if len(groups) != 1 || groups[0].images[0] != "original" {
		t.Fatalf("art fallback: %#v", groups)
	}
}

func TestPartialSubshellOperationsTargetWholeDesktop(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "ryostore")
	argsFile := filepath.Join(dir, "args")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$STORE_TEST_ARGS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORE_TEST_ARGS", argsFile)
	v := NewRyostoreView(ryostore.New(program), nil)
	item := ryostore.Item{Name: "Shell", ID: "shell", Category: "subshells", Source: "other", Installed: true, InstalledParts: []string{"dock/first"}, Parts: map[string]ryostore.PartSummary{"desktop": {}}}
	for _, remove := range []bool{false, true} {
		if err := v.runInstall(context.Background(), item, remove, false); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(argsFile)
		if err != nil {
			t.Fatal(err)
		}
		verb := "install"
		if remove {
			verb = "remove"
		}
		want := verb + "\nsubshells\nshell\n--source\nother\n"
		if !remove {
			want += "--part\ndesktop\n"
		}
		if string(got) != want {
			t.Fatalf("arguments: got %q, want %q", got, want)
		}
	}
}

func TestStoreCatalogueShowsSubshellsAndComponentCollections(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	catalog := ryostore.Catalog{Items: []ryostore.Item{
		{ID: "desktop", Category: "subshells"},
		{ID: "dock", Category: "docks"},
		{ID: "bar-only", Category: "subshells", Metadata: map[string]any{"componentsOnly": true}},
		{ID: "custom", Category: "subshells", UserSource: true},
	}}
	v.results <- storeResult{catalog: &catalog}
	v.consume()
	if len(v.catalog.Items) != 3 || v.catalog.Items[0].ID != "desktop" || v.catalog.Items[1].ID != "bar-only" || v.catalog.Items[2].ID != "custom" {
		t.Fatalf("visible items: %#v", v.catalog.Items)
	}
	for _, section := range []string{"docks", "barstyles", "decor", "launchers", "unknown"} {
		v.Open(section)
		if v.showingSources || v.installedOnly.Value {
			t.Fatalf("legacy link %q did not open subshells", section)
		}
	}
}

func TestComponentCollectionInstallsBarNotDesktop(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "ryostore")
	args := filepath.Join(dir, "args")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$STORE_TEST_ARGS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORE_TEST_ARGS", args)
	v := NewRyostoreView(ryostore.New(program), nil)
	item := ryostore.Item{ID: "arcane", Category: "subshells", Metadata: map[string]any{"componentsOnly": true}, Parts: map[string]ryostore.PartSummary{"bar": {}}}
	if storeCanInstallWhole(item) || !storeCanInstallBar(item) {
		t.Fatal("component collection treated as a desktop")
	}
	if err := v.runInstall(context.Background(), item, false, true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(args)
	if err != nil || string(got) != "install\nsubshells\narcane\n--part\nbar\n" {
		t.Fatalf("bar install arguments: %q, %v", got, err)
	}
}
