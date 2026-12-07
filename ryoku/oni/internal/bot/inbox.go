package bot

import (
	"slices"
	"strings"
	"time"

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

// history is bot id's memory changes, newest first.
func (b *Bots) history(id string) []wire.BotMemoryLog {
	var list []wire.BotMemoryLog
	if err := settings.ReadFile(b.file(id, fileHistory), &list); err != nil || list == nil {
		return []wire.BotMemoryLog{}
	}
	slices.Reverse(list)
	return list
}

// logMemory records one memory change; the caller holds b.mu.
func (b *Bots) logMemory(id string, e wire.BotMemoryLog) {
	var list []wire.BotMemoryLog
	_ = settings.ReadFile(b.file(id, fileHistory), &list)
	e.Time = b.now().UTC()
	list = append(list, e)
	if len(list) > historyKeep {
		list = list[len(list)-historyKeep:]
	}
	if err := settings.WriteFile(b.file(id, fileHistory), list); err != nil {
		b.logf("could not save the memory history of %s: %v", id, err)
	}
}

// remember puts one dated fact at the top of bot id's memory. A fact that
// looks like it holds a secret is refused: memory never keeps one.
func (b *Bots) remember(id, run, fact string) error {
	fact = strings.Join(strings.Fields(fact), " ")
	if fact == "" {
		return invalid("Say the fact to remember.")
	}
	if len([]rune(fact)) > factRunes {
		return invalid("A fact is one line of at most 500 characters; longer notes go in memory/<topic>.md.")
	}
	if redact.Text(fact) != fact {
		return wire.NewError(wire.CodeDenied, "That looks like it holds a secret, and memory never keeps one.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	mem := readText(b.file(id, fileMemory))
	line := "- " + b.now().Format("2006-01-02") + " " + fact
	next := line + "\n" + mem
	if len(next) > memoryBytes {
		return wire.NewError(wire.CodeTooLarge, "MEMORY.md is full; forget an old fact first.")
	}
	if err := writeText(b.file(id, fileMemory), next); err != nil {
		return err
	}
	b.logMemory(id, wire.BotMemoryLog{Kind: "added", Line: fact, Run: run})
	return nil
}

// forget removes the fact whose words are words: the line that is exactly
// them (after its date) or the only line that holds them.
func (b *Bots) forget(id, run, words string) error {
	words = strings.Join(strings.Fields(words), " ")
	if words == "" {
		return invalid("Say the words of the fact to forget.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := strings.Split(readText(b.file(id, fileMemory)), "\n")
	exact, holds := -1, []int{}
	for i, l := range lines {
		text := factText(l)
		if text == "" {
			continue
		}
		if text == words {
			exact = i
			break
		}
		if strings.Contains(text, words) {
			holds = append(holds, i)
		}
	}
	at := exact
	if at < 0 {
		switch len(holds) {
		case 0:
			return wire.NewError(wire.CodeNotFound, "No fact in memory holds those words.")
		case 1:
			at = holds[0]
		default:
			return invalid("More than one fact holds those words; give the whole fact.")
		}
	}
	gone := factText(lines[at])
	lines = slices.Delete(lines, at, at+1)
	if err := writeText(b.file(id, fileMemory), strings.Join(lines, "\n")); err != nil {
		return err
	}
	b.logMemory(id, wire.BotMemoryLog{Kind: "forgot", Line: gone, Run: run})
	return nil
}

// factText is a memory line without its list mark and date.
func factText(line string) string {
	t := strings.TrimSpace(line)
	t = strings.TrimSpace(strings.TrimPrefix(t, "- "))
	if len(t) >= 11 && t[4] == '-' && t[7] == '-' && t[10] == ' ' {
		if _, err := time.Parse("2006-01-02", t[:10]); err == nil {
			t = strings.TrimSpace(t[11:])
		}
	}
	return t
}
