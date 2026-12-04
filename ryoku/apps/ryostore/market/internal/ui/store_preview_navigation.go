package ui

import (
	"fmt"
	"image"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

var storeExpandIcon, _ = widget.NewIcon(icons.NavigationFullscreen)

var viewerPreviousIcon, _ = widget.NewIcon(icons.NavigationChevronLeft)
var viewerNextIcon, _ = widget.NewIcon(icons.NavigationChevronRight)
var viewerZoomOutIcon, _ = widget.NewIcon(icons.ContentRemove)
var viewerZoomInIcon, _ = widget.NewIcon(icons.ContentAdd)

func (v *RyostoreView) viewerIcon(gtx layout.Context, key, name string, icon *widget.Icon, enabled bool, action func()) layout.Dimensions {
	click := v.control(key)
	if enabled && click.Clicked(gtx) {
		action()
		gtx.Execute(op.InvalidateCmd{})
	}
	if !enabled {
		gtx = gtx.Disabled()
	}
	size := gtx.Dp(36)
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	dims := click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		if enabled {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		bg, ink := colors.surface2, colors.bright
		if !enabled {
			ink = colors.dim
		} else if click.Hovered() || gtx.Focused(click) {
			bg = colors.raised
		}
		return roundedBackground(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(20)
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return icon.Layout(gtx, ink)
			})
		})
	})
	if gtx.Focused(click) {
		kit.FocusRing(gtx, shapeTheme, image.Rectangle{Max: dims.Size}, gtx.Dp(4))
	}
	return dims
}

func (v *RyostoreView) resetPreviewZoom() {
	v.previewZoom = 1
	v.previewPan = f32.Point{}
}

func (v *RyostoreView) closePreview() {
	v.previewFull = false
	v.resetPreviewZoom()
}

func (v *RyostoreView) previewWithExpand(gtx layout.Context, th *material.Theme, raw string) layout.Dimensions {
	dims := v.preview(gtx, th, raw, false)
	entry, ok := v.previewCache[storePreviewKey(raw, false)]
	if !ok || entry.err != nil || raw == "" || storeExpandIcon == nil {
		return dims
	}
	rect, scale := screenshotPlacement(entry.image.Size(), dims.Size)
	if scale == 0 {
		return dims
	}
	size := min(gtx.Dp(32), min(rect.Dx(), rect.Dy()))
	if size <= 0 {
		return dims
	}
	margin := min(gtx.Dp(6), min(rect.Dx()-size, rect.Dy()-size))
	offset := image.Pt(rect.Max.X-margin-size, rect.Min.Y+margin)
	stack := op.Offset(offset).Push(gtx.Ops)
	defer stack.Pop()
	area := clip.Rect{Max: image.Pt(size, size)}.Push(gtx.Ops)
	defer area.Pop()
	click := v.control("expand-preview-image")
	if click.Clicked(gtx) {
		v.previewFull = true
		v.resetPreviewZoom()
		gtx.Execute(op.InvalidateCmd{})
	}
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp("Expand image").Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return roundedBackground(gtx, colors.surface, 4, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				iconSize := min(gtx.Dp(20), size)
				gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
				return storeExpandIcon.Layout(gtx, colors.bright)
			})
		})
	})
	if gtx.Focused(click) {
		kit.FocusRing(gtx, shapeTheme, image.Rectangle{Max: image.Pt(size, size)}, gtx.Dp(4))
	}
	return dims
}

// storePreviewWindow keeps the current image visible while limiting thumbnail
// requests and controls to the space available. Previous and Next reach the
// rest, including when there is only room for one thumbnail.
func storePreviewWindow(count, selected, capacity int) (int, int) {
	capacity = min(count, max(1, capacity))
	start := max(0, min(selected-capacity/2, count-capacity))
	return start, start + capacity
}

func layoutStoreGallery(v *RyostoreView, gtx layout.Context, th *material.Theme, item ryostore.Item, full bool) layout.Dimensions {
	groups := storePreviewGroups(item)
	if len(groups) == 0 {
		return layout.Dimensions{}
	}
	v.previewGroup = max(0, min(v.previewGroup, len(groups)-1))
	group := groups[v.previewGroup]
	v.previewIndex = max(0, min(v.previewIndex, len(group.images)-1))

	gap := shapeTheme.Sp.S2
	imageRow := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.previewWithExpand(gtx, th, group.images[v.previewIndex])
	})
	if full {
		imageRow = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.zoomPreview(gtx, th, group.images[v.previewIndex])
		})
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !full {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: shapeTheme.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, mediumLabel(th, 15, "Image viewer", colors.bright).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.button(gtx, th, "open-preview", "Open externally", false, !v.busy, func() { v.openLink(group.images[v.previewIndex]) })
					}),
					layout.Rigid(layout.Spacer{Width: gap}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.viewerIcon(gtx, "expand-preview", "Close image viewer", storeExpandIcon, true, v.closePreview)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(groups) == 1 {
				if group.name == "Preview" {
					return storeText(th, "Preview")(gtx)
				}
				return storeText(th, "Screenshots: "+group.name)(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(storeText(th, fmt.Sprintf("Screenshots: %s (%d of %d)", group.name, v.previewGroup+1, len(groups)))),
				storeGap(gap),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.galleryGroups.Layout(gtx, len(groups), func(gtx layout.Context, i int) layout.Dimensions {
						return layout.Inset{Right: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return v.button(gtx, th, fmt.Sprintf("preview-group:%d", i), groups[i].name, v.previewGroup == i, true, func() {
								if v.previewGroup != i || v.previewIndex != 0 {
									v.resetPreviewZoom()
								}
								v.previewGroup = i
								v.previewIndex = 0
							})
						})
					})
				}),
				storeGap(gap),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(groups) == 2 && len(groups[0].name)+len(groups[1].name) < 32 && gtx.Constraints.Max.X >= gtx.Dp(400) {
						return layout.Dimensions{}
					}
					return layoutStorePreviewPair(gtx, gap,
						func(gtx layout.Context) layout.Dimensions {
							return v.button(gtx, th, "previous-preview-group", "Previous part", false, true, func() {
								v.resetPreviewZoom()
								v.previewGroup = (v.previewGroup + len(groups) - 1) % len(groups)
								v.previewIndex = 0
							})
						},
						func(gtx layout.Context) layout.Dimensions {
							return v.button(gtx, th, "next-preview-group", "Next part", false, true, func() {
								v.resetPreviewZoom()
								v.previewGroup = (v.previewGroup + 1) % len(groups)
								v.previewIndex = 0
							})
						})
				}),
			)
		}),
		storeGap(gap),
		imageRow,
		storeGap(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if full {
				return layout.Dimensions{}
			}
			return storeText(th, fmt.Sprintf("Image %d of %d", v.previewIndex+1, len(group.images)))(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(group.images) < 2 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if full {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutStorePreviewThumbnails(v, gtx, th, group.images)
					})
				}
				return layoutStorePreviewThumbnails(v, gtx, th, group.images)
			})
		}),
		storeGap(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if full {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.viewerIcon(gtx, "previous-preview", "Previous image", viewerPreviousIcon, len(group.images) > 1, func() {
								v.resetPreviewZoom()
								v.previewIndex = (v.previewIndex + len(group.images) - 1) % len(group.images)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: gap, Right: gap}.Layout(gtx, storeText(th, fmt.Sprintf("%d / %d", v.previewIndex+1, len(group.images))))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.viewerIcon(gtx, "next-preview", "Next image", viewerNextIcon, len(group.images) > 1, func() {
								v.resetPreviewZoom()
								v.previewIndex = (v.previewIndex + 1) % len(group.images)
							})
						}),
						layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S4}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.viewerIcon(gtx, "preview-zoom-out", "Zoom out", viewerZoomOutIcon, v.previewZoom > 1, func() { v.adjustPreviewZoom(1 / 1.25) })
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: gap, Right: gap}.Layout(gtx, storeText(th, fmt.Sprintf("%.0f%%", v.previewZoom*100)))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.viewerIcon(gtx, "preview-zoom-in", "Zoom in", viewerZoomInIcon, v.previewZoom < 4, func() { v.adjustPreviewZoom(1.25) })
						}),
						layout.Rigid(layout.Spacer{Width: gap}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.button(gtx, th, "preview-zoom-reset", "Fit", false, v.previewZoom > 1, v.resetPreviewZoom)
						}),
					)
				})
			}
			var actions []layout.Widget
			if len(group.images) > 1 {
				actions = append(actions,
					func(gtx layout.Context) layout.Dimensions {
						return v.button(gtx, th, "previous-preview", "Previous", false, true, func() {
							v.resetPreviewZoom()
							v.previewIndex = (v.previewIndex + len(group.images) - 1) % len(group.images)
						})
					},
					func(gtx layout.Context) layout.Dimensions {
						return v.button(gtx, th, "next-preview", "Next", false, true, func() {
							v.resetPreviewZoom()
							v.previewIndex = (v.previewIndex + 1) % len(group.images)
						})
					})
			}
			actions = append(actions,
				func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "expand-preview", "Full-size viewer", false, true, func() {
						v.previewFull = true
						v.resetPreviewZoom()
					})
				},
				func(gtx layout.Context) layout.Dimensions {
					return v.button(gtx, th, "open-preview", "Open externally", false, !v.busy, func() { v.openLink(group.images[v.previewIndex]) })
				})
			return detailActions(gtx, func(layout.Context) layout.Dimensions { return layout.Dimensions{} }, actions)
		}),
	)
}

// Separate rows on narrow surfaces rather than squeezing or overlapping buttons.
func layoutStorePreviewPair(gtx layout.Context, gap unit.Dp, first, second layout.Widget) layout.Dimensions {
	if gtx.Constraints.Max.X < gtx.Dp(340) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(first), storeGap(gap), layout.Rigid(second))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(first), layout.Rigid(layout.Spacer{Width: gap}.Layout), layout.Rigid(second))
}

func layoutStorePreviewThumbnails(v *RyostoreView, gtx layout.Context, th *material.Theme, images []string) layout.Dimensions {
	width := gtx.Dp(76)
	spacing := gtx.Dp(shapeTheme.Sp.S2)
	capacity := max(1, (gtx.Constraints.Max.X+spacing)/(max(1, width+spacing)))
	start, end := storePreviewWindow(len(images), v.previewIndex, min(capacity, 7))
	children := make([]layout.FlexChild, 0, (end-start)*2-1)
	for i := start; i < end; i++ {
		i := i
		if i > start {
			children = append(children, layout.Rigid(layout.Spacer{Width: shapeTheme.Sp.S2}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			click := v.control(fmt.Sprintf("preview-image:%d:%d", v.previewGroup, i))
			if click.Clicked(gtx) {
				if v.previewIndex != i {
					v.resetPreviewZoom()
				}
				v.previewIndex = i
				gtx.Execute(op.InvalidateCmd{})
			}
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(fmt.Sprintf("Image %d of %d", i+1, len(images))).Add(gtx.Ops)
				semantic.SelectedOp(i == v.previewIndex).Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				w := max(0, min(gtx.Constraints.Max.X, width))
				gtx.Constraints.Max.X = w
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, w)
				border := colors.line
				if i == v.previewIndex {
					border = colors.accent
				}
				dims := boxed(gtx, colors.surface, border, 0, func(gtx layout.Context) layout.Dimensions {
					return v.previewIn(gtx, th, images[i], image.Pt(max(0, w), gtx.Dp(48)), true)
				})
				if gtx.Focused(click) {
					kit.FocusRing(gtx, shapeTheme, image.Rectangle{Max: dims.Size}, gtx.Dp(6))
				}
				return dims
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}
