package main

import (
	"context"
	"encoding/json"
	"math"
	"time"

	wm "ryoku-wm"
)

// Where the helper appears: the selection's rectangle when something can
// tell it (the browser through its pointer-up point, AT-SPI extents with the
// window's place), else the pointer through the wm seam, else the QML probe.

// oniTextExtents is a text range's box as AT-SPI reports it, in screen (0)
// and window (1) coordinates. On Wayland toolkits answer screen like window.
type oniTextExtents struct {
	screen, window oniHelperRect
}

// oniSelectionExtents reads the selected range's box where the toolkit
// gives one. It is meaningful only on a showing node.
func oniSelectionExtents(ctx context.Context, node oniAccessible) *oniTextExtents {
	n, ok := node.(oniDBusNode)
	if !ok {
		return nil
	}
	start, end, err := n.selectedRange(ctx)
	if err != nil || end <= start {
		return nil
	}
	var out oniTextExtents
	for coord, dst := range []*oniHelperRect{&out.screen, &out.window} {
		var x, y, w, h int32
		if n.call(ctx, "org.a11y.atspi.Text.GetRangeExtents", start, end, uint32(coord)).Store(&x, &y, &w, &h) != nil {
			return nil
		}
		*dst = oniHelperRect{X: int(x), Y: int(y), W: int(w), H: int(h)}
	}
	if out.window.W <= 0 || out.window.H <= 0 || out.window.W > 1<<14 || out.window.H > 1<<14 {
		return nil
	}
	return &out
}

// oniHelperLocatePointer asks the wm seam where the pointer is, where the
// compositor can tell; the scale is the output's.
func (d *daemon) oniHelperLocatePointer() (oniHelperAnchor, float64, bool) {
	if d.wmc == nil {
		return oniHelperAnchor{}, 0, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	if !d.wmc.CanContext(ctx, wm.CapPointerPosition) {
		return oniHelperAnchor{}, 0, false
	}
	out, err := d.wmc.ActOutputContext(ctx, wm.ActionPointerLocate)
	if err != nil {
		return oniHelperAnchor{}, 0, false
	}
	var p struct {
		Output string  `json:"output"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
	}
	if json.Unmarshal([]byte(out), &p) != nil || p.Output == "" {
		return oniHelperAnchor{}, 0, false
	}
	return oniHelperAnchor{Output: p.Output, X: int(math.Round(p.X)), Y: int(math.Round(p.Y)), Kind: "pointer"}, d.oniHelperOutputScale(p.Output), true
}

func (d *daemon) oniHelperOutputScale(name string) float64 {
	d.wmMu.Lock()
	defer d.wmMu.Unlock()
	for _, o := range d.wmOutputs {
		if o.Name == name && o.Scale > 0 {
			return o.Scale
		}
	}
	return 1
}

// oniHelperFocusedWindow is the focused window from the state the wm watcher
// keeps warm; nothing is asked of the compositor.
func (d *daemon) oniHelperFocusedWindow() oniHelperWindow {
	d.wmMu.Lock()
	state := wm.Snapshot{FocusedOutput: d.activeMon, Outputs: d.wmOutputs, Windows: d.wmWindows}
	d.wmMu.Unlock()
	pid := oniFocusedPID(state)
	for _, w := range state.Windows {
		if w.Pid == pid && pid > 0 && w.FocusOrder == 0 && w.Output == state.FocusedOutput {
			return oniHelperWindow{ID: w.ID, App: w.AppID, Title: w.Title, Pid: w.Pid, Output: w.Output, X: w.X, Y: w.Y, Placed: w.Placed}
		}
	}
	return oniHelperWindow{Output: state.FocusedOutput}
}

// oniHelperOutputOrigin is an output's global logical origin.
func (d *daemon) oniHelperOutputOrigin(name string) (int, int, bool) {
	d.wmMu.Lock()
	defer d.wmMu.Unlock()
	for _, o := range d.wmOutputs {
		if o.Name == name {
			return o.X, o.Y, true
		}
	}
	return 0, 0, false
}

// pointerAnchor is the pointer, or a probe request when the compositor
// cannot say where it is.
func (h *oniHelper) pointerAnchor() oniHelperAnchor {
	if anchor, _, ok := h.locate(); ok {
		return anchor
	}
	return oniHelperAnchor{Output: h.focused().Output, Kind: "probe"}
}

// extentsAnchor places at the AT-SPI box: global when the toolkit knows its
// place (screen differs from window), else the window's place from the wm
// seam plus the window-relative box. An unplaced window falls back to the
// pointer: a guess must never land off screen.
func (h *oniHelper) extentsAnchor(win oniHelperWindow, ext *oniTextExtents) oniHelperAnchor {
	if ext == nil || h.d == nil {
		return h.pointerAnchor()
	}
	var gx, gy int
	switch {
	case ext.screen != ext.window:
		gx, gy = ext.screen.X, ext.screen.Y
	case win.Placed:
		gx, gy = win.X+ext.window.X, win.Y+ext.window.Y
	default:
		return h.pointerAnchor()
	}
	ox, oy, ok := h.d.oniHelperOutputOrigin(win.Output)
	if !ok {
		return h.pointerAnchor()
	}
	rect := &oniHelperRect{X: gx - ox, Y: gy - oy, W: ext.window.W, H: ext.window.H}
	return oniHelperAnchor{Output: win.Output, X: rect.X + rect.W/2, Y: rect.Y + rect.H, Rect: rect, Kind: "selection"}
}

// oniHelperBrowserRect maps a page selection onto the output: the pointer
// was at the page's pointer-up point, so rect = pointer + k·(rect − point),
// k the CSS-to-logical scale (devicePixelRatio over the output scale, which
// is the page zoom on a native Wayland browser).
func oniHelperBrowserRect(pointer oniHelperAnchor, scale float64, b *oniHelperBrowserSelection) oniHelperAnchor {
	if b.rect == nil || b.point == nil {
		return pointer
	}
	k := b.zoom
	if b.dpr > 0 && scale > 0 {
		k = b.dpr / scale
	}
	if !(k > 0.1 && k < 10) {
		k = 1
	}
	x := float64(pointer.X) + k*(float64(b.rect.X)-b.point.X)
	y := float64(pointer.Y) + k*(float64(b.rect.Y)-b.point.Y)
	rect := &oniHelperRect{X: int(math.Round(x)), Y: int(math.Round(y)), W: int(math.Round(k * float64(b.rect.W))), H: int(math.Round(k * float64(b.rect.H)))}
	// The drag ended near the start of the selection: it went up or left.
	cx, cy := float64(b.rect.X)+float64(b.rect.W)/2, float64(b.rect.Y)+float64(b.rect.H)/2
	up := b.point.Y < cy && b.point.X < cx
	return oniHelperAnchor{Output: pointer.Output, X: pointer.X, Y: pointer.Y, Rect: rect, Kind: "selection", Up: up}
}

// pointer is QML's answer to a probe anchor: where the pointer is, output
// local. A browser selection waiting for it is placed now.
func (h *oniHelper) pointer(output string, x, y int) error {
	if _, err := h.access(); err != nil {
		return err
	}
	if output == "" || x < 0 || y < 0 || x > 1<<15 || y > 1<<15 {
		return errOniHelperNoAnswer
	}
	h.mu.Lock()
	scaleOf := h.scaleOf
	h.mu.Unlock()
	scale := scaleOf(output)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.frame.Anchor.Kind != "probe" {
		return nil
	}
	anchor := oniHelperAnchor{Output: output, X: x, Y: y, Kind: "pointer"}
	if b := h.pending; b != nil && h.selection.Source == "browser" {
		anchor = oniHelperBrowserRect(anchor, scale, b)
		b.anchor = anchor
		h.pending = nil
	}
	h.frame.Anchor = anchor
	h.publishLocked()
	return nil
}
