package main

import (
	"reflect"
	"testing"
)

// The sticker, scene settings and shipped renderer are enough to reproduce a
// full illustrated world on another desktop. No user's artwork is required.
func TestStudioIllustratedScenes(t *testing.T) {
	studioCLIHome(t)
	owner := codedDesign{kind: 2, name: "test", cardID: [8]byte{12, 29}}
	levels, err := encodeLevels(owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dragon", "tidepool"} {
		t.Run(name, func(t *testing.T) {
			project, err := studioReadTemplate(name)
			if err != nil {
				t.Fatal(err)
			}
			s := project.Card.Scene
			s.Sticker = project.Card.Sticker
			if s.Preset != name || !s.Sticker.Enabled || !s.Sticker.Back || len(project.Layers) != 0 {
				t.Fatal("expected a full canvas world with its code on the back")
			}
			print, err := attachScenePrint(testSceneImage(), levels, s)
			if err != nil {
				t.Fatal(err)
			}
			got, scene, art, err := readScenePrint(print)
			if err != nil || got != owner || !reflect.DeepEqual(scene, &s) || len(art) != 0 {
				t.Fatalf("scene did not survive the print round trip: %v", err)
			}
		})
	}
}
