package ui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
)

// storeZoomPlacement fits the whole image at 1x and limits panning so an
// enlarged image cannot be dragged beyond its edges. Short axes stay centred.
func storeZoomPlacement(source, viewport image.Point, zoom float32, pan f32.Point) (f32.Point, float32, f32.Point) {
	_, fit := screenshotPlacement(source, viewport)
	if fit == 0 {
		return f32.Point{}, 0, f32.Point{}
	}
	zoom = max(1, min(4, zoom))
	scale := fit * zoom
	width, height := float32(source.X)*scale, float32(source.Y)*scale
	limitX := max(0, (width-float32(viewport.X))/2)
	limitY := max(0, (height-float32(viewport.Y))/2)
	pan.X = max(-limitX, min(limitX, pan.X))
	pan.Y = max(-limitY, min(limitY, pan.Y))
	return f32.Pt((float32(viewport.X)-width)/2+pan.X, (float32(viewport.Y)-height)/2+pan.Y), scale, pan
}

func (v *RyostoreView) adjustPreviewZoom(factor float32) {
	zoom := max(1, min(4, v.previewZoom))
	next := max(1, min(4, zoom*factor))
	if next == zoom {
		return
	}
	v.previewZoom = next
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *RyostoreView) zoomPreview(gtx layout.Context, th *material.Theme, raw string) layout.Dimensions {
	bounds := gtx.Constraints.Max
	bounds.X, bounds.Y = max(0, bounds.X), max(0, bounds.Y)
	entry, ok := v.previewCache[storePreviewKey(raw, false)]
	if !ok || entry.err != nil || raw == "" {
		v.previewDragging = false
		return v.previewIn(gtx, th, raw, bounds, false)
	}
	v.previewClock++
	entry.used = v.previewClock
	v.previewCache[storePreviewKey(raw, false)] = entry
	v.previewZoom = max(1, min(4, v.previewZoom))
	filter := pointer.Filter{Target: &v.previewDragTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel}
	for {
		e, ok := gtx.Event(filter)
		if !ok {
			break
		}
		p, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		switch p.Kind {
		case pointer.Press:
			if v.previewZoom > 1 && !v.previewDragging && (p.Source == pointer.Touch || p.Buttons&pointer.ButtonPrimary != 0) {
				v.previewDragging, v.previewPointer, v.previewDragPosition = true, p.PointerID, p.Position
				gtx.Execute(pointer.GrabCmd{Tag: &v.previewDragTag, ID: p.PointerID})
			}
		case pointer.Drag:
			if v.previewDragging && p.PointerID == v.previewPointer {
				v.previewPan = v.previewPan.Add(p.Position.Sub(v.previewDragPosition))
				v.previewDragPosition = p.Position
			}
		case pointer.Release, pointer.Cancel:
			if p.PointerID == v.previewPointer {
				v.previewDragging = false
			}
		}
	}
	origin, scale, pan := storeZoomPlacement(entry.image.Size(), bounds, v.previewZoom, v.previewPan)
	v.previewPan = pan
	paint.FillShape(gtx.Ops, colors.surface, clip.Rect{Max: bounds}.Op())
	area := clip.Rect{Max: bounds}.Push(gtx.Ops)
	if v.previewZoom > 1 {
		if v.previewDragging {
			pointer.CursorGrabbing.Add(gtx.Ops)
		} else {
			pointer.CursorGrab.Add(gtx.Ops)
		}
		event.Op(gtx.Ops, &v.previewDragTag)
	} else {
		v.previewDragging = false
	}
	if scale > 0 {
		transform := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(origin)).Push(gtx.Ops)
		entry.image.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		transform.Pop()
	}
	area.Pop()
	return layout.Dimensions{Size: bounds}
}
