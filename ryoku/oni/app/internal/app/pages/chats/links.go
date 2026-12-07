package chats

import (
	"io"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"ryoku-i18n"

	"ryoku/oni/app/internal/app/chat"
	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/pages/chatpanel"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// links are the chats linked into each chat's next message, by chat; a new
// chat keeps its own under "". They are only references: onid sends a short
// summary of each with the message, never the transcript.
type links struct {
	by map[string][]string
	// the link that just landed, outlined until the next one or the send
	fresh string
}

func (l *links) of(chatID string) []string { return l.by[chatID] }

// add links other into chatID's next message, or says in words why not.
func (l *links) add(e *env.Env, chatID, other string) {
	l.addIn(e.Snapshot(), chatID, other, e.Notify)
}

func (l *links) addIn(snapshot state.Snapshot, chatID, other string, notify func(string)) {
	if l.by == nil {
		l.by = make(map[string][]string)
	}
	info, ok := snapshot.Sessions[other]
	switch {
	case !ok:
		notify(i18n.T("That chat is gone."))
	case other == chatID:
		notify(i18n.T("This is the chat you are in."))
	case info.Temporary:
		notify(i18n.T("A temporary chat lives in memory only, so it cannot be linked."))
	case slices.Contains(l.by[chatID], other):
		l.fresh = other
	case len(l.by[chatID]) >= protocol.LinksMax:
		notify(i18n.Tf("A message takes at most %d linked chats. Take one out first.", protocol.LinksMax))
	default:
		l.by[chatID] = append(l.by[chatID], other)
		l.fresh = other
	}
}

func (l *links) remove(chatID, other string) {
	l.by[chatID] = slices.DeleteFunc(l.by[chatID], func(id string) bool { return id == other })
	if l.fresh == other {
		l.fresh = ""
	}
}

// take hands the links to a message being sent and clears them.
func (l *links) take(chatID string) []string {
	taken := l.by[chatID]
	delete(l.by, chatID)
	l.fresh = ""
	return taken
}

// move carries the new chat's links to the chat it became.
func (l *links) move(from, to string) {
	if list, ok := l.by[from]; ok {
		if l.by == nil {
			l.by = make(map[string][]string)
		}
		l.by[to] = list
		delete(l.by, from)
	}
}

// chips are the composer's chips for chatID's links.
func (l *links) chips(e *env.Env, snapshot state.Snapshot, chatID string) []chat.LinkChip {
	ids := l.by[chatID]
	chips := make([]chat.LinkChip, 0, len(ids))
	for _, id := range ids {
		info, ok := snapshot.Sessions[id]
		if !ok {
			continue
		}
		chips = append(chips, chat.LinkChip{ID: id, Title: chatTitle(info), Detail: linkDetail(snapshot, info), Fresh: id == l.fresh})
	}
	return chips
}

// linkDetail is the quiet word beside a linked chat: what it waits on, or its size.
func linkDetail(snapshot state.Snapshot, info protocol.SessionInfo) string {
	switch {
	case needsYou(snapshot, info):
		return i18n.T("asks")
	case running(info):
		return i18n.T("working")
	case info.Turns == 1:
		return i18n.T("1 turn")
	}
	return i18n.Tf("%s turns", strconv.Itoa(info.Turns))
}

// mentions are the chats an @ may link into chatID, best match first.
func mentions(e *env.Env, snapshot state.Snapshot, chatID, query string) []chat.Mention {
	var leading, inside []chat.Mention
	for _, id := range snapshot.Order {
		info, ok := snapshot.Sessions[id]
		if !ok || id == chatID || !listed(info) || info.Temporary {
			continue
		}
		title := chatTitle(info)
		mention := chat.Mention{ID: id, Title: title, Detail: rowFacts(e, snapshot, info)}
		name := strings.ToLower(title)
		switch {
		case query == "" || strings.HasPrefix(name, query):
			leading = append(leading, mention)
		case strings.Contains(name, query):
			inside = append(inside, mention)
		}
	}
	return append(leading, inside...)
}

// dropTarget is the composer as a place a dragged chat lands: it lights up
// while a chat travels, and a drop links the chat.
type dropTarget struct {
	tag    struct{}
	active bool
}

// events reads what reached the composer; dropped is the chat a drop carried.
func (d *dropTarget) events(gtx layout.Context) (dropped string, ok bool) {
	for {
		raw, more := gtx.Event(transfer.TargetFilter{Target: &d.tag, Type: chatpanel.ChatMime})
		if !more {
			return dropped, ok
		}
		switch ev := raw.(type) {
		case transfer.InitiateEvent:
			d.active = true
		case transfer.CancelEvent:
			d.active = false
		case transfer.DataEvent:
			d.active = false
			reader := ev.Open()
			data, err := io.ReadAll(io.LimitReader(reader, 256))
			reader.Close()
			if err == nil && len(data) > 0 {
				dropped, ok = string(data), true
			}
		}
	}
}

// area registers the composer's rectangle as the target.
func (d *dropTarget) area(gtx layout.Context, size layout.Dimensions) {
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.tag)
	area.Pop()
	pass.Pop()
}
