package inbox

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// card measures, as the Inbox mockup sets them
const (
	cardFolded unit.Dp = 66
	cardPad    unit.Dp = 16
	cardText   unit.Dp = 64
	cardTile   unit.Dp = 36
)

// answer is one thing a card lets the reader say, in the order the card
// sets it out; the number keys pick them by that order.
type answer struct {
	label   string
	gold    bool
	plaque  *kit.Plaque
	act     func()
	opensUp bool
}

// card is the state one item keeps between frames: its fold, its
// controls, and the height it unfolds to.
type card struct {
	head  kit.Click
	hover anim.Tween
	grow  anim.Tween
	// the height the open card took last time it was drawn, and the height it was drawn at
	full, drawn int

	quick   [6]kit.Plaque
	deny    kit.Plaque
	split   kit.SplitPlaque
	menu    kit.Menu
	reply   kit.Plaque
	review  kit.Plaque
	edit    kit.Plaque
	decline kit.Plaque
	send    kit.Plaque
	rule    kit.Click
	source  kit.Click
	answers [6]kit.Plaque
}

// layoutCard draws one item at the width it is given, folded or open by
// open; it eases between the two over the morph time.
func (p *Page) layoutCard(gtx layout.Context, e *env.Env, c *card, it item, open, chosen bool) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	folded := gtx.Dp(cardFolded)
	c.grow.Duration, c.grow.Ease = th.Motion.Unfold*2, anim.EaseChisel
	target := float32(0)
	if open {
		target = 1
	}
	c.grow.Set(gtx, target)
	grow := c.grow.Value(gtx)

	// the open body, recorded so its height is known before the card is drawn
	var body op.CallOp
	if grow > 0 {
		record := op.Record(gtx.Ops)
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(width, 1<<16)}
		if !open {
			child = child.Disabled()
		}
		dims := p.layoutOpen(child, e, c, it)
		body = record.Stop()
		c.full = max(folded, dims.Size.Y)
	}
	height := folded + int(float32(max(0, c.full-folded))*grow+.5)
	size := image.Pt(width, height)
	c.drawn = height

	planes := th.Planes()
	cut := gtx.Dp(th.Cut.Mid)
	bounds := image.Rectangle{Max: size}
	kit.Fill(gtx, th.Theme, bounds, cut, planes.Card)
	stroke := planes.CardStroke
	if stroke.A == 0 {
		stroke = palette.WithAlpha(th.R.Vein, .6)
	}
	if it.high {
		stroke = palette.Mix(stroke, palette.WithAlpha(th.R.Jasper, .6), grow)
	}
	kit.Stroke(gtx, th.Theme, bounds, cut, max(1, gtx.Dp(1)), stroke)

	area := clip.Rect(bounds).Push(gtx.Ops)
	defer area.Pop()

	// the head: a press folds or opens the card
	headHeight := folded
	look.Place(gtx, image.Rect(0, 0, width, headHeight), func(gtx layout.Context) layout.Dimensions {
		return c.head.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(it.title).Add(gtx.Ops)
			semantic.DescriptionOp(it.fromKind + sourceDot + it.from).Add(gtx.Ops)
			semantic.SelectedOp(open).Add(gtx.Ops)
			hover := look.Transition(gtx, &c.hover, c.head.Hovered() && gtx.Source.Enabled(), th.Motion.HoverIn, th.Motion.HoverOut)
			if hover > 0 {
				kit.Fill(gtx, th.Theme, image.Rectangle{Max: gtx.Constraints.Max}, cut, palette.WithAlpha(th.R.Hover(), hover))
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	})
	if chosen {
		kit.FocusRing(gtx, th.Theme, bounds, cut)
	}

	icon, tone := it.tile()
	tile := gtx.Dp(cardTile)
	tileTop := (folded - tile) / 2
	look.Place(gtx, image.Rect(gtx.Dp(cardPad), tileTop, gtx.Dp(cardPad)+tile, tileTop+tile), func(gtx layout.Context) layout.Dimensions {
		return look.LeadTile(gtx, th, icon, "", tone, cardTile)
	})

	// what stands at the head's far end: the folded answers, or the open card's risk and clock
	right := width - gtx.Dp(cardPad)
	if grow < 1 {
		answers := p.quickAnswers(gtx, e, c, it)
		call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return answerRow(gtx, th, answers, true) })
		fade := paint.PushOpacity(gtx.Ops, 1-grow)
		place(gtx, image.Pt(right-dims.Size.X, (folded-dims.Size.Y)/2), call)
		fade.Pop()
		right -= int(float32(dims.Size.X)*(1-grow)+.5) + gtx.Dp(th.Sp.S3)
	}
	if grow > 0 && (it.high || !it.expires.IsZero()) {
		call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return p.headFacts(gtx, e, it) })
		fade := paint.PushOpacity(gtx.Ops, grow)
		place(gtx, image.Pt(width-gtx.Dp(cardPad)-dims.Size.X, (folded-dims.Size.Y)/2), call)
		fade.Pop()
		right = min(right, width-gtx.Dp(cardPad)-dims.Size.X-gtx.Dp(th.Sp.S3))
	}

	text := gtx.Dp(cardText)
	titleCall, titleDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-text)
		return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, it.title)
	})
	sourceCall, sourceDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, right-text)
		return p.layoutSource(gtx, e, c, it)
	})
	top := (folded - titleDims.Size.Y - sourceDims.Size.Y - gtx.Dp(2)) / 2
	place(gtx, image.Pt(text, top), titleCall)
	place(gtx, image.Pt(text, top+titleDims.Size.Y+gtx.Dp(2)), sourceCall)

	if c.head.Clicked(gtx) {
		p.setOpen(it.key, !open)
		// the keys answer the card the reader just chose
		gtx.Execute(key.FocusCmd{Tag: &p.keys})
	}
	if c.source.Clicked(gtx) {
		p.openSource(e, it)
	}
	if c.rule.Clicked(gtx) {
		e.OpenOni("approvals/rules")
	}

	if grow > 0 {
		fade := paint.PushOpacity(gtx.Ops, grow)
		body.Add(gtx.Ops)
		fade.Pop()
	}
	return layout.Dimensions{Size: size}
}

// layoutSource is the line under the title: what asked, the name of where
// it asked, which opens it, and how long ago.
func (p *Page) layoutSource(gtx layout.Context, e *env.Env, c *card, it item) layout.Dimensions {
	th := e.Theme
	glyph := look.Icon.Memory
	switch {
	case it.fromChat:
		glyph = look.Icon.Ask
	case it.bot != "":
		glyph = look.Icon.Agents
	case it.kind == kindApproval:
		glyph = look.Icon.Oni
	}
	age := look.Ago(gtx.Now, it.asked)
	switch it.kind {
	case kindQuestion:
		age = i18n.Tf("waiting since %s", age)
	case kindApproval:
		age = i18n.Tf("asked %s", age)
	}
	words := it.fromKind
	if it.from != "" {
		words = it.fromKind + sourceDot + it.from
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(look.IconWidget(glyph, 14, th.R.Fg3)),
		layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Constraints.Max.X * 3 / 4
					return c.source.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.Button.Add(gtx.Ops)
						semantic.LabelOp(i18n.Tf("Open %s", words)).Add(gtx.Ops)
						return kit.Label{Style: th.T.Caption, Color: th.R.GoldInk, MaxLines: 1}.Layout(gtx, th.Theme, words)
					})
				}),
				layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, sourceDot+age)),
			)
		}),
	)
}

// headFacts are the open approval's risk and when it runs out.
func (p *Page) headFacts(gtx layout.Context, e *env.Env, it item) layout.Dimensions {
	th := e.Theme
	var children []layout.FlexChild
	if it.high {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return look.Tag(gtx, th, palette.Failed, look.Icon.Warning, i18n.T("High risk"))
		}))
	}
	if !it.expires.IsZero() {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout))
		}
		// a clock time, not a countdown: a waiting card asks for no frame
		children = append(children, layout.Rigid(kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3,
			i18n.Tf("expires %s", it.expires.Local().Format(time.TimeOnly)))))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// quickAnswers are what the folded row offers: the safe answers of a low
// risk approval or a question, else the way to read it first.
func (p *Page) quickAnswers(gtx layout.Context, e *env.Env, c *card, it item) []answer {
	if !it.quick() {
		c.review.Label, c.review.Icon = i18n.T("Review"), look.Icon.ExpandMore
		return []answer{{label: c.review.Label, plaque: &c.review, opensUp: true, act: func() { p.setOpen(it.key, true) }}}
	}
	return p.answersOf(e, c, it, true)
}

// answersOf are an item's answers in the order its card sets them out.
func (p *Page) answersOf(e *env.Env, c *card, it item, folded bool) []answer {
	switch {
	case it.kind == kindQuestion && it.permission != nil:
		options := it.permission.Options
		var list []answer
		for index, option := range options[:min(len(options), len(c.answers))] {
			plaque := &c.answers[index]
			if folded {
				plaque = &c.quick[index]
			}
			option := option
			list = append(list, answer{label: option.Label, gold: index == 0, plaque: plaque, act: func() {
				p.answerChat(e, it, option, i18n.Tf("You chose %s", option.Label))
			}})
		}
		return list
	case it.kind == kindApproval:
		deny := answer{label: i18n.T("Deny"), plaque: &c.deny, gold: it.high, act: func() { p.deny(e, it) }}
		allow := answer{label: i18n.T("Allow once"), gold: !it.high, act: func() { p.allowOnce(e, it) }}
		if folded {
			deny.plaque, allow.plaque = &c.quick[0], &c.quick[1]
		}
		return []answer{deny, allow}
	case it.kind == kindBot:
		return p.botAnswers(e, c, it, folded)
	}
	return nil
}

// answerRow sets answers side by side and runs the one pressed.
func answerRow(gtx layout.Context, th *look.Theme, answers []answer, small bool) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(answers))
	for index, a := range answers {
		if index > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout))
		}
		a := a
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			a.plaque.Small, a.plaque.Label = small, a.label
			switch {
			case a.gold:
				a.plaque.Kind = kit.PlaqueGold
			case a.opensUp:
				a.plaque.Kind = kit.PlaqueLine
			default:
				a.plaque.Kind = kit.PlaqueTonal
			}
			if a.plaque.Clicked(gtx) && a.act != nil {
				a.act()
			}
			return a.plaque.Layout(gtx, th.Theme)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// layoutOpen is the open card under its head: exactly what, how risky,
// then the decision; or the words that will go out before they are sent.
func (p *Page) layoutOpen(gtx layout.Context, e *env.Env, c *card, it item) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(cardPad)
	inner := width - 2*pad
	y := gtx.Dp(cardFolded) - gtx.Dp(4)
	put := func(x int, w layout.Widget) layout.Dimensions {
		call, dims := measure(gtx, w)
		place(gtx, image.Pt(x, y), call)
		return dims
	}
	switch {
	case it.kind == kindApproval:
		if it.exact != "" {
			y += put(pad, func(gtx layout.Context) layout.Dimensions {
				return exactBox(gtx, th, it.exact, inner, it.high)
			}).Size.Y + gtx.Dp(th.Sp.S3)
		}
		y += put(pad, func(gtx layout.Context) layout.Dimensions {
			return riskLine(gtx, th, it, inner)
		}).Size.Y + gtx.Dp(th.Sp.S3)
		row, rowDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return p.decisionRow(gtx, e, c, it) })
		place(gtx, image.Pt(width-pad-rowDims.Size.X, y), row)
		if rule := p.ruleWords(it); rule != "" {
			ruleCall, ruleDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
				return c.rule.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.Button.Add(gtx.Ops)
					semantic.LabelOp(rule).Add(gtx.Ops)
					return kit.RawText(th.Theme, th.T.Caption, th.R.GoldInk, rule)(gtx)
				})
			})
			place(gtx, image.Pt(pad, y+(rowDims.Size.Y-ruleDims.Size.Y)/2), ruleCall)
		}
		y += rowDims.Size.Y
	case it.kind == kindQuestion:
		answers := p.answersOf(e, c, it, false)
		row, rowDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return answerRow(gtx, th, answers, false) })
		place(gtx, image.Pt(pad, y), row)
		c.reply.Kind, c.reply.Icon, c.reply.Label = kit.PlaqueLine, look.Icon.OpenInNew, i18n.T("Reply in chat")
		if c.reply.Clicked(gtx) {
			p.openSource(e, it)
		}
		replyCall, replyDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return c.reply.Layout(gtx, th.Theme) })
		place(gtx, image.Pt(width-pad-replyDims.Size.X, y), replyCall)
		y += max(rowDims.Size.Y, replyDims.Size.Y) + gtx.Dp(th.Sp.S2)
		y += put(pad, kit.RawText(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("The harness keeps waiting; this one never times out."))).Size.Y
	case it.kind == kindBot:
		if it.exact != "" {
			y += put(pad, func(gtx layout.Context) layout.Dimensions {
				return wordsBox(gtx, th, it.exact, inner)
			}).Size.Y + gtx.Dp(th.Sp.S3)
		}
		if it.notes != "" {
			y += put(pad, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = inner
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 4}.Layout(gtx, th.Theme, it.notes)
			}).Size.Y + gtx.Dp(th.Sp.S3)
		}
		answers := p.answersOf(e, c, it, false)
		row, rowDims := measure(gtx, func(gtx layout.Context) layout.Dimensions { return answerRow(gtx, th, answers, false) })
		place(gtx, image.Pt(width-pad-rowDims.Size.X, y), row)
		captionCall, captionDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, width-2*pad-rowDims.Size.X-gtx.Dp(th.Sp.S3))
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th.Theme, botCaption(it))
		})
		place(gtx, image.Pt(pad, y+(rowDims.Size.Y-captionDims.Size.Y)/2), captionCall)
		y += max(rowDims.Size.Y, captionDims.Size.Y)
	default:
		// memory's suggestions keep their own decision card
		y += put(pad, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = inner
			p.needs.HeadWidth = width - pad - gtx.Dp(cardText)
			return p.needs.Layout(gtx, e, *it.need)
		}).Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y+pad)}
}

// botAnswers are what a bot's question or card lets the reader say, the
// likely one filled and last: a question's options, a proposal's Create, a
// limit's raise, a report's Open.
func (p *Page) botAnswers(e *env.Env, c *card, it item, folded bool) []answer {
	plaques := c.answers[:]
	if folded {
		plaques = c.quick[:]
	}
	if it.botCard == nil {
		var list []answer
		for index, option := range it.choices[:min(len(it.choices), len(plaques))] {
			n := index + 1
			list = append(list, answer{label: option, plaque: &plaques[index], gold: n == it.recommended, act: func() { p.chooseBot(e, it, n) }})
		}
		return list
	}
	dismiss := func(line string) func() { return func() { p.dismissBot(e, it, line) } }
	open := func() {
		p.dismissBot(e, it, i18n.Tf("Opened: %s", it.title))
		p.openSource(e, it)
	}
	switch it.botCard.Kind {
	case wire.BotCardProposal:
		create := i18n.T("Create schedule")
		if it.botCard.Proposal != nil && it.botCard.Proposal.Bot != nil {
			create = i18n.T("Create bot")
		}
		return []answer{
			{label: i18n.T("Decline"), plaque: &plaques[0], act: dismiss(i18n.Tf("Declined: %s", it.title))},
			{label: create, plaque: &plaques[1], gold: true, act: func() { p.acceptProposal(e, it) }},
		}
	case wire.BotCardLimit:
		return []answer{
			{label: i18n.T("Keep it paused"), plaque: &plaques[0], act: dismiss(i18n.Tf("Kept paused: %s", it.title))},
			{label: i18n.T("Raise the limit by half"), plaque: &plaques[1], gold: true, act: func() { p.raiseLimit(e, it) }},
		}
	}
	return []answer{
		{label: i18n.T("Dismiss"), plaque: &plaques[0], act: dismiss(i18n.Tf("Read: %s", it.title))},
		{label: i18n.T("Open"), plaque: &plaques[1], gold: true, act: open},
	}
}

// botCaption says what answering a bot does.
func botCaption(it item) string {
	if it.botCard == nil {
		if !it.expires.IsZero() {
			return i18n.Tf("%s waits until %s; no answer counts as no.", it.from, it.expires.Local().Format("Mon 15:04"))
		}
		return i18n.Tf("%s waits for your choice.", it.from)
	}
	switch it.botCard.Kind {
	case wire.BotCardProposal:
		return i18n.T("Nothing is made until you press Create.")
	case wire.BotCardLimit:
		return i18n.T("It waits at its limit until you answer.")
	case wire.BotCardBlocked:
		return i18n.T("Said once; it is not repeated.")
	}
	return i18n.T("Reading it clears it.")
}

// decisionRow is the open approval's answer: Deny, then Allow once with
// what else it may grant behind its arrow. On a high risk the filled
// one is Deny.
func (p *Page) decisionRow(gtx layout.Context, e *env.Env, c *card, it item) layout.Dimensions {
	th := e.Theme
	c.deny.Kind, c.deny.Small, c.deny.Label = kit.PlaqueTonal, false, i18n.T("Deny")
	c.split.Kind, c.split.Label = kit.PlaqueGold, i18n.T("Allow once")
	if it.high {
		c.deny.Kind, c.split.Kind = kit.PlaqueGold, kit.PlaqueLine
	}
	if c.deny.Clicked(gtx) {
		p.deny(e, it)
	}
	if c.split.MainClicked(gtx) {
		p.allowOnce(e, it)
	}
	more := p.grants(it)
	if c.split.MoreClicked(gtx) && len(more) > 0 {
		tag := &c.split.More
		if e.Overlays.IsOpen(tag) {
			e.Overlays.Close(tag)
		} else {
			anchor := e.Overlays.AnchorOf(&c.split.More.Clickable, image.Pt(gtx.Dp(40), gtx.Dp(40)))
			e.Overlays.Open(tag, anchor, look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
				items := make([]kit.MenuItem, len(more))
				for index, grant := range more {
					items[index] = kit.MenuItem{Label: grant.label, Shortcut: grant.says}
				}
				dims := c.menu.Layout(gtx, th.Theme, items)
				if index, ok := c.menu.Clicked(gtx); ok && index < len(more) {
					e.Overlays.Close(tag)
					more[index].act(e)
				}
				return dims
			})
		}
	}
	c.split.Open = e.Overlays.IsOpen(&c.split.More)
	row := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.deny.Layout(gtx, th.Theme) }),
		layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
	}
	if len(more) == 0 {
		c.quick[2].Kind, c.quick[2].Label = c.split.Kind, c.split.Label
		if c.quick[2].Clicked(gtx) {
			p.allowOnce(e, it)
		}
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.quick[2].Layout(gtx, th.Theme) }))
	} else {
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.split.Layout(gtx, th.Theme) }))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
}

// grant is a lasting answer the split's menu offers, naming what it grants.
type grant struct {
	label, says string
	act         func(e *env.Env)
}

func (p *Page) grants(it item) []grant {
	var list []grant
	switch {
	case it.oni != nil:
		for _, option := range it.oni.Options {
			switch option {
			case wire.VerdictSession:
				list = append(list, grant{i18n.T("For this session"), i18n.T("until the chat ends"), func(e *env.Env) {
					p.answerOni(e, it, wire.VerdictSession, i18n.Tf("Allowed for this session: %s", it.title))
				}})
			case wire.VerdictAlways:
				list = append(list, grant{i18n.T("Always allow"), i18n.T("from now on"), func(e *env.Env) { p.alwaysOni(e, it) }})
			}
		}
	case it.permission != nil:
		for _, option := range it.permission.Options {
			if option.Kind == protocol.OptAllowAlways {
				option := option
				list = append(list, grant{i18n.T("Always allow"), i18n.T("in this chat"), func(e *env.Env) {
					p.answerChat(e, it, option, i18n.Tf("Always allowed in this chat: %s", it.title))
				}})
			}
		}
	}
	return list
}

// ruleWords names the rule that made Oni ask, for an approval of a tool class.
func (p *Page) ruleWords(it item) string {
	if it.oni == nil || it.class == "" {
		return ""
	}
	name := map[string]string{
		wire.ClassApps: i18n.T("Apps"), wire.ClassBrowser: i18n.T("Browser"), wire.ClassExec: i18n.T("Commands"),
		wire.ClassInput: i18n.T("Typing and pointer"), wire.ClassScreenshot: i18n.T("Screenshots"),
	}[it.class]
	if name == "" {
		return ""
	}
	mode := i18n.T("ask first")
	if p.rules[it.class] == wire.ModeAllow {
		mode = i18n.T("allowed")
	}
	return i18n.Tf("Rule: %s, %s", name, mode)
}

// exactBox is the exact thing that would run, in the value face, at most two lines.
func exactBox(gtx layout.Context, th *look.Theme, exact string, width int, high bool) layout.Dimensions {
	field := th.R.Field
	if high {
		field = th.R.MineralField(palette.Attention)
	}
	pad := gtx.Dp(12)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-2*pad)
		return kit.Label{Style: th.T.Mono, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th.Theme, exact)
	})
	height := dims.Size.Y + 2*gtx.Dp(8)
	kit.Fill(gtx, th.Theme, image.Rect(0, 0, width, height), gtx.Dp(th.Cut.Small), field)
	place(gtx, image.Pt(pad, gtx.Dp(8)), call)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// wordsBox is what a team would send, in full, before anything goes out.
func wordsBox(gtx layout.Context, th *look.Theme, words string, width int) layout.Dimensions {
	pad := gtx.Dp(14)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-2*pad)
		return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 6}.Layout(gtx, th.Theme, words)
	})
	height := dims.Size.Y + 2*gtx.Dp(10)
	kit.Fill(gtx, th.Theme, image.Rect(0, 0, width, height), gtx.Dp(th.Cut.Small), th.R.Field)
	place(gtx, image.Pt(pad, gtx.Dp(10)), call)
	return layout.Dimensions{Size: image.Pt(width, height)}
}

// riskLine says how risky the request looks and where it runs, beside its mark.
func riskLine(gtx layout.Context, th *look.Theme, it item, width int) layout.Dimensions {
	glyph, ink := look.Icon.Check, th.R.Jade
	if it.high {
		glyph, ink = look.Icon.Warning, th.R.Amber
	}
	words := it.risk
	if it.notes != "" {
		words += "  " + it.notes
	}
	side := gtx.Dp(17)
	look.PlaceIcon(gtx, glyph, image.Pt(0, gtx.Dp(1)), 17, ink)
	call, dims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, width-side-gtx.Dp(8))
		return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th.Theme, words)
	})
	place(gtx, image.Pt(side+gtx.Dp(8), 0), call)
	return layout.Dimensions{Size: image.Pt(width, max(side, dims.Size.Y))}
}

func measure(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	record := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := w(gtx)
	return record.Stop(), dims
}

func place(gtx layout.Context, at image.Point, call op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
}
