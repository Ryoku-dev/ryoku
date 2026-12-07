package settings

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// Only the active section builds blocks. Its long groups still use a virtual list.
func (p *Page) sectionBlocks(gtx layout.Context, e *env.Env, section int) []layout.Widget {
	clear(p.blocks)
	blocks := p.blocks[:0]
	switch section {
	case sectionAppearance:
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutAppearance(gtx, e) })
		blocks = spacedBlocks(e.Theme, blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutKeys(gtx, e) })
	case sectionChats:
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutAsk(gtx, e) })
		if e.Feature("history") {
			blocks = p.resumeBlocks(gtx, e, blocks)
		}
		if e.Feature("prompts") {
			blocks = p.promptsBlocks(gtx, e, blocks)
		}
		blocks = spacedBlocks(e.Theme, blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutAgents(gtx, e) })
		if e.Feature("mcp") {
			blocks = p.mcpBlocks(gtx, e, blocks)
		}
		blocks = p.featureBlocks(gtx, e, blocks, featuresAsk, featuresAnswers)
	case sectionWork:
		if e.Feature("diskcare") {
			blocks = p.diskBlocks(gtx, e, blocks)
		}
		blocks = p.featureBlocks(gtx, e, blocks, featuresWork)
	case sectionBots:
		blocks = p.botsBlocks(gtx, e, blocks)
	case sectionMemory:
		blocks = p.memoryBlocks(gtx, e, blocks)
		if e.Feature("profile") {
			blocks = p.profileBlocks(gtx, e, blocks)
		}
	case sectionSkills:
		blocks = p.skillsBlocks(gtx, e, blocks)
	case sectionSearch:
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutSearch(gtx, e) })
		blocks = p.featureBlocks(gtx, e, blocks, featuresKnowing)
	case sectionLearn:
		blocks = p.featureBlocks(gtx, e, blocks, featuresLearning)
	default:
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return p.layoutAbout(gtx, e) })
	}
	p.blocks = blocks
	return blocks
}

// the gap between the groups of a section
func spacedBlocks(th *look.Theme, blocks []layout.Widget, groups ...layout.Widget) []layout.Widget {
	for _, group := range groups {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S5}.Layout(gtx, group)
		})
	}
	return blocks
}

// the small head of a group inside a section, and what the group is about when that needs saying
func groupHead(th *look.Theme, title, caption string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(kit.RawText(th.Theme, th.T.Title, th.R.Fg, title))}
		if caption != "" {
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
				layout.Rigid(look.Paragraph(th, th.T.Detail, th.R.Fg2, caption)),
			)
		}
		return layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
}

// a group's head, its slab of rows, and the save for what it holds when it holds anything to save
func group(th *look.Theme, title, caption string, rows []look.Setting, save layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(groupHead(th, title, caption)),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return look.SettingsSlab(gtx, th, rows) }),
		}
		if save != nil {
			children = append(children, layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout), layout.Rigid(save))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// the save under a group, dimmed while nothing in it changed
func groupSave(th *look.Theme, plaque *kit.Plaque, changed bool) layout.Widget {
	plaque.Kind, plaque.Small, plaque.Label = kit.PlaqueTonal, true, i18n.T("Save")
	return func(gtx layout.Context) layout.Dimensions {
		if !changed {
			gtx = gtx.Disabled()
		}
		return plaque.Layout(gtx, th.Theme)
	}
}

// read right after it is drawn: by the next frame the setting has overwritten the flip
func namedSwitch(gtx layout.Context, th *look.Theme, name string, toggle *kit.Toggle, flipped func(on bool)) layout.Dimensions {
	dimensions := look.Named(gtx, name, func(gtx layout.Context) layout.Dimensions { return toggle.Layout(gtx, th.Theme) })
	if toggle.Changed() && flipped != nil {
		flipped(toggle.Value)
	}
	return dimensions
}

// The scroll hit area reaches the pane edge, even when the column is centered.
func (p *Page) layoutCategory(gtx layout.Context, e *env.Env, inset, width int) layout.Dimensions {
	gtx = look.SettingsPageContext(gtx)
	th := e.Theme
	blocks := p.sectionBlocks(gtx, e, p.current)
	if p.jumped {
		p.scroll.UpdateInput(gtx)
		p.scroll.ScrollTo(0)
		p.jumped = false
		gtx.Execute(op.InvalidateCmd{})
	}
	dimensions := p.scroll.Layout(gtx, th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
		full := gtx.Constraints.Max.X
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = min(gtx.Constraints.Min.X, width), width
		defer op.Offset(image.Pt(inset, 0)).Push(gtx.Ops).Pop()
		var spacing layout.Inset
		if index == 0 {
			spacing.Top = th.Sp.S4
		}
		if index == len(blocks)-1 {
			spacing.Bottom = th.Sp.S5
		}
		gtx.Constraints.Max.Y = 1 << 20
		dimensions := spacing.Layout(gtx, blocks[index])
		return layout.Dimensions{Size: image.Pt(full, dimensions.Size.Y)}
	})
	if p.jumped {
		// A link inside the active page was clicked during layout.
		gtx.Execute(op.InvalidateCmd{})
	}
	return dimensions
}
