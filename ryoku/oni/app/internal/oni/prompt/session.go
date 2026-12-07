package prompt

import (
	"sync"

	"ryoku-i18n"
)

// Outcome is how a prompt ended.
type Outcome uint8

const (
	// Open means the prompt is still up.
	Open Outcome = iota
	// Accepted means the keeper took the answer.
	Accepted
	// Refused means the tries ran out.
	Refused
	// Cancelled means the reader closed the prompt or chose to deny.
	Cancelled
	// Broken means the keeper stopped answering.
	Broken
)

// State is a prompt at one moment.
type State struct {
	// Waiting is true while the keeper checks an answer.
	Waiting bool
	// Message is the keeper's last refusal.
	Message string
	// Left is how many tries remain, or -1 before the keeper said.
	Left int
	// Refusals counts wrong answers, so the view can react to each once.
	Refusals int
	Outcome  Outcome
}

// Session runs one question from the keeper to its end. Its I/O happens off
// the window's goroutine; State is safe to read from it.
type Session struct {
	link       *Link
	request    Request
	invalidate func()

	mu    sync.Mutex
	state State
	// sent is the answer on its way: its kind decides what the keeper's next move means
	sent kind
}

// kind is what the window last sent the keeper.
type kind uint8

const (
	passphrase kind = iota
	denial
	cancel
)

// Start reads the keeper's question and listens for its replies until the
// channel ends. invalidate asks the window for a frame when the state changes.
func Start(link *Link, invalidate func()) (*Session, error) {
	request, err := link.ReadRequest()
	if err != nil {
		return nil, err
	}
	s := &Session{link: link, request: request, invalidate: invalidate, state: State{Left: -1}}
	go s.listen()
	return s, nil
}

// listen takes the keeper's verdicts as they come. It is the only reader, so
// a keeper that goes away ends the prompt at once instead of at the next answer.
func (s *Session) listen() {
	for {
		verdict, err := s.link.ReadVerdict()
		if err != nil {
			s.change(func(state *State) {
				switch {
				case state.Outcome != Open:
				case state.Waiting && s.sent == cancel:
					// the keeper hung up on hearing the cancel, before this side had noted it
					state.Outcome = Cancelled
				default:
					state.Outcome, state.Message = Broken, i18n.T("Kura stopped answering.")
				}
				state.Waiting = false
			})
			return
		}
		s.change(func(state *State) {
			// a verdict nobody is waiting for answers nothing
			if !state.Waiting || state.Outcome != Open {
				return
			}
			state.Waiting = false
			switch {
			case s.sent == denial:
				state.Outcome = Cancelled
			case verdict.OK:
				state.Outcome = Accepted
			default:
				state.Message, state.Left = verdict.Message, verdict.Left
				state.Refusals++
				if verdict.Left <= 0 {
					state.Outcome = Refused
				}
			}
		})
	}
}

// Request is the question being asked.
func (s *Session) Request() Request { return s.request }

// State is where the prompt stands.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Session) change(edit func(state *State)) {
	s.mu.Lock()
	edit(&s.state)
	s.mu.Unlock()
	if s.invalidate != nil {
		s.invalidate()
	}
}

// begin claims the link for one answer; false means one is already on its
// way or the prompt is over.
func (s *Session) begin(sent kind) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Waiting || s.state.Outcome != Open {
		return false
	}
	s.state.Waiting, s.sent = true, sent
	return true
}

// send writes one answer off the window's goroutine. A write that fails
// means the keeper is gone.
func (s *Session) send(answer Answer, sent func(state *State)) {
	go func() {
		err := s.link.WriteAnswer(answer)
		s.change(func(state *State) {
			switch {
			case err != nil && state.Outcome == Open:
				state.Waiting, state.Outcome, state.Message = false, Broken, i18n.T("Kura stopped answering.")
			case err == nil && sent != nil:
				sent(state)
			}
		})
	}()
}

// Submit sends the passphrase with a choice; the keeper's verdict follows.
// The passphrase is not kept: it is encoded, sent and dropped.
func (s *Session) Submit(text, choice string) {
	if s.begin(passphrase) {
		s.send(Answer{Passphrase: text, Choice: choice}, nil)
	}
}

// Deny answers an approval with a refusal, which needs no passphrase. The
// keeper's reply to it ends the prompt.
func (s *Session) Deny() {
	if s.begin(denial) {
		s.send(Answer{Choice: ChoiceDeny}, nil)
	}
}

// Cancel tells the keeper the reader walked away. Nothing is owed in reply.
func (s *Session) Cancel() {
	if s.begin(cancel) {
		s.send(Answer{Cancel: true}, func(state *State) {
			if state.Outcome == Open {
				state.Waiting, state.Outcome = false, Cancelled
			}
		})
	}
}
