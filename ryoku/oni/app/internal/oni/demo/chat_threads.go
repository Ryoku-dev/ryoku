package demo

import (
	"fmt"
	"path/filepath"
	"time"

	"ryoku/oni/wire"
)

// The demo's chat family, as the round-5 Chat mockups draw it: a parent
// waiting on a question with two children its harness started, a chat and a
// fork of it, a child with a chat linked into it, and older chats beside them.
const (
	ThreadParent = "agent-20261207-094000-0b01"
	ThreadAudit  = "agent-20261207-095200-0b02"
	ThreadFooter = "agent-20261207-095300-0b03"
	ThreadGraph  = "agent-20261207-090000-0b04"
	ThreadFork   = "agent-20261207-091500-0b05"
	ThreadUpdate = "ask-20261207-095700-0b06"
	ThreadPolish = "agent-20261206-101000-0b07"
)

// claudeModels is the model list a Claude Code chat of the demo offers.
var claudeModels = wire.ChatChoiceData{Current: "anthropic/claude-sonnet-4-5", Options: []wire.ChatChoice{
	{ID: "anthropic/claude-sonnet-4-5", Name: "Sonnet 4.5"}, {ID: "anthropic/claude-opus-4-5", Name: "Opus 4.5"}, {ID: "anthropic/claude-haiku-4-5", Name: "Haiku 4.5"},
}}

// seedThreads adds the family to b; d's lock held, under book.
func (d *Daemon) seedThreads(b *chatBook) {
	now := d.now().UTC()
	at := func(minutes int) time.Time { return now.Add(-time.Duration(minutes) * time.Minute) }
	add := func(info wire.ChatInfo, events func(ch *demoChat, t time.Time)) *demoChat {
		ch := &demoChat{info: info}
		ch.info.Origin = "app"
		b.chats[info.ID] = ch
		if events != nil {
			events(ch, info.Created)
		}
		ch.info.Updated = info.Updated
		return ch
	}
	step := func(t time.Time, seconds int) time.Time { return t.Add(time.Duration(seconds) * time.Second) }
	tool := func(call, title, kind, status, input, output string) wire.ChatToolData {
		return wire.ChatToolData{Call: call, Title: title, Kind: kind, Status: status, Input: input, Output: output}
	}

	add(wire.ChatInfo{
		ID: ThreadParent, Kind: wire.ChatKindAgent, Title: "Set up the pnpm workspace", Harness: "claude", Model: "anthropic/claude-sonnet-4-5",
		Mode: wire.ChatModeAsk, Cwd: workRoot, State: wire.ChatWaiting, Created: at(52), Updated: at(0), Turns: 1, Pending: 1, Alive: true,
		Children: []string{ThreadAudit, ThreadFooter}, LastMessageAt: at(1),
	}, func(ch *demoChat, t time.Time) {
		ch.open, ch.answer = "q1", make(chan string, 1)
		d.emit(b, ch, wire.ChatEvModel, claudeModels, t)
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{Text: "Move the site to a pnpm workspace and keep the account app working."}, t)
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 1}, t)
		d.emit(b, ch, wire.ChatEvText, wire.ChatTextData{Message: "p1", Delta: "I will look at how the two apps are laid out, then move them one at a time so the account app keeps building."}, step(t, 3))
		d.emit(b, ch, wire.ChatEvTool, tool("p-read", "Read package.json and account/package.json", "read", wire.ChatToolDone, "", ""), step(t, 4))
		d.emit(b, ch, wire.ChatEvTool, tool("p-read", "", "", wire.ChatToolDone, "", "{ \"name\": \"site\" }"), step(t, 5))
		d.emit(b, ch, wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeChild, Text: "Claude Code started «Audit billing config»."}, step(t, 600))
		d.emit(b, ch, wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeChild, Text: "Claude Code started «Fix the footer links»."}, step(t, 660))
		d.emit(b, ch, wire.ChatEvPermission, wire.ChatPermissionData{
			Request: "q1", Title: "pnpm-lock.yaml and account/package-lock.json disagree. Which one should the workspace keep?", Kind: "question",
			Options: []wire.ChatPermissionOption{
				{ID: "allow", Label: "Keep pnpm-lock.yaml", Kind: "allow_once"},
				{ID: "always", Label: "Keep package-lock.json", Kind: "allow_once"},
				{ID: "reject", Label: "Regenerate both", Kind: "reject_once"},
			},
		}, at(1))
	})

	started := at(40)
	add(wire.ChatInfo{
		ID: ThreadAudit, Kind: wire.ChatKindAgent, Title: "Audit billing config", Harness: "claude", Model: "anthropic/claude-sonnet-4-5",
		Mode: wire.ChatModeReadOnly, Cwd: filepath.Join(workTreesRoot, "hyperion", "pnpm-ws"), State: wire.ChatWorking, Created: at(40), Updated: at(2), Turns: 2, Alive: true,
		Parent: ThreadParent, Rel: wire.ChatRelChild, ForkTurn: 4, StartedBy: wire.ChatByAgent, TurnStarted: &started, Steps: 2, LastMessageAt: at(2),
		Activity: "Reading account/billing/webhooks.ts",
	}, func(ch *demoChat, t time.Time) {
		d.emit(b, ch, wire.ChatEvModel, claudeModels, t)
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{From: ThreadParent, Text: "Audit the billing config in account/ before the move. List every env var and Stripe webhook route it uses. Change nothing."}, t)
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 1}, t)
		d.emit(b, ch, wire.ChatEvTool, tool("a-read", "Read account/billing, 14 files", "read", wire.ChatToolPending, "", ""), step(t, 2))
		d.emit(b, ch, wire.ChatEvTool, tool("a-read", "", "", wire.ChatToolDone, "", "14 files"), step(t, 2).Add(900*time.Millisecond))
		d.emit(b, ch, wire.ChatEvText, wire.ChatTextData{Message: "a1", Delta: "Six env vars and two webhook routes. The webhook secret is read from STRIPE_WEBHOOK_SECRET in two places, and one of them is the build script."}, step(t, 5))
		d.emit(b, ch, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: 1, Stop: wire.ChatStopEnd}, step(t, 6))
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{Text: "Check the webhook handlers too, the way the commit graph chat read its routes.", Links: []string{ThreadGraph}}, at(3))
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 2}, at(3))
		d.emit(b, ch, wire.ChatEvTool, tool("a-hooks", "Reading account/billing/webhooks.ts", "read", wire.ChatToolRunning, "", "export async function POST(req) {\n  const sig = req.headers.get('stripe-signature')"), now.Add(-4*time.Second))
	})
	add(wire.ChatInfo{
		ID: ThreadFooter, Kind: wire.ChatKindAgent, Title: "Fix the footer links", Harness: "claude", Mode: wire.ChatModeAsk,
		Cwd: filepath.Join(workTreesRoot, "hyperion", "docs-refresh"), State: wire.ChatIdle, Created: at(39), Updated: at(9), Turns: 1,
		Parent: ThreadParent, Rel: wire.ChatRelChild, ForkTurn: 4, StartedBy: wire.ChatByAgent, LastMessageAt: at(9),
	}, func(ch *demoChat, t time.Time) {
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{From: ThreadParent, Text: "Fix the footer links that point at the old docs paths."}, t)
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 1}, t)
		d.emit(b, ch, wire.ChatEvText, wire.ChatTextData{Message: "f1", Delta: "Three links pointed at /docs/v1; they now point at /docs."}, at(9))
		d.emit(b, ch, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: 1, Stop: wire.ChatStopEnd}, at(9))
	})

	add(wire.ChatInfo{
		ID: ThreadUpdate, Kind: wire.ChatKindAsk, Title: "Why did the last update fail?", Harness: "omp", Model: "freeai/qwen-coder",
		Mode: wire.ChatModeAsk, Cwd: filepath.Join(workHome, ".local", "share", "ryoku", "oni", "chats", ThreadUpdate, "work"), State: wire.ChatWaiting,
		Created: at(3), Updated: at(3), Turns: 1, Pending: 1, Alive: true, LastMessageAt: at(3),
	}, func(ch *demoChat, t time.Time) {
		ch.open, ch.answer = "u1", make(chan string, 1)
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{Text: "Why did the last update fail?"}, t)
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 1}, t)
		d.emit(b, ch, wire.ChatEvPermission, wire.ChatPermissionData{Request: "u1", Title: "omp wants to run journalctl -u ryoku-update -n 80", Kind: "execute",
			Input: "journalctl -u ryoku-update -n 80", Options: []wire.ChatPermissionOption{
				{ID: "allow", Label: "Allow once", Kind: "allow_once"}, {ID: "reject", Label: "Reject", Kind: "reject_once"},
			}}, step(t, 2))
	})

	graphStarted := at(20)
	add(wire.ChatInfo{
		ID: ThreadGraph, Kind: wire.ChatKindAgent, Title: "Build the commit graph", Harness: "omp", Model: "freeai/qwen-coder",
		Mode: wire.ChatModeAuto, Cwd: workRoot, State: wire.ChatWorking, Created: at(60), Updated: at(1), Turns: 14, Alive: true,
		TurnStarted: &graphStarted, Steps: 2, Children: []string{ThreadFork}, LastMessageAt: at(1), Activity: "Drawing the lanes",
	}, func(ch *demoChat, t time.Time) {
		d.emit(b, ch, wire.ChatEvUser, wire.ChatUserData{Text: "Build the commit graph for the Work page."}, t)
		d.emit(b, ch, wire.ChatEvTurnStart, wire.ChatTurnStartData{Turn: 1}, t)
		d.emit(b, ch, wire.ChatEvText, wire.ChatTextData{Message: "g1", Delta: "The routes are read from git log --graph and drawn as lanes."}, step(t, 30))
		d.emit(b, ch, wire.ChatEvTurnEnd, wire.ChatTurnEndData{Turn: 1, Stop: wire.ChatStopEnd}, step(t, 40))
	})
	add(wire.ChatInfo{
		ID: ThreadFork, Kind: wire.ChatKindAgent, Title: "Build the commit graph", Harness: "omp", Model: "freeai/qwen-coder",
		Mode: wire.ChatModeAsk, Cwd: workRoot, State: wire.ChatIdle, Created: at(45), Updated: at(20), Turns: 4,
		Parent: ThreadGraph, Rel: wire.ChatRelFork, ForkTurn: 4, ForkMode: wire.ChatForkExact, StartedBy: wire.ChatByPerson, LastMessageAt: at(20),
	}, func(ch *demoChat, t time.Time) {
		d.emit(b, ch, wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeFork, Text: "This chat is an exact copy of «Build the commit graph» up to turn 4."}, t)
	})
	add(wire.ChatInfo{
		ID: ThreadPolish, Kind: wire.ChatKindAgent, Title: "Polish provider cards", Harness: "claude", Mode: wire.ChatModeAsk,
		Cwd: workTunes, State: wire.ChatIdle, Created: now.Add(-26 * time.Hour), Updated: now.Add(-25 * time.Hour), Turns: 3,
		LastMessageAt: now.Add(-25 * time.Hour),
	}, nil)
}

// forkChat copies src up to the turn holding seq (0: its last finished turn)
// into a new chat: exact for a harness that forks its sessions, else a recap.
func (d *Daemon) forkChat(b *chatBook, a wire.ChatForkArgs) (wire.ChatInfo, error) {
	src, err := d.chatOf(b, a.ID)
	if err != nil {
		return wire.ChatInfo{}, err
	}
	if src.info.Temporary {
		return wire.ChatInfo{}, invalid("A temporary chat lives in memory only, so it cannot be forked.")
	}
	end, turn := int64(0), 0
	for _, ev := range src.events {
		if ev.Kind != wire.ChatEvTurnEnd {
			continue
		}
		end, turn = ev.Seq, turn+1
		if a.Seq > 0 && ev.Seq >= a.Seq {
			break
		}
	}
	if end == 0 {
		return wire.ChatInfo{}, invalid("This chat has no finished answer to fork from yet.")
	}
	mode := wire.ChatForkRecap
	if src.info.Harness == "omp" && end == lastTurnEnd(src) && a.Cwd == "" {
		mode = wire.ChatForkExact
	}
	if a.Mode == wire.ChatForkExact && mode != wire.ChatForkExact {
		return wire.ChatInfo{}, wire.NewError(wire.CodeUnsupported, "This harness cannot copy the chat exactly here; fork with a recap.")
	}
	now := d.now().UTC()
	id := fmt.Sprintf("%s-%s-%04x", src.info.Kind, now.Format("20060102-150405"), len(b.chats)+1)
	info := src.info
	info.ID, info.Title, info.State, info.Created, info.Updated = id, cmpOr(a.Title, src.info.Title), wire.ChatIdle, now, now
	info.Parent, info.Rel, info.ForkSeq, info.ForkTurn, info.ForkMode, info.StartedBy = src.info.ID, wire.ChatRelFork, end, turn, mode, wire.ChatByPerson
	info.Children, info.Pending, info.TurnStarted, info.Turns, info.LastSeq, info.Alive = nil, 0, nil, turn, 0, false
	if a.Cwd != "" {
		info.Cwd = a.Cwd
	}
	ch := &demoChat{info: info}
	b.chats[id] = ch
	for _, ev := range src.events {
		if ev.Seq > end {
			break
		}
		d.emit(b, ch, ev.Kind, ev.Data, ev.TS)
	}
	text := fmt.Sprintf("This chat is an exact copy of «%s» up to turn %d.", src.info.Title, turn)
	if mode == wire.ChatForkRecap {
		text = fmt.Sprintf("This chat goes on from «%s» at turn %d, with a summary of the conversation.", src.info.Title, turn)
	}
	d.emit(b, ch, wire.ChatEvNotice, wire.ChatNoticeData{Kind: wire.ChatNoticeFork, Text: text}, now)
	src.info.Children = append(src.info.Children, id)
	d.publishChat(b, wire.EventChatInfo, src.info)
	d.publishChat(b, wire.EventChatInfo, ch.info)
	return ch.info, nil
}

func lastTurnEnd(ch *demoChat) int64 {
	for index := len(ch.events) - 1; index >= 0; index-- {
		if ch.events[index].Kind == wire.ChatEvTurnEnd {
			return ch.events[index].Seq
		}
	}
	return 0
}

func init() {
	quick(wire.OpChatFork, func(c *call) (any, error) {
		a, err := args[wire.ChatForkArgs](c)
		if err != nil {
			return nil, err
		}
		return c.d.forkChat(c.d.book(), a)
	})
}
