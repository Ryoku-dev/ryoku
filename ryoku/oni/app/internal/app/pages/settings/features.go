package settings

import (
	"image"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/desktop"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type featuresPanel struct {
	toggles [24]kit.Toggle
	on, off kit.Plaque
	open    kit.Plaque
	theia   kit.Plaque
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
		{"searchsteps", i18n.T("Search steps"), i18n.T("What Rashin searched and read while it answers")},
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

func featuresOn(features map[string]bool) int {
	on := 0
	for _, id := range protocol.FeatureIDs {
		if features[id] {
			on++
		}
	}
	return on
}

func featuresCount(features map[string]bool) string {
	return i18n.Tf("%d of %d on", featuresOn(features), len(protocol.FeatureIDs))
}

// one slab of switches for each area, under the count and the two acts that set them all
func (p *Page) featuresBlocks(gtx layout.Context, e *env.Env, blocks []layout.Widget) []layout.Widget {
	th := e.Theme
	b := &p.features
	features := e.Snapshot().Settings.Features
	bulk := func(button *kit.Plaque, label string, value bool) layout.Widget {
		button.Kind, button.Small, button.Label = kit.PlaqueQuiet, true, label
		return func(gtx layout.Context) layout.Dimensions {
			if button.Clicked(gtx) {
				patch := make(map[string]any, len(protocol.FeatureIDs))
				for _, id := range protocol.FeatureIDs {
					patch[id] = value
				}
				set(e, "features", patch)
			}
			return button.Layout(gtx, th.Theme)
		}
	}
	blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
		return look.SettingsSlab(gtx, th, []look.Setting{{
			Title:  i18n.T("Optional features"),
			Detail: featuresCount(features),
			Control: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(bulk(&b.on, i18n.T("Turn all on"), true)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
					layout.Rigid(bulk(&b.off, i18n.T("Turn all off"), false)),
				)
			},
		}})
	})
	all := appFeatures()
	groups := [...]struct {
		title      string
		start, end int
	}{
		{i18n.T("Ask"), 0, 8},
		{i18n.T("Answers"), 8, 13},
		{i18n.T("Agents and Teams"), 13, 18},
		{i18n.T("Memory and Index"), 18, 20},
		{i18n.T("Learning"), 20, 24},
	}
	for _, category := range groups {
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
		blocks = spacedBlocks(th, blocks, group(th, category.title, "", rows, nil))
	}
	b.theia.Kind, b.theia.Small, b.theia.Label, b.theia.Icon = kit.PlaqueQuiet, true, i18n.T("Open Theia settings"), look.Icon.OpenInNew
	theia := []look.Setting{{
		Title: i18n.T("Theia"), Detail: i18n.T("The tools that appear when you point at the screen or highlight text"),
		Control: func(gtx layout.Context) layout.Dimensions {
			if b.theia.Clicked(gtx) && e.Desktop.Launch != nil {
				e.Desktop.Launch(desktop.LaunchRequest{Name: "ryoku-shell", Args: []string{"hub", "open", "rashin/theia-on"}, Front: image.Pt(1100, 820)}, func(err error) {
					if err != nil {
						e.Notify(err.Error())
					}
				})
			}
			return b.theia.Layout(gtx, th.Theme)
		},
	}}
	return spacedBlocks(th, blocks, group(th, i18n.T("Desktop"), "", theia, nil))
}

// General names how many optional features are on and leads to them
func (p *Page) featuresRow(gtx layout.Context, e *env.Env) look.Setting {
	th, button := e.Theme, &p.features.open
	button.Kind, button.Small, button.Label, button.Icon = kit.PlaqueQuiet, true, i18n.T("Open Features"), look.Icon.Forward
	if button.Clicked(gtx) {
		p.jump(sectionFeatures)
	}
	return look.Setting{
		Title:   i18n.T("Optional features"),
		Detail:  featuresCount(e.Snapshot().Settings.Features),
		Control: func(gtx layout.Context) layout.Dimensions { return button.Layout(gtx, th.Theme) },
	}
}
