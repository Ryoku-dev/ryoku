package route

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/llm"
)

// Logins are the harness sign-ins the person added as providers: Oni runs
// the harness (Codex, Claude Code) over ACP and it answers with its own
// login. No key is involved and no HTTP request leaves the Gate for them;
// the harness makes its own.
type Logins interface {
	// Logins are the sign-ins added, each as a provider with the models
	// last read from it. It answers at once from what it holds.
	Logins() []Login
	// Ask streams one answer to req from login's model through text, and
	// returns what it can say of the tokens used. A sign-in the harness
	// lacks is an *AuthError.
	Ask(ctx context.Context, login, model string, req llm.Request, text func(string)) (llm.Usage, error)
}

// Login is one harness sign-in as a provider. Ready says the harness can
// answer now; Why says what to do when it cannot.
type Login struct {
	Provider catalog.Provider
	Ready    bool
	Why      string
}

// AuthError is a harness that is not signed in, or whose sign-in was
// refused.
type AuthError struct{ Message string }

func (e *AuthError) Error() string { return e.Message }

// loginEntries are the sign-ins as routing sees them, after the table.
func (r *Router) loginEntries(place int) []entry {
	if r.opts.Logins == nil {
		return nil
	}
	var out []entry
	for _, l := range r.opts.Logins.Logins() {
		p := l.Provider
		p.Keyless = true
		out = append(out, entry{p: p, login: true, running: l.Ready, refused: l.Why, place: place + len(out)})
	}
	return out
}

// attemptLogin asks a harness sign-in. The answer streams from the moment
// the harness starts; a harness that fails before it shows any text fails
// the attempt as a provider would, and the next candidate is asked.
func (r *Router) attemptLogin(ctx context.Context, req llm.Request, c candidate) (llm.Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	s := &loginStream{cancel: cancel, pieces: make(chan string, 64), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		usage, err := r.opts.Logins.Ask(ctx, c.e.p.ID, c.m.ID, req, func(text string) {
			select {
			case s.pieces <- text:
			case <-ctx.Done():
			}
		})
		s.mu.Lock()
		s.usage, s.err = usage, err
		s.mu.Unlock()
	}()
	return s, nil
}

// loginStream is a harness's answer as an llm.Stream.
type loginStream struct {
	cancel context.CancelFunc
	pieces chan string
	done   chan struct{}

	mu    sync.Mutex
	usage llm.Usage
	err   error
}

func (s *loginStream) Next() (llm.Delta, error) {
	select {
	case text := <-s.pieces:
		return llm.Delta{Text: text}, nil
	case <-s.done:
	}
	// what was sent before the harness ended still comes first
	select {
	case text := <-s.pieces:
		return llm.Delta{Text: text}, nil
	default:
	}
	s.mu.Lock()
	err := s.err
	s.mu.Unlock()
	if err == nil {
		return llm.Delta{}, io.EOF
	}
	if auth, ok := errors.AsType[*AuthError](err); ok {
		// a 401 rests the sign-in as a refused key would, so the next
		// candidate answers
		return llm.Delta{}, &upstreamError{status: http.StatusUnauthorized, text: auth.Message}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return llm.Delta{}, err
	}
	return llm.Delta{}, &upstreamError{status: 502, text: err.Error()}
}

func (s *loginStream) Final() llm.Final {
	s.mu.Lock()
	defer s.mu.Unlock()
	return llm.Final{Finish: llm.FinishStop, Usage: s.usage}
}

func (s *loginStream) Close() error {
	s.cancel()
	<-s.done
	return nil
}
