package settings

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type featuresPanel struct {
	toggles [24]kit.Toggle
}

type appFeature struct {
	id, name, detail string
}

func appFeatures() [24]appFeature {
	return [24]appFeature{
		{"prompts", i18n.T("Prompt library"), i18n.T("Prompts, templates and snippets a slash away in Ask")},
		{"enhance", i18n.T("Improve my prompt"), i18n.T("Rewrite a draft so it gets a better answer")},
		{"askwriting", i18n.T("Writing tools in Ask"), i18n.T("Fix, rewrite or change the tone of what you send")},
		{"analyze", i18n.T("Analyze a file"), i18n.T("Ask about a file's contents and key numbers")},
		{"audio", i18n.T("Audio files"), i18n.T("A transcript and summary of a recording")},
		{"video", i18n.T("Video links"), i18n.T("A summary of a video with its key moments")},
		{"history", i18n.T("Star and archive"), i18n.T("Keep favourite conversations on top, tuck old ones away")},
		{"searchsteps", i18n.T("Search steps"), i18n.T("What Ryoni searched and read while it answers")},
		{"compare", i18n.T("Compare models"), i18n.T("Two or three models answer the same question side by side")},
		{"share", i18n.T("Share as a picture"), i18n.T("Turn an answer into a picture to send anywhere")},
		{"quote", i18n.T("Ask again about a picture"), i18n.T("Put a picture from a conversation back into your question")},
		{"mindmap", i18n.T("Mind maps"), i18n.T("Explore and save a mind map drawn in an answer")},
		{"artifacts", i18n.T("Artifacts"), i18n.T("Preview pages agents make and let them fix what breaks")},
		{"research", i18n.T("Deep research"), i18n.T("A research dream that ends in a cited report")},
		{"schedules", i18n.T("Scheduled runs"), i18n.T("Questions, tasks or research on a schedule")},
		{"setupcards", i18n.T("Setup cards"), i18n.T("Agents pause with clear steps when they need you")},
		{"mcp", i18n.T("MCP servers"), i18n.T("Your own tool servers, with sign-in and a health check")},
		{"diskcare", i18n.T("Disk care"), i18n.T("See what agents keep on disk and clear it")},
		{"profile", i18n.T("About me"), i18n.T("Your name, your work and how you like answers")},
		{"collections", i18n.T("Collections"), i18n.T("Save answers and files, then chat with them together")},
		{protocol.FeatureAutolearn, i18n.T("Learn skills from its work"), i18n.T("What worked in a session becomes a skill you can review")},
		{protocol.FeatureDecisions, i18n.T("Remember project decisions"), i18n.T("Decisions stay with each project for later sessions")},
		{protocol.FeatureRules, i18n.T("Stream rules and make-a-rule"), i18n.T("Project rules apply while an answer is written")},
		{protocol.FeatureGrievances, i18n.T("Tool reports"), i18n.T("A private report when a tool misbehaves")},
	}
}

// the groups of optional switches, each shown in the section it belongs to
const (
	featuresAsk = iota
	featuresAnswers
	featuresWork
	featuresKnowing
	featuresLearning
)

type featureGroup struct {
	title      string
	start, end int
}

func featureGroups() [5]featureGroup {
	return [5]featureGroup{
		{i18n.T("Ask, optional"), 0, 8},
		{i18n.T("Answers, optional"), 8, 13},
		{i18n.T("Agents and teams, optional"), 13, 18},
		{i18n.T("Memory and search, optional"), 18, 20},
		{i18n.T("What Ryoni learns"), 20, 24},
	}
}

// the switches of the given groups, each a slab under its head, after the section's own settings
func (p *Page) featureBlocks(gtx layout.Context, e *env.Env, blocks []layout.Widget, which ...int) []layout.Widget {
	th := e.Theme
	b := &p.features
	features := e.Snapshot().Settings.Features
	all := appFeatures()
	groups := featureGroups()
	for _, at := range which {
		category := groups[at]
		rows := make([]look.Setting, 0, category.end-category.start)
		for index := category.start; index < category.end; index++ {
			feature := all[index]
			toggle := &b.toggles[index]
			rows = append(rows, look.Setting{
				Title: feature.name, Detail: feature.detail,
				Control: func(gtx layout.Context) layout.Dimensions {
					toggle.Value = features[feature.id]
					return namedSwitch(gtx, th, feature.name, toggle, func(on bool) { set(e, "features", map[string]any{feature.id: on}) })
				},
			})
		}
		if len(blocks) == 0 {
			blocks = append(blocks, group(th, category.title, "", rows, nil))
			continue
		}
		blocks = spacedBlocks(th, blocks, group(th, category.title, "", rows, nil))
	}
	return blocks
}

// LearningOn counts what Ryoni may learn from how the person works, the
// learning switches that are on.
func LearningOn(features map[string]bool) int {
	on := 0
	all := appFeatures()
	for _, feature := range all[featureGroups()[featuresLearning].start:] {
		if features[feature.id] {
			on++
		}
	}
	return on
}
