package route

import (
	"container/list"
	"sync"
	"time"
)

// maxSticky bounds how many conversations keep their model at once; past
// it the one set longest ago is forgotten.
const maxSticky = 4096

// stickiness remembers which model answered each conversation, so a
// conversation keeps one model while it stays available: a model change
// mid-conversation loses its prompt cache and its way of working. A
// conversation is known by its client and the id the client gave it, so
// one client can never steer another's.
type stickiness struct {
	mu    sync.Mutex
	m     map[stickKey]*list.Element
	order *list.List
}

type stickKey struct {
	client       string
	conversation string
}

// stick is a conversation's model, and the class its last user turn needed
// (empty when the order was not by class), which the turn's tool steps
// keep without deciding again.
type stick struct {
	key   stickKey
	id    string
	tier  string
	until time.Time
}

func (s *stickiness) get(client, conversation string, now time.Time) (stick, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[stickKey{client, conversation}]
	if !ok {
		return stick{}, false
	}
	kept := e.Value.(stick)
	if !now.Before(kept.until) {
		s.order.Remove(e)
		delete(s.m, kept.key)
		return stick{}, false
	}
	return kept, true
}

func (s *stickiness) set(client, conversation, id, tier string, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m, s.order = make(map[stickKey]*list.Element), list.New()
	}
	key := stickKey{client, conversation}
	if e, ok := s.m[key]; ok {
		e.Value = stick{key: key, id: id, tier: tier, until: until}
		s.order.MoveToBack(e)
		return
	}
	for s.order.Len() >= maxSticky {
		oldest := s.order.Front()
		s.order.Remove(oldest)
		delete(s.m, oldest.Value.(stick).key)
	}
	s.m[key] = s.order.PushBack(stick{key: key, id: id, tier: tier, until: until})
}
