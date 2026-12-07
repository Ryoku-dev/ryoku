package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/wire"
)

// The demo's chats play onid's chat.* ops with the preview's scripted turn:
// a thought, a command that asks first, its output and an answer, so
// "ryoni-app --demo" runs Ask and Agents over the real transport. Their
// state lives beside the Daemon, one book per daemon, under its lock.

// SeededChat is the Ask chat the demo starts with: its last turn waits on
// a permission, as a still of a live chat shows it.
const SeededChat = "ask-20261202-142200-0a1f"

type chatBook struct {
	chats map[string]*demoChat
	feeds map[*chatFeed]bool
}

type demoChat struct {
	info   wire.ChatInfo
	events []wire.ChatEvent
	// open names the permission request the running turn waits on, and
	// answer receives its option
	open   string
	answer chan string
	cancel context.CancelFunc
}

type chatFeed struct {
	signal chan struct{}
	items  []chatFeedItem
}

type chatFeedItem struct {
	event string
	data  any
}

var books = struct {
	sync.Mutex
	of map[*Daemon]*chatBook
}{of: map[*Daemon]*chatBook{}}

// book is d's chats, seeded on first use; call it with d's lock held.
func (d *Daemon) book() *chatBook {
	books.Lock()
	defer books.Unlock()
	b := books.of[d]
	if b == nil {
		b = &chatBook{chats: map[string]*demoChat{}, feeds: map[*chatFeed]bool{}}
		books.of[d] = b
		d.seedChats(b)
	}
	return b
}

func (d *Daemon) seedChats(b *chatBook) {
	at := d.now().Add(-8 * time.Minute).UTC()
	ch := &demoChat{info: wire.ChatInfo{
		ID: SeededChat, Kind: wire.ChatKindAsk, Title: "What is using my disk?", Harness: "omp", Model: "freeai/qwen-coder",
		Mode: wire.ChatModeAsk, Origin: "app", State: wire.ChatWaiting, Created: at, Updated: at.Add(40 * time.Second),
		Turns: 1, Pending: 1, Alive: true, Activity: "Read disk usage", TurnStarted: &at, Steps: 2, LastMessageAt: at,
	}}
	ch.info.Cwd = "/home/you/.local/share/ryoku/oni/chats/" + SeededChat + "/work"
	for i, step := range turnScript(1, "What is using my disk?", "r1") {
		if step.kind == wire.ChatEvPermission {
			ch.open = "r1"
			ch.answer = make(chan string, 1)
			d.emit(b, ch, step.kind, step.data, at.Add(time.Duration(i)*time.Second))
			break
		}
		d.emit(b, ch, step.kind, step.data, at.Add(time.Duration(i)*time.Second))
	}
	b.chats[ch.info.ID] = ch
	d.seedThreads(b)
}

// chatStep is one event of the scripted turn and the paces before it.
type chatStep struct {
	paces int
	kind  string
	data  any
}

// turnScript is the preview's disk turn as a harness chat plays it.
func turnScript(turn int, text, request string) []chatStep {
	id := func(name string) string { return fmt.Sprintf("%s-%d", name, turn) }
	usage, folders := id("usage"), id("folders")
	steps := []chatStep{
		{0, wire.ChatEvUser, wire.ChatUserData{Text: text}},
		{0, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: turn}},
		{1, wire.ChatEvThought, wire.ChatTextData{Message: id("thought"), Delta: "Reading how the disk is used before answering."}},
		{1, wire.ChatEvPlan, wire.ChatPlanData{Entries: []wire.ChatPlanEntry{
			{Content: "Read disk usage", Status: "in_progress"}, {Content: "Find the largest folders", Status: "pending"},
		}}},
		{1, wire.ChatEvTool, wire.ChatToolData{Call: usage, Title: "Read disk usage", Kind: "execute", Status: wire.ChatToolDone, Input: "df -h /",
			Output: "/dev/nvme0n1p2  476G  412G   40G  92% /"}},
		{1, wire.ChatEvTool, wire.ChatToolData{Call: folders, Title: "Find the largest folders", Kind: "execute", Status: wire.ChatToolPending, Input: "du -sh ~/.cache/*"}},
		{0, wire.ChatEvPermission, wire.ChatPermissionData{Request: request, Call: folders, Title: "omp wants to run du -sh ~/.cache/*", Kind: "execute", Input: "du -sh ~/.cache/*",
			Options: []wire.ChatPermissionOption{
				{ID: "allow", Label: "Allow once", Kind: "allow_once"},
				{ID: "always", Label: "Always allow", Kind: "allow_always"},
				{ID: "reject", Label: "Reject", Kind: "reject_once"},
			}}},
	}
	return steps
}

// afterAnswer is the rest of the turn once its question was answered.
func afterAnswer(turn int, allowed bool) []chatStep {
	id := func(name string) string { return fmt.Sprintf("%s-%d", name, turn) }
	folders, message := id("folders"), id("answer")
	if !allowed {
		return []chatStep{
			{0, wire.ChatEvTool, wire.ChatToolData{Call: folders, Status: wire.ChatToolFailed, Output: "Not run: you said no."}},
			{1, wire.ChatEvText, wire.ChatTextData{Message: message, Delta: "Your disk is 92% full. I did not look further, as you asked."}},
			{0, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: turn, Stop: wire.ChatStopEnd}},
		}
	}
	steps := []chatStep{
		{1, wire.ChatEvTool, wire.ChatToolData{Call: folders, Status: wire.ChatToolDone, Output: "38G  ~/.cache/go-build\n21G  ~/.cache/yay\n9G   ~/.cache/ryoku"}},
		{0, wire.ChatEvPlan, wire.ChatPlanData{Entries: []wire.ChatPlanEntry{
			{Content: "Read disk usage", Status: "completed"}, {Content: "Find the largest folders", Status: "completed"},
		}}},
	}
	answer := "Your disk is **92% full**, and most of what can go is cache.\n\n" +
		"1. The Go build cache holds 38 GB. `go clean -cache` empties it.\n" +
		"2. Package build folders hold 21 GB.\n\nNothing here needs you to delete your own files."
	for _, piece := range strings.SplitAfter(answer, " ") {
		steps = append(steps, chatStep{0, wire.ChatEvText, wire.ChatTextData{Message: message, Delta: piece}})
	}
	return append(steps, chatStep{1, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: turn, Stop: wire.ChatStopEnd, Usage: &wire.ChatTokenUsage{Input: 1840, Output: 96}}})
}

// emit appends one event to ch and sends it to every feed; d's lock held.
func (d *Daemon) emit(b *chatBook, ch *demoChat, kind string, data any, at time.Time) {
	raw, _ := json.Marshal(data)
	ev := wire.ChatEvent{Session: ch.info.ID, Seq: int64(len(ch.events) + 1), TS: at, Kind: kind, Data: raw}
	ch.events = append(ch.events, ev)
	ch.info.LastSeq = ev.Seq
	ch.info.Updated = at
	switch kind {
	case wire.ChatEvText:
		var t wire.ChatTextData
		_ = json.Unmarshal(raw, &t)
		// the latest visible text, as onid keeps it: at most 140 runes
		preview := []rune(ch.info.Preview + t.Delta)
		ch.info.Preview = strings.TrimLeft(string(preview[max(0, len(preview)-140):]), " \n")
		ch.info.LastMessageAt = at
	case wire.ChatEvTool:
		ch.info.Steps++
	}
	d.publishChat(b, wire.EventChatEvent, ev)
}

func (d *Daemon) publishChat(b *chatBook, event string, data any) {
	for f := range b.feeds {
		f.items = append(f.items, chatFeedItem{event: event, data: data})
		select {
		case f.signal <- struct{}{}:
		default:
		}
	}
}

func (d *Daemon) setChatState(b *chatBook, ch *demoChat, state string) {
	ch.info.State, ch.info.Alive = state, state != wire.ChatStopped
	ch.info.Pending = 0
	if state == wire.ChatWaiting {
		ch.info.Pending = 1
	}
	if state == wire.ChatIdle {
		ch.info.TurnStarted = nil
	}
	d.publishChat(b, wire.EventChatInfo, ch.info)
}

func (d *Daemon) chatOf(b *chatBook, id string) (*demoChat, error) {
	ch := b.chats[id]
	if ch == nil {
		return nil, notFound("No chat %s.", id)
	}
	return ch, nil
}

// play runs the rest of a turn from steps, pacing it, then waits on its
// question and plays the end the answer picks.
func (d *Daemon) play(ctx context.Context, b *chatBook, ch *demoChat, turn int, steps []chatStep) {
	pause := func(n int) bool {
		if d.options.Pace <= 0 || n == 0 {
			return ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d.options.Pace * time.Duration(n)):
			return true
		}
	}
	for _, step := range steps {
		if !pause(step.paces) {
			d.endCancelled(b, ch, turn)
			return
		}
		d.mu.Lock()
		d.emit(b, ch, step.kind, step.data, d.now().UTC())
		if step.kind == wire.ChatEvPermission {
			ch.open = step.data.(wire.ChatPermissionData).Request
			d.setChatState(b, ch, wire.ChatWaiting)
		}
		if step.kind == wire.ChatEvTurnEnd {
			ch.cancel = nil
			d.setChatState(b, ch, wire.ChatIdle)
		}
		answer := ch.answer
		d.mu.Unlock()
		if step.kind == wire.ChatEvPermission {
			var option string
			select {
			case <-ctx.Done():
				d.endCancelled(b, ch, turn)
				return
			case option = <-answer:
			}
			d.play(ctx, b, ch, turn, afterAnswer(turn, option == "allow" || option == "always"))
			return
		}
	}
}

func (d *Daemon) endCancelled(b *chatBook, ch *demoChat, turn int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if ch.open != "" {
		d.emit(b, ch, wire.ChatEvPermissionResolved, wire.ChatPermissionResolvedData{Request: ch.open, Outcome: wire.ChatOutcomeCancelled, By: wire.ChatByUser}, d.now().UTC())
		ch.open = ""
	}
	d.emit(b, ch, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: turn, Stop: wire.ChatStopCancelled}, d.now().UTC())
	ch.cancel = nil
	d.setChatState(b, ch, wire.ChatIdle)
}

func init() {
	quick(wire.OpChatNew, func(c *call) (any, error) {
		a, err := args[wire.ChatNewArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		kind := cmpOr(a.Kind, wire.ChatKindAsk)
		harness := cmpOr(a.Harness, c.d.selected)
		if !slices.ContainsFunc(c.d.harnessCopy(), func(h wire.Harness) bool { return h.ID == harness && h.AcpReady }) {
			return nil, invalid("%s cannot hold a chat here.", harness)
		}
		if kind == wire.ChatKindAgent && !strings.HasPrefix(a.Cwd, "/") {
			return nil, invalid("An agent chat needs the full path of the folder it works in.")
		}
		now := c.d.now().UTC()
		id := fmt.Sprintf("%s-%s-%04x", kind, now.Format("20060102-150405"), len(b.chats)+1)
		ch := &demoChat{info: wire.ChatInfo{
			ID: id, Kind: kind, Title: cmpOr(a.Title, "New chat"), Harness: harness, Model: a.Model, Mode: cmpOr(a.Mode, wire.ChatModeAsk),
			Cwd: a.Cwd, Origin: cmpOr(a.Origin, "app"), State: wire.ChatIdle, Created: now, Updated: now, Temporary: a.Temporary,
		}}
		b.chats[id] = ch
		c.d.emit(b, ch, wire.ChatEvMode, wire.ChatChoiceData{Current: ch.info.Mode, Options: []wire.ChatChoice{
			{ID: wire.ChatModeReadOnly, Name: "Read only"}, {ID: wire.ChatModeAsk, Name: "Ask"}, {ID: wire.ChatModeAuto, Name: "Auto"},
		}}, now)
		c.d.emit(b, ch, wire.ChatEvModel, wire.ChatChoiceData{Current: cmpOr(a.Model, "freeai/qwen-coder"), Options: []wire.ChatChoice{
			{ID: "freeai/qwen-coder", Name: "Qwen 3.6 Coder"}, {ID: "freeai/qwen7b", Name: "Qwen 3.6"},
		}}, now)
		c.d.publishChat(b, wire.EventChatInfo, ch.info)
		return ch.info, nil
	})
	quick(wire.OpChatList, func(c *call) (any, error) {
		a, err := args[wire.ChatListArgs](c)
		if err != nil {
			return nil, err
		}
		out := wire.ChatListResult{Sessions: []wire.ChatInfo{}}
		for _, ch := range c.d.book().chats {
			if (a.Kind == "" || a.Kind == ch.info.Kind) && (a.Before == 0 || ch.info.Updated.UnixMilli() < a.Before) {
				out.Sessions = append(out.Sessions, ch.info)
			}
		}
		slices.SortFunc(out.Sessions, func(x, y wire.ChatInfo) int { return y.Updated.Compare(x.Updated) })
		if a.Limit > 0 && len(out.Sessions) > a.Limit {
			out.Sessions = out.Sessions[:a.Limit]
		}
		return out, nil
	})
	quick(wire.OpChatAttach, func(c *call) (any, error) {
		a, err := args[wire.ChatAttachArgs](c)
		if err != nil {
			return nil, err
		}
		ch, err := c.d.chatOf(c.d.book(), a.ID)
		if err != nil {
			return nil, err
		}
		out := wire.ChatAttachResult{Info: ch.info, Events: []wire.ChatEvent{}}
		for _, ev := range ch.events {
			if ev.Seq > a.Since {
				out.Events = append(out.Events, ev)
			}
		}
		return out, nil
	})
	slow(wire.OpChatFeed, func(c *call) (any, error) {
		f := &chatFeed{signal: make(chan struct{}, 1)}
		var b *chatBook
		c.d.locked(func() {
			b = c.d.book()
			b.feeds[f] = true
		})
		defer c.d.locked(func() { delete(b.feeds, f) })
		for {
			select {
			case <-c.ctx.Done():
				return nil, nil
			case <-f.signal:
			}
			var items []chatFeedItem
			c.d.locked(func() { items, f.items = f.items, nil })
			for _, it := range items {
				c.event(it.event, it.data)
			}
		}
	})
	quick(wire.OpChatPrompt, func(c *call) (any, error) {
		a, err := args[wire.ChatPromptArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		ch, err := c.d.chatOf(b, a.ID)
		if err != nil {
			return nil, err
		}
		if ch.cancel != nil {
			return nil, wire.NewError(wire.CodeBusy, "This chat is still working on the last message; wait for it or cancel it.")
		}
		ch.info.Turns++
		turn := ch.info.Turns
		if ch.info.Title == "New chat" {
			ch.info.Title = firstWords(a.Text, 6)
		}
		now := c.d.now().UTC()
		ch.info.TurnStarted = &now
		ctx, cancel := context.WithCancel(c.d.ctx)
		ch.cancel, ch.answer = cancel, make(chan string, 1)
		c.d.setChatState(b, ch, wire.ChatWorking)
		go c.d.play(ctx, b, ch, turn, turnScript(turn, a.Text, fmt.Sprintf("r%d", turn)))
		return wire.ChatPromptResult{Turn: turn}, nil
	})
	quick(wire.OpChatPermission, func(c *call) (any, error) {
		a, err := args[wire.ChatPermissionArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		ch, err := c.d.chatOf(b, a.ID)
		if err != nil {
			return nil, err
		}
		if ch.open == "" || ch.open != a.Request {
			return nil, notFound("That question is no longer waiting for an answer.")
		}
		if a.Option != "allow" && a.Option != "always" && a.Option != "reject" {
			return nil, invalid("That answer is not one this question offers.")
		}
		c.d.emit(b, ch, wire.ChatEvPermissionResolved, wire.ChatPermissionResolvedData{Request: a.Request, Option: a.Option, Outcome: wire.ChatOutcomeSelected, By: wire.ChatByUser}, c.d.now().UTC())
		ch.open = ""
		c.d.setChatState(b, ch, wire.ChatWorking)
		if ch.cancel == nil {
			// the seeded turn was not started by this daemon: play its end now
			ctx, cancel := context.WithCancel(c.d.ctx)
			ch.cancel = cancel
			go c.d.play(ctx, b, ch, ch.info.Turns, afterAnswer(ch.info.Turns, a.Option != "reject"))
			return wire.Empty{}, nil
		}
		ch.answer <- a.Option
		return wire.Empty{}, nil
	})
	quick(wire.OpChatCancel, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		ch, err := c.d.chatOf(b, a.ID)
		if err != nil {
			return nil, err
		}
		if ch.cancel != nil {
			ch.cancel()
		} else if ch.open != "" {
			turn := ch.info.Turns
			go c.d.endCancelled(b, ch, turn)
		}
		return ch.info, nil
	})
	quick(wire.OpChatStop, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		ch, err := c.d.chatOf(b, a.ID)
		if err != nil {
			return nil, err
		}
		if ch.cancel != nil {
			ch.cancel()
		}
		c.d.setChatState(b, ch, wire.ChatStopped)
		return ch.info, nil
	})
	quick(wire.OpChatDelete, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		ch, err := c.d.chatOf(b, a.ID)
		if err != nil {
			return nil, err
		}
		if ch.cancel != nil {
			ch.cancel()
		}
		delete(b.chats, a.ID)
		c.d.publishChat(b, wire.EventChatRemoved, wire.ChatRemoved{ID: a.ID})
		return wire.Empty{}, nil
	})
	quick(wire.OpChatRename, func(c *call) (any, error) {
		a, err := args[wire.ChatRenameArgs](c)
		if err != nil {
			return nil, err
		}
		return c.d.changeChat(a.ID, func(ch *demoChat) error {
			if strings.TrimSpace(a.Title) == "" {
				return invalid("Give the chat a title.")
			}
			ch.info.Title = strings.TrimSpace(a.Title)
			return nil
		})
	})
	quick(wire.OpChatRead, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		return c.d.changeChat(a.ID, func(ch *demoChat) error { ch.info.Unread = false; return nil })
	})
	quick(wire.OpChatSetMode, func(c *call) (any, error) {
		a, err := args[wire.ChatSetModeArgs](c)
		if err != nil {
			return nil, err
		}
		if a.Mode != wire.ChatModeReadOnly && a.Mode != wire.ChatModeAsk && a.Mode != wire.ChatModeAuto {
			return nil, invalid("A chat's mode is read-only, ask or auto.")
		}
		return c.d.changeChat(a.ID, func(ch *demoChat) error { ch.info.Mode = a.Mode; return nil })
	})
	quick(wire.OpChatSetModel, func(c *call) (any, error) {
		a, err := args[wire.ChatSetModelArgs](c)
		if err != nil {
			return nil, err
		}
		b := c.d.book()
		info, err := c.d.changeChat(a.ID, func(ch *demoChat) error { ch.info.Model = a.Model; return nil })
		if err == nil {
			c.d.emit(b, b.chats[a.ID], wire.ChatEvModel, wire.ChatChoiceData{Current: a.Model, Options: []wire.ChatChoice{
				{ID: "freeai/qwen-coder", Name: "Qwen 3.6 Coder"}, {ID: "freeai/qwen7b", Name: "Qwen 3.6"},
			}}, c.d.now().UTC())
		}
		return info, err
	})
	quick(wire.OpChatSetOption, func(c *call) (any, error) {
		a, err := args[wire.ChatSetOptionArgs](c)
		if err != nil {
			return nil, err
		}
		if _, err := c.d.chatOf(c.d.book(), a.ID); err != nil {
			return nil, err
		}
		return nil, invalid("%s offers no option %q.", "This harness", a.Option)
	})
}

// changeChat edits one chat and tells the feeds; d's lock held.
func (d *Daemon) changeChat(id string, edit func(*demoChat) error) (wire.ChatInfo, error) {
	b := d.book()
	ch, err := d.chatOf(b, id)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	if err := edit(ch); err != nil {
		return wire.ChatInfo{}, err
	}
	d.publishChat(b, wire.EventChatInfo, ch.info)
	return ch.info, nil
}

func cmpOr(s, fallback string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return fallback
}

func firstWords(text string, n int) string {
	words := strings.Fields(text)
	if len(words) > n {
		words = words[:n]
	}
	return strings.Join(words, " ")
}
