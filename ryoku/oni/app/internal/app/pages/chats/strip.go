package chats

import (
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// stripWidth is the list folded to its state tiles, where the window has no
// room for the list beside a chat and its panel.
const stripWidth unit.Dp = 64

// strip is the list as a column of state tiles; its top button opens the
// whole list over the chat.
type strip struct {
	open  kit.IconPlaque
	tiles map[string]*widget.Clickable
	tips  map[string]*kit.Tooltip
	sheet chatList
}

// around draws the strip at the content's left edge when the frame does not
// stand the list beside it, and content in the rest.
func (s *strip) around(gtx layout.Context, e *env.Env, p *Page, content layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	if p.listShown || e.Class == look.Compact {
		return content(gtx)
	}
	th := e.Theme
	width := gtx.Dp(stripWidth)
	s.layout(gtx, e, p, width)
	look.FillRect(gtx, image.Rect(width, 0, width+max(1, gtx.Dp(1)), size.Y), th.R.Edge)
	offset := op.Offset(image.Pt(width+1, 0)).Push(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(0, size.X-width-1), size.Y))
	content(inner)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

func (s *strip) layout(gtx layout.Context, e *env.Env, p *Page, width int) {
	th := e.Theme
	if s.tiles == nil {
		s.tiles = make(map[string]*widget.Clickable)
		s.tips = make(map[string]*kit.Tooltip)
	}
	if s.open.Clicked(gtx) {
		s.openList(e, p)
	}
	snapshot := p.list.snapshot(e.Snapshot(), p.selected)
	t := buildTree(snapshot, p.list.folded)
	y := gtx.Dp(th.Sp.S3)
	cell := gtx.Dp(44)
	x := (width - cell) / 2
	look.Place(gtx, image.Rect(x, y, x+cell, y+cell), func(gtx layout.Context) layout.Dimensions {
		s.open.Kind, s.open.Small, s.open.Icon, s.open.Description = kit.PlaqueQuiet, false, iconMenu, i18n.T("Show the chats")
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return s.open.Layout(gtx, th.Theme) })
	})
	y += cell + gtx.Dp(th.Sp.S3)
	for _, at := range []group{groupNeeds, groupRunning, groupEarlier} {
		for _, item := range t.groups[at] {
			if y+cell > gtx.Constraints.Max.Y {
				return
			}
			info := item.info
			click := s.tiles[info.ID]
			if click == nil {
				click = new(widget.Clickable)
				s.tiles[info.ID] = click
			}
			tip := s.tips[info.ID]
			if tip == nil {
				tip = new(kit.Tooltip)
				s.tips[info.ID] = tip
			}
			if click.Clicked(gtx) {
				e.Navigate(protocol.TabAgent, info.ID)
			}
			selected := info.ID == p.selected
			kind := tileOf(snapshot, info)
			look.Place(gtx, image.Rect(x, y, x+cell, y+cell), func(gtx layout.Context) layout.Dimensions {
				return tip.Layout(gtx, th.Theme, chatTitle(info), func(gtx layout.Context) layout.Dimensions {
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp(chatTitle(info)).Add(gtx.Ops)
						bounds := image.Rectangle{Max: image.Pt(cell, cell)}
						if selected {
							// the open chat stands on a plate with the accent round it, so it is found at a glance
							kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), th.R.Container)
							kit.Stroke(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), max(2, gtx.Dp(2)), th.R.Gold)
						}
						dims := layout.Center.Layout(layoutExact(gtx, cell), func(gtx layout.Context) layout.Dimensions {
							return tile(gtx, th, kind, 32)
						})
						initial(gtx, th, chatTitle(info), cell, selected)
						return dims
					})
				})
			})
			y += cell + gtx.Dp(th.Sp.S2)
		}
	}
}

// initial is the first letter of a chat's title on a small plate at the foot
// of its tile, so tiles of one state still tell apart.
func initial(gtx layout.Context, th *look.Theme, title string, cell int, selected bool) {
	letter, _ := utf8.DecodeRuneInString(strings.TrimSpace(title))
	if letter == utf8.RuneError {
		return
	}
	side := gtx.Dp(16)
	at := image.Rect(cell-side, cell-side, cell, cell)
	fill, ink := th.R.Stone4, th.R.Fg
	if selected {
		fill, ink = th.R.Gold, th.R.OnGold
	}
	kit.Fill(gtx, th.Theme, at, gtx.Dp(3), fill)
	look.Place(gtx, at, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(at.Size())
		return layout.Center.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, ink, strings.ToUpper(string(letter))))
	})
}

func layoutExact(gtx layout.Context, side int) layout.Context {
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	return gtx
}

// openList raises the whole list over the chat, beside the strip.
func (s *strip) openList(e *env.Env, p *Page) {
	tag := &s.sheet
	anchor := image.Rect(0, 0, 0, 0)
	s.sheet.folded, s.sheet.rows = p.list.folded, p.list.rows
	e.Overlays.Open(tag, anchor, look.Placement{Width: 296, Frame: true}, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(296), min(gtx.Constraints.Max.Y, gtx.Dp(560))))
		dims := s.sheet.layout(gtx, e, p).Dimensions
		// a row picked opens its chat, and the list goes back to the strip
		if s.sheet.navigated {
			s.sheet.navigated = false
			e.Overlays.Close(tag)
		}
		return dims
	})
}
