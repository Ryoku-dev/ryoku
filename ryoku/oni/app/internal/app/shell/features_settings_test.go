package shell

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"ryoku/oni/app/internal/protocol"
)

// Keep the owner-facing set explicit so a removed or missing switch cannot make
// a bulk action pass by changing the catalogue the assertion reads from.
var discoverableFeatureIDs = []string{
	"compare", "research", "schedules", "prompts", "enhance", "askwriting", "analyze", "audio", "video", "share",
	"quote", "history", "searchsteps", "mindmap", "artifacts", "collections", "profile", "setupcards", "mcp", "diskcare",
	protocol.FeatureAutolearn, protocol.FeatureDecisions, protocol.FeatureRules, protocol.FeatureGrievances,
}

func (s *stage) wantFeatures(enabled ...string) {
	s.t.Helper()
	features := s.settings().Features
	for _, id := range discoverableFeatureIDs {
		if got, want := features[id], slices.Contains(enabled, id); got != want {
			s.t.Errorf("feature %s = %v, want %v", id, got, want)
		}
	}
	for id, on := range features {
		if on && !slices.Contains(discoverableFeatureIDs, id) {
			s.t.Errorf("an unexpected feature is on: %s", id)
		}
	}
}

// Reach the control by scrolling the open section through the input router.
func (s *stage) scrollToFeatureControl(name string) {
	s.t.Helper()
	if s.shell.router.Tab != protocol.TabSettings {
		s.t.Fatal("Settings is not open")
	}
	top, bottom := s.size.Y/6, s.size.Y-32
	for range 120 {
		scroll := float32(40)
		if node, ok := s.named(name); ok {
			at := centre(node.Desc.Bounds)
			if at.Y >= top && at.Y < bottom {
				return
			}
			if at.Y < top {
				scroll = -scroll
			}
		}
		at := f32.Pt(float32(s.size.X*2/3), float32(s.size.Y/2))
		s.queue(
			pointer.Event{Kind: pointer.Move, Position: at},
			pointer.Event{Kind: pointer.Scroll, Position: at, Scroll: f32.Pt(0, scroll)},
		)
		s.settle()
	}
	s.t.Fatalf("could not scroll to %q; on screen: %v", name, s.names())
}

// The Features section went away; its old route still lands, on Learning's
// list of what Ryoni learns, from the demo route, at startup and from ui.open.
func TestTheOldFeaturesRouteLandsOnWhatRyoniLearns(t *testing.T) {
	want := func(t *testing.T, stage *stage, how string) {
		t.Helper()
		if place := stage.shell.router.Current(); place.Tab != protocol.TabSettings || place.SettingsSection != "learn" {
			t.Fatalf("%s opened %#v, want settings/learn", how, place)
		}
		if _, shown := stage.named("Learn skills from its work"); !shown {
			t.Fatalf("%s did not show what Ryoni learns; on screen: %v", how, stage.names())
		}
	}
	t.Run("demo route", func(t *testing.T) {
		stage := newStage(t, image.Pt(1440, 900))
		stage.open("settings/features")
		want(t, stage, "the demo route")
		stage.wantFeatures()
	})
	t.Run("startup", func(t *testing.T) {
		stage := newStage(t, image.Pt(1440, 900))
		stage.shell = newShell(stage.runtime, Options{Route: protocol.TabSettings, SettingsSection: "features"})
		stage.frame()
		stage.settle()
		want(t, stage, "startup")
	})
	t.Run("running app", func(t *testing.T) {
		stage := newStage(t, image.Pt(1440, 900))
		stage.open("ask/new")
		data, err := json.Marshal(protocol.UIOpenParams{Tab: protocol.TabSettings, View: "features"})
		if err != nil {
			t.Fatal(err)
		}
		if err := stage.runtime.store.Apply(protocol.Event{Event: protocol.EvtUIFocus, Data: data}); err != nil {
			t.Fatal(err)
		}
		stage.frame()
		stage.settle()
		want(t, stage, "ui.open focus")
	})
}

func TestCompareModelsSwitchChangesTheDaemonAndAnswerSurface(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 1600))
	const answer = "ask/ask-20261110-094200-a17c"
	stage.open(answer)
	stage.wantFeatures()
	if _, shown := stage.named("Compare"); shown {
		t.Fatal("an answer offers Compare while Compare models is off")
	}

	stage.open("settings/chats")
	stage.scrollToFeatureControl("Compare models")
	stage.click("Compare models")
	stage.await("Compare models reaches settings.features.compare", func() bool { return stage.settings().Features["compare"] })
	stage.wantFeatures("compare")

	stage.open(answer)
	stage.await("Compare appears on the answer", func() bool { _, shown := stage.named("Compare"); return shown })
	stage.open("settings/chats")
	stage.scrollToFeatureControl("Compare models")
	stage.click("Compare models")
	stage.await("Compare models turns off again", func() bool { return !stage.settings().Features["compare"] })
	stage.wantFeatures()
	stage.open(answer)
	if _, shown := stage.named("Compare"); shown {
		t.Fatal("the answer still offers Compare after its feature was turned off")
	}
}

func TestLearningFeatureSwitchesPersistIndependently(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.open("settings/learn")
	for _, feature := range []struct{ id, name string }{
		{protocol.FeatureAutolearn, "Learn skills from its work"},
		{protocol.FeatureDecisions, "Remember project decisions"},
		{protocol.FeatureRules, "Stream rules and make-a-rule"},
		{protocol.FeatureGrievances, "Tool reports"},
	} {
		stage.scrollToFeatureControl(feature.name)
		stage.click(feature.name)
		id := feature.id
		stage.await(feature.name+" turns on", func() bool { return stage.settings().Features[id] })
	}
	stage.wantFeatures(protocol.FeatureAutolearn, protocol.FeatureDecisions, protocol.FeatureRules, protocol.FeatureGrievances)
}
