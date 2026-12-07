package shell

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
)

// the rail's measures, as the frame mockup sets them
const (
	railInset    unit.Dp = 16
	railBrandTop unit.Dp = 16
	railFabTop   unit.Dp = 68
	railFab      unit.Dp = 52
	railListTop  unit.Dp = 136
	railRow      unit.Dp = 48
	railRowGap   unit.Dp = 4
	railFootRow  unit.Dp = 66
	railFootVein unit.Dp = 80
	// a folded rail sets each name under its glyph
	railTile unit.Dp = 60
)

type navRow struct {
	click kit.Click
	hover anim.Tween
	press anim.Tween
	focus anim.Tween
}

// rail is the window's one navigation: the brand, the place's key action,
// the five places and Settings at the foot. The current place is a filled
// container that glides to the next one; nothing else on it moves.
type rail struct {
	rows      [placeCount]navRow
	fab       kit.Click
	fabHover  anim.Tween
	fabPress  anim.Tween
	fabFocus  anim.Tween
	fabIcon   kit.IconPlaque
	fabShown  anim.Tween
	fabLabel  string
	slab      look.Selection
	move      kit.Click
	peekTag   struct{}
	peekPlace railPlace
	peekSince time.Time
	peeking   bool
}

type railLayout struct {
	brand image.Rectangle
	fab   image.Rectangle
	rows  [placeCount]image.Rectangle
	vein  int
}

// resolveRail places the rail's parts in a column of the given size; folded
// is the narrow rail of glyphs with their names under them.
func resolveRail(gtx layout.Context, size image.Point, folded bool) railLayout {
	var resolved railLayout
	inset := gtx.Dp(railInset)
	if folded {
		inset = gtx.Dp(8)
	}
	width := max(0, size.X-2*inset)
	resolved.brand = image.Rect(0, 0, size.X, gtx.Dp(look.TopBar))
	resolved.fab = image.Rect(inset, gtx.Dp(railFabTop), inset+width, gtx.Dp(railFabTop)+gtx.Dp(railFab))
	row, gap := gtx.Dp(railRow), gtx.Dp(railRowGap)
	if folded {
		row = gtx.Dp(railTile)
	}
	y := gtx.Dp(railListTop)
	for _, place := range railPlaces {
		resolved.rows[place] = image.Rect(inset, y, inset+width, y+row)
		y += row + gap
	}
	foot := size.Y - gtx.Dp(railFootRow)
	if folded {
		foot = size.Y - row - gtx.Dp(8)
	}
	// a window too short for the stack keeps Settings under it
	foot = max(foot, y+gtx.Dp(28))
	resolved.rows[placeSettings] = image.Rect(inset, foot, inset+width, foot+row)
	resolved.vein = foot - gtx.Dp(railFootVein-railFootRow)
	return resolved
}

// Layout draws the rail down the window's leading edge, the top bar's band
// included: the brand stands in it.
func (bar *rail) Layout(gtx layout.Context, s *uiShell, e *env.Env, folded bool) layout.Dimensions {
	size := gtx.Constraints.Max
	th := e.Theme
	current := placeOf(s.router.Current())
	bar.handle(gtx, s, e)
	geometry := resolveRail(gtx, size, folded)
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	defer area.Pop()

	bar.layoutBrand(gtx, th, geometry.brand, folded)
	bar.layoutFab(gtx, s, e, geometry.fab, current, folded)

	// the one filled container stands under the current place and glides to the next
	if target := geometry.rows[current]; !target.Empty() {
		kit.Fill(gtx, th.Theme, bar.slab.Rect(gtx, current.label(), target, th.Motion.Select), gtx.Dp(th.Cut.Mid), th.R.Container)
	}
	peek := railPlace(placeCount)
	for _, place := range railPlaces {
		bar.layoutRow(gtx, th, s, place, geometry.rows[place], folded, place == current)
		if bar.rows[place].click.Hovered() {
			peek = place
		}
	}
	inset := geometry.rows[placeSettings].Min.X + gtx.Dp(12)
	look.FillRect(gtx, image.Rect(inset, geometry.vein, size.X-inset, geometry.vein+max(1, gtx.Dp(1))), th.R.Line())
	bar.layoutRow(gtx, th, s, placeSettings, geometry.rows[placeSettings], folded, current == placeSettings)
	if bar.rows[placeSettings].click.Hovered() {
		peek = placeSettings
	}
	// the open rail names its places itself, so only the folded one names what is under the pointer
	if !folded || s.router.Modal {
		peek = placeCount
	}
	bar.updatePeek(gtx, s, e, peek)
	return layout.Dimensions{Size: size}
}

// the brand: Oni's sign and the app's name, a handle that moves the window
func (bar *rail) layoutBrand(gtx layout.Context, th *look.Theme, rectangle image.Rectangle, folded bool) {
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		bar.move.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
			system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
			return layout.Dimensions{Size: size}
		})
		side := gtx.Dp(28)
		x := gtx.Dp(20)
		if folded {
			x = (size.X - side) / 2
		}
		box := image.Rect(x, (size.Y-side)/2, x+side, (size.Y+side)/2)
		kit.Fill(gtx, th.Theme, box, gtx.Dp(th.Cut.Small), th.R.Field)
		inner := gtx.Dp(18)
		look.PlaceSign(gtx, th, look.OniSign, image.Rect(x+(side-inner)/2, box.Min.Y+(side-inner)/2, x+(side+inner)/2, box.Min.Y+(side+inner)/2), th.R.Gold)
		if !folded {
			look.Place(gtx, image.Rect(box.Max.X+gtx.Dp(10), 0, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, kit.RawText(th.Theme, th.T.Title, th.R.Fg, i18n.T("Ryoni")))
			})
		}
		return layout.Dimensions{Size: size}
	})
}

// the place's key action; a place without one keeps the slot, so the places
// under it never move, and the button fades in and out where it stands
func (bar *rail) layoutFab(gtx layout.Context, s *uiShell, e *env.Env, rectangle image.Rectangle, current railPlace, folded bool) {
	th := e.Theme
	label := s.keyAction()
	if label != "" {
		bar.fabLabel = label
	}
	bar.fabShown.Duration, bar.fabShown.Ease = th.Motion.Select, anim.EaseChisel
	shown := float32(0)
	if label != "" {
		shown = 1
	}
	bar.fabShown.Set(gtx, shown)
	alpha := bar.fabShown.Value(gtx)
	if alpha <= 0 || bar.fabLabel == "" {
		return
	}
	child := gtx
	if label == "" {
		// fading out, it no longer answers
		child = child.Disabled()
	}
	opacity := paint.PushOpacity(gtx.Ops, alpha)
	defer opacity.Pop()
	look.Place(child, rectangle, func(gtx layout.Context) layout.Dimensions {
		if folded {
			bar.fabIcon.Kind, bar.fabIcon.Icon, bar.fabIcon.Description = kit.PlaqueGold, look.Icon.Add, bar.fabLabel+"  Ctrl N"
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return bar.fabIcon.Layout(gtx, th.Theme) })
		}
		return bar.layoutExtendedFab(gtx, th)
	})
}

// layoutExtendedFab is the place's key action as the rail's widest control:
// filled in the accent, its glyph and name in the middle, sinking a little
// under a press.
func (bar *rail) layoutExtendedFab(gtx layout.Context, th *look.Theme) layout.Dimensions {
	size := gtx.Constraints.Max
	original := gtx
	dims := bar.fab.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(bar.fabLabel).Add(gtx.Ops)
		hover := look.Transition(gtx, &bar.fabHover, bar.fab.Hovered() && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
		press := look.Transition(gtx, &bar.fabPress, bar.fab.Pressed(), th.Motion.Press, th.Motion.Press)
		sink := int(float32(gtx.Dp(2))*press + .5)
		ink := palette.Mix(th.R.Gold, th.R.OnGold, .08*hover+.06*press)
		kit.Fill(gtx, th.Theme, image.Rect(0, sink, size.X, size.Y), gtx.Dp(12), ink)
		call, content := record(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(look.IconWidget(look.Icon.Add, 22, th.R.OnGold)),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(kit.RawText(th.Theme, th.T.Row, th.R.OnGold, bar.fabLabel)),
			)
		})
		placeCall(gtx, image.Pt((size.X-content.Size.X)/2, (size.Y-content.Size.Y)/2+sink), call)
		return layout.Dimensions{Size: size}
	})
	focus := look.Transition(original, &bar.fabFocus, original.Focused(&bar.fab.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
	kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: dims.Size}, gtx.Dp(12), focus)
	return dims
}

func (bar *rail) handle(gtx layout.Context, s *uiShell, e *env.Env) {
	for {
		click, ok := bar.move.Update(gtx)
		if !ok {
			break
		}
		if click.NumClicks >= 2 && s.windowAction != nil {
			if s.maximized {
				s.windowAction(system.ActionUnmaximize)
			} else {
				s.windowAction(system.ActionMaximize)
			}
		}
	}
	if bar.fab.Clicked(gtx) || bar.fabIcon.Clicked(gtx) {
		s.newCurrent(e)
	}
	for place := range placeCount {
		if bar.rows[place].click.Clicked(gtx) {
			s.openPlace(place)
		}
	}
}

func (bar *rail) layoutRow(gtx layout.Context, th *look.Theme, s *uiShell, place railPlace, rectangle image.Rectangle, folded, current bool) {
	if rectangle.Dx() <= 0 {
		return
	}
	row := &bar.rows[place]
	count := 0
	if place == placeInbox {
		count = s.router.Inbox
	}
	look.Place(gtx, rectangle, func(gtx layout.Context) layout.Dimensions {
		original := gtx
		dimensions := row.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			// the name stays the place's; what waits there is said beside it
			semantic.LabelOp(place.label()).Add(gtx.Ops)
			if count > 0 {
				semantic.DescriptionOp(i18n.Tf("%d waiting", count)).Add(gtx.Ops)
			}
			semantic.SelectedOp(current).Add(gtx.Ops)
			drawRailRow(gtx, th, row, place, folded, current, count)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		focus := look.Transition(original, &row.focus, original.Focused(&row.click.Clickable), th.Motion.FocusIn, th.Motion.FocusOut)
		kit.FocusRingAlpha(original, th.Theme, image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Mid), focus)
		return dimensions
	})
}

func drawRailRow(gtx layout.Context, th *look.Theme, row *navRow, place railPlace, folded, current bool, count int) {
	size := gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	hover := look.Transition(gtx, &row.hover, row.click.Hovered() && gtx.Source.Enabled() && !current, th.Motion.HoverIn, th.Motion.HoverOut)
	press := look.Transition(gtx, &row.press, row.click.Pressed(), th.Motion.Press, th.Motion.Press)
	if hover > 0 || press > 0 {
		kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Mid), palette.WithAlpha(th.R.Hover(), min(1, hover+press*.5)))
	}
	ink, label := th.R.Fg2, th.R.Fg
	if current {
		ink, label = th.R.OnContainer, th.R.OnContainer
	}
	icon, sign := place.glyph(current)
	glyph := gtx.Dp(22)
	if folded {
		line := gtx.Sp(th.T.Caption.Line)
		y := (size.Y - glyph - gtx.Dp(4) - line) / 2
		box := image.Rect((size.X-glyph)/2, y, (size.X+glyph)/2, y+glyph)
		placeGlyph(gtx, th, icon, sign, box, ink)
		look.Place(gtx, image.Rect(0, box.Max.Y+gtx.Dp(4), size.X, box.Max.Y+gtx.Dp(4)+line), func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, label, place.label()))
		})
		if count > 0 {
			call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return look.Badge(gtx, th, count) })
			x := min(size.X-dims.Size.X, box.Max.X-gtx.Dp(4))
			placeCall(gtx, image.Pt(x, max(0, box.Min.Y-gtx.Dp(8))), call)
		}
		return
	}
	box := image.Rect(gtx.Dp(14), (size.Y-glyph)/2, gtx.Dp(14)+glyph, (size.Y+glyph)/2)
	placeGlyph(gtx, th, icon, sign, box, ink)
	right := size.X - gtx.Dp(12)
	if count > 0 {
		call, dims := record(gtx, func(gtx layout.Context) layout.Dimensions { return look.Badge(gtx, th, count) })
		right -= dims.Size.X
		placeCall(gtx, image.Pt(right, (size.Y-dims.Size.Y)/2), call)
		right -= gtx.Dp(8)
	}
	left := gtx.Dp(52)
	look.Place(gtx, image.Rect(left, 0, max(left, right), size.Y), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, kit.RawText(th.Theme, look.NavText(th, current), label, place.label()))
	})
}

func placeGlyph(gtx layout.Context, th *look.Theme, icon *widget.Icon, sign string, box image.Rectangle, ink color.NRGBA) {
	if sign != "" {
		look.PlaceSign(gtx, th, sign, box, ink)
		return
	}
	look.PlaceIcon(gtx, icon, box.Min, unit.Dp(float32(box.Dx())/gtx.Metric.PxPerDp), ink)
}

// the folded rail has no words, so resting on a glyph names it beside the rail
func (bar *rail) updatePeek(gtx layout.Context, s *uiShell, e *env.Env, place railPlace) {
	if place == placeCount || !gtx.Source.Enabled() {
		bar.peeking = false
		s.overlay.Close(&bar.peekTag)
		return
	}
	if !bar.peeking || place != bar.peekPlace {
		bar.peeking, bar.peekPlace, bar.peekSince = true, place, gtx.Now
		s.overlay.Close(&bar.peekTag)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(480 * time.Millisecond)})
		return
	}
	if gtx.Now.Sub(bar.peekSince) < 480*time.Millisecond {
		return
	}
	x := gtx.Constraints.Max.X + gtx.Dp(4)
	y := e.Overlays.Pointer().Y
	s.overlay.Open(&bar.peekTag, image.Rect(x, y, x, y), look.Placement{Passive: true, Frame: true}, func(gtx layout.Context) layout.Dimensions {
		th := e.Theme
		return layout.Inset{Left: th.Sp.S1, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(kit.RawText(th.Theme, th.T.Label, th.R.Fg, place.label())),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, place.shortcut())),
			)
		})
	})
}

func record(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return macro.Stop(), dims
}

func placeCall(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}
