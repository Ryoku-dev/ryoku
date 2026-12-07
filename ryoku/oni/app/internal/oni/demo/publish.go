package demo

import (
	"encoding/json"

	"ryoku/oni/wire"
)

// subscriber is one running subscribe request.
type subscriber struct {
	topics map[string]bool
	events chan topicEvent
}

type topicEvent struct {
	topic string
	data  json.RawMessage
}

// publish hands the current value of each topic to every subscriber that
// follows it. Call it with the lock held, after the change.
func (d *Daemon) publish(topics ...string) {
	for _, topic := range topics {
		var value any
		switch topic {
		case wire.TopicStatus:
			value = d.status()
		case wire.TopicApprovals:
			value = wire.ApprovalsEvent{Pending: d.pendingCopy()}
		case wire.TopicHarness:
			value = wire.HarnessEvent{Harnesses: d.harnessCopy(), Selected: d.selected}
		case wire.TopicGate:
			value = d.gateStatus()
		case wire.TopicKura:
			value = d.kuraPublic()
		default:
			continue
		}
		d.send(topic, value)
	}
}

// send hands one value to the subscribers of topic. A subscriber that has
// stopped reading loses the event rather than stalling the daemon.
func (d *Daemon) send(topic string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	for sub := range d.subs {
		if !sub.topics[topic] {
			continue
		}
		select {
		case sub.events <- topicEvent{topic: topic, data: data}:
		default:
		}
	}
}

func init() {
	slow(wire.OpSubscribe, func(c *call) (any, error) {
		a, err := args[wire.SubscribeArgs](c)
		if err != nil {
			return nil, err
		}
		known := map[string]bool{
			wire.TopicStatus: true, wire.TopicApprovals: true, wire.TopicActivity: true, wire.TopicUsage: true,
			wire.TopicHarness: true, wire.TopicGate: true, wire.TopicKura: true, wire.TopicBots: true, wire.TopicHelperStatus: true, wire.TopicHelper: true, wire.TopicHelperSpeak: true,
		}
		sub := &subscriber{topics: map[string]bool{}, events: make(chan topicEvent, 256)}
		for _, topic := range a.Topics {
			if !known[topic] {
				return nil, invalid("There is no topic called %q.", topic)
			}
			sub.topics[topic] = true
		}
		c.d.locked(func() { c.d.subs[sub] = struct{}{} })
		defer c.d.locked(func() { delete(c.d.subs, sub) })
		for {
			select {
			case <-c.ctx.Done():
				return wire.Empty{}, nil
			case ev := <-sub.events:
				c.event(ev.topic, ev.data)
			}
		}
	})
}
