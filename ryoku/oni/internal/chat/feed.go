package chat

import (
	"context"
	"sync"

	"ryoku/oni/wire"
)

// feedQueue is how many events one feed may fall behind by. A feed that
// falls further drops what it holds and tells its client which chats lost
// events (chat.gap); the client attaches again from its last sequence
// number, which onid serves from the transcript. Nothing is silently
// skipped: text deltas are not whole states.
const feedQueue = 1024

type feedItem struct {
	session string
	event   string
	data    any
}

// feed is one chat.feed stream.
type feed struct {
	filter map[string]bool
	signal chan struct{}

	mu    sync.Mutex
	items []feedItem
	gaps  []string
}

func newFeed(sessions []string) *feed {
	f := &feed{signal: make(chan struct{}, 1)}
	if len(sessions) > 0 {
		f.filter = map[string]bool{}
		for _, s := range sessions {
			f.filter[s] = true
		}
	}
	return f
}

func (f *feed) wants(session string) bool { return f.filter == nil || f.filter[session] }

func (f *feed) push(it feedItem) {
	f.mu.Lock()
	if len(f.items) >= feedQueue {
		seen := map[string]bool{}
		for _, g := range f.gaps {
			seen[g] = true
		}
		for _, old := range f.items {
			if !seen[old.session] {
				seen[old.session] = true
				f.gaps = append(f.gaps, old.session)
			}
		}
		f.items = f.items[:0]
	}
	f.items = append(f.items, it)
	f.mu.Unlock()
	select {
	case f.signal <- struct{}{}:
	default:
	}
}

func (f *feed) take() ([]feedItem, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items, gaps := f.items, f.gaps
	f.items, f.gaps = nil, nil
	return items, gaps
}

// publish sends one change of chat session to every feed that follows it.
func (h *Host) publish(session, event string, data any) {
	h.mu.Lock()
	feeds := make([]*feed, 0, len(h.feeds))
	for f := range h.feeds {
		if f.wants(session) {
			feeds = append(feeds, f)
		}
	}
	h.mu.Unlock()
	for _, f := range feeds {
		f.push(feedItem{session: session, event: event, data: data})
	}
}

// Feed streams changes to the chats named in sessions (every chat when
// none) through send until ctx ends or send fails. A gap is sent before
// the events that follow it.
func (h *Host) Feed(ctx context.Context, sessions []string, send func(event string, data any) error) error {
	f := newFeed(sessions)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return wire.NewError(wire.CodeUnavailable, "Oni is stopping.")
	}
	h.feeds[f] = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.feeds, f)
		h.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-h.ctx.Done():
			return wire.NewError(wire.CodeUnavailable, "Oni is stopping.")
		case <-f.signal:
		}
		items, gaps := f.take()
		for _, g := range gaps {
			if err := send(wire.EventChatGap, wire.ChatGap{Session: g}); err != nil {
				return err
			}
		}
		for _, it := range items {
			if err := send(it.event, it.data); err != nil {
				return err
			}
		}
	}
}
