package route

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
)

const (
	maxAttempts = 6
	// firstByteBudget is how long hosted models have, together, to start
	// answering.
	firstByteBudget = 45 * time.Second
	// maxHeld bounds what an attempt may send before its first piece of
	// content, all of which is held until then.
	maxHeld = 1 << 20
)

var (
	// streamIdleGap is how long an answer that has started may go quiet.
	streamIdleGap = 60 * time.Second
	errStreamIdle = errors.New("the provider sent nothing for 60 seconds")
	// errHeldTooMuch is a provider that sent more than maxHeld before
	// showing anything of an answer
	errHeldTooMuch = errors.New("the provider sent more than 1 MiB before any answer")
)

// Stream routes req by plan. It fails at once when nothing can take the
// request, with an *llm.NoRoute that says why, or a *proto.Problem when Kura
// is locked. Otherwise the stream fails over between candidates until the
// first piece of the answer reaches the caller, and never after.
func (r *Router) Stream(ctx context.Context, req llm.Request, plan Plan) (llm.Stream, error) {
	sel, err := r.candidates(ctx, req, plan)
	if err != nil {
		return nil, err
	}
	return &routed{r: r, ctx: ctx, req: req, plan: plan, list: sel.list, first: sel.first, tier: sel.need.Tier, started: r.now()}, nil
}

// routed is one routed request.
type routed struct {
	r     *Router
	ctx   context.Context
	req   llm.Request
	plan  Plan
	list  []candidate
	first string
	// tier is the class the turn needed, kept with the conversation's model
	tier string

	// failure is the last attempt's error; failovers say, for the reason,
	// which models gave up and why
	failure   error
	failovers []string

	started  time.Time
	attempts int
	next     int
	cur      llm.Stream
	cand     candidate
	// attemptStarted and deadline time the current attempt; a local model
	// may first have to load, so it waits longer, and localSpent is that
	// waiting, which the hosted budget does not count
	attemptStarted time.Time
	deadline       time.Time
	localSpent     time.Duration
	committed      bool
	finished       bool
	closed         bool
	firstAt        time.Time
	output         int
	final          llm.Final
	// held are the current attempt's deltas that carry only the provider's
	// own bytes, kept until a piece of content commits the attempt; queue is
	// what is released then, in order
	held      []llm.Delta
	queue     []llm.Delta
	heldBytes int

	mu sync.Mutex
}

func (s *routed) Next() (llm.Delta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return llm.Delta{}, io.EOF
	}
	if len(s.queue) > 0 {
		delta := s.queue[0]
		s.queue = s.queue[1:]
		return delta, nil
	}
	if s.finished {
		return llm.Delta{}, io.EOF
	}
	for {
		if s.cur == nil {
			if err := s.begin(); err != nil {
				s.finished = true
				return llm.Delta{}, err
			}
			if s.cur == nil {
				continue
			}
		}
		delta, err := s.nextDelta()
		if err == nil {
			if !content(delta) {
				switch {
				case len(delta.Raw) == 0:
				case s.committed:
					return delta, nil
				default:
					// bytes with nothing to show are not yet an answer: this
					// attempt may still fail and another start over
					s.held = append(s.held, delta)
					s.heldBytes += deltaBytes(delta)
					if s.heldBytes > maxHeld {
						_ = s.cur.Close()
						s.cur = nil
						if fatal := s.failed(&streamError{errHeldTooMuch}); fatal != nil {
							s.finished = true
							return llm.Delta{}, fatal
						}
					}
				}
				continue
			}
			if !s.committed {
				s.committed = true
				s.firstAt = s.r.now()
			}
			s.output += len(delta.Text) + len(delta.Reasoning)
			for _, call := range delta.ToolCalls {
				s.output += len(call.Name) + len(call.Arguments)
			}
			if len(s.held) > 0 {
				s.queue = append(s.held[1:], delta)
				delta, s.held, s.heldBytes = s.held[0], nil, 0
			}
			return delta, nil
		}
		if errors.Is(err, io.EOF) {
			if !s.committed {
				_ = s.cur.Close()
				s.cur = nil
				if fatal := s.failed(errors.New("the provider returned an empty completion")); fatal != nil {
					s.finished = true
					return llm.Delta{}, fatal
				}
				continue
			}
			s.succeed()
			return llm.Delta{}, io.EOF
		}
		if s.committed {
			s.count(false)
			_ = s.cur.Close()
			s.cur = nil
			s.finished = true
			return llm.Delta{}, &cleanError{err}
		}
		_ = s.cur.Close()
		s.cur = nil
		if fatal := s.failed(&streamError{err}); fatal != nil {
			s.finished = true
			return llm.Delta{}, fatal
		}
	}
}

// begin starts the next candidate, leaving s.cur nil when that attempt
// failed in a way another candidate may not. It returns the error that ends
// the request when none is left.
func (s *routed) begin() error {
	if s.attempts >= maxAttempts || s.next >= len(s.list) {
		return s.exhausted()
	}
	next := s.list[s.next]
	if !next.local() && !s.r.now().Before(s.hostedDeadline()) {
		if s.plan.Strict {
			return &llm.NoRoute{Reason: fmt.Sprintf("%s did not start answering within 45 seconds. Pick another model or a route.", next.name())}
		}
		return errors.New("No model started answering within 45 seconds.")
	}
	s.cand = next
	s.next++
	s.attempts++
	s.attemptStarted = s.r.now()
	s.deadline = s.hostedDeadline()
	if next.local() {
		s.deadline = s.attemptStarted.Add(local.FirstByteBudget)
	}
	stream, err := s.r.attempt(s.ctx, s.req, next, s.deadline)
	if err == nil {
		s.cur = stream
		return nil
	}
	var problem *proto.Problem
	if errors.As(err, &problem) {
		shown := *problem
		shown.Message = providerText(shown.Message)
		return &shown
	}
	return s.failed(err)
}

// hostedDeadline is when a hosted model must have started answering: the
// budget from the start, not counting time spent waiting on local models.
func (s *routed) hostedDeadline() time.Time {
	return s.started.Add(s.localSpent + firstByteBudget)
}

// exhausted is the error once every candidate was tried.
func (s *routed) exhausted() error {
	if s.plan.Strict {
		return s.pinFailed(s.failure)
	}
	if s.failure == nil {
		return errors.New("Every model that could take this request failed.")
	}
	return &routedFailure{message: fmt.Sprintf("Every model that could take this request failed. The last one said: %s.", cleanText(s.failure)), cause: s.failure}
}

// failed books a failed attempt and decides whether to go on. It returns
// nil to try the next candidate, or the error that ends the request.
func (s *routed) failed(err error) error {
	// the provider's bytes so far belong to an answer that will not be given
	s.held, s.heldBytes = nil, 0
	if s.cand.local() {
		s.localSpent += s.r.now().Sub(s.attemptStarted)
	}
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	s.failure = err
	s.count(false)
	now := s.r.now()
	c := s.cand
	class := classifyFailure(err, c.m.ID, now)
	rest := func(model string, d time.Duration) {
		_ = s.r.opts.Ledger.SetCooldown(ledger.Cooldown{Provider: c.e.p.ID, Model: model, Until: now.Add(d), Reason: class.reason})
	}
	switch class.kind {
	case failureAuth, failureCredit, failureUpstream:
		rest("", class.duration)
		s.skip(func(o candidate) bool { return o.e.p.ID == c.e.p.ID })
	case failureRate:
		rest(c.m.ID, class.duration)
		if c.e.p.Keyless {
			s.skip(func(o candidate) bool { return o.id() == c.id() })
		} else {
			// a keyed provider counts its limit against the key, which is the
			// provider's one key
			rest("", class.duration)
			s.skip(func(o candidate) bool { return o.e.p.ID == c.e.p.ID })
		}
	case failureModel:
		rest(c.m.ID, class.duration)
		s.skip(func(o candidate) bool { return o.id() == c.id() })
	case failureContext:
		window := c.m.Context
		s.skip(func(o candidate) bool { return o.m.Context <= window })
	case failureRender:
		s.skip(func(o candidate) bool { return o.e.p.Protocol == c.e.p.Protocol })
	default:
		if s.plan.Strict {
			return s.pinFailed(err)
		}
		return &cleanError{err}
	}
	s.failovers = append(s.failovers, c.id()+": "+class.reason)
	if s.plan.Strict {
		return s.pinFailed(err)
	}
	return nil
}

// skip drops the untried candidates drop matches.
func (s *routed) skip(drop func(candidate) bool) {
	kept := s.list[:s.next]
	for _, c := range s.list[s.next:] {
		if !drop(c) {
			kept = append(kept, c)
		}
	}
	s.list = kept
}

// pinFailed tells a strict request's failure as its model's, with the
// provider's reason, and offers the way out. A cancelled request stays
// cancelled.
func (s *routed) pinFailed(cause error) error {
	if errors.Is(cause, context.Canceled) {
		return cause
	}
	name := s.cand.name
	if s.cand.m == nil {
		name = s.list[0].name
	}
	reason := "no answer"
	if errors.Is(cause, context.DeadlineExceeded) && s.cand.local() {
		reason = fmt.Sprintf("no answer within %d minutes", int(local.FirstByteBudget/time.Minute))
	} else if cause != nil {
		if text := cleanText(cause); text != "" {
			reason = text
		}
	}
	route := &llm.NoRoute{Reason: fmt.Sprintf("%s did not answer: %s. Pick another model or a route.", name(), reason)}
	if cause == nil {
		return route
	}
	return &routedFailure{message: route.Reason, route: route, cause: cause}
}

// cleanText is a failure's text as Oni may show and keep it, without the
// full stop a sentence around it adds.
func cleanText(err error) string {
	return strings.TrimRight(strings.TrimSpace(providerText(err.Error())), ".")
}

// deltaBytes is what a delta holds, counted against maxHeld.
func deltaBytes(d llm.Delta) int {
	n := len(d.Text) + len(d.Reasoning) + len(d.Signature) + len(d.Raw)
	if d.ToolArgs != nil {
		n += len(d.ToolArgs.Fragment)
	}
	for _, call := range d.ToolCalls {
		n += len(call.Name) + len(call.Arguments)
	}
	return n
}

// routedFailure is a failure told in plain words that keeps its cause for
// errors.Is and errors.As; route is set when it says what to pick instead.
type routedFailure struct {
	message string
	route   *llm.NoRoute
	cause   error
}

func (e *routedFailure) Error() string { return e.message }

func (e *routedFailure) Unwrap() []error {
	if e.route != nil {
		return []error{e.route, e.cause}
	}
	return []error{e.cause}
}

// content says a delta shows something of the answer, which commits the
// attempt; a delta with only the provider's bytes does not.
func content(d llm.Delta) bool {
	return d.Text != "" || d.Reasoning != "" || d.Signature != "" || d.ToolStart != nil || d.ToolArgs != nil || len(d.ToolCalls) > 0
}

// nextDelta reads the current attempt within its budget: the first-byte
// deadline before the answer started, the idle gap after.
func (s *routed) nextDelta() (llm.Delta, error) {
	cur := s.cur
	wait := streamIdleGap
	timeout := errStreamIdle
	if !s.committed {
		wait = s.deadline.Sub(s.r.now())
		timeout = context.DeadlineExceeded
		if wait <= 0 {
			return llm.Delta{}, timeout
		}
	}
	type result struct {
		delta llm.Delta
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		delta, err := cur.Next()
		ch <- result{delta, err}
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case got := <-ch:
		return got.delta, got.err
	case <-s.ctx.Done():
		_ = cur.Close()
		return llm.Delta{}, s.ctx.Err()
	case <-timer.C:
		_ = cur.Close()
		return llm.Delta{}, timeout
	}
}

// succeed closes the books on the answering attempt.
func (s *routed) succeed() {
	inner := s.cur.Final()
	usage := s.usage(inner.Usage)
	finish := inner.Finish
	if finish == "" {
		finish = llm.FinishStop
	}
	c := s.cand
	reason := s.first
	if len(s.failovers) > 0 {
		reason = "failed over from " + strings.Join(s.failovers, "; ")
	}
	s.final = llm.Final{
		Model: c.id(), Provider: c.e.p.ID, Finish: finish, Usage: usage,
		Attempts: s.attempts, Context: c.m.Context, Reason: reason,
	}
	now := s.r.now()
	ttfb := s.firstAt.Sub(s.attemptStarted)
	_ = s.r.opts.Ledger.RecordSuccess(c.e.p.ID, c.m.ID, ledger.Stat{Latency: now.Sub(s.attemptStarted), TTFB: ttfb, At: now})
	s.count(true)
	if s.plan.Conversation != "" && s.plan.Sticky > 0 && !s.plan.Strict {
		s.r.sticky.set(s.plan.Client, s.plan.Conversation, c.id(), s.tier, now.Add(s.plan.Sticky))
	}
	_ = s.cur.Close()
	s.cur = nil
	s.finished = true
}

// count records the current attempt in the hourly counters.
func (s *routed) count(ok bool) {
	counts := ledger.Counts{Requests: 1}
	if !ok {
		counts.Failures = 1
	}
	if s.committed || ok {
		var reported llm.Usage
		if s.cur != nil {
			reported = s.cur.Final().Usage
		}
		usage := s.usage(reported)
		counts.Input, counts.Output = int64(usage.Input), int64(usage.Output)
		counts.CacheRead, counts.CacheWrite = int64(usage.CacheRead), int64(usage.CacheWrite)
	}
	if ok && !s.firstAt.IsZero() {
		counts.TTFBSum, counts.TTFBCount = s.firstAt.Sub(s.attemptStarted).Milliseconds(), 1
	}
	key := ledger.Key{Client: s.plan.Client, Provider: s.cand.e.p.ID, Model: s.cand.m.ID}
	_ = s.r.opts.Ledger.Count(s.r.now(), key, counts)
}

// usage is what the provider counted, or an estimate when it said nothing.
func (s *routed) usage(reported llm.Usage) llm.Usage {
	if reported.Input > 0 || reported.Output > 0 {
		return reported
	}
	return llm.Usage{
		Input: llm.EstimateRequest(s.req), Output: (s.output + 3) / 4,
		CacheRead: reported.CacheRead, CacheWrite: reported.CacheWrite, Estimated: true,
	}
}

func (s *routed) Final() llm.Final {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.final
}

func (s *routed) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.cur != nil {
		return s.cur.Close()
	}
	return nil
}
