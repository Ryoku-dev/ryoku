// Package approve decides whether Oni may go ahead with something that needs
// the person at the desktop: a tool that acts on the machine, or a one-click
// use of a stored item the Kura keeper asked about. It applies the standing
// rules and grants, shows the rest on the desktop and waits for an answer.
package approve

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// Kinds of approval. An agent approval is a permission a harness asked for
// in a chat Oni hosts: it has no class, never leaves a grant (the harness
// keeps its own memory of an "always" answer) and its caller learns
// whether anyone answered, so an unanswered one can be cancelled instead
// of refused.
const (
	KindTool  = "tool"
	KindUse   = "use"
	KindAgent = "agent"
	// KindBot is a question or permission of a bot's unattended run. It is
	// parked: nobody holds a connection open for it. It shows in the Inbox
	// (the approvals list) and not on the desktop, waits up to the bot's
	// approval hours, and its answer, or its expiry as no, reaches the
	// broker's Resolved.
	KindBot = "bot"
)

// BotTTL is how long a parked bot approval waits unless the bot says
// otherwise.
const BotTTL = 24 * time.Hour

// Risk levels an approval shows.
const (
	RiskNormal = "normal"
	RiskHigh   = "high"
)

// TTL is how long an approval waits for an answer before it counts as denied.
const TTL = 90 * time.Second

// AgentTTL is how long a harness's permission waits in a chat: long enough
// for a person to come back to the desk.
const AgentTTL = 10 * time.Minute

// Classes are the tool classes a rule can name.
var Classes = []string{wire.ClassApps, wire.ClassBrowser, wire.ClassChat, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot}

// verdicts is every answer, in the order a desktop shows them.
var verdicts = []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny}

// Presenter puts an approval in front of the person and takes it away again.
// The control role implements it on the supervisor link to the shell.
type Presenter interface {
	Show(wire.Approval) error
	End(id string)
}

// Options configures a Broker. Every field may be left zero.
type Options struct {
	Presenter Presenter
	// Settings reports whether full access is on; nil means it is off.
	Settings func() (fullAccess bool)
	// RulesPath is the rules file; empty means paths.Rules().
	RulesPath string
	Now       func() time.Time
	// Notify is told of every change to the waiting approvals.
	Notify func(topic string, data any)
	// Resolved is told how each approval that waited ended: the verdict of
	// an answer, or deny with answered false when it expired or its asker
	// went away. It runs after the approval left the waiting set, outside
	// the broker's locks.
	Resolved func(a wire.Approval, verdict string, answered bool)
}

// Request is one thing that needs an answer.
type Request struct {
	Kind      string
	Class     string
	Title     string
	Subject   string
	Detail    []string
	Risk      string
	Key       string
	Requester wire.Requester
	// Options are the answers offered; empty means all four.
	Options []string
	// TTL is how long the approval waits; zero means TTL.
	TTL time.Duration
	// Explicit marks an override only the person may give, such as a
	// blocked shortcut: no standing rule, full access or grant lets it
	// through, it offers only once and deny, and its answer leaves no
	// grant.
	Explicit bool
	// Opened, when set, is told the approval just before it starts
	// waiting, so nobody can answer it before the caller knows its id; a
	// caller that answers it on another path keeps the id.
	Opened func(wire.Approval)
	// Choices are a bot question's options, two to six; each is answered
	// as wire.VerdictChoice and its number. Only a bot approval has them.
	Choices []string
}

// Broker decides and remembers. It is safe for concurrent use.
type Broker struct {
	presenter Presenter
	full      func() bool
	rulesPath string
	now       func() time.Time
	notify    func(string, any)
	resolved  func(wire.Approval, string, bool)
	ttl       time.Duration

	// notifyMu orders changes to the waiting set with the notifications that
	// describe them, so a listener never sees an older set after a newer one.
	notifyMu sync.Mutex
	mu       sync.Mutex
	pending  map[string]*pending
	seq      uint64
	rules    ruleFile
	session  map[string][]grant // by requester session
}

type pending struct {
	approval wire.Approval
	class    string
	key      string
	explicit bool
	seq      uint64
	answer   chan string
	// expiry ends a parked approval nobody waits on.
	expiry *time.Timer
}

// New returns a broker with the rules in o.RulesPath. A rules file that
// cannot be read gives a broker on which every class asks and no lasting
// grant applies, together with an error that says why; the file is left as
// it is until the next change of a rule or grant.
func New(o Options) (*Broker, error) {
	b := &Broker{
		presenter: o.Presenter,
		full:      o.Settings,
		rulesPath: o.RulesPath,
		now:       o.Now,
		notify:    o.Notify,
		resolved:  o.Resolved,
		ttl:       TTL,
		pending:   map[string]*pending{},
		session:   map[string][]grant{},
	}
	if b.full == nil {
		b.full = func() bool { return false }
	}
	if b.rulesPath == "" {
		b.rulesPath = paths.Rules()
	}
	if b.now == nil {
		b.now = time.Now
	}
	if b.notify == nil {
		b.notify = func(string, any) {}
	}
	rules, err := loadRules(b.rulesPath)
	b.rules = rules
	return b, err
}

// Ask returns the verdict for r. A tool request goes ahead with "once"
// without asking when full access is on, when its class is allowed, or when
// a standing grant covers its key, unless it is explicit; anything else
// waits for the person. A use request always waits: the keeper keeps its own
// grants. An approval that expires, or whose context ends, is "deny".
func (b *Broker) Ask(ctx context.Context, r Request) (string, error) {
	verdict, answered, err := b.Wait(ctx, r)
	if err != nil || !answered {
		return wire.VerdictDeny, err
	}
	return verdict, nil
}

// Wait is Ask that also reports whether anyone answered: an approval that
// expired or whose context ended comes back as deny with answered false,
// so a caller that must not read silence as a refusal can tell the two
// apart. A request that went ahead on a standing rule counts as answered.
func (b *Broker) Wait(ctx context.Context, r Request) (verdict string, answered bool, err error) {
	if r.Kind == KindBot {
		return wire.VerdictDeny, false, wire.NewError(wire.CodeInvalid, "A bot's approval is parked, never waited on.")
	}
	options, err := validate(r)
	if err != nil {
		return wire.VerdictDeny, false, err
	}
	if r.Kind == KindTool && !r.Explicit && b.standing(r) {
		return wire.VerdictOnce, true, nil
	}
	ttl := r.TTL
	if ttl <= 0 {
		ttl = b.ttl
	}
	p, err := b.open(r, options, ttl)
	if err != nil {
		return wire.VerdictDeny, false, err
	}
	if b.presenter != nil {
		// A desktop that cannot show it leaves the approval waiting: the
		// Oni app's Approvals page can still answer it until it expires.
		_ = b.presenter.Show(p.approval)
	}
	timer := time.NewTimer(ttl)
	defer timer.Stop()
	select {
	case verdict := <-p.answer:
		return verdict, true, nil
	case <-ctx.Done():
	case <-timer.C:
	}
	if !b.close(p.approval.ID) {
		// Answer took it first and has already sent the verdict.
		return <-p.answer, true, nil
	}
	if b.resolved != nil {
		b.resolved(p.approval, wire.VerdictDeny, false)
	}
	return wire.VerdictDeny, false, nil
}

// standing reports whether a tool request may go ahead without asking.
func (b *Broker) standing(r Request) bool {
	if b.full() {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.rules.Tools[r.Class] == wire.ModeAllow {
		return true
	}
	if r.Key == "" {
		return false
	}
	for _, g := range b.rules.Grants {
		if g.Key == r.Key && g.Class == r.Class {
			return true
		}
	}
	if r.Requester.Session != "" {
		for _, g := range b.session[r.Requester.Session] {
			if g.Key == r.Key && g.Class == r.Class {
				return true
			}
		}
	}
	return false
}

func (b *Broker) open(r Request, options []string, ttl time.Duration) (*pending, error) {
	return b.openUntil(r, options, b.now().Add(ttl))
}

func (b *Broker) openUntil(r Request, options []string, expires time.Time) (*pending, error) {
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	now := b.now()
	risk := r.Risk
	if risk == "" {
		risk = RiskNormal
	}
	detail := slices.Clone(r.Detail)
	if detail == nil {
		detail = []string{}
	}
	p := &pending{
		approval: wire.Approval{
			ID:        id,
			Kind:      r.Kind,
			Class:     r.Class,
			Title:     r.Title,
			Subject:   r.Subject,
			Risk:      risk,
			Detail:    detail,
			Options:   options,
			Choices:   slices.Clone(r.Choices),
			Requester: r.Requester,
			Created:   now.UnixMilli(),
			Expires:   expires.UnixMilli(),
		},
		class:    r.Class,
		key:      r.Key,
		explicit: r.Explicit,
		answer:   make(chan string, 1),
	}
	// the caller learns the id before anyone can see or answer it
	if r.Opened != nil {
		r.Opened(p.approval)
	}
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	b.mu.Lock()
	b.seq++
	p.seq = b.seq
	b.pending[id] = p
	snapshot := b.pendingLocked()
	b.mu.Unlock()
	b.notify(wire.TopicApprovals, wire.ApprovalsEvent{Pending: snapshot})
	return p, nil
}

// close takes approval id off the waiting set unanswered and reports
// whether it was still waiting.
func (b *Broker) close(id string) bool {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	b.mu.Lock()
	if b.pending[id] == nil {
		b.mu.Unlock()
		return false
	}
	if p := b.pending[id]; p.expiry != nil {
		p.expiry.Stop()
	}
	delete(b.pending, id)
	snapshot := b.pendingLocked()
	b.mu.Unlock()
	b.ended(id, snapshot)
	return true
}

// ended takes approval id off the desktop and tells the listeners.
func (b *Broker) ended(id string, snapshot []wire.Approval) {
	if b.presenter != nil {
		b.presenter.End(id)
	}
	b.notify(wire.TopicApprovals, wire.ApprovalsEvent{Pending: snapshot})
}

// Answer gives the waiting approval id its verdict. A "session" or "always"
// answer to a tool approval also leaves a grant for the same key.
func (b *Broker) Answer(id, verdict string) error {
	p, err := b.answer(id, verdict)
	if err == nil && b.resolved != nil {
		b.resolved(p.approval, verdict, true)
	}
	return err
}

func (b *Broker) answer(id, verdict string) (*pending, error) {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	b.mu.Lock()
	p := b.pending[id]
	if p == nil {
		b.mu.Unlock()
		return nil, wire.NewError(wire.CodeNotFound, "That approval is no longer waiting for an answer.")
	}
	if !slices.Contains(p.approval.Options, verdict) {
		b.mu.Unlock()
		return nil, wire.NewError(wire.CodeInvalid, "That answer is not one this approval offers.")
	}
	if err := b.rememberLocked(p, verdict); err != nil {
		b.mu.Unlock()
		return nil, err
	}
	if p.expiry != nil {
		p.expiry.Stop()
	}
	delete(b.pending, id)
	snapshot := b.pendingLocked()
	b.mu.Unlock()
	p.answer <- verdict
	b.ended(id, snapshot)
	return p, nil
}

// RequesterPid returns the kernel-verified pid of the process whose request
// is waiting as approval id, so the control role can refuse an answer that
// comes from that same process. ok is false when id is not waiting.
func (b *Broker) RequesterPid(id string) (pid int, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.pending[id]
	if p == nil {
		return 0, false
	}
	return p.approval.Requester.Pid, true
}

// Pending returns every approval still waiting, oldest first.
func (b *Broker) Pending() []wire.Approval {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pendingLocked()
}

func (b *Broker) pendingLocked() []wire.Approval {
	list := make([]*pending, 0, len(b.pending))
	for _, p := range b.pending {
		list = append(list, p)
	}
	slices.SortFunc(list, func(x, y *pending) int { return cmp.Compare(x.seq, y.seq) })
	out := make([]wire.Approval, len(list))
	for i, p := range list {
		out[i] = p.approval
		out[i].Detail = slices.Clone(p.approval.Detail)
		out[i].Options = slices.Clone(p.approval.Options)
	}
	return out
}

// validate checks r and returns the answers its approval offers. Deny is
// always offered: nobody may be left without a way to refuse. An explicit
// approval offers only once and deny.
func validate(r Request) ([]string, error) {
	switch r.Kind {
	case KindTool:
		if !slices.Contains(Classes, r.Class) {
			return nil, wire.NewError(wire.CodeInvalid, "The approval names a tool class Oni does not know.")
		}
	case KindUse:
	case KindAgent:
		if r.Class != "" {
			return nil, wire.NewError(wire.CodeInvalid, "A harness's permission request has no tool class.")
		}
	case KindBot:
		if r.Class != "" && !slices.Contains(Classes, r.Class) {
			return nil, wire.NewError(wire.CodeInvalid, "The approval names a tool class Oni does not know.")
		}
	default:
		return nil, wire.NewError(wire.CodeInvalid, "The approval must be for a tool, for a use of a stored item, for a harness's permission request or for a bot.")
	}
	if len(r.Choices) > 0 {
		if r.Kind != KindBot {
			return nil, wire.NewError(wire.CodeInvalid, "Only a bot's question offers choices.")
		}
		if err := ValidChoices(r.Choices); err != nil {
			return nil, err
		}
		options := make([]string, 0, len(r.Choices)+1)
		for i := range r.Choices {
			options = append(options, ChoiceVerdict(i+1))
		}
		return append(options, wire.VerdictDeny), nil
	}
	if r.Title == "" {
		return nil, wire.NewError(wire.CodeInvalid, "The approval needs a title that says what Oni is about to do.")
	}
	if r.Risk != "" && r.Risk != RiskNormal && r.Risk != RiskHigh {
		return nil, wire.NewError(wire.CodeInvalid, "The approval risk must be normal or high.")
	}
	for _, o := range r.Options {
		if !slices.Contains(verdicts, o) {
			return nil, wire.NewError(wire.CodeInvalid, "The approval offers an answer Oni does not know.")
		}
	}
	if r.Explicit {
		return []string{wire.VerdictOnce, wire.VerdictDeny}, nil
	}
	options := make([]string, 0, len(verdicts))
	for _, v := range verdicts {
		// A caller outside a session has no session for a grant to end
		// with, so that answer would be "once" under another name.
		if v == wire.VerdictSession && r.Requester.Session == "" {
			continue
		}
		if v == wire.VerdictDeny || len(r.Options) == 0 || slices.Contains(r.Options, v) {
			options = append(options, v)
		}
	}
	return options, nil
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", wire.NewError(wire.CodeInternal, "Oni could not make an approval id.")
	}
	return hex.EncodeToString(b[:]), nil
}

// ChoiceVerdict is the answer that picks option n of a bot's question,
// counted from 1.
func ChoiceVerdict(n int) string { return wire.VerdictChoice + strconv.Itoa(n) }

// ChoiceOf reads which option a verdict picks; ok is false for any other
// answer.
func ChoiceOf(verdict string) (n int, ok bool) {
	rest, found := strings.CutPrefix(verdict, wire.VerdictChoice)
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}

// ValidChoices checks a bot question's options: two to six, each one line
// of at most 80 characters, none repeated.
func ValidChoices(choices []string) error {
	if len(choices) < wire.BotOptionsMin || len(choices) > wire.BotOptionsMax {
		return wire.NewError(wire.CodeInvalid, "A question offers two to six options.")
	}
	seen := map[string]bool{}
	for _, c := range choices {
		t := strings.TrimSpace(c)
		if t == "" || t != c || strings.ContainsAny(c, "\r\n") || utf8.RuneCountInString(c) > wire.BotOptionRunes || !utf8.ValidString(c) {
			return wire.NewError(wire.CodeInvalid, "Each option is one line of at most 80 characters.")
		}
		if seen[c] {
			return wire.NewError(wire.CodeInvalid, "Each option must differ from the others.")
		}
		seen[c] = true
	}
	return nil
}

// Park opens a bot approval that waits for the person without anyone
// holding a connection open: it is listed with the waiting approvals, not
// shown on the desktop, and ends at expires as no. Its answer, or its
// expiry, reaches Resolved; a bot keeps its question on disk and parks it
// again under a new id when onid starts.
func (b *Broker) Park(r Request, expires time.Time) (wire.Approval, error) {
	if r.Kind != KindBot {
		return wire.Approval{}, wire.NewError(wire.CodeInvalid, "Only a bot's approval can be parked.")
	}
	options, err := validate(r)
	if err != nil {
		return wire.Approval{}, err
	}
	if !expires.After(b.now()) {
		return wire.Approval{}, wire.NewError(wire.CodeInvalid, "A parked approval must end in the future.")
	}
	p, err := b.openUntil(r, options, expires)
	if err != nil {
		return wire.Approval{}, err
	}
	id := p.approval.ID
	b.mu.Lock()
	if b.pending[id] == p {
		p.expiry = time.AfterFunc(expires.Sub(b.now()), func() { b.Withdraw(id) })
	}
	b.mu.Unlock()
	return p.approval, nil
}

// Withdraw ends a waiting approval unanswered, as its expiry does: it
// counts as no and Resolved hears answered false. It reports whether the
// approval was still waiting.
func (b *Broker) Withdraw(id string) bool {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil || !b.close(id) {
		return false
	}
	if b.resolved != nil {
		b.resolved(p.approval, wire.VerdictDeny, false)
	}
	return true
}
