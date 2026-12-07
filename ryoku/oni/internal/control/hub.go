package control

import (
	"fmt"
	"slices"
	"sync"

	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// topics are what a subscription may follow.
var topics = []string{
	wire.TopicStatus, wire.TopicApprovals, wire.TopicActivity, wire.TopicUsage,
	wire.TopicHarness, wire.TopicGate, wire.TopicKura,
	wire.TopicHelper, wire.TopicHelperStatus, wire.TopicHelperSpeak,
}

// subQueue is how many changes one subscriber may fall behind by before
// the oldest are dropped; every topic but the timelines is a whole state,
// so a later event replaces what an earlier one said.
const subQueue = 64

type event struct {
	topic string
	data  any
}

type subscriber struct {
	topics map[string]bool
	ch     chan event
}

// hub sends each change to the subscribers that follow its topic.
type hub struct {
	mu   sync.Mutex
	subs map[*subscriber]bool
}

func newHub() *hub { return &hub{subs: map[*subscriber]bool{}} }

func (h *hub) publish(topic string, data any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.topics[topic] {
			continue
		}
		for {
			select {
			case s.ch <- event{topic, data}:
			default:
				select {
				case <-s.ch:
				default:
				}
				continue
			}
			break
		}
	}
}

// wants reports whether anyone follows topic, so costly events are only
// built for someone.
func (h *hub) wants(topic string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.topics[topic] {
			return true
		}
	}
	return false
}

func (h *hub) add(names []string) *subscriber {
	s := &subscriber{topics: map[string]bool{}, ch: make(chan event, subQueue)}
	for _, n := range names {
		s.topics[n] = true
	}
	h.mu.Lock()
	h.subs[s] = true
	h.mu.Unlock()
	return s
}

func (h *hub) remove(s *subscriber) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
}

// subscribe streams the named topics until the client goes away. Each
// topic that is a whole state is sent once at the start, so a client never
// waits for a change to learn where things stand.
func (d *daemon) subscribe(c opmux.Call) (any, error) {
	var args wire.SubscribeArgs
	if err := c.Decode(&args); err != nil {
		return nil, err
	}
	if len(args.Topics) == 0 {
		return nil, wire.NewError(wire.CodeInvalid, "Name at least one topic to follow.")
	}
	for _, t := range args.Topics {
		if !slices.Contains(topics, t) {
			return nil, wire.NewError(wire.CodeInvalid, fmt.Sprintf("%q is not a topic Oni sends.", t))
		}
	}
	s := d.hub.add(args.Topics)
	defer d.hub.remove(s)
	for _, t := range args.Topics {
		if data, ok := d.snapshot(t); ok {
			if err := c.Event(t, data); err != nil {
				return nil, err
			}
		}
	}
	for {
		select {
		case <-c.Context().Done():
			return nil, c.Context().Err()
		case e := <-s.ch:
			if err := c.Event(e.topic, e.data); err != nil {
				return nil, err
			}
		}
	}
}

// snapshot is the current value of a state topic.
func (d *daemon) snapshot(topic string) (any, bool) {
	switch topic {
	case wire.TopicStatus:
		return d.statusNow(), true
	case wire.TopicApprovals:
		return wire.ApprovalsEvent{Pending: d.broker.Pending()}, true
	case wire.TopicKura:
		return d.keeper.known(), true
	case wire.TopicGate:
		return d.gate.Status(), true
	case wire.TopicHelperStatus:
		return d.helper.Status(d.ctx), true
	case wire.TopicHarness:
		if ev, err := harnessEvent(); err == nil {
			return ev, true
		}
	}
	return nil, false
}
