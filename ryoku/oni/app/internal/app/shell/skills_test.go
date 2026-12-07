package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/app/internal/protocol"
)

func (s *stage) skillsOff() []string {
	s.t.Helper()
	var settings protocol.Settings
	if err := s.runtime.client.Call(context.Background(), protocol.MSettingsGet, protocol.Empty{}, &settings); err != nil {
		s.t.Fatal(err)
	}
	return settings.Skills.Off
}

// Settings, Skills turns a set off for every model, reads a skill in the side panel and copies a missing command's install line
func TestSettingsSkillsTurnsASetOffReadsASkillAndCopiesTheInstall(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	// Knowledge's Skills tab in Settings
	stage.open("settings")
	stage.click("Knowledge")
	stage.click("Skills")
	stage.await("the sets arrive", func() bool { _, ok := stage.named("Superpowers for every model"); return ok })

	stage.scrollToFeatureControl("OpenSpec for every model")
	stage.click("OpenSpec for every model")
	stage.await("the daemon stores OpenSpec as off", func() bool { return slices.Equal(stage.skillsOff(), []string{"openspec"}) })

	stage.scrollToFeatureControl("Copy the openspec install command")
	stage.click("Copy the openspec install command")
	if got := stage.clipboard(); got != "npm install -g @fission-ai/openspec" {
		t.Fatalf("the clipboard holds %q", got)
	}

	stage.scrollToFeatureControl("systematic-debugging")
	stage.click("systematic-debugging")
	stage.await("the skill's text in the side panel", func() bool { _, ok := stage.named("Systematic Debugging"); return ok })
	if _, ok := stage.named("Close systematic-debugging"); !ok {
		t.Fatalf("the sheet has no Close: %v", stage.names())
	}
	if slices.ContainsFunc(stage.names(), func(name string) bool { return strings.Contains(name, "description:") }) {
		t.Fatal("the sheet shows the skill's frontmatter")
	}
	stage.click("Close systematic-debugging")
	stage.await("the sheet to close", func() bool { _, ok := stage.named("Systematic Debugging"); return !ok })
}
