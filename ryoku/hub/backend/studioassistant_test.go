package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioValidateCandidateDoesNotSave(t *testing.T) {
	studioTestHome(t)
	id, dir := studioTestCreate(t, "Original")
	path := filepath.Join(dir, "project.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "Proposed"
	p.Layers = []studioLayer{studioTestLayer("l1234")}
	p.Layers[0].Opacity = 3
	check := func() (any, error) {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return studioCommand([]string{"validate", id}, bytes.NewReader(raw))
	}
	result, err := check()
	if err != nil {
		t.Fatal(err)
	}
	if got := result.(studioProject); got.Name != p.Name || got.Layers[0].Opacity != 1 {
		t.Fatal("did not return the normalized candidate")
	}
	p.Layers[0].Motion = []studioMotion{{Preset: "unknown"}}
	if _, err := check(); err == nil {
		t.Fatal("accepted invalid animation")
	}
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, saved) {
		t.Fatalf("validation touched the project: %v", err)
	}
}
