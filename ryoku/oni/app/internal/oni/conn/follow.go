package conn

import (
	"context"
	"encoding/json"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// Follow listens to topics the shared subscription does not carry, on a
// connection of its own, and hands each event to on on the window's
// goroutine. It ends with the returned stop, with the store, or when the
// daemon ends the connection; a daemon that does not know a topic ends it
// at once, which leaves the caller reading what it asks for instead.
func (s *Store) Follow(topics []string, on func(topic string, data []byte)) (stop func()) {
	ctx, cancel := context.WithCancel(s.ctx)
	go func() {
		defer cancel()
		if !s.linked() {
			return
		}
		c, err := client.Dial(ctx, wire.SideAdmin)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.Subscribe(ctx, topics, func(topic string, data json.RawMessage) {
			event := []byte(data)
			s.post(func() { on(topic, event) })
		})
	}()
	return cancel
}

// Work runs a step that is not a call to the daemon, such as a program the
// page starts, off the window's goroutine and hands its outcome to done on
// it, so the window draws again when it ends.
func (s *Store) Work(step func() error, done func(error)) {
	go func() {
		err := step()
		s.post(func() {
			if done != nil {
				done(err)
			}
		})
	}()
}
