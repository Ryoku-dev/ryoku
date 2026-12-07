package keeper

import (
	"context"
	"net"
	"sync"

	"ryoku/oni/wire"
)

// channel is the inherited socketpair to control. It is not accepted, so it
// carries no ready byte. The keeper sends requests (soft.approve,
// window.focus, notify) that control answers by id in any order, and the
// state event, id 0, named after the kura topic. When it closes, control is
// gone and the keeper locks and exits.
type channel struct {
	wc     *wire.Conn
	closed chan struct{}
	once   sync.Once

	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan *wire.Reply
}

func newChannel(nc net.Conn) *channel {
	ch := &channel{wc: wire.NewConn(nc), closed: make(chan struct{}), waiting: map[uint64]chan *wire.Reply{}}
	go ch.read()
	return ch
}

func (ch *channel) read() {
	defer ch.close()
	for {
		m, err := ch.wc.ReadMessage()
		if err != nil {
			return
		}
		reply, ok := m.(*wire.Reply)
		if !ok {
			continue
		}
		ch.mu.Lock()
		wait := ch.waiting[reply.ID]
		delete(ch.waiting, reply.ID)
		ch.mu.Unlock()
		if wait != nil {
			wait <- reply
		}
	}
}

func (ch *channel) close() {
	ch.once.Do(func() {
		close(ch.closed)
		ch.wc.Close()
	})
}

func gone() error {
	return wire.NewError(wire.CodeUnavailable, "Oni's control process is gone.")
}

// call sends op and waits for control's answer. When ctx ends first,
// control is told to drop the request.
func (ch *channel) call(ctx context.Context, op string, args, result any) error {
	wait := make(chan *wire.Reply, 1)
	ch.mu.Lock()
	ch.next++
	id := ch.next
	ch.waiting[id] = wait
	ch.mu.Unlock()
	forget := func() {
		ch.mu.Lock()
		delete(ch.waiting, id)
		ch.mu.Unlock()
	}
	req, err := wire.NewRequest(id, op, args)
	if err == nil {
		err = ch.wc.WriteMessage(req)
	}
	if err != nil {
		forget()
		if wire.CodeOf(err) != "" {
			return err
		}
		return gone()
	}
	select {
	case reply := <-wait:
		if !reply.OK {
			return reply.Error
		}
		if result == nil {
			return nil
		}
		return wire.DecodeArgs(reply.Result, result)
	case <-ctx.Done():
		forget()
		_ = ch.wc.WriteMessage(&wire.Cancel{ID: id, Cancel: true})
		return ctx.Err()
	case <-ch.closed:
		return gone()
	}
}

// notify sends an event that answers no request.
func (ch *channel) notify(name string, data any) error {
	ev, err := wire.NewEvent(0, name, data)
	if err != nil {
		return err
	}
	return ch.wc.WriteMessage(ev)
}
