package ui

import (
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryomarket/internal/ryostore"
)

func TestDetailActionsWrapWithoutOverlapping(t *testing.T) {
	for _, width := range []int{180, 420} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 500)}}
		widget := func(w int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(w, 32)} }
		}
		dims := detailActions(gtx, widget(50), []layout.Widget{widget(90), widget(100), widget(80)})
		if dims.Size.X > width || (width == 180 && dims.Size.Y < 96) || (width == 420 && dims.Size.Y != 32) {
			t.Fatalf("width %d: actions overlap or overflow: %v", width, dims.Size)
		}
	}
}

func TestPartialSubshellOffersWholeInstallation(t *testing.T) {
	for _, width := range []int{320, 1100} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			v := NewRyostoreView(nil, nil)
			item := ryostore.Item{Name: strings.Repeat("Long item name ", 4), Category: "subshells", Installed: true, InstalledParts: []string{"bar"}, Parts: map[string]ryostore.PartSummary{"bar": {Name: "Bar"}, "desktop": {Name: "Desktop"}}}
			var router input.Router
			var ops op.Ops
			frame := func() {
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(width, 900))}
				v.detailView(gtx, newTheme(), item)
				router.Frame(&ops)
			}
			frame()
			if _, ok := v.clicks["apply"]; ok {
				t.Fatal("partial desktop offered whole-desktop apply")
			}
			v.control("install").Click()
			frame()
			if v.pending != "install" {
				t.Fatal("partial desktop cannot be installed whole")
			}
			v.control("cancel").Click()
			frame()
			if v.pending != "" {
				t.Fatal("confirmation did not cancel")
			}
		})
	}
}

func TestDetailConfirmationExplainsRemovalScope(t *testing.T) {
	if got := detailConfirmation("Remove", "QS Bar"); got != "Remove the whole QS Bar?" {
		t.Fatalf("whole-item confirmation: %q", got)
	}
}

func TestPartialSubshellWithoutDesktopCannotOfferWholeInstall(t *testing.T) {
	v := NewRyostoreView(nil, nil)
	item := ryostore.Item{Name: "Shell", Category: "subshells", Installed: true, InstalledParts: []string{"bar"}}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1100, 900))}
	v.detailView(gtx, newTheme(), item)
	if _, ok := v.clicks["install"]; ok {
		t.Fatal("partial desktop without an advertised desktop part offered whole installation")
	}
	if _, ok := v.clicks["remove"]; !ok {
		t.Fatal("partial desktop cannot be removed")
	}
}
