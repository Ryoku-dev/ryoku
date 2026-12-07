package learning

import (
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

type skillsSection struct {
	result  protocol.LearningSkillsResult
	rows    map[string]*itemRow
	detail  protocol.SkillContent
	opened  string
	pending uint64
	err     string
}

func (s *skillsSection) load(e *env.Env) {
	s.pending++
	request := s.pending
	var result protocol.LearningSkillsResult
	e.Call(protocol.MLearningSkills, nil, &result, func(err error) {
		if request != s.pending {
			return
		}
		if err != nil {
			s.err = err.Error()
			return
		}
		s.result, s.err = result, ""
	})
}

func (s *skillsSection) layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	if s.rows == nil {
		s.rows = make(map[string]*itemRow)
	}
	var rows []layout.Widget
	if s.err != "" {
		rows = append(rows, look.Paragraph(th, th.T.Detail, th.R.Jasper, i18n.Tf("Could not read learned skills: %s", s.err)))
	}
	for _, skill := range s.result.Skills {
		name := skill.Name
		row := s.rows[name]
		if row == nil {
			row = &itemRow{}
			s.rows[name] = row
		}
		open := i18n.T("Open skill")
		if s.opened == name {
			open = i18n.T("Close skill")
		}
		spec := rowSpec{
			Title: name, Detail: skill.Description, Open: s.opened == name,
			Menu: []kit.MenuItem{
				{Icon: look.Icon.FolderOpen, Label: open, Shortcut: i18n.T("Enter")},
				{Icon: look.Icon.Delete, Label: i18n.T("Delete skill"), Shortcut: i18n.T("Delete"), Danger: true},
			},
		}
		// a built-in or authored skill of the same name is the one that runs
		if skill.Shadowed {
			spec.Trail = i18n.T("Not used")
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			dimensions, event := row.layout(gtx, e, spec)
			switch {
			case event.activated || event.picked == 0:
				s.toggle(e, name)
			case event.deleted || event.picked == 1:
				s.delete(e, name)
			}
			if s.opened != name {
				return dimensions
			}
			text := withoutFrontmatter(s.detail.Text)
			if text == "" {
				text = i18n.T("Reading skill…")
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(layout.Context) layout.Dimensions { return dimensions }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return opened(gtx, th, text) }),
			)
		})
	}
	return rowList(gtx, th, i18n.T("Skills Rashin writes from its work are listed here."), rows)
}

// a skill file opens with its frontmatter, which the row's name and line already say
func withoutFrontmatter(text string) string {
	rest, ok := strings.CutPrefix(strings.TrimLeft(text, "\n"), "---\n")
	if !ok {
		return text
	}
	if _, body, found := strings.Cut(rest, "\n---"); found {
		return strings.TrimSpace(body)
	}
	return text
}

func (s *skillsSection) toggle(e *env.Env, name string) {
	if s.opened == name {
		s.opened, s.detail = "", protocol.SkillContent{}
		return
	}
	s.opened, s.detail = name, protocol.SkillContent{}
	var result protocol.SkillContent
	e.Call(protocol.MSkillsGet, protocol.SkillParams{ID: protocol.ManagedSkillSet + "/" + name}, &result, func(err error) {
		if s.opened != name {
			return
		}
		if err != nil {
			s.detail.Text = err.Error()
			return
		}
		s.detail = result
	})
}

func (s *skillsSection) delete(e *env.Env, name string) {
	var result protocol.LearningSkillsResult
	e.Call(protocol.MLearningSkillDelete, protocol.LearningSkillParams{Name: name}, &result, func(err error) {
		if err != nil {
			e.Report(err)
			return
		}
		s.result = result
		if s.opened == name {
			s.opened, s.detail = "", protocol.SkillContent{}
		}
		e.Notify(i18n.T("Skill deleted."))
	})
}
