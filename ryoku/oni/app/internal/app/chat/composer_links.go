package chat

import (
	"image"
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
)

// LinkChip is a chat linked into the next message: its title, a word of
// its state or size ("14 turns"), and Fresh while it has just landed, which
// outlines it in the accent.
type LinkChip struct {
	ID, Title, Detail string
	Fresh             bool
}

// Mention is a chat the @ picker offers.
type Mention struct {
	ID, Title, Detail string
}

const mentionLimit = 6

type mentionState struct {
	open    bool
	cursor  int
	query   string
	at      int
	matches []Mention
	rows    [mentionLimit]struct{}
	// the text Escape shut the list at; it stays shut until that changes
	dismissed string
	unlink    map[string]*kit.IconPlaque
}

// mentionQuery finds an @ word at the end of text: the @ starts the text or
// follows a space, and nothing after it is a space.
func mentionQuery(text string) (query string, at int, ok bool) {
	at = strings.LastIndexByte(text, '@')
	if at < 0 {
		return "", 0, false
	}
	if at > 0 && !unicode.IsSpace(rune(text[at-1])) {
		return "", 0, false
	}
	query = text[at+1:]
	if strings.IndexFunc(query, unicode.IsSpace) >= 0 {
		return "", 0, false
	}
	return strings.ToLower(query), at, true
}

func (state *composerState) processMentions(gtx layout.Context, options ComposerOptions) {
	mention := &state.mention
	text := state.editor.Text()
	if text != mention.dismissed {
		mention.dismissed = ""
	}
	query, at, typing := mentionQuery(text)
	mention.open = typing && options.Mentions != nil && !options.Disabled && mention.dismissed == "" && gtx.Focused(&state.editor)
	if mention.open {
		mention.query, mention.at = query, at
		mention.matches = options.Mentions(query)
		if len(mention.matches) > mentionLimit {
			mention.matches = mention.matches[:mentionLimit]
		}
		mention.open = len(mention.matches) > 0
	}
	if !mention.open {
		mention.cursor = 0
		return
	}
	mention.cursor = min(mention.cursor, len(mention.matches)-1)
	for index := range mention.matches {
		for {
			raw, ok := gtx.Event(pointer.Filter{Target: &mention.rows[index], Kinds: pointer.Enter | pointer.Press})
			if !ok {
				break
			}
			switch raw.(pointer.Event).Kind {
			case pointer.Enter:
				mention.cursor = index
			case pointer.Press:
				state.completeMention(index)
				return
			}
		}
	}
	for {
		raw, ok := gtx.Event(
			key.Filter{Focus: &state.editor, Name: key.NameUpArrow},
			key.Filter{Focus: &state.editor, Name: key.NameDownArrow},
			key.Filter{Focus: &state.editor, Name: key.NameTab},
			key.Filter{Focus: &state.editor, Name: key.NameReturn},
			key.Filter{Focus: &state.editor, Name: key.NameEscape},
		)
		if !ok {
			return
		}
		pressed, ok := raw.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		switch pressed.Name {
		case key.NameUpArrow:
			mention.cursor = (mention.cursor + len(mention.matches) - 1) % len(mention.matches)
		case key.NameDownArrow:
			mention.cursor = (mention.cursor + 1) % len(mention.matches)
		case key.NameEscape:
			mention.open, mention.dismissed = false, text
			return
		default:
			state.completeMention(mention.cursor)
			return
		}
	}
}

// the @ word leaves the text and the chat lands as a chip, which the page adds
func (state *composerState) completeMention(index int) {
	mention := &state.mention
	picked := mention.matches[index]
	state.setText(strings.TrimRight(state.editor.Text()[:mention.at], " "))
	if state.editor.Len() > 0 {
		state.editor.Insert(" ")
	}
	state.actions = append(state.actions, Action{Kind: ActLink, Value: picked.ID})
	mention.open, mention.cursor = false, 0
}

func (state *composerState) layoutMentions(gtx layout.Context, th *theme.Theme, width int) {
	mention := &state.mention
	if !mention.open {
		return
	}
	row, inset, edge := gtx.Dp(48), gtx.Dp(13), gtx.Dp(4)
	head := gtx.Dp(28)
	height := head + len(mention.matches)*row + 2*edge
	bounds := image.Rect(0, 0, width, height)
	macro := op.Record(gtx.Ops)
	kit.SlabSurface(gtx, th, bounds, gtx.Dp(th.Cut.Menu), th.Planes().Card)
	headAt := op.Offset(image.Pt(inset, edge)).Push(gtx.Ops)
	line := gtx
	line.Constraints = layout.Exact(image.Pt(max(0, width-2*inset), head))
	layout.W.Layout(line, kit.RawText(th, th.T.Caption, th.R.Fg3, i18n.T("Link a chat. Its summary goes with your message.")))
	headAt.Pop()
	for index, item := range mention.matches {
		top := edge + head + index*row
		area := clip.Rect(image.Rect(edge, top, width-edge, top+row)).Push(gtx.Ops)
		event.Op(gtx.Ops, &mention.rows[index])
		semantic.LabelOp(i18n.Tf("Link «%s»", item.Title)).Add(gtx.Ops)
		semantic.Button.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()
		ink, detail := th.R.Fg, th.R.Fg3
		if index == mention.cursor {
			kit.Fill(gtx, th, image.Rect(edge, top, width-edge, top+row), gtx.Dp(th.Cut.Small), th.R.Select())
			ink, detail = th.R.OnContainer, th.R.OnContainer
		}
		offset := op.Offset(image.Pt(inset, top)).Push(gtx.Ops)
		cell := gtx
		cell.Constraints = layout.Exact(image.Pt(max(0, width-2*inset), row))
		layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(cell,
			layout.Rigid(look.IconWidget(look.Icon.Link, 16, detail)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Label, Color: ink, MaxLines: 1}.Layout(gtx, th, item.Title)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Caption, Color: detail, MaxLines: 1}.Layout(gtx, th, item.Detail)
					}),
				)
			}),
		)
		offset.Pop()
	}
	call := macro.Stop()
	offset := op.Offset(image.Pt(0, -height-gtx.Dp(4))).Push(gtx.Ops)
	op.Defer(gtx.Ops, call)
	offset.Pop()
}

// the linked chats, one chip each: link glyph, title, a quiet detail and the cross that unlinks it
func (state *composerState) layoutLinks(gtx layout.Context, th *theme.Theme, links []LinkChip) layout.Dimensions {
	if state.mention.unlink == nil {
		state.mention.unlink = make(map[string]*kit.IconPlaque)
	}
	return look.Flow{Gap: th.Sp.S2, LineGap: th.Sp.S1}.Layout(gtx, len(links), func(gtx layout.Context, index int) layout.Dimensions {
		chip := links[index]
		remove := state.mention.unlink[chip.ID]
		if remove == nil {
			remove = &kit.IconPlaque{Kind: kit.PlaqueQuiet, Small: true, Icon: look.Icon.Close}
			state.mention.unlink[chip.ID] = remove
		}
		remove.Description = i18n.Tf("Unlink «%s»", chip.Title)
		if remove.Clicked(gtx) {
			state.actions = append(state.actions, Action{Kind: ActUnlink, Value: chip.ID})
		}
		height := gtx.Dp(30)
		record := op.Record(gtx.Ops)
		row := gtx
		row.Constraints.Min = image.Point{}
		row.Constraints.Max.Y = height
		row.Constraints.Max.X = min(row.Constraints.Max.X, gtx.Dp(320))
		dims := layout.Inset{Left: th.Sp.S3, Right: 2}.Layout(row, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = height
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(look.IconWidget(look.Icon.Link, 14, th.R.Fg2)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Caption, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, chip.Title)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if chip.Detail == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: th.Sp.S2}.Layout(gtx, kit.RawText(th, th.T.Caption, th.R.Fg3, chip.Detail))
				}),
				layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return remove.Layout(gtx, th) }),
			)
		})
		call := record.Stop()
		bounds := image.Rect(0, 0, dims.Size.X, height)
		cut := gtx.Dp(th.Cut.Small)
		kit.Fill(gtx, th, bounds, cut, th.R.Stone3)
		if chip.Fresh {
			kit.Stroke(gtx, th, bounds, cut, gtx.Dp(1), th.R.Gold)
		}
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: bounds.Max}
	})
}
