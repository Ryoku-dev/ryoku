package ui

import (
	"errors"
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
)

func TestStoreCoverPrefersScreenshots(t *testing.T) {
	item := ryostore.Item{Art: "art.webp", Screenshots: []string{"screen.webp"}, Previews: []ryostore.ComponentPreview{{Screenshots: []string{"part.webp"}}}}
	if got := storeCover(item); got != "screen.webp" {
		t.Fatalf("cover = %q", got)
	}
	item.Screenshots = nil
	if got := storeCover(item); got != "part.webp" {
		t.Fatalf("cover = %q", got)
	}
	item.Previews = nil
	if got := storeCover(item); got != "art.webp" {
		t.Fatalf("cover = %q", got)
	}
}

func TestStorePreviewCacheEvictsOldEntriesAndCachesErrors(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	for i := range 129 {
		key := fmt.Sprintf("%d", i)
		v.previewPending[key] = true
		v.previewActive++
		v.previewResults <- storePreviewResult{url: key, err: errors.New("unavailable")}
		v.consumePreviews()
	}
	if len(v.previewCache) != 128 {
		t.Fatalf("cache contains %d entries", len(v.previewCache))
	}
	if _, ok := v.previewCache["0"]; ok {
		t.Fatal("oldest entry was not evicted")
	}
	if v.previewCache["128"].err == nil {
		t.Fatal("failure was not cached")
	}
	if len(v.previewPending) != 0 {
		t.Fatal("completed previews remain pending")
	}

	v.previewActive++
	v.previewResults <- storePreviewResult{url: "image", image: image.NewRGBA(image.Rect(0, 0, 10, 20))}
	v.consumePreviews()
	if v.previewPixels != 200 {
		t.Fatalf("pixel accounting = %d", v.previewPixels)
	}
}

func TestNaturalScrollRoutesBackendDeltasAcrossMixedRows(t *testing.T) {
	for _, tc := range []struct {
		name          string
		wayland       bool
		first, offset int
	}{
		{name: "x11", first: 1, offset: 5},
		{name: "wayland", wayland: true, first: 1, offset: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var router input.Router
			var ops op.Ops
			list := layout.List{Axis: layout.Vertical}
			var scroll NaturalScroll
			scroll.SetWayland(tc.wayland)
			gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(image.Pt(100, 20))}
			heights := []int{10, 30, 20, 40, 50}
			row := func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(100, heights[i])}
			}
			frame := func() {
				ops.Reset()
				scroll.Layout(gtx, &list, len(heights), row)
				router.Frame(&ops)
			}
			frame()
			for range 5 {
				router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(5, 5), Scroll: f32.Pt(0, 3)})
				frame()
			}
			if list.Position.First != tc.first || list.Position.Offset != tc.offset {
				t.Fatalf("position = %d + %d, want %d + %d", list.Position.First, list.Position.Offset, tc.first, tc.offset)
			}
		})
	}
}

func TestStorePreviewQueuesWhenWorkersAreBusy(t *testing.T) {
	wake := make(chan struct{}, 1)
	v := NewRyostoreView(nil, func() { wake <- struct{}{} })
	v.previewActive = 4
	first := t.TempDir() + "/first.webp"
	second := t.TempDir() + "/second.webp"
	v.loadPreview(first, false)
	v.loadPreview(second, false)
	v.loadPreview(first, false)
	if len(v.previewQueue) != 2 || v.previewQueue[0].raw != first || v.previewQueue[1].raw != second {
		t.Fatalf("waiting previews = %v", v.previewQueue)
	}
	v.previewResults <- storePreviewResult{url: "completed", err: errors.New("unavailable")}
	if !v.consumePreviews() {
		t.Fatal("completion did not request a redraw")
	}
	select {
	case <-wake:
	case <-time.After(5 * time.Second):
		t.Fatal("queued preview did not start")
	}
	result := <-v.previewResults
	if result.url != first || result.err == nil {
		t.Fatalf("first queued result = %+v", result)
	}
}

func TestStoreButtonInvalidatesAfterAction(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 60))}
	v.control("next-preview").Click()
	changed := false
	v.button(gtx, newTheme(), "next-preview", "Next", false, true, func() { changed = true })
	router.Frame(&ops)
	if !changed {
		t.Fatal("click did not run the action")
	}
	if _, ok := router.WakeupTime(); !ok {
		t.Fatal("action did not schedule the frame needed to show its result")
	}
}

func TestStoreThumbnailsFitWideGalleryWithoutEvictingFirst(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	thumbnail := storeThumbnail(src)
	size := thumbnail.Bounds().Size()
	if size.X*size.Y > 400000 || size.X >= 1920 {
		t.Fatalf("thumbnail dimensions = %v", size)
	}
	if src.Bounds().Size() != image.Pt(1920, 1080) {
		t.Fatal("thumbnail generation modified the original")
	}
	v := NewRyostoreView(nil, nil)
	for i := range 20 {
		v.previewActive++
		v.previewResults <- storePreviewResult{url: storePreviewKey(fmt.Sprint(i), true), image: thumbnail}
		v.consumePreviews()
	}
	if _, ok := v.previewCache[storePreviewKey("0", true)]; !ok {
		t.Fatal("wide gallery evicted its first visible image")
	}
}

func TestStoreLastPreviewCompletionSchedulesFrame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preview.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	wake := make(chan struct{}, 1)
	v := NewRyostoreView(nil, func() { wake <- struct{}{} })
	v.loaded = true
	v.loadPreview(path, true)
	select {
	case <-wake:
	case <-time.After(5 * time.Second):
		t.Fatal("last preview completion did not wake the window")
	}
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(500, 400))}
	v.Layout(gtx, newTheme())
	router.Frame(&ops)
	if _, ok := v.previewCache[storePreviewKey(path, true)]; !ok {
		t.Fatal("completed image was not cached")
	}
	if _, ok := router.WakeupTime(); !ok {
		t.Fatal("completion did not schedule the follow-up frame")
	}
}
