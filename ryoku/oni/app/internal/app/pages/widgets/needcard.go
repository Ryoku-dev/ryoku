package widgets

import (
	"image"
	"sort"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// a detail longer than this unfolds on request
const detailLines = 8

// NeedCards holds the decisions waiting for the user and the answers they gave here
type NeedCards struct {
	Task  string
	Quiet bool // another action on the page owns its one gold plaque
	// Bare says the card stands in a card that already names what asks and
	// says when: no slab of its own, no claim word, no repeated title
	Bare bool
	// HeadWidth is the width in pixels of the line the outer card's head says
	// its title in; a bare card says in full what that line cuts short
	HeadWidth int

	cards   map[string]*needCard
	answers map[string]answer
	// the oldest open need owns the hero card even if another action owns the gold
	urgent string
}

type needCard struct {
	tablet, record kit.Disclosure

	approve, always, deny kit.Plaque
	note                  kit.TextField
	more                  kit.Plaque
	source                kit.Click
	// the whole text is shown
	all bool
	// a suggestion's text is being edited before it is kept
	editing bool
	// the suggestions of a card of several and the ones answered on their own rows
	rows     map[string]*suggestionRow
	answered map[string]bool
}

type answer struct {
	line string
	need Need
}

// NeedKey names a need by the place its suggested memories came from.
func NeedKey(need Need) string {
	if len(need.Memories) > 0 {
		return suggestionKey(need.Memories[0])
	}
	return ""
}

// Shown returns the needs given and the ones answered here, oldest first so an
// answer folds where its card stood. A card whose need went, answered elsewhere
// or expired, goes with whatever was typed into it.
func (c *NeedCards) Shown(needs []Need) []Need {
	shown := make([]Need, 0, len(needs)+len(c.answers))
	listed := make(map[string]bool, len(needs)+len(c.answers))
	for _, need := range needs {
		key := NeedKey(need)
		listed[key] = true
		shown = append(shown, need)
	}
	for key, answered := range c.answers {
		// on a task page only that task's answers fold in; the Inbox keeps them all
		if !listed[key] && (c.Task == "" || answered.need.taskID() == c.Task) {
			listed[key] = true
			shown = append(shown, answered.need)
		}
	}
	for key := range c.cards {
		if !listed[key] {
			delete(c.cards, key)
		}
	}
	sort.SliceStable(shown, func(i, j int) bool { return shown[i].At.Before(shown[j].At) })
	c.urgent = ""
	for _, need := range shown {
		key := NeedKey(need)
		if _, done := c.answers[key]; done {
			continue
		}
		if c.urgent == "" {
			c.urgent = key
		}
	}
	return shown
}

// Open counts the needs still waiting for an answer among the shown ones.
func (c *NeedCards) Open(shown []Need) int {
	count := 0
	for _, need := range shown {
		if _, done := c.answers[NeedKey(need)]; !done {
			count++
		}
	}
	return count
}

func (c *NeedCards) card(key string) *needCard {
	if c.cards == nil {
		c.cards = make(map[string]*needCard)
	}
	card := c.cards[key]
	if card == nil {
		card = new(needCard)
		c.cards[key] = card
	}
	return card
}

// Layout draws one need's card: the decision while it is open, one line of
// record once it was answered here.
func (c *NeedCards) Layout(gtx layout.Context, e *env.Env, need Need) layout.Dimensions {
	th := e.Theme
	key := NeedKey(need)
	card := c.card(key)
	answered, done := c.answers[key]
	card.tablet.Open = !done
	card.record.Open = done
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return card.tablet.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return c.layoutTablet(gtx, e, card, need)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return card.record.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layoutRecord(gtx, th, answered.line)
			})
		}),
	)
}

// a need stands on its pane as a notched slab, its tone in the notch and the claim word; the urgent one is the hero
func (c *NeedCards) layoutTablet(gtx layout.Context, e *env.Env, card *needCard, need Need) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	// inside a card the likely answer is the one filled plaque; elsewhere only the oldest need holds the gold
	gold := c.Bare || NeedKey(need) == c.urgent && !c.Quiet
	tone := palette.Attention
	var children []layout.FlexChild
	children = c.memoryField(gtx, e, snapshot, card, need, gold)
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	var dimensions layout.Dimensions
	if c.Bare {
		dimensions = body(gtx)
	} else if NeedKey(need) == c.urgent {
		dimensions = HeroSlab(gtx, th, tone, body)
	} else {
		dimensions = NotchedSlab(gtx, th, tone, th.Sp.S4, body)
	}
	return dimensions
}

// the claim word in its tone's ink, the notch already marks the corner
func claimRow(th *look.Theme, tone palette.Tone, word, ago string) layout.Widget {
	ink := th.R.Stone(tone)
	if tone == palette.Idle {
		ink = th.R.Fg2
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Label, Color: ink, MaxLines: 1}.Layout(gtx, th.Theme, word)
			}),
			layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, ago)),
		)
	}
}

// where a suggestion came from: suggestions a bot made live with the bots
func (c *NeedCards) layoutWhere(gtx layout.Context, e *env.Env, card *needCard, source protocol.MemorySource) layout.Dimensions {
	th := e.Theme
	if card.source.Clicked(gtx) && e.NavigateBots != nil {
		e.NavigateBots(env.BotsPlace{Tab: env.TabBots})
	}
	title := source.Title
	if title == "" {
		title = i18n.T("Bots")
	}
	return look.Link(gtx, th, &card.source, title)
}

// what the user answered, folded to one line on the slab the card stood on
func layoutRecord(gtx layout.Context, th *look.Theme, line string) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dimensions := layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(look.Icon.Check, 16, th.R.Fg3)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th.Theme, line)
			}),
		)
	})
	call := record.Stop()
	bounds, cut := image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Small)
	kit.SlabSurface(gtx, th.Theme, bounds, cut, th.R.Slab)
	call.Add(gtx.Ops)
	return dimensions
}

// the card folds to one line that records the answer for the rest of the session
func (c *NeedCards) fold(key string, need Need, line string) {
	if c.answers == nil {
		c.answers = make(map[string]answer)
	}
	c.answers[key] = answer{line: line, need: need}
}

func (c *NeedCards) undo(e *env.Env, key string) func(error) {
	return func(err error) {
		if err != nil {
			delete(c.answers, key)
			e.Notify(err.Error())
		}
	}
}
