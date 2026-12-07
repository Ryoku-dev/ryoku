package bots

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"ryoku/oni/app/internal/app/look"
)

// row is one pressable line of a list: a press opens it, a secondary press
// asks for its menu where the pointer stands. Its wash eases on a spring.
type row struct {
	click     kit.Click
	secondary struct{}
	hover     anim.Spring
	menu      bool
}

// rows keeps a row's state by its key.
type rows map[string]*row

func (r *rows) get(key string) *row {
	if *r == nil {
		*r = rows{}
	}
	got := (*r)[key]
	if got == nil {
		got = &row{}
		(*r)[key] = got
	}
	return got
}

// layout draws the row at the width it is given and the height content
// takes, with the selection or hover wash beneath.
func (r *row) layout(gtx layout.Context, th *look.Theme, label string, selected bool, content layout.Widget) layout.Dimensions {
	if r.hover.Omega == 0 {
		r.hover.Omega, r.hover.Rest = 30, 0.01
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &r.secondary, Kinds: pointer.Press})
		if !ok {
			break
		}
		if press, ok := ev.(pointer.Event); ok && press.Buttons.Contain(pointer.ButtonSecondary) {
			r.menu = true
		}
	}
	call, dims := measure(gtx, content)
	width := gtx.Constraints.Max.X
	bounds := image.Rect(0, 0, width, dims.Size.Y)
	target := float32(0)
	if r.click.Hovered() && gtx.Source.Enabled() {
		target = 1
	}
	r.hover.Set(target)
	look.RowWash(gtx, th, bounds, r.hover.Value(gtx), 0, selected)
	r.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Dimensions{Size: bounds.Max}
	})
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(bounds).Push(gtx.Ops)
	event.Op(gtx.Ops, &r.secondary)
	area.Pop()
	pass.Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

// menuAsked reports a secondary press since it was last asked.
func (r *row) menuAsked() bool {
	asked := r.menu
	r.menu = false
	return asked
}
