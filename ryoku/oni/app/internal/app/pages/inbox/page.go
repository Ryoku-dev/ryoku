// Package inbox is the one place that says what is blocked on the reader:
// the approvals Oni waits on, the questions harnesses ask in chats, what
// bots ask and tell, and what memory suggests keeping, in one feed of cards
// of one shape. The answer goes straight to whoever asked.
package inbox

import (
	"context"
	"image"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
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
	"ryoku/oni/app/internal/app/pages/widgets"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// receiptLife is how long an answered card stays as its one-line receipt
// before the list closes the gap.
const receiptLife = 1400 * time.Millisecond

// receiptHeight is the receipt's line, in dp.
const receiptHeight unit.Dp = 44

type Page struct {
	// Oni is the link to Oni's daemon, whose approvals the feed shows
	Oni *conn.Store

	filter kit.Segmented
	list   look.Scroller
	cards  map[string]*card
	// open holds the cards the reader opened or folded; the rest follow
	// the default: the first card, the one that needs most care, is open
	open map[string]bool
	// chosen is the card the keys answer, "" for the first; keyed says the
	// keys moved it, so it shows its ring
	chosen string
	keyed  bool
	keys   struct{}
	arrive bool

	needs       widgets.NeedCards
	suggestions widgets.Suggestions
	memoryNeeds []widgets.Need
	attached    map[string]bool

	receipts []receipt
	// drawn is the keys of the cards in the order last drawn
	drawn   []string
	rules   map[string]string
	rulesAt bool

	// reveal is a bot whose cards open on the next frame
	reveal string

	empty kit.Plaque
}

// receipt is an answered card for a moment: the line that says what was
// answered, where the card stood.
type receipt struct {
	key   string
	line  string
	at    time.Time
	index int
	// from is the height the card stood at when it was answered
	from  int
	morph anim.Tween
	fold  anim.Tween
	set   bool
}

func New() *Page { return &Page{needs: widgets.NeedCards{Quiet: true, Bare: true}} }

// Select opens the feed, with a bot's cards open when the place names one.
func (p *Page) Select(e *env.Env, place env.BotsPlace) {
	p.arrive = true
	if place.Bot != "" {
		p.reveal = place.Bot
		p.filter.Selected = filterBots
	}
}

// ShowApprovals opens the feed on the approvals, where a link to Oni's
// waiting approvals leads.
func (p *Page) ShowApprovals() {
	p.arrive = true
	p.filter.Selected = filterApprovals
}

// Arrive puts the keyboard on the feed the next time it is drawn.
func (p *Page) Arrive() { p.arrive = true }

// the feed is its own list, so the frame keeps none for it
func (p *Page) List(gtx layout.Context, e *env.Env) look.ListDimensions { return look.ListDimensions{} }

// Count is how many things wait for the reader, everywhere: the rail's badge.
func (p *Page) Count(e *env.Env) int { return p.waiting(e) }

// the Inbox starts nothing new
func (p *Page) New(*env.Env) {}

func (p *Page) NewLabel() string { return "" }

// the feed decides inline; its menus are overlays of the window
func (p *Page) Overlay(gtx layout.Context, e *env.Env) bool { return false }

// FocusHome is the feed, where J, K and the number keys work.
func (p *Page) FocusHome() any { return &p.keys }

func (p *Page) card(key string) *card {
	if p.cards == nil {
		p.cards = make(map[string]*card)
	}
	c := p.cards[key]
	if c == nil {
		c = &card{}
		p.cards[key] = c
	}
	return c
}

func (p *Page) setOpen(key string, open bool) {
	if p.open == nil {
		p.open = make(map[string]bool)
	}
	p.open[key] = open
	p.chosen = key
}

// isOpen is whether a card is open: as the reader left it, else open when
// it is the first card of the feed.
func (p *Page) isOpen(key string, first bool) bool {
	if open, ok := p.open[key]; ok {
		return open
	}
	return first
}

func (p *Page) Content(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Theme
	p.readRules()
	items := p.collect(e)
	if p.reveal != "" {
		for _, it := range items {
			if it.bot == p.reveal {
				p.setOpen(it.key, true)
			}
		}
		p.reveal = ""
	}
	if p.arrive {
		p.arrive = false
		gtx.Execute(key.FocusCmd{Tag: &p.keys})
	}

	counts := [4]int{len(items)}
	for _, it := range items {
		for filter := filterApprovals; filter <= filterBots; filter++ {
			if it.matches(filter) {
				counts[filter]++
			}
		}
	}
	if index, ok := p.filter.Changed(); ok {
		p.filter.Selected = index
	}
	shown := items[:0:0]
	for _, it := range items {
		if it.matches(p.filter.Selected) && !p.answering(it.key) {
			shown = append(shown, it)
		}
	}
	p.handleKeys(gtx, e, shown)

	size := gtx.Constraints.Max
	inset := gtx.Dp(look.PlaceBarInset)
	if size.X < gtx.Dp(600) {
		inset = gtx.Dp(th.Sp.S4)
	}
	width := size.X - 2*inset

	// the head: where you are, where the answer goes, and the filter
	head := look.Place(gtx, image.Rect(inset, gtx.Dp(14), size.X-inset, gtx.Dp(70)), func(gtx layout.Context) layout.Dimensions {
		return p.layoutHead(gtx, e, counts, len(items))
	})
	top := gtx.Dp(14) + head.Size.Y + gtx.Dp(8)

	// the foot says the keys and what happens to an approval nobody answers
	foot := gtx.Dp(34)
	look.Place(gtx, image.Rect(inset, size.Y-foot, size.X-inset, size.Y), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, kit.RawText(th.Theme, th.T.Caption, th.R.Fg3,
			i18n.T("J K  move     1 2 3  answer     Enter  open where it came from     An approval nobody answers counts as denied after 90 s; a bot's waits its own hours.")))
	})

	feed := image.Rect(0, top, size.X, size.Y-foot)
	key.InputHintOp{Tag: &p.keys, Hint: key.HintAny}.Add(gtx.Ops)
	look.Place(gtx, feed, func(gtx layout.Context) layout.Dimensions {
		// the feed holds the keyboard: without its input area the focus asked for never lands
		area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, &p.keys)
		area.Pop()
		if len(shown) == 0 && len(p.receipts) == 0 {
			return p.layoutEmpty(gtx, e, len(items) > 0)
		}
		return p.layoutFeed(gtx, e, shown, inset, width)
	})
	return layout.Dimensions{Size: size}
}

func (p *Page) layoutHead(gtx layout.Context, e *env.Env, counts [4]int, total int) layout.Dimensions {
	th := e.Theme
	width := gtx.Constraints.Max.X
	p.filter.Labels = []string{
		i18n.Tf("All %d", counts[filterAll]), i18n.Tf("Approvals %d", counts[filterApprovals]),
		i18n.Tf("Questions %d", counts[filterQuestions]), i18n.Tf("Bots %d", counts[filterBots]),
	}
	filterCall, filterDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Dp(420), width/2)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return p.filter.Layout(gtx, th.Theme)
	})
	place(gtx, image.Pt(width-filterDims.Size.X, gtx.Dp(4)), filterCall)
	room := width - filterDims.Size.X - gtx.Dp(th.Sp.S4)
	titleCall, titleDims := measure(gtx, kit.RawText(th.Theme, th.T.Section, th.R.Fg, i18n.T("Inbox")))
	place(gtx, image.Point{}, titleCall)
	says := i18n.T("Nothing is waiting.")
	if total > 0 {
		says = i18n.Tf("%d waiting. Your answer goes straight to the program that asked.", total)
	}
	lineCall, lineDims := measure(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = max(0, room)
		return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, says)
	})
	place(gtx, image.Pt(0, titleDims.Size.Y+gtx.Dp(2)), lineCall)
	return layout.Dimensions{Size: image.Pt(width, max(titleDims.Size.Y+gtx.Dp(2)+lineDims.Size.Y, filterDims.Size.Y+gtx.Dp(4)))}
}

// layoutFeed draws the cards, with the receipts of what was just answered
// standing where their cards stood.
func (p *Page) layoutFeed(gtx layout.Context, e *env.Env, shown []item, inset, width int) layout.Dimensions {
	th := e.Theme
	now := gtx.Now
	// a receipt goes once its moment is over and its fold has closed
	kept := p.receipts[:0]
	for _, r := range p.receipts {
		if now.Sub(r.at) < receiptLife+th.Motion.Select || !r.set {
			kept = append(kept, r)
		}
	}
	p.receipts = kept
	type entry struct {
		it      *item
		receipt *receipt
	}
	entries := make([]entry, 0, len(shown)+len(p.receipts))
	for index := range shown {
		entries = append(entries, entry{it: &shown[index]})
	}
	for index := range p.receipts {
		at := min(p.receipts[index].index, len(entries))
		entries = append(entries[:at], append([]entry{{receipt: &p.receipts[index]}}, entries[at:]...)...)
	}
	chosen := p.chosenKey(shown)
	firstKey := ""
	if len(shown) > 0 {
		firstKey = shown[0].key
	}
	p.drawn = p.drawn[:0]
	for _, it := range shown {
		p.drawn = append(p.drawn, it.key)
	}
	gap := gtx.Dp(8)
	return p.list.Layout(gtx, th, len(entries), func(gtx layout.Context, index int) layout.Dimensions {
		full := gtx.Constraints.Max.X
		offset := op.Offset(image.Pt(inset, 0)).Push(gtx.Ops)
		defer offset.Pop()
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(width, 1<<16)}
		var dims layout.Dimensions
		if r := entries[index].receipt; r != nil {
			dims = p.layoutReceipt(child, e, r)
		} else {
			it := *entries[index].it
			dims = p.layoutCard(child, e, p.card(it.key), it, p.isOpen(it.key, it.key == firstKey), p.keyed && it.key == chosen)
		}
		if dims.Size.Y == 0 {
			return layout.Dimensions{Size: image.Pt(full, 0)}
		}
		return layout.Dimensions{Size: image.Pt(full, dims.Size.Y+gap)}
	})
}

// layoutReceipt is an answered card for a moment, then nothing: it folds
// shut over the select time so the list closes its gap without a jump.
func (p *Page) layoutReceipt(gtx layout.Context, e *env.Env, r *receipt) layout.Dimensions {
	th := e.Theme
	height := gtx.Dp(receiptHeight)
	if !r.set {
		r.set, r.at = true, gtx.Now
		// the card morphs down to its line, then the line folds shut
		r.morph = anim.Tween{Duration: th.Motion.Move, Ease: anim.EaseChisel}
		r.morph.Set(gtx, 0)
		r.morph.Set(gtx, 1)
		r.fold = anim.Tween{Duration: th.Motion.Select, Ease: anim.EaseChisel}
		r.fold.Set(gtx, 1)
	}
	if gtx.Now.Sub(r.at) >= receiptLife {
		r.fold.Set(gtx, 0)
	} else {
		gtx.Execute(op.InvalidateCmd{At: r.at.Add(receiptLife)})
	}
	from := max(r.from, height)
	morph := r.morph.Value(gtx)
	shown := r.fold.Value(gtx)
	h := int((float32(from) + float32(height-from)*morph) * shown)
	if h <= 0 {
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	bounds := image.Rect(0, 0, width, h)
	fade := paint.PushOpacity(gtx.Ops, shown)
	area := clip.Rect(bounds).Push(gtx.Ops)
	kit.Fill(gtx, th.Theme, bounds, gtx.Dp(th.Cut.Mid), th.R.MineralField(palette.Alive))
	line := min(h, height)
	look.PlaceIcon(gtx, look.Icon.Check, image.Pt(gtx.Dp(cardPad), (line-gtx.Dp(18))/2), 18, th.R.Jade)
	look.Place(gtx, image.Rect(gtx.Dp(cardPad)+gtx.Dp(28), 0, width-gtx.Dp(cardPad), line), func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Detail, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, r.line)
		})
	})
	area.Pop()
	fade.Pop()
	return layout.Dimensions{Size: bounds.Max}
}

func (p *Page) layoutEmpty(gtx layout.Context, e *env.Env, filtered bool) layout.Dimensions {
	empty := kit.Empty{Icon: look.Icon.Inbox, Title: i18n.T("Nothing is waiting"),
		Body: i18n.T("When Oni, a harness in a chat or a bot needs your answer, it shows here and in the rail.")}
	if filtered {
		p.empty.Kind, p.empty.Label = kit.PlaqueTonal, i18n.T("Show everything")
		if p.empty.Clicked(gtx) {
			p.filter.Selected = filterAll
		}
		empty.Title, empty.Body = i18n.T("Nothing of this kind is waiting"), i18n.T("Something else is.")
		empty.Actions = []*kit.Plaque{&p.empty}
	}
	return empty.Layout(gtx, e.Theme.Theme)
}

// chosenKey is the card the keys answer: the one chosen, else the first.
func (p *Page) chosenKey(shown []item) string {
	for _, it := range shown {
		if it.key == p.chosen {
			return it.key
		}
	}
	if len(shown) > 0 {
		return shown[0].key
	}
	return ""
}

// handleKeys moves the choice with J and K, answers with 1, 2 and 3, and
// opens where the chosen card came from with Enter.
func (p *Page) handleKeys(gtx layout.Context, e *env.Env, shown []item) {
	tag := &p.keys
	for {
		raw, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: "J"}, key.Filter{Focus: tag, Name: "K"},
			key.Filter{Focus: tag, Name: key.NameDownArrow}, key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: "1"}, key.Filter{Focus: tag, Name: "2"}, key.Filter{Focus: tag, Name: "3"},
			key.Filter{Focus: tag, Name: key.NameReturn}, key.Filter{Focus: tag, Name: key.NameEnter},
			key.Filter{Focus: tag, Name: key.NameSpace},
		)
		if !ok {
			return
		}
		pressed, ok := raw.(key.Event)
		if !ok || pressed.State != key.Press || len(shown) == 0 {
			continue
		}
		current := 0
		for index, it := range shown {
			if it.key == p.chosenKey(shown) {
				current = index
			}
		}
		it := shown[current]
		switch pressed.Name {
		case "J", key.NameDownArrow:
			p.chosen, p.keyed = shown[min(current+1, len(shown)-1)].key, true
		case "K", key.NameUpArrow:
			p.chosen, p.keyed = shown[max(current-1, 0)].key, true
		case key.NameSpace:
			p.setOpen(it.key, !p.isOpen(it.key, current == 0))
		case key.NameReturn, key.NameEnter:
			p.openSource(e, it)
		default:
			number := int(pressed.Name[0] - '1')
			open := p.isOpen(it.key, current == 0)
			// a card that must be read first opens instead of answering
			if !open && !it.quick() {
				p.setOpen(it.key, true)
				break
			}
			answers := p.answersOf(e, p.card(it.key), it, !open)
			if number < len(answers) && answers[number].act != nil {
				answers[number].act()
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// readRules asks Oni once how each tool class is treated, for the rule a
// card names.
func (p *Page) readRules() {
	if p.rulesAt || p.Oni == nil || p.Oni.Snapshot().Phase != conn.Ready {
		return
	}
	p.rulesAt = true
	p.Oni.RulesGet(func(result wire.RulesGetResult, err error) {
		if err != nil {
			p.rulesAt = false
			return
		}
		p.rules = result.Tools
	})
}

// answered folds a card to its receipt where it stood.
func (p *Page) answered(it item, line string) {
	index := 0
	for at, key := range p.drawn {
		if key == it.key {
			index = at
		}
	}
	from := 0
	if c := p.cards[it.key]; c != nil {
		from = c.drawn
	}
	p.receipts = append(p.receipts, receipt{key: it.key, line: line, index: index, from: from})
	delete(p.open, it.key)
	if p.chosen == it.key {
		p.chosen = ""
	}
}

// answering says whether a card was just answered, so it stands as its
// receipt until the asker took the answer in.
func (p *Page) answering(key string) bool {
	for _, r := range p.receipts {
		if r.key == key {
			return true
		}
	}
	return false
}

func (p *Page) answerOni(e *env.Env, it item, verdict, line string) {
	if p.Oni == nil || it.oni == nil {
		return
	}
	p.answered(it, line)
	p.Oni.ApprovalsAnswer(it.oni.ID, verdict, func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
	})
}

// alwaysOni grants for good, and offers to take it back: the snackbar's
// Undo revokes the grant the answer left.
func (p *Page) alwaysOni(e *env.Env, it item) {
	if p.Oni == nil || it.oni == nil {
		return
	}
	store := p.Oni
	p.answered(it, i18n.Tf("Always allowed: %s", it.title))
	store.ApprovalsGrants(func(before wire.ApprovalsGrantsResult, err error) {
		had := make(map[string]bool, len(before.Grants))
		for _, grant := range before.Grants {
			had[grant.ID] = true
		}
		store.ApprovalsAnswer(it.oni.ID, wire.VerdictAlways, func(err error) {
			if err != nil {
				e.Notify(err.Error())
				return
			}
			e.NotifyAction(i18n.Tf("Always allowed: %s", it.title), i18n.T("Undo"), func() {
				store.ApprovalsGrants(func(after wire.ApprovalsGrantsResult, err error) {
					taken := false
					for _, grant := range after.Grants {
						if !had[grant.ID] {
							taken = true
							store.ApprovalsGrantRevoke(grant.ID, func(err error) {
								if err != nil {
									e.Notify(err.Error())
								}
							})
						}
					}
					if err != nil || !taken {
						e.Notify(i18n.T("The grant could not be found to take back. Standing grants are under Settings, Harnesses, Permissions."))
						return
					}
					e.Notify(i18n.T("Taken back. It asks again next time."))
				})
			})
		})
	})
}

func (p *Page) deny(e *env.Env, it item) {
	line := i18n.Tf("Denied: %s", it.title)
	switch {
	case it.oni != nil:
		p.answerOni(e, it, wire.VerdictDeny, line)
	case it.permission != nil:
		for _, option := range it.permission.Options {
			if option.Kind == protocol.OptRejectOnce || option.Kind == protocol.OptRejectAlways {
				p.answerChat(e, it, option, line)
				return
			}
		}
	}
}

func (p *Page) allowOnce(e *env.Env, it item) {
	line := i18n.Tf("Allowed once: %s", it.title)
	switch {
	case it.oni != nil:
		p.answerOni(e, it, wire.VerdictOnce, line)
	case it.permission != nil:
		for _, option := range it.permission.Options {
			if option.Kind == protocol.OptAllowOnce {
				p.answerChat(e, it, option, line)
				return
			}
		}
		if len(it.permission.Options) > 0 {
			p.answerChat(e, it, it.permission.Options[0], line)
		}
	}
}

func (p *Page) answerChat(e *env.Env, it item, option protocol.PermissionOption, line string) {
	if it.permission == nil {
		return
	}
	p.answered(it, line)
	params := protocol.PermissionParams{ID: it.session, Request: it.permission.Request, Option: option.ID}
	e.Call(protocol.MSessionPermission, params, new(protocol.Empty), func(err error) {
		if err != nil {
			e.Notify(err.Error())
		}
	})
}

// chooseBot answers a bot's question with its option n, from 1; the bot's
// parked run goes on with that choice.
func (p *Page) chooseBot(e *env.Env, it item, n int) {
	if n < 1 || n > len(it.choices) {
		return
	}
	p.answerOni(e, it, wire.VerdictChoice+strconv.Itoa(n), i18n.Tf("You chose %s: %s", it.choices[n-1], it.title))
}

// botsCall runs one bot op away from the frame; a refusal is said at the
// foot of the pane.
func botsCall(e *env.Env, op string, args any, done func()) {
	bots := e.Client.Bots()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := bots.Call(ctx, op, args, nil)
		e.Post(func() {
			if err != nil {
				e.Notify(err.Error())
			} else if done != nil {
				done()
			}
		})
	}()
}

// dismissBot marks a bot's card read; it leaves the feed.
func (p *Page) dismissBot(e *env.Env, it item, line string) {
	if it.botCard == nil {
		return
	}
	p.answered(it, line)
	botsCall(e, wire.OpBotInboxDismiss, wire.IDArgs{ID: it.botCard.ID}, nil)
}

// acceptProposal makes what a bot proposed: a schedule arrives switched
// off, a bot arrives paused.
func (p *Page) acceptProposal(e *env.Env, it item) {
	if it.botCard == nil || it.botCard.Proposal == nil {
		return
	}
	p.answered(it, i18n.Tf("Created: %s", it.title))
	botsCall(e, wire.OpBotProposalAccept, wire.IDArgs{ID: it.botCard.ID}, func() {
		e.Notify(i18n.T("Created. It stays off until you turn it on."))
	})
}

// limitStep rounds a raised limit up to a figure that reads at a glance.
const limitStep = 100_000

// raiseLimit lets a bot that stopped at its monthly limit work again with
// half as much more.
func (p *Page) raiseLimit(e *env.Env, it item) {
	if it.botCard == nil {
		return
	}
	bot, ok := e.Client.Bots().Snapshot().Bot(it.bot)
	if !ok {
		return
	}
	base := max(bot.Budget.MonthTokens, limitStep)
	budget := bot.Budget
	budget.MonthTokens = (base + (base+1)/2 + limitStep - 1) / limitStep * limitStep
	p.answered(it, i18n.Tf("Raised the limit: %s", it.title))
	card := it.botCard.ID
	botsCall(e, wire.OpBotUpdate, wire.BotUpdateArgs{ID: bot.ID, Budget: &budget}, func() {
		botsCall(e, wire.OpBotResume, wire.IDArgs{ID: bot.ID}, func() {
			botsCall(e, wire.OpBotInboxDismiss, wire.IDArgs{ID: card}, nil)
		})
	})
}

// openSource goes where the card came from, with it in view.
func (p *Page) openSource(e *env.Env, it item) {
	session := it.session
	if it.oni != nil {
		session = it.oni.Requester.Session
	}
	switch {
	case it.botCard != nil && it.botCard.Run != "":
		e.NavigateBots(env.BotsPlace{Tab: env.TabRuns, Bot: it.bot, Run: it.botCard.Run})
	case it.bot != "":
		e.NavigateBots(env.BotsPlace{Tab: env.TabBots, Bot: it.bot, View: env.BotOverview})
	case session != "" && e.Snapshot().Sessions[session].ID != "":
		tab := protocol.TabAgent
		if kind, ok := protocol.KindOfSession(session); ok && kind == protocol.KindAsk {
			tab = protocol.TabAsk
		}
		e.Navigate(tab, session)
	case it.oni != nil && e.OpenOni != nil:
		e.OpenOni("activity")
	case it.need != nil && len(it.need.Memories) > 0 && e.OpenMemory != nil:
		e.OpenMemory(env.MemoryPlace{Filter: env.MemorySuggested})
	}
}

// BotWaits says how many cards one bot has waiting on the reader.
func (p *Page) BotWaits(e *env.Env, bot string) int { return len(p.botItems(e, bot)) }

// LayoutBot draws what one bot waits on the reader for, open: the same
// cards the feed shows, answered here or there. It draws nothing when the
// bot waits on nothing.
func (p *Page) LayoutBot(gtx layout.Context, e *env.Env, bot string) layout.Dimensions {
	items := p.botItems(e, bot)
	// an answer's receipt only stands in the feed; here the card simply goes
	kept := p.receipts[:0]
	for _, r := range p.receipts {
		if gtx.Now.Sub(r.at) < 2*receiptLife || !r.set {
			kept = append(kept, r)
		}
	}
	p.receipts = kept
	width := gtx.Constraints.Max.X
	y, gap := 0, gtx.Dp(8)
	for _, it := range items {
		if p.answering(it.key) {
			continue
		}
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(width, 1<<16)}
		call, dims := measure(child, func(gtx layout.Context) layout.Dimensions {
			return p.layoutCard(gtx, e, p.card(it.key), it, p.isOpen(it.key, true), false)
		})
		if y > 0 {
			y += gap
		}
		place(gtx, image.Pt(0, y), call)
		y += dims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// botItems are one bot's questions and unread cards, as the feed orders them.
func (p *Page) botItems(e *env.Env, bot string) []item {
	known, cards := botsKnown(e)
	var items []item
	if p.Oni != nil {
		if oni := p.Oni.Snapshot(); oni.Phase == conn.Ready || oni.Phase == conn.Lost {
			for _, a := range oni.Pending {
				if a.Requester.Bot == bot {
					items = append(items, oniItem(e.Snapshot(), nil, known, a))
				}
			}
		}
	}
	for index := range cards {
		if cards[index].Bot == bot && waitingCard(cards[index]) {
			items = append(items, botCardItem(&cards[index]))
		}
	}
	sortItems(items)
	return items
}
