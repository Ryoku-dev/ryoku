// Package chatpanel is the right panel of a chat: what changed where it
// works, and the chats around it. Changes is the Work place's own Changes
// component scoped to the chat's folder; Chats is the chat's family (the chat
// that started it, itself, its siblings, children and forks) and the chats
// linked into it. A row of Chats is a drag source for a composer, as a list
// row is.
package chatpanel

import (
	"image"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/projects/workview"
)

// Width is the panel's width beside a chat.
const Width unit.Dp = 372

// ChatMime is the transfer type a dragged chat travels as: its id.
const ChatMime = "application/x-ryoni-chat"

// Tabs of the panel.
const (
	TabChanges = iota
	TabChats
)

var (
	iconDrag   = kit.Icon(symbols.DragIndicator)
	iconUnlink = kit.Icon(symbols.Close)
)

// Row is one chat of the Chats tab.
type Row struct {
	ID, Title, Facts string
	Icon             *widget.Icon
	Tone             palette.Tone
	// Current marks the open chat; Stop offers to stop a running child;
	// Unlink offers to take a linked chat out.
	Current, Stop, Unlink bool
}

// Section is one group of the Chats tab; Empty says why it has no rows.
type Section struct {
	Title, Empty string
	Rows         []Row
}

// Input is what the panel shows this frame.
type Input struct {
	// Folder is where the chat works; Changes shows its checkout.
	Folder string
	// Base is the branch "Against base" compares with.
	Base     string
	Sections []Section
}

// Event is what the reader did in the panel.
type Event struct {
	Kind int
	ID   string
	// Text is the message of an EventSend: the review comments, listed.
	Text string
}

// Event kinds.
const (
	EventOpen = iota + 1
	EventStop
	EventUnlink
	EventClose
	// EventSend asks to send the review comments written on the diff to the
	// chat as one message; ID is the checkout they belong to.
	EventSend
)

// Panel is the right panel; the zero value is ready.
type Panel struct {
	tabs    kit.Tabs
	close   kit.IconPlaque
	changes workview.Changes
	scroll  layout.List
	rows    map[string]*rowState
	events  []Event
	// the tab the panel last drew, so Changes reads again when it comes into view
	shown    int
	drawn    bool
	dragging Dragged
	// the tab's content glides in when the tab changes
	slide anim.Spring
}

type rowState struct {
	click  kit.Click
	drag   widget.Draggable
	stop   kit.IconPlaque
	unlink kit.IconPlaque
	hover  look.Hover
}

// Dragged is a chat on its way to a composer.
type Dragged struct {
	ID, Title string
}

// Tab is the tab shown.
func (p *Panel) Tab() int { return p.tabs.Selected }

// SetTab shows a tab.
func (p *Panel) SetTab(tab int) { p.tabs.Selected = tab }

// Sent is told the comments of a checkout went to the chat.
func (p *Panel) Sent(checkout string) { p.changes.Sent(checkout) }

// Summary is what the Changes tab counted, for the header's Changes button.
func (p *Panel) Summary() (files, added, removed int, ok bool) { return p.changes.Summary() }

// Shown tells the panel it came into view, so Changes reads again.
func (p *Panel) Shown() { p.changes.Shown() }

// Events returns and clears what the reader did.
func (p *Panel) Events() []Event {
	events := p.events
	p.events = nil
	return events
}

// Dragging is the chat being dragged from the panel, if one is.
func (p *Panel) Dragging() (Dragged, bool) { return p.dragging, p.dragging.ID != "" }

// Layout draws the panel.
func (p *Panel) Layout(gtx layout.Context, e *env.Env, in Input) layout.Dimensions {
	th := e.Theme
	if p.rows == nil {
		p.rows = make(map[string]*rowState)
		p.tabs.Labels = []string{i18n.T("Changes"), i18n.T("Chats")}
		p.scroll.Axis = layout.Vertical
	}
	if !p.drawn || p.shown != p.tabs.Selected {
		if p.tabs.Selected == TabChanges {
			p.changes.Shown()
		}
		p.slide.Omega = 24
		if p.drawn {
			p.slide.Snap(1)
		}
		p.slide.Set(0)
		p.shown, p.drawn = p.tabs.Selected, true
	}
	if p.close.Clicked(gtx) {
		p.events = append(p.events, Event{Kind: EventClose})
	}
	size := gtx.Constraints.Max
	head := gtx.Dp(52)
	pad := gtx.Dp(th.Sp.S4)
	look.Place(gtx, image.Rect(pad, 0, size.X-gtx.Dp(th.Sp.S2), head), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.tabs.Layout(gtx, th.Theme) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.close.Kind, p.close.Small, p.close.Icon = kit.PlaqueQuiet, true, look.Icon.Close
				p.close.Description = i18n.T("Close the panel") + "  Ctrl \\"
				return p.close.Layout(gtx, th.Theme)
			}),
		)
	})
	look.FillRect(gtx, image.Rect(0, head, size.X, head+max(1, gtx.Dp(1))), th.R.Edge)
	slide := p.slide.Value(gtx)
	body := image.Rect(0, head+1, size.X, size.Y)
	area := clip.Rect(body).Push(gtx.Ops)
	offset := op.Offset(image.Pt(int(float32(gtx.Dp(16))*slide), 0)).Push(gtx.Ops)
	look.Place(gtx, body, func(gtx layout.Context) layout.Dimensions {
		if p.tabs.Selected == TabChanges {
			if in.Folder == "" {
				return layout.Center.Layout(gtx, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("This chat works in no folder of a project, so nothing here can change.")))
			}
			return p.changes.Layout(gtx, e, in.Folder, workview.ChangesOptions{Stacked: true, Bar: true, Footer: true, SendComments: true, Base: in.Base})
		}
		return p.layoutChats(gtx, e, in.Sections)
	})
	offset.Pop()
	area.Pop()
	if checkout, text, ok := p.changes.TakeSend(); ok {
		p.events = append(p.events, Event{Kind: EventSend, ID: checkout, Text: text})
	}
	if _, changed := p.tabs.Changed(); changed && p.tabs.Selected == TabChanges {
		p.changes.Shown()
	}
	return layout.Dimensions{Size: size}
}

func (p *Panel) layoutChats(gtx layout.Context, e *env.Env, sections []Section) layout.Dimensions {
	th := e.Theme
	type item struct {
		head  string
		empty string
		row   *Row
	}
	var items []item
	for index := range sections {
		section := &sections[index]
		items = append(items, item{head: section.Title})
		if len(section.Rows) == 0 {
			items = append(items, item{empty: section.Empty})
		}
		for row := range section.Rows {
			items = append(items, item{row: &section.Rows[row]})
		}
	}
	p.dragging = Dragged{}
	return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return p.scroll.Layout(gtx, len(items), func(gtx layout.Context, index int) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			current := items[index]
			switch {
			case current.head != "":
				return layout.Inset{Top: th.Sp.S4, Bottom: th.Sp.S2, Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.LayoutSpacedCaps(gtx, th.Theme, th.T.Caption, th.R.Fg3, .06, current.head)
				})
			case current.row == nil:
				return layout.Inset{Left: th.Sp.S3, Bottom: th.Sp.S2}.Layout(gtx, kit.Text(th.Theme, th.T.Caption, th.R.Fg3, current.empty))
			}
			return p.layoutRow(gtx, e, *current.row)
		})
	})
}

func (p *Panel) layoutRow(gtx layout.Context, e *env.Env, row Row) layout.Dimensions {
	th := e.Theme
	state := p.rows[row.ID]
	if state == nil {
		state = &rowState{}
		state.drag.Type = ChatMime
		p.rows[row.ID] = state
	}
	if state.click.Clicked(gtx) && !row.Current {
		p.events = append(p.events, Event{Kind: EventOpen, ID: row.ID})
	}
	if state.stop.Clicked(gtx) {
		p.events = append(p.events, Event{Kind: EventStop, ID: row.ID})
	}
	if state.unlink.Clicked(gtx) {
		p.events = append(p.events, Event{Kind: EventUnlink, ID: row.ID})
	}
	if mime, requested := state.drag.Update(gtx); requested {
		state.drag.Offer(gtx, mime, readCloser(row.ID))
	}
	if state.drag.Dragging() {
		p.dragging = Dragged{ID: row.ID, Title: row.Title}
	}
	height := gtx.Dp(52)
	width := gtx.Constraints.Max.X
	if !row.Current {
		// the drag watches the row underneath, and presses pass through the click above it to the drag
		state.drag.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(width, height)}
		}, func(gtx layout.Context) layout.Dimensions {
			return Ghost(gtx, th, row.Icon, row.Tone, row.Title, row.Facts)
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		dims, hover := state.hover.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return state.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(row.Title).Add(gtx.Ops)
				return layout.Dimensions{Size: image.Pt(width, height)}
			})
		})
		pass.Pop()
		look.RowWash(gtx, th, image.Rectangle{Max: dims.Size}, hover, 0, row.Current)
		if hover > 0 && !row.Current {
			look.PlaceIcon(gtx, iconDrag, image.Pt(-gtx.Dp(6), (height-gtx.Dp(16))/2), 16, th.R.Fg3)
		}
		look.Place(gtx, image.Rect(gtx.Dp(th.Sp.S3), 0, width-gtx.Dp(th.Sp.S1), height), func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return Tile(gtx, th, row.Icon, row.Tone, 32) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, row.Title)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, row.Facts)
						}),
					)
				}),
			}
			if row.Stop {
				state.stop.Kind, state.stop.Small, state.stop.Icon = kit.PlaqueQuiet, true, look.Icon.Stop
				state.stop.Description = i18n.Tf("Stop «%s»", row.Title)
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.stop.Layout(gtx, th.Theme) }))
			}
			if row.Unlink {
				state.unlink.Kind, state.unlink.Small, state.unlink.Icon = kit.PlaqueQuiet, true, iconUnlink
				state.unlink.Description = i18n.Tf("Unlink «%s»", row.Title)
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.unlink.Layout(gtx, th.Theme) }))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
		return layout.Dimensions{Size: image.Pt(width, height)}
	}
	return body(gtx)
}

// Tile is a chat's leading tile: its state's glyph on a quiet square, the
// glyph in the state's mineral where the state is one the reader acts on.
func Tile(gtx layout.Context, th *look.Theme, icon *widget.Icon, tone palette.Tone, size unit.Dp) layout.Dimensions {
	side := gtx.Dp(size)
	bounds := image.Rect(0, 0, side, side)
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Small), th.R.Stone3)
	ink := th.R.Fg2
	if tone != palette.Idle {
		ink = th.R.Stone(tone)
	}
	glyph := gtx.Dp(size * 9 / 16)
	look.PlaceIcon(gtx, icon, image.Pt((side-glyph)/2, (side-glyph)/2), size*9/16, ink)
	return layout.Dimensions{Size: bounds.Max}
}

// Ghost is a chat row lifted by a drag: its tile and title on a card with the accent edge.
func Ghost(gtx layout.Context, th *look.Theme, icon *widget.Icon, tone palette.Tone, title, facts string) layout.Dimensions {
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(280), gtx.Dp(56))}
	record := op.Record(gtx.Ops)
	dims := layout.UniformInset(th.Sp.S2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return Tile(gtx, th, icon, tone, 32) }),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, title)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, facts)
					}),
				)
			}),
		)
	})
	call := record.Stop()
	bounds := image.Rectangle{Max: image.Pt(gtx.Dp(280), dims.Size.Y)}
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th.Theme, bounds, cut, th.Planes().Card)
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1.5)), th.R.Gold)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: bounds.Max}
}

type stringReader struct{ *strings.Reader }

func (stringReader) Close() error { return nil }

func readCloser(value string) stringReader { return stringReader{strings.NewReader(value)} }
