package ui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type storePreviewRequest struct {
	raw, key  string
	thumbnail bool
}

func storePreviewKey(raw string, thumbnail bool) string {
	if thumbnail {
		return raw + "\x00thumbnail"
	}
	return raw
}

// Keep enough tiles resident for a wide viewport without reducing the
// original-resolution image used by the full-size viewer.
func storeThumbnail(src image.Image) image.Image {
	size := src.Bounds().Size()
	const maxPixels = 400000
	if int64(size.X)*int64(size.Y) <= maxPixels {
		return src
	}
	scale := math.Sqrt(float64(maxPixels) / float64(size.X*size.Y))
	width, height := max(1, int(float64(size.X)*scale)), max(1, int(float64(size.Y)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	bounds := src.Bounds()
	for y := range height {
		sy := bounds.Min.Y + y*size.Y/height
		for x := range width {
			sx := bounds.Min.X + x*size.X/width
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// Images are decoded off the event goroutine. Both failures and successes are
// cached, so an unavailable image does not trigger a request on every frame.
type storeCachedPreview struct {
	image  paint.ImageOp
	err    error
	pixels int64
	used   uint64
}

func (v *RyostoreView) consumePreviews() bool {
	changed := false
	for {
		select {
		case result := <-v.previewResults:
			changed = true
			v.previewActive--
			delete(v.previewPending, result.url)
			v.previewClock++
			entry := storeCachedPreview{err: result.err, used: v.previewClock}
			if result.err == nil {
				entry.image = paint.NewImageOp(result.image)
				s := result.image.Bounds().Size()
				entry.pixels = int64(s.X) * int64(s.Y)
			}
			v.previewCache[result.url] = entry
			v.previewPixels += entry.pixels
			for len(v.previewCache) > 128 || v.previewPixels > 32000000 {
				var oldest string
				var age uint64 = ^uint64(0)
				for key, candidate := range v.previewCache {
					if key != result.url && candidate.used < age {
						oldest, age = key, candidate.used
					}
				}
				if oldest == "" {
					break
				}
				v.previewPixels -= v.previewCache[oldest].pixels
				delete(v.previewCache, oldest)
			}
			if len(v.previewQueue) > 0 {
				next := v.previewQueue[0]
				v.previewQueue[0] = storePreviewRequest{}
				v.previewQueue = v.previewQueue[1:]
				v.startPreview(next)
			}
		default:
			return changed
		}
	}
}

func (v *RyostoreView) previewIn(gtx layout.Context, th *material.Theme, raw string, bounds image.Point, cover bool) layout.Dimensions {
	bounds.X = max(0, bounds.X)
	bounds.Y = max(0, bounds.Y)
	paint.FillShape(gtx.Ops, colors.surface, clip.Rect{Max: bounds}.Op())
	key := storePreviewKey(raw, cover)
	entry, ok := v.previewCache[key]
	if !ok {
		v.loadPreview(raw, cover)
	}
	if !ok || entry.err != nil || raw == "" {
		text := "Loading preview…"
		if raw == "" {
			text = "No preview available"
		} else if ok {
			text = "Preview unavailable"
		}
		gtx.Constraints = layout.Exact(bounds)
		layout.Center.Layout(gtx, storeText(th, text))
		return layout.Dimensions{Size: bounds}
	}
	v.previewClock++
	entry.used = v.previewClock
	v.previewCache[key] = entry
	size := entry.image.Size()
	rect, scale := screenshotPlacement(size, bounds)
	if cover && size.X > 0 && size.Y > 0 && bounds.X > 0 && bounds.Y > 0 {
		scale = max(float32(bounds.X)/float32(size.X), float32(bounds.Y)/float32(size.Y))
		w, h := int(float32(size.X)*scale), int(float32(size.Y)*scale)
		rect = image.Rect((bounds.X-w)/2, (bounds.Y-h)/2, (bounds.X-w)/2+w, (bounds.Y-h)/2+h)
	}
	if scale > 0 {
		defer clip.Rect{Max: bounds}.Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(layout.FPt(rect.Min))).Push(gtx.Ops).Pop()
		entry.image.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	return layout.Dimensions{Size: bounds}
}

func storeCover(item ryostore.Item) string {
	if len(item.Screenshots) > 0 {
		return item.Screenshots[0]
	}
	for _, preview := range item.Previews {
		if len(preview.Screenshots) > 0 {
			return preview.Screenshots[0]
		}
	}
	if item.Art != "" {
		return item.Art
	}
	return item.ArtRaw
}

func (v *RyostoreView) catalogGrid(gtx layout.Context, th *material.Theme, items []ryostore.Item) layout.Dimensions {
	columns := max(1, min(4, (gtx.Constraints.Max.X+gtx.Dp(12))/max(1, gtx.Dp(260))))
	rows := (len(items) + columns - 1) / columns
	return v.scroll.Layout(gtx, &v.list, rows, func(gtx layout.Context, row int) layout.Dimensions {
		children := make([]layout.FlexChild, 0, columns*2)
		for col := range columns {
			if col > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout))
			}
			index := row*columns + col
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if index >= len(items) {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return v.catalogTile(gtx, th, items[index])
			}))
		}
		return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func (v *RyostoreView) catalogTile(gtx layout.Context, th *material.Theme, item ryostore.Item) layout.Dimensions {
	click := v.control("item:" + storeKey(item))
	if click.Clicked(gtx) {
		v.selected, v.pending = storeKey(item), ""
		v.batchPending, v.previewFull = false, false
		v.previewGroup, v.previewIndex = 0, 0
		v.dither.Value = false
		v.list.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(item.Name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		dims := boxed(gtx, colors.surface, colors.line, 0, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if marketCategory(v.category) == "colorschemes" && storeCover(item) == "" {
						return layout.Dimensions{}
					}
					return v.previewIn(gtx, th, storeCover(item), image.Pt(width, max(gtx.Dp(110), width*9/16)), true)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						name := heading(th, unit.Sp(16), item.Name, colors.bright)
						name.MaxLines = 1
						summary := label(th, unit.Sp(13), item.Summary, colors.subtle)
						summary.MaxLines = 2
						status := item.SourceName
						if storeInstalled(item) {
							status += " · Installed"
						}
						if item.UpdateAvailable {
							status += " · Update available"
						}
						if item.Unavailable {
							status += " · Unavailable"
						}
						if item.DownloadPaused {
							status += " · Downloads paused"
						}
						state := label(th, unit.Sp(12), status, colors.subtle)
						state.MaxLines = 1
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name.Layout), storeGap(5), layout.Rigid(summary.Layout), storeGap(8), layout.Rigid(state.Layout))
					})
				}),
			)
		})
		if gtx.Focused(click) {
			kit.FocusRing(gtx, shapeTheme, image.Rectangle{Max: dims.Size}, gtx.Dp(6))
		}
		return dims
	})
}

// NaturalScroll preserves native list gestures and converts Wayland wheel
// distances to physical pixels. Keep one instance per list.
type NaturalScroll struct {
	tag      struct{}
	fraction float32
	wayland  bool
}

// SetWayland must reflect the actual Gio ViewEvent, not an environment guess.
func (s *NaturalScroll) SetWayland(wayland bool) {
	if s.wayland != wayland {
		s.fraction = 0
		s.wayland = wayland
	}
}

// Layout leaves X11 and other backends entirely to Gio's native list.
func (s *NaturalScroll) Layout(gtx layout.Context, list *layout.List, count int, row layout.ListElement) layout.Dimensions {
	if !s.wayland {
		return list.Layout(gtx, count, row)
	}
	minScroll, maxScroll := -1000000, 1000000
	if list.Position.First == 0 && list.Position.Offset <= 0 {
		minScroll = 0
	}
	if list.Position.First+list.Position.Count >= count && list.Position.OffsetLast >= 0 {
		maxScroll = 0
	}
	filter := pointer.Filter{Target: &s.tag, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: minScroll, Max: maxScroll}}
	for {
		e, ok := gtx.Event(filter)
		if !ok {
			break
		}
		if scroll, ok := e.(pointer.Event); ok {
			s.fraction += scroll.Scroll.Y * gtx.Metric.PxPerDp
			delta := int(s.fraction)
			s.fraction -= float32(delta)
			list.Position.Offset += delta
		}
	}
	dims := list.Layout(gtx, count, row)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	pass.Pop()
	area.Pop()
	return dims
}
