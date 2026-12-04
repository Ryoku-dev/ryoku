package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func TestStoreSubshellSelectionKeepsFilters(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	a := &App{view: viewRyostore, ryostoreView: v}
	v.query.SetText("night")
	v.installedOnly.Value = true
	v.selected = "old item"
	v.showingSources = true
	v.batchPending = true
	a.openStoreCategory()
	if v.showingSources || v.selected != "" || v.batchPending {
		t.Fatal("subshell navigation did not reset the view")
	}
	if v.query.Text() != "night" || !v.installedOnly.Value {
		t.Fatal("subshell navigation lost filters")
	}
}

func TestStoreFolderClickSchedulesUpdatedTree(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "animated"
		if reduced {
			name = "reduced motion"
		}
		t.Run(name, func(t *testing.T) {
			v := NewRyostoreView(nil, nil)
			v.catalog.Items = []ryostore.Item{{Category: "subshells"}, {Category: "subshells"}, {Category: "subshells"}}
			a := &App{view: viewRyostore, ryostoreView: v, state: &state.Store{}, theme: newTheme()}
			a.reducedMotion.Value = reduced
			a.navigationList.Axis = layout.Vertical
			var router input.Router
			var ops op.Ops
			now := time.Unix(1, 0)
			frame := func() {
				router.WakeupTime()
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(260, 300))}
				a.storeNavigation(gtx, false)
				router.Frame(&ops)
			}
			hasLabel := func(label string) bool {
				for _, node := range router.AppendSemantics(nil) {
					if node.Desc.Label == label {
						return true
					}
				}
				return false
			}
			clickFolder := func() {
				router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: f32.Pt(10, 10), Buttons: pointer.ButtonPrimary})
				frame()
				router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(10, 10)})
				frame()
				if _, ok := router.WakeupTime(); !ok {
					t.Fatal("folder click did not schedule the updated tree")
				}
				frame()
			}
			frame()
			if !hasLabel("Subshells, 3 items") {
				t.Fatal("initially expanded tree is missing its category")
			}
			clickFolder()
			if !a.storeTreeClosed || !hasLabel("RyoStore, collapsed") {
				t.Fatal("first click did not close the folder")
			}
			if reduced && hasLabel("Subshells, 3 items") {
				t.Fatal("reduced motion did not close the tree immediately")
			}
			if !reduced {
				if !hasLabel("Subshells, 3 items") {
					t.Fatal("closing tree disappeared before its transition")
				}
				if _, ok := router.WakeupTime(); !ok {
					t.Fatal("closing transition did not request another frame")
				}
				now = now.Add(300 * time.Millisecond)
				frame()
				if hasLabel("Subshells, 3 items") {
					t.Fatal("closing transition did not remove the category")
				}
			}
			clickFolder()
			if a.storeTreeClosed || !hasLabel("RyoStore, expanded") {
				t.Fatal("second click did not reopen the folder")
			}
			if !reduced {
				now = now.Add(300 * time.Millisecond)
				frame()
			}
			if !hasLabel("Subshells, 3 items") {
				t.Fatal("reopened tree is missing its category")
			}
			now = now.Add(time.Second)
			frame()
			if _, ok := router.WakeupTime(); ok {
				t.Fatal("settled sidebar still schedules frames")
			}
		})
	}
}
