package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"ryoku/oni/wire"
)

// A fork copies a chat up to the end of one of its finished turns into a
// new chat. The copy is exact when the harness copies its own session
// (ACP session/fork): only at the source's last finished turn, while no
// turn of the source runs, and only for a harness that offers it. Every
// other fork is a recap: a new harness session, whose first message
// carries a bounded summary of the conversation up to the fork. Either way
// the new chat's transcript starts with the source's events up to the
// fork, numbered afresh, and a notice that says which copy it got.

// Fork copies chat args.ID into a new chat and returns it. An exact fork of
// a source whose harness runs is made by that harness at once; one whose
// harness is stopped is made by the new chat's own harness, which Fork
// starts and waits for, so the result names the copy it got.
func (h *Host) Fork(ctx context.Context, args wire.ChatForkArgs) (wire.ChatInfo, error) {
	mode := cmpOr(args.Mode, wire.ChatForkAuto)
	if mode != wire.ChatForkAuto && mode != wire.ChatForkExact && mode != wire.ChatForkRecap {
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "A fork is auto, exact or recap.")
	}
	src, err := h.get(args.ID)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	src.mu.Lock()
	if src.info.Temporary {
		src.mu.Unlock()
		return wire.ChatInfo{}, wire.NewError(wire.CodeInvalid, "A temporary chat cannot be forked.")
	}
	if err := src.loadLocked(); err != nil {
		src.mu.Unlock()
		return wire.ChatInfo{}, err
	}
	events, st := src.events, src.store
	info := src.info
	busy := src.running || len(src.perms) > 0
	session, client, stale := src.acpSession, src.client, src.fresh || src.forkFrom != ""
	src.mu.Unlock()
	if st != nil && len(events) > 0 && events[0].Seq > 1 {
		if all, err := readEvents(st.dir); err == nil {
			events = append(olderThan(all, events[0].Seq), events...)
		}
	}
	cut, turn, err := forkPoint(events, args.Seq)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	last := lastTurnEnd(events)
	// only a whole session the harness still holds can be copied exactly
	whole := cut == last && !busy && session != "" && !stale
	if mode == wire.ChatForkExact && !whole {
		return wire.ChatInfo{}, wire.NewError(wire.CodeUnsupported, "Oni can copy a chat exactly only at its last finished turn, while it is not working; fork it with a recap instead.")
	}
	exact := whole && mode != wire.ChatForkRecap
	cwd := info.Cwd
	if info.Kind == wire.ChatKindAgent && args.Cwd != "" {
		cwd = args.Cwd
	}
	title := cmpOr(args.Title, "Fork of "+info.Title)
	copied := events[:cut+1]
	if len(copied) > maxMemoryEvents {
		copied = copied[len(copied)-maxMemoryEvents:]
	}
	c, err := h.create(wire.ChatNewArgs{
		Harness: info.Harness, Kind: info.Kind, Cwd: cwd, Mode: info.Mode, Title: title, Origin: "fork",
	}, func(c *chat) {
		c.info.Parent, c.info.Rel, c.info.StartedBy = info.ID, wire.ChatRelFork, wire.ChatByPerson
		c.info.ForkSeq, c.info.ForkTurn = events[cut].Seq, turn
		c.forkTitle = info.Title
		c.wantModel = info.Model
		// a fork of a bot's chat in its work folder stays the bot's
		if cwd == info.Cwd {
			c.info.Bot = info.Bot
		}
		c.seedLocked(copied, turn)
	})
	if err != nil {
		return wire.ChatInfo{}, err
	}
	h.adopt(info.ID, c)
	name := harnessName(info.Harness)
	switch {
	case exact && client != nil:
		// the source's harness holds the session and its latest turn: it
		// makes the copy, which the new chat opens in a harness of its own
		fctx, cancel := context.WithTimeout(ctx, h.o.StartTimeout)
		res, ferr := client.ForkSession(fctx, session, c.workspace)
		if ferr == nil {
			_ = client.CloseSession(fctx, res.SessionID)
		}
		cancel()
		c.mu.Lock()
		if ferr == nil {
			c.acpSession = res.SessionID
		}
		c.settleForkLocked(ferr == nil, name)
		c.mu.Unlock()
		if ferr != nil && mode == wire.ChatForkExact {
			_ = h.Delete(c.info.ID)
			return wire.ChatInfo{}, wire.NewError(wire.CodeUnsupported, name+" could not copy its session; fork the chat with a recap instead.")
		}
	case exact:
		// the new chat's own harness makes the copy as it starts
		c.mu.Lock()
		c.forkFrom = session
		c.saveMetaLocked()
		c.mu.Unlock()
		done := make(chan struct{})
		started := h.spawn(func(ctx context.Context) {
			defer close(done)
			if err := c.ensure(ctx); err != nil {
				c.mu.Lock()
				c.failLocked(err)
				c.mu.Unlock()
			}
		})
		if !started {
			return wire.ChatInfo{}, wire.NewError(wire.CodeUnavailable, "Oni is stopping.")
		}
		select {
		case <-done:
		case <-ctx.Done():
			return c.snapshot(), nil
		}
		if got := c.snapshot(); mode == wire.ChatForkExact && got.ForkMode != wire.ChatForkExact {
			_ = h.Delete(got.ID)
			if got.State == wire.ChatFailed {
				return wire.ChatInfo{}, wire.NewError(wire.CodeUnavailable, got.Error)
			}
			return wire.ChatInfo{}, wire.NewError(wire.CodeUnsupported, name+" could not copy its session; fork the chat with a recap instead.")
		}
		return c.snapshot(), nil
	default:
		c.mu.Lock()
		c.settleForkLocked(false, name)
		c.mu.Unlock()
	}
	h.start(c)
	return c.snapshot(), nil
}

// forkPoint is the index of the turn_end that ends the turn holding event
// seq (0 means the last finished turn) and that turn's number.
func forkPoint(events []wire.ChatEvent, seq int64) (int, int, error) {
	last := lastTurnEnd(events)
	if last < 0 {
		return 0, 0, wire.NewError(wire.CodeInvalid, "This chat has no finished turn to fork from.")
	}
	if seq <= 0 {
		seq = events[last].Seq
	}
	for i, ev := range events {
		if ev.Kind != wire.ChatEvTurnEnd || ev.Seq < seq {
			continue
		}
		var d wire.ChatTurnEndData
		_ = json.Unmarshal(ev.Data, &d)
		return i, d.Turn, nil
	}
	return 0, 0, wire.NewError(wire.CodeInvalid, "That turn has not finished yet; fork from a finished one.")
}

func lastTurnEnd(events []wire.ChatEvent) int {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == wire.ChatEvTurnEnd {
			return i
		}
	}
	return -1
}

// seedLocked starts a new chat's transcript with a copy of another's
// events up to turn: numbered afresh, kept, folded into the summary, and
// not sent to the feeds, which hear of the chat once it is listed. Title
// events stay behind, since the new chat has its own.
func (c *chat) seedLocked(events []wire.ChatEvent, turn int) {
	for _, ev := range events {
		if ev.Kind == wire.ChatEvTitle {
			continue
		}
		c.seq++
		ev.Session, ev.Seq = c.info.ID, c.seq
		c.events = append(c.events, ev)
		if c.store != nil {
			c.store.event(ev)
		}
		switch ev.Kind {
		case wire.ChatEvUser:
			var d wire.ChatUserData
			if json.Unmarshal(ev.Data, &d) == nil {
				c.fold(ev.Kind, d, ev.TS)
			}
		case wire.ChatEvText:
			var d wire.ChatTextData
			if json.Unmarshal(ev.Data, &d) == nil {
				c.fold(ev.Kind, d, ev.TS)
			}
		}
	}
	c.info.LastSeq = c.seq
	c.turn, c.info.Turns = turn, turn
}

// settleForkLocked records which copy a fork got and says so in its
// transcript; a recap is owed with the next message.
func (c *chat) settleForkLocked(exact bool, harnessName string) {
	from := "another chat"
	if c.forkTitle != "" {
		from = "«" + c.forkTitle + "»"
	}
	text := fmt.Sprintf("This chat goes on from %s after turn %d. %s has the whole conversation.", from, c.info.ForkTurn, harnessName)
	c.info.ForkMode = wire.ChatForkExact
	if !exact {
		c.info.ForkMode = wire.ChatForkRecap
		c.fresh = true
		text = fmt.Sprintf("This chat goes on from %s after turn %d. %s gets a summary of the conversation with your next message, not the conversation itself.", from, c.info.ForkTurn, harnessName)
	}
	c.emitLocked(wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeFork, Text: text})
	c.saveMetaLocked()
}

// children are the listed chats whose parent is chat id.
func (h *Host) children(id string) []*chat {
	var out []*chat
	for _, c := range h.list() {
		if c.snapshot().Parent == id {
			out = append(out, c)
		}
	}
	return out
}

// adopt adds child to the Children of chat parent, oldest first.
func (h *Host) adopt(parent string, child *chat) {
	p, err := h.get(parent)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(p.info.Children, child.info.ID) {
		return
	}
	p.info.Children = append(slices.Clone(p.info.Children), child.info.ID)
	p.publishInfoLocked()
}

// disown takes chat id out of the Children of chat parent.
func (h *Host) disown(parent, id string) {
	if parent == "" {
		return
	}
	p, err := h.get(parent)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := slices.Index(p.info.Children, id); i >= 0 {
		p.info.Children = slices.Delete(slices.Clone(p.info.Children), i, i+1)
		if len(p.info.Children) == 0 {
			p.info.Children = nil
		}
		p.publishInfoLocked()
	}
}

// linkFamilies fills each kept chat's Children from its children's
// Parent, oldest first, once Open has read them all.
func (h *Host) linkFamilies() {
	kids := map[string][]*chat{}
	for _, c := range h.chats {
		if p := c.info.Parent; p != "" && h.chats[p] != nil {
			kids[p] = append(kids[p], c)
		}
	}
	for id, list := range kids {
		slices.SortFunc(list, func(a, b *chat) int {
			if c := a.info.Created.Compare(b.info.Created); c != 0 {
				return c
			}
			return cmp.Compare(a.info.ID, b.info.ID)
		})
		p := h.chats[id]
		for _, c := range list {
			p.info.Children = append(p.info.Children, c.info.ID)
		}
		p.published = p.info
	}
}
