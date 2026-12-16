package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useTracksFixture serves testdata/tracks as Ryoku's own catalogue: main is
// the catalogue base and each pinned commit a folder beside it.
func useTracksFixture(t *testing.T, root string, unstable bool) {
	t.Helper()
	setTransactionXDG(t)
	main := filepath.Join(root, "main")
	t.Setenv("RYOSTORE_REVAMPED_BASE", main)
	previousRoot, previousChannel := trackedCatalogueRoot, onUnstable
	trackedCatalogueRoot = func(base string) (string, bool) { return root, base == main }
	onUnstable = func() bool { return unstable }
	t.Cleanup(func() { trackedCatalogueRoot, onUnstable = previousRoot, previousChannel })
}

func tracksFixtureRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "tracks"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// copyTracksFixture is a writable copy, for tests that change the catalogue.
func copyTracksFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(tracksFixtureRoot(t))); err != nil {
		t.Fatal(err)
	}
	return root
}

type trackExpectation struct {
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Unstable bool   `json:"unstable"`
}

// The fixture's expect.json is the contract both Store engines are held to.
func TestTracksParityFixture(t *testing.T) {
	root := tracksFixtureRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expect map[string]json.RawMessage
	if err := json.Unmarshal(raw, &expect); err != nil {
		t.Fatal(err)
	}
	for _, track := range []string{"stable", "unstable"} {
		t.Run(track, func(t *testing.T) {
			useTracksFixture(t, root, track == "unstable")
			var want map[string]trackExpectation
			if err := json.Unmarshal(expect[track], &want); err != nil {
				t.Fatal(err)
			}
			cache := newCatalogCache()
			got := map[string]trackExpectation{}
			for _, category := range []string{"subshells", "rices"} {
				entries, _, err := loadProductRegistry(context.Background(), cache, category, true)
				if err != nil {
					t.Fatal(err)
				}
				for _, entry := range entries {
					pin, ok := cache.pin(entry.Path + "/-")
					if !ok {
						t.Fatalf("%s has no pin", entry.Path)
					}
					got[entry.Path] = trackExpectation{
						Version: entry.Version, Commit: strings.TrimPrefix(pin.cache.base, root+"/"), Unstable: pin.unstable,
					}
				}
			}
			if len(got) != len(want) {
				t.Fatalf("listed %v, want %v", got, want)
			}
			for key, w := range want {
				if got[key] != w {
					t.Errorf("%s: got %+v, want %+v", key, got[key], w)
				}
			}
		})
	}
}

// The catalogue has no tracks.json today: every client reads registry.json
// exactly as before, through the strict loader.
func TestTracksAbsentReadsTheRegistry(t *testing.T) {
	for name, body := range map[string]string{
		"missing":      "",
		"newer schema": `{"schema":3,"subshells":[],"rices":[]}`,
		"unreadable":   `{"schema":2,`,
	} {
		t.Run(name, func(t *testing.T) {
			root := copyTracksFixture(t)
			tracks := filepath.Join(root, "main", "tracks.json")
			if body == "" {
				if err := os.Remove(tracks); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(tracks, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			useTracksFixture(t, root, false)
			cache := newCatalogCache()
			entries, _, err := loadProductRegistry(context.Background(), cache, "subshells", true)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 || entries[0].ID != "alpha" || entries[0].Version != "1.0.0" || entries[1].ID != "gamma" {
				t.Fatalf("entries %+v", entries)
			}
			if _, pinned := cache.pin("subshells/alpha/manifest.json"); pinned || cache.baseFor("subshells/alpha") != cache.base {
				t.Error("an item read from the registry is still pinned")
			}
		})
	}
}

// A missing file is asked for once per process; a refresh finds it once it
// is published, and pins go when it disappears again.
func TestTracksAppearOnRefresh(t *testing.T) {
	root := copyTracksFixture(t)
	tracks := filepath.Join(root, "main", "tracks.json")
	body, err := os.ReadFile(tracks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(tracks); err != nil {
		t.Fatal(err)
	}
	useTracksFixture(t, root, false)
	ctx := context.Background()
	cache := newCatalogCache()
	count := func(refresh bool) int {
		entries, _, err := loadProductRegistry(ctx, cache, "subshells", refresh)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	if n := count(true); n != 2 {
		t.Fatalf("registry lists %d", n)
	}
	if err := os.WriteFile(tracks, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if n := count(false); n != 2 {
		t.Fatalf("a memoised read asked again: %d", n)
	}
	if n := count(true); n != 3 {
		t.Fatalf("a refresh missed the tracks: %d", n)
	}
	if err := os.Remove(tracks); err != nil {
		t.Fatal(err)
	}
	// like a registry, a file gone from the source keeps serving its last copy offline
	if err := os.Remove(filepath.Join(cache.dir, "tracks.json")); err != nil {
		t.Fatal(err)
	}
	if n := count(true); n != 2 {
		t.Fatalf("registry lists %d", n)
	}
	if _, pinned := cache.pin("subshells/alpha/manifest.json"); pinned {
		t.Error("pins outlived the tracks")
	}
}

func TestTrackRowsAreCheckedLikeRegistryRows(t *testing.T) {
	row := func(id, version string) map[string]json.RawMessage {
		entry := map[string]any{
			"id": id, "name": "A", "version": version, "path": "subshells/" + id, "author": "a", "summary": "a",
			"description": "a", "tags": []string{}, "screenshots": []string{}, "preview": "p.webp",
			"manifest": "manifest.json", "manifestSha256": strings.Repeat("a", 64), "upstream": "https://example.test",
			"comingSoon": true,
		}
		data, _ := json.Marshal(entry)
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(data, &fields)
		return fields
	}
	good := &catalogueTrack{Commit: strings.Repeat("1", 40), Row: row("alpha", "1.0.0")}
	unstable := &catalogueTrack{Commit: strings.Repeat("2", 40), Row: row("alpha", "1.1.0")}
	if entry, commit, flagged, err := trackedEntry("subshells", catalogueTrackItem{ID: "alpha", Stable: good, Unstable: unstable}, false); err != nil ||
		entry.Version != "1.0.0" || commit != good.Commit || flagged {
		t.Fatalf("an unknown row field was not ignored: %+v %q %v %v", entry, commit, flagged, err)
	}
	for name, stable := range map[string]*catalogueTrack{
		"short commit": {Commit: "1111", Row: row("alpha", "1.0.0")},
		"other id":     {Commit: good.Commit, Row: row("other", "1.0.0")},
		"no version":   {Commit: good.Commit, Row: row("alpha", "")},
		"no row":       {Commit: good.Commit},
	} {
		if _, _, _, err := trackedEntry("subshells", catalogueTrackItem{ID: "alpha", Stable: stable, Unstable: unstable}, false); err == nil {
			t.Errorf("%s: a broken stable track let its unstable version through", name)
		}
	}
}

func TestOnlyRyokusCatalogueIsTracked(t *testing.T) {
	for base, want := range map[string]bool{
		defaultCatalogBase: true, unstableCatalogBase: true, defaultExtrasBase: false,
		"https://raw.githubusercontent.com/someone/ryostore/main": false,
	} {
		if _, got := trackedCatalogueRoot(base); got != want {
			t.Errorf("%s tracked: %v", base, got)
		}
	}
	useTracksFixture(t, tracksFixtureRoot(t), false)
	cache := newCatalogCache()
	cache.source = "mine"
	if _, _, ok := loadTrackedRegistry(context.Background(), cache, "subshells", true); ok {
		t.Error("a store the user added read Ryoku's tracks")
	}
	if _, _, ok := loadTrackedRegistry(context.Background(), newCatalogCache(), "plugins", true); ok {
		t.Error("an untracked category read the tracks")
	}
}

// A stable machine installs the pinned stable files and sees the unstable-only
// rice flagged; an unstable machine installs the unstable version.
func TestTrackedRiceInstallsFromItsPinnedCommit(t *testing.T) {
	root := tracksFixtureRoot(t)
	for _, c := range []struct {
		unstable bool
		version  string
	}{{false, "1.0.0"}, {true, "1.1.0"}} {
		useTracksFixture(t, root, c.unstable)
		ctx := context.Background()
		p := newRiceProvider(newCatalogCache())
		items, _, err := p.Load(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		flags := map[string]bool{}
		for _, item := range items {
			flags[item.ID] = item.Unstable
			if item.ID == "bold" && !strings.HasPrefix(item.Art, root+"/"+strings.Repeat("2", 40)+"/rices/bold/") {
				t.Errorf("bold's picture is not pinned: %s", item.Art)
			}
		}
		if len(items) != 2 || flags["calm"] || flags["bold"] == c.unstable {
			t.Errorf("unstable machine %v: flags %v", c.unstable, flags)
		}
		if err := p.Install(ctx, "calm"); err != nil {
			t.Fatal(err)
		}
		receipt, err := readReceipt("rices", "calm")
		if err != nil || receipt.Version != c.version {
			t.Fatalf("receipt %+v, %v", receipt, err)
		}
		data, err := os.ReadFile(filepath.Join(configHome(), "ryoku", "rices", "calm", "rice.json"))
		if err != nil || !strings.Contains(string(data), c.version) {
			t.Errorf("installed rice.json %q, %v", data, err)
		}
	}
}

func TestUnstableOfferChangesTheRevision(t *testing.T) {
	item := Item{Category: "rices", ID: "bold", Version: "0.1.0"}
	before := catalogRevision(Catalog{Items: []Item{item}})
	item.Unstable = true
	if catalogRevision(Catalog{Items: []Item{item}}) == before {
		t.Error("an item turning unstable kept its revision")
	}
}
