package widgets

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// originBench is a window of one opener standing off the corner, and the
// dialog it opens.
type originBench struct {
	t       *testing.T
	theme   *theme.Theme
	router  input.Router
	ops     op.Ops
	now     time.Time
	size    image.Point
	origins Origins
	opener  Opener
	dialog  kit.Dialog
	// at is where the opener stands, as the page that lays it out puts it
	at image.Point
	// laid is the opener's size, and opened counts the dialogs its clicks opened
	laid   image.Point
	opened int
}

func newOriginBench(t *testing.T) *originBench {
	t.Helper()
	anim.SetReduce(false)
	t.Cleanup(func() { anim.SetReduce(false) })
	b := &originBench{
		t: t, theme: theme.New(palette.Signature(true)), size: image.Pt(700, 500), at: image.Pt(210, 130),
		now: time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC),
	}
	b.opener.Kind, b.opener.Label = kit.PlaqueGold, "Open"
	b.frame()
	return b
}

func (b *originBench) frame() {
	b.ops.Reset()
	gtx := layout.Context{
		Ops: &b.ops, Now: b.now, Source: b.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(b.size),
	}
	b.origins.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		offset := op.Offset(b.at).Push(gtx.Ops)
		loose := gtx
		loose.Constraints.Min = image.Point{}
		b.laid = b.opener.Layout(loose, b.theme).Size
		offset.Pop()
		if b.opener.Clicked(gtx) {
			b.dialog.Open, b.dialog.Opener = true, &b.opener.Clickable
			Grow(gtx, &b.dialog, b.opener.Anchor())
			b.opened++
		}
		b.dialog.Layout(gtx, b.theme, "Open?", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
		return layout.Dimensions{Size: b.size}
	})
	b.router.Frame(&b.ops)
	b.now = b.now.Add(16 * time.Millisecond)
}

func (b *originBench) pointer(kind pointer.Kind, at image.Point) {
	b.router.Queue(pointer.Event{
		Kind: kind, Source: pointer.Mouse, PointerID: 1, Buttons: pointer.ButtonPrimary,
		Position: f32.Pt(float32(at.X), float32(at.Y)), Time: b.now.Sub(time.Date(2026, 12, 2, 14, 30, 0, 0, time.UTC)),
	})
	b.frame()
	b.now = b.now.Add(40 * time.Millisecond)
}

func (b *originBench) bounds() image.Rectangle {
	return image.Rectangle{Min: b.at, Max: b.at.Add(b.laid)}
}

func TestAPressOnTheOpenerFindsItsPlaceInTheWindow(t *testing.T) {
	b := newOriginBench(t)
	inside := b.at.Add(image.Pt(b.laid.X/3, b.laid.Y/2))
	b.pointer(pointer.Move, inside)
	b.pointer(pointer.Press, inside)
	b.pointer(pointer.Release, inside)
	if b.opened != 1 {
		t.Fatalf("the click opened %d dialogs", b.opened)
	}
	if got := b.dialog.Origin.Bounds; got != b.bounds() {
		t.Fatalf("the dialog grows out of %v, the opener stands at %v", got, b.bounds())
	}
}

func TestAKeyOnTheOpenerFindsNoPlace(t *testing.T) {
	b := newOriginBench(t)
	b.router.Source().Execute(key.FocusCmd{Tag: &b.opener.Clickable})
	b.frame()
	b.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	b.frame()
	b.router.Queue(key.Event{Name: key.NameReturn, State: key.Release})
	b.frame()
	if b.opened != 1 {
		t.Fatalf("the key opened %d dialogs", b.opened)
	}
	if got := b.dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the dialog grows out of %v", got)
	}
}

func TestAPressThatLeftTheOpenerDoesNotLendItsPlaceToAKey(t *testing.T) {
	b := newOriginBench(t)
	inside := b.at.Add(image.Pt(5, 5))
	b.pointer(pointer.Move, inside)
	b.pointer(pointer.Press, inside)
	// let go away from it: no click
	b.pointer(pointer.Move, image.Pt(600, 400))
	b.pointer(pointer.Release, image.Pt(600, 400))
	if b.opened != 0 {
		t.Fatal("a press let go elsewhere clicked the opener")
	}
	b.router.Source().Execute(key.FocusCmd{Tag: &b.opener.Clickable})
	b.frame()
	b.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	b.frame()
	b.router.Queue(key.Event{Name: key.NameReturn, State: key.Release})
	b.frame()
	if b.opened != 1 {
		t.Fatalf("the key opened %d dialogs", b.opened)
	}
	if got := b.dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("the key borrowed the place %v from a press that clicked nothing", got)
	}
}

func TestAnOpenerThatMovedLetsTheDialogGoWithoutIt(t *testing.T) {
	b := newOriginBench(t)
	inside := b.at.Add(image.Pt(5, 5))
	b.pointer(pointer.Move, inside)
	b.pointer(pointer.Press, inside)
	b.pointer(pointer.Release, inside)
	if got := b.dialog.Origin.Bounds; got != b.bounds() {
		t.Fatalf("the dialog grows out of %v, the opener stands at %v", got, b.bounds())
	}
	// a row above it appeared: the opener's size is what tells
	b.opener.Label = "Open the dialog that was asked for"
	b.frame()
	b.now = b.now.Add(time.Second)
	b.frame()
	if got := b.dialog.Origin.Bounds; !got.Empty() {
		t.Fatalf("a changed opener still stands for %v", got)
	}
}
