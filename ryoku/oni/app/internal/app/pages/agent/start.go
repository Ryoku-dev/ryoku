package agent

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

type boardStart struct {
	rows map[string]*placeRow
	add  kit.Plaque
	// a project that was just added, chosen once the daemon lists it
	added string
}

// one place an agent can work, a flat row: its name over where it is, the chosen one on the selected wash
type placeRow struct {
	click kit.Click
	hover look.Hover
	press anim.Tween
}

func (s *boardStart) row(key string) *placeRow {
	if s.rows == nil {
		s.rows = make(map[string]*placeRow)
	}
	row := s.rows[key]
	if row == nil {
		row = new(placeRow)
		s.rows[key] = row
	}
	return row
}

func (s *boardStart) layoutPlaces(gtx layout.Context, e *env.Env, snapshot state.Snapshot, b *board) layout.Dimensions {
	th := e.Theme
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	pick := func(index int) {
		b.place.projectIndex, b.place.worktreeIndex = index, worktreeRoot
		b.composer.Focus()
	}
	children := []layout.FlexChild{
		layout.Rigid(look.SectionHead(th, look.Head{Title: i18n.T("Where it works")})),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
	}
	place := func(key, title, facts string, index int) {
		row := s.row(key)
		if row.click.Clicked(gtx) {
			pick(index)
		}
		chosen := b.place.projectIndex == index
		var trail layout.Widget
		if chosen && index > 0 {
			b.place.worktree.Form, b.place.worktree.Label, b.place.worktree.Return = look.SelectQuiet, i18n.T("Worktree"), b.composer.FocusTag()
			b.place.worktree.Icon = look.Icon.Branch
			trail = func(gtx layout.Context) layout.Dimensions {
				return b.place.worktree.LayoutOptions(gtx, th, e.Overlays, look.Labelled(b.place.worktreeLabels(snapshot)), b.place.worktreeIndex)
			}
		} else if chosen {
			trail = look.IconWidget(look.Icon.Check, 20, th.R.Fg2)
		}
		if len(children) > 2 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 2}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return row.layout(gtx, th, title, facts, chosen, trail)
		}))
	}
	place("home", i18n.T("No project"), i18n.T("Your home folder"), 0)
	for index, project := range snapshot.Projects {
		if project.ID == s.added {
			s.added = ""
			b.place.projectIndex, b.place.worktreeIndex = index+1, worktreeRoot
		}
		place("project:"+project.ID, project.Name, paths.Short(project.Root), index+1)
	}
	s.add.Kind, s.add.Small, s.add.Label, s.add.Icon = kit.PlaqueQuiet, true, i18n.T("Add project"), look.Icon.Add
	if s.add.Clicked(gtx) {
		s.addProject(e, b)
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return s.add.Layout(gtx, th.Theme)
		}),
	)
	dimensions := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	b.place.update()
	return dimensions
}

// 48 high: the name over one line of where it is, the trailing room holds the chosen mark or the worktree choice
func (row *placeRow) layout(gtx layout.Context, th *look.Theme, title, facts string, chosen bool, trail layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(48))
	pad := gtx.Dp(th.Sp.S3)
	titleInk, quiet := look.RowInk(th, chosen)
	dimensions, hover := row.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		return row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	})
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	bounds := image.Rectangle{Max: size}
	look.RowWash(gtx, th, bounds, hover, press, chosen)
	if gtx.Focused(&row.click.Clickable) {
		kit.FocusRing(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small))
	}
	reserve := 0
	if trail != nil {
		record := op.Record(gtx.Ops)
		measure := gtx
		measure.Constraints = layout.Constraints{Max: image.Pt(size.X/2, size.Y)}
		trailed := trail(measure)
		call := record.Stop()
		reserve = trailed.Size.X + pad
		offset := op.Offset(image.Pt(size.X-pad-trailed.Size.X, (size.Y-trailed.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
	}
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad-reserve), size.Y)}
	look.MiddleLeft(text, pad, size.Y, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Row, Color: titleInk, MaxLines: 1}.Layout(gtx, th.Theme, title)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th.Theme, facts)
			}),
		)
	})
	return dimensions
}

func (s *boardStart) addProject(e *env.Env, b *board) {
	e.ChooseFolder(i18n.T("Add a project"), paths.Home(), func(folder string) {
		var added protocol.ProjectInfo
		e.Call(protocol.MProjectsAdd, protocol.ProjectAddParams{Path: folder}, &added, func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			s.added = added.ID
			b.composer.Focus()
		})
	}, func() {
		// without a chooser the Projects page has the field to type a folder into
		e.Navigate(protocol.TabProjects, "")
	})
}
