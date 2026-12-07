// Package conn is the one store the pages read: Oni's state as the daemon
// reports it, kept current by a subscription, and the calls the pages make.
package conn

import (
	"context"
	"sync"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// Phase is where the link to the daemon stands.
type Phase uint8

const (
	// Connecting is the first dial, before anything answered.
	Connecting Phase = iota
	// Off means Oni is switched off; it is a state, not a fault.
	Off
	// Ready means the daemon answered and the subscription is live.
	Ready
	// Lost means the daemon stopped answering; the store keeps trying.
	Lost
)

// Tail is how many activity entries and request rows the store keeps.
const Tail = 240

// Snapshot is the store at one moment. Its slices are never changed after
// they are handed out, so a page may keep one across frames.
type Snapshot struct {
	Phase Phase
	// Problem is a sentence for the banner while the phase is Lost.
	Problem string
	// Reason is what stopped the last dial, minus the banner's promise to
	// keep trying, for a caller that will not wait for it.
	Reason string
	// Loaded is true once the daemon's state was read at least once, so a
	// page has something to show even while the link is lost.
	Loaded bool
	// Switching is true from a press on the master switch until the daemon
	// has followed it.
	Switching bool
	// Link counts the connections that reached Ready. A page that reads its
	// own facts reads them again when it changes: the daemon behind a new
	// connection may be another one.
	Link uint64

	Status    wire.Status
	Harnesses []wire.Harness
	Selected  string
	Gate      wire.GateStatus
	Kura      wire.KuraState
	Pending   []wire.Approval
	// Activity and Requests are newest first, at most Tail long.
	Activity []wire.Entry
	Requests []wire.RequestRow

	// KuraOpen is true while the app's own Kura connection has proved the
	// passphrase.
	KuraOpen bool
}

// Options are the seams a window, the demo and the tests set.
type Options struct {
	// Invalidate asks the window for a frame. It may be called from any goroutine.
	Invalidate func()
	// TurnOn switches Oni on while the daemon is down; nil runs "ryoni on".
	TurnOn func(ctx context.Context) error
	// TurnOff switches Oni off when the admin socket is gone; nil runs "ryoni off".
	TurnOff func(ctx context.Context) error
	// RetryMin and RetryMax bound the pause between dials; zero means 250 ms and 5 s.
	RetryMin, RetryMax time.Duration
	// OffPoll is how often an off Oni is asked again; zero means 3 s.
	OffPoll time.Duration
}

// Store holds the state and the connections behind it.
type Store struct {
	options Options
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	wake    chan struct{}

	mu   sync.Mutex
	snap Snapshot
	cmd  *client.Conn
	// fresh names the topics an event has filled since the last connect, so
	// the first fetch never overwrites newer news with older.
	fresh map[string]bool
	posts []func()

	kura kuraLink
}

// New makes a store. Start begins the link.
func New(options Options) *Store {
	if options.RetryMin <= 0 {
		options.RetryMin = 250 * time.Millisecond
	}
	if options.RetryMax <= 0 {
		options.RetryMax = 5 * time.Second
	}
	if options.OffPoll <= 0 {
		options.OffPoll = 3 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Store{
		options: options, ctx: ctx, cancel: cancel,
		done: make(chan struct{}), wake: make(chan struct{}, 1), fresh: map[string]bool{},
	}
}

// Start dials the daemon and keeps the link up until Close.
func (s *Store) Start() { go s.run() }

// Close ends the link and the Kura connection and waits for both to stop.
func (s *Store) Close() {
	s.cancel()
	s.mu.Lock()
	cmd := s.cmd
	s.cmd = nil
	s.mu.Unlock()
	if cmd != nil {
		cmd.Close()
	}
	s.kura.drop()
	<-s.done
}

// Snapshot returns the state as it stands.
func (s *Store) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

// Drain runs the results that calls posted back. The window calls it as a
// frame starts, so a page's callback always runs on the window's goroutine.
func (s *Store) Drain() {
	s.mu.Lock()
	posts := s.posts
	s.posts = nil
	s.mu.Unlock()
	for _, post := range posts {
		post()
	}
}

func (s *Store) post(fn func()) {
	s.mu.Lock()
	s.posts = append(s.posts, fn)
	s.mu.Unlock()
	s.invalidate()
}

func (s *Store) invalidate() {
	if s.options.Invalidate != nil {
		s.options.Invalidate()
	}
}

// changeIf is change for an edit that may find nothing to do: it asks for a
// frame only when the edit says it changed the state.
func (s *Store) changeIf(edit func(snap *Snapshot) bool) {
	s.mu.Lock()
	changed := edit(&s.snap)
	s.mu.Unlock()
	if changed {
		s.invalidate()
	}
}

// change edits the state under the lock and asks for a frame.
func (s *Store) change(edit func(snap *Snapshot)) {
	s.mu.Lock()
	edit(&s.snap)
	s.mu.Unlock()
	s.invalidate()
}
