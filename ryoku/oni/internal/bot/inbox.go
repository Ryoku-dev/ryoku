package bot

import (
	"slices"

	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// cardsKeep bounds the Inbox cards kept; the oldest read ones go first.
const cardsKeep = 500

func (b *Bots) cards() []wire.BotCard {
	var list []wire.BotCard
	if err := settings.ReadFile(b.file("", fileInbox), &list); err != nil || list == nil {
		return []wire.BotCard{}
	}
	return list
}

func (b *Bots) saveCards(list []wire.BotCard) {
	if len(list) > cardsKeep {
		slices.SortStableFunc(list, func(x, y wire.BotCard) int {
			switch {
			case x.Read == y.Read:
				return 0
			case x.Read:
				return -1
			}
			return 1
		})
		list = list[len(list)-cardsKeep:]
	}
	if err := settings.WriteFile(b.file("", fileInbox), list); err != nil {
		b.logf("could not save the Inbox cards: %v", err)
	}
}

// card adds one card; the caller holds b.mu.
func (b *Bots) cardLocked(c wire.BotCard) wire.BotCard {
	c.ID = "c-" + randomHex(6)
	c.Time = b.now().UTC()
	c.Title = oneLine(redact.Text(c.Title), 200)
	c.Body = redact.Text(c.Body)
	if len(c.Body) > 32<<10 {
		c.Body = c.Body[:32<<10]
	}
	if c.Name == "" {
		if rec, err := b.load(c.Bot); err == nil {
			c.Name = rec.Name
		}
	}
	b.saveCards(append(b.cards(), c))
	return c
}

// Inbox is every card, newest first.
func (b *Bots) Inbox() wire.BotInboxResult {
	list := b.cards()
	slices.Reverse(list)
	return wire.BotInboxResult{Cards: list}
}

func (b *Bots) unread() int {
	n := 0
	for _, c := range b.cards() {
		if !c.Read {
			n++
		}
	}
	return n
}

// Dismiss marks card id read.
func (b *Bots) Dismiss(id string) error {
	b.mu.Lock()
	list := b.cards()
	i := slices.IndexFunc(list, func(c wire.BotCard) bool { return c.ID == id })
	if i < 0 {
		b.mu.Unlock()
		return wire.NewError(wire.CodeNotFound, "There is no such card.")
	}
	list[i].Read = true
	b.saveCards(list)
	bot := list[i].Bot
	b.mu.Unlock()
	b.changed(bot)
	return nil
}

// Accept makes what proposal card id proposes, as the person: a schedule
// arrives switched off, a bot paused with nothing granted.
func (b *Bots) Accept(id string) (wire.BotCard, error) {
	b.mu.Lock()
	list := b.cards()
	i := slices.IndexFunc(list, func(c wire.BotCard) bool { return c.ID == id })
	if i < 0 || list[i].Kind != wire.BotCardProposal || list[i].Proposal == nil {
		b.mu.Unlock()
		return wire.BotCard{}, wire.NewError(wire.CodeNotFound, "There is no such proposal.")
	}
	card := list[i]
	b.mu.Unlock()
	if card.Proposal.Accepted != "" {
		return card, wire.NewError(wire.CodeBusy, "That proposal was already accepted.")
	}
	var made string
	switch card.Proposal.Kind {
	case "schedule":
		s := *card.Proposal.Schedule
		s.Enabled = false
		got, err := b.PutSchedule(card.Bot, s, true)
		if err != nil {
			return card, err
		}
		made = got.ID
	case "bot":
		args := *card.Proposal.Bot
		rec, err := b.Create(args)
		if err != nil {
			return card, err
		}
		if _, err := b.SetPaused(rec.ID, true); err != nil {
			return card, err
		}
		made = rec.ID
	}
	b.mu.Lock()
	list = b.cards()
	if i = slices.IndexFunc(list, func(c wire.BotCard) bool { return c.ID == id }); i >= 0 {
		list[i].Proposal.Accepted = made
		list[i].Read = true
		card = list[i]
		b.saveCards(list)
	}
	b.mu.Unlock()
	b.changed(card.Bot)
	return card, nil
}
