// Package helper is onid's side of Oni Helper: the menu of actions, the
// streamed answers through the Gate, their short follow-up threads, the
// hand-over into a Ryoni chat and the kept excerpts. The shell daemon
// gathers the selection and draws the window; this package only answers.
//
// The selected text and the page it came from are untrusted: every prompt
// fences them as data, and what is written to disk is scrubbed of Kura
// secrets and redacted first.
package helper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"sync"
	"time"

	"ryoku/oni/internal/gate"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Gate is what the helper needs of the Gate.
type Gate interface {
	Complete(ctx context.Context, c gate.Completion, delta func(string)) (gate.CompletionResult, error)
	Status() wire.GateStatus
	Usable(model string) string
	// Names are the display names of a model id and its provider; for ""
	// or a route, the route's name and Oni.
	Names(id string) (model, provider string)
}

// Chats is what the helper needs of the chat host.
type Chats interface {
	New(args wire.ChatNewArgs) (wire.ChatInfo, error)
	Prompt(args wire.ChatPromptArgs) (wire.ChatPromptResult, error)
}

// Options are the helper's ties to the rest of onid.
type Options struct {
	Gate  Gate
	Chats Chats
	// Settings is oni.helper as last read.
	Settings func() settings.Helper
	// Dir holds actions.json and excerpts.json.
	Dir string
	// Scrub takes Kura secrets out of a text and returns "" when it cannot
	// tell (Kura locked).
	Scrub func(string) string
	// Publish sends an event to subscribers.
	Publish func(topic string, data any)
	// Browsers lists the browsers the extension can be added to.
	Browsers func(ctx context.Context) []wire.HelperBrowser
	// UsedLanguage is told each language a translation ran in, so the
	// settings keep the most recent first.
	UsedLanguage func(lang string)
	Now          func() time.Time
	// Flush is how long deltas are gathered before one event; 0 is 40 ms.
	Flush time.Duration
}

// Service is Oni Helper in onid.
type Service struct {
	o      Options
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	runs    map[string]*run
	threads map[string]*thread
	order   []string // thread ids, least recently used first
	// files guards actions.json and excerpts.json.
	files sync.Mutex
	wg    sync.WaitGroup
}

// New makes the service; Close stops every run.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Flush == 0 {
		o.Flush = 40 * time.Millisecond
	}
	if o.Publish == nil {
		o.Publish = func(string, any) {}
	}
	if o.Scrub == nil {
		o.Scrub = func(s string) string { return s }
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{o: o, ctx: ctx, cancel: cancel, runs: map[string]*run{}, threads: map[string]*thread{}}
}

// Close stops every run and waits for them.
func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

// Busy reports a run in progress.
func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.runs) > 0
}

func (s *Service) settings() settings.Helper {
	if s.o.Settings == nil {
		return settings.Helper{}
	}
	return s.o.Settings()
}

func (s *Service) actionsPath() string  { return filepath.Join(s.o.Dir, "actions.json") }
func (s *Service) excerptsPath() string { return filepath.Join(s.o.Dir, "excerpts.json") }

// off is the refusal of every op that needs the switch on.
func off() error {
	return wire.NewError(wire.CodeUnavailable, "Oni Helper is off. Turn it on in Ryoni.")
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
