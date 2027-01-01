package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"ryoku-cli/internal/ryokumanifest"
)

func TestProviderVariantMustReachManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sample")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "caps.go"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`var caps = Caps{Packages: []string{"ryoku-desktop-sample", "sample"}}`)
	if _, err := readDirBodies(root, "caps.go"); err == nil {
		t.Fatal("accepted an inline package list that the manifest would silently skip")
	}
	write(`var compositorPackages = []string{"ryoku-desktop-sample", "sample"}`)
	if bodies, err := readDirBodies(root, "caps.go"); err != nil || bodies["sample"] == "" {
		t.Fatalf("missing provider in release inputs: %v, %v", bodies, err)
	}
}

// A package a settings page installs on request belongs to no box by default.
// The first-party lane is delivered to every box by the next update, so
// niri's key sound engine landed on Hyprland machines.
func TestOnDemandPackagesStayOutOfTheFirstPartyLane(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "..")
	// only what decides the lane: the NixOS port carries none of the Arch lists
	recipes, err := readDirBodies(filepath.Join(repo, "release/packages"), "PKGBUILD")
	if err != nil || len(recipes) == 0 {
		t.Fatalf("no package recipes found: %v", err)
	}
	providers, err := readDirBodies(filepath.Join(repo, "ryoku", "wm"), "caps.go")
	if err != nil {
		t.Fatal(err)
	}
	lane := ryokumanifest.Build(ryokumanifest.Inputs{FirstParty: recipes, Compositor: providers}).FirstParty
	schemas, err := filepath.Glob(filepath.Join(repo, "ryoku", "wm", "*", "schema.json"))
	if err != nil || len(schemas) == 0 {
		t.Fatalf("no compositor settings found: %v", err)
	}
	asked := regexp.MustCompile(`"pkg": *"([^"]+)"`)
	for _, path := range schemas {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range asked.FindAllStringSubmatch(string(body), -1) {
			if slices.Contains(lane, m[1]) {
				t.Errorf("%s installs %s on request, and every box gets it anyway", path, m[1])
			}
		}
	}
}
