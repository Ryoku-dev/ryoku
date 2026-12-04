package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

// openStoreCategory returns to the default desktop catalogue.
func (a *App) openStoreCategory() { a.selectStoreCategory("subshells") }

func (a *App) selectStoreCategory(category string) {
	v := a.ryostoreView
	query, installed := v.query.Text(), v.installedOnly.Value
	if v.busy {
		return
	}
	v.Open(category)
	v.query.SetText(query)
	v.installedOnly.Value = installed
	v.batchPending = false
	if a.view != viewRyostore {
		a.navigate(viewRyostore)
	}
}

func (a *App) storeNavButton(id string) *widget.Clickable {
	if a.navButtons == nil {
		a.navButtons = make(map[string]*widget.Clickable)
	}
	if a.navButtons[id] == nil {
		a.navButtons[id] = new(widget.Clickable)
	}
	return a.navButtons[id]
}

func (a *App) storeNavigation(gtx layout.Context, compact bool) layout.Dimensions {
	if !a.customisationsAvailable() {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.softwareNavRow(gtx, compact, viewBrowse, "Applications")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.softwareNavRow(gtx, compact, viewInstalled, "Installed")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.softwareNavRow(gtx, compact, viewUpdates, "Updates")
			}),
		)
	}
	v := a.ryostoreView
	opened := !compact && !a.storeTreeClosed
	unfold := a.navMotion.Value(gtx, "store:unfold", opened, 260*time.Millisecond, a.reducedMotion.Value)
	count := 1
	if !compact && unfold > 0 {
		count += len(marketCategories)
	}
	if a.applicationsAvailable() {
		count++
		if a.applicationsAvailable() && !compact && a.view != viewRyostore && a.view != viewPreferences {
			count += 2
		}
	}
	return a.navigationScroll.Layout(gtx, &a.navigationList, count, func(gtx layout.Context, index int) layout.Dimensions {
		if index == 0 {
			click := a.storeNavButton("store:folder")
			if click.Clicked(gtx) {
				if compact || a.view != viewRyostore {
					a.collapsed = false
					a.navigationExpanded = true
					a.storeTreeClosed = false
					if a.view != viewRyostore {
						a.navigate(viewRyostore)
					}
				} else {
					a.storeTreeClosed = !a.storeTreeClosed
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			for {
				e, ok := gtx.Event(key.Filter{Focus: click, Name: key.NameLeftArrow}, key.Filter{Focus: click, Name: key.NameRightArrow})
				if !ok {
					break
				}
				if event, ok := e.(key.Event); ok && event.State == key.Press {
					if event.Name == key.NameLeftArrow {
						a.storeTreeClosed = true
					} else {
						a.collapsed = false
						a.navigationExpanded = true
						a.storeTreeClosed = false
					}
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			return a.storeFolderRow(gtx, click, compact, opened)
		}
		if !compact && unfold > 0 && index <= len(marketCategories) {
			category := marketCategories[index-1]
			id, name, n := category.id, category.label, len(marketItems(v.catalog.Items, category.id))
			click := a.storeNavButton("store:category:" + id)
			if click.Clicked(gtx) {
				a.selectStoreCategory(id)
				gtx.Execute(op.InvalidateCmd{})
			}
			for {
				e, ok := gtx.Event(key.Filter{Focus: click, Name: key.NameLeftArrow})
				if !ok {
					break
				}
				if event, ok := e.(key.Event); ok && event.State == key.Press {
					a.storeTreeClosed = true
					gtx.Execute(key.FocusCmd{Tag: a.storeNavButton("store:folder")})
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			selected := a.view == viewRyostore && !v.showingSources && marketCategory(v.category) == id
			height := int(float32(gtx.Dp(30)) * unfold)
			if height == 0 {
				return layout.Dimensions{}
			}
			defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, height)}.Push(gtx.Ops).Pop()
			defer op.Offset(image.Pt(-gtx.Dp(unit.Dp(8*(1-unfold))), 0)).Push(gtx.Ops).Pop()
			a.storeCategoryRow(gtx, click, id, name, n, selected)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
		}
		appIndex := index - 1
		if !compact && unfold > 0 {
			appIndex -= len(marketCategories)
		}
		view, title := viewBrowse, "Applications"
		if appIndex == 1 {
			view, title = viewInstalled, "Installed"
		}
		if appIndex == 2 {
			view, title = viewUpdates, "Updates"
		}
		click := a.storeNavButton(view)
		if click.Clicked(gtx) {
			a.navigate(view)
			gtx.Execute(op.InvalidateCmd{})
		}
		return a.railAction(gtx, click, view, title, compact, a.view == view)
	})
}

func (a *App) storeFolderRow(gtx layout.Context, click *widget.Clickable, compact, opened bool) layout.Dimensions {
	hover := a.navMotion.Value(gtx, "hover:store:folder", click.Hovered() || gtx.Focused(click), 240*time.Millisecond, a.reducedMotion.Value)
	active := a.navMotion.Value(gtx, "selected:store:folder", a.view == viewRyostore && !opened, 240*time.Millisecond, a.reducedMotion.Value)
	unfold := a.navMotion.Value(gtx, "store:unfold", opened, 260*time.Millisecond, a.reducedMotion.Value)
	bg := blendColor(shapeTheme.Planes().Side, desktop.Roles.Select(), float64(active))
	bg = blendColor(bg, colors.bright, float64(hover)*0.06)
	fg := blendColor(colors.subtle, colors.bright, float64(hover))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		state := "collapsed"
		if opened {
			state = "expanded"
		}
		semantic.LabelOp("RyoStore, " + state).Add(gtx.Ops)
		semantic.SelectedOp(a.view == viewRyostore && !opened).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return roundedBackground(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(34)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if compact {
					size := gtx.Dp(18)
					gtx.Constraints.Min = image.Pt(size, size)
					gtx.Constraints.Max = gtx.Constraints.Min
					return navigationIcons[viewRyostore].Layout(gtx, fg)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						size := gtx.Dp(16)
						gtx.Constraints.Min = image.Pt(size, size)
						gtx.Constraints.Max = gtx.Constraints.Min
						transform := f32.Affine2D{}.Rotate(f32.Pt(float32(size)/2, float32(size)/2), float32(math.Pi/2)*unfold)
						defer op.Affine(transform).Push(gtx.Ops).Pop()
						return navigationIcons["tree-closed"].Layout(gtx, fg)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						defer op.Offset(image.Pt(gtx.Dp(unit.Dp(2*hover)), 0)).Push(gtx.Ops).Pop()
						ink := blendColor(colors.dim, colors.accent, float64(unfold))
						return label(a.theme, 10, "00", ink).Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(mediumLabel(a.theme, 11, "R Y O S T O R E", colors.bright).Layout),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						y := gtx.Dp(1)
						paint.FillShape(gtx.Ops, desktop.Roles.Guide(), clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, y)}.Op())
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(label(a.theme, 10, fmt.Sprint(len(marketCategories)), colors.dim).Layout),
				)
			})
		})
	})
}

// West keeps the row's width and height, but Gio's W alignment only clears
// the horizontal minimum. Clear the vertical minimum for the label so it is
// measured at its natural height before W centres it in the row.
func storeRowLabel(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return content(gtx)
	})
}

func (a *App) storeCategoryRow(gtx layout.Context, click *widget.Clickable, id, name string, count int, selected bool) layout.Dimensions {
	hover := a.navMotion.Value(gtx, "hover:store:"+id, click.Hovered() || gtx.Focused(click), 240*time.Millisecond, a.reducedMotion.Value)
	active := a.navMotion.Value(gtx, "selected:store:"+id, selected, 240*time.Millisecond, a.reducedMotion.Value)
	guide := desktop.Roles.Guide()
	if a.view == viewRyostore {
		guide = desktop.Roles.GuideLit()
	}
	x, h := gtx.Dp(6), gtx.Dp(30)
	paint.FillShape(gtx.Ops, guide, clip.Rect{Min: image.Pt(x, 0), Max: image.Pt(x+gtx.Dp(1), h)}.Op())
	branch := guide
	if selected {
		branch = colors.accent
	}
	paint.FillShape(gtx.Ops, branch, clip.Rect{Min: image.Pt(x, h/2), Max: image.Pt(x+gtx.Dp(8), h/2+gtx.Dp(1))}.Op())
	bg := blendColor(shapeTheme.Planes().Side, desktop.Roles.Select(), float64(active))
	bg = blendColor(bg, colors.bright, float64(hover)*0.06)
	fg := blendColor(colors.subtle, desktop.Roles.OnContainer, float64(active))
	fg = blendColor(fg, colors.bright, float64(hover)*(1-float64(active)))
	return layout.Inset{Left: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(fmt.Sprintf("%s, %d items", name, count)).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
			return roundedBackground(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					title := label(a.theme, 13, name, fg)
					title.MaxLines = 1
					return storeRowLabel(gtx, title.Layout)
				})
			})
		})
	})
}
