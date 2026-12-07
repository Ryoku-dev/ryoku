package route

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/llm"
)

// Classes of model, weakest first, as routing asks for them.
const (
	Light    = catalog.ClassLight
	Standard = catalog.ClassStandard
	Strong   = catalog.ClassStrong
)

// How sure a rule is. A sure rule is never second-guessed by a decider in
// the ambiguous mode.
const (
	Sure   = 0.9
	Likely = 0.6
	Unsure = 0.3
)

// StateMax is the most of the last message a decider is shown, in runes.
const StateMax = 4000

// Features are what the rules and a decider read of a request. They are
// gathered with no I/O. A decider is shown Text alone: never the system
// prompt, earlier turns, tool output, pictures, headers or keys.
type Features struct {
	// Text is the last message the person wrote, cut to StateMax.
	Text string
	// System is the start of the system prompt, which only the rules read.
	System string
	// Client is the Gate client the request came from.
	Client string
	// Requested is the model name the client asked for when its mapping led
	// to the route; it may carry the harness's own class (haiku, opus).
	Requested string
	// Turns counts the person's messages; ToolResult is a request whose
	// last message is a tool's answer, a step of an agent loop.
	Turns      int
	ToolResult bool
	Tools      int
	// Reasoning is the effort asked for, MaxTokens the answer's cap.
	Reasoning string
	MaxTokens int
	Images    bool
	// Estimate is the request's size in tokens; Largest the largest window
	// among the standard and strong models that could take it.
	Estimate int
	Largest  int
}

// Need is the class of model a request needs, how sure the router is, and
// why, for the ledger.
type Need struct {
	Tier string
	Conf float64
	// By is "rules", "route", "turn" or "decider:<name>".
	By     string
	Reason string
}

func (n Need) String() string {
	return n.Tier + ": " + n.Reason + " (" + n.By + ")"
}

// A Decider is an optional model that judges a request's class. It never
// blocks an answer: any error, a timeout or a low confidence leaves the
// rules' answer standing.
type Decider interface {
	Decide(ctx context.Context, f Features) (Need, error)
	// Name names the decider in the ledger's reason.
	Name() string
	// Remote says the decider runs off this computer, so it is never asked
	// for a request that may only use local models.
	Remote() bool
}

// Decider modes.
const (
	// DecideOff never asks the decider.
	DecideOff = "off"
	// DecideAmbiguous asks it when the rules are not sure.
	DecideAmbiguous = "ambiguous"
	// DecideAlways asks it for every user turn.
	DecideAlways = "always"
)

// DeciderOptions are how the router uses a decider.
type DeciderOptions struct {
	Mode string
	// Timeout bounds one decision; Floor is the confidence below which the
	// rules' answer stands.
	Timeout time.Duration
	Floor   float64
}

// Default budgets: a hosted decider answers in about 140 ms, a local one in
// tens of milliseconds once loaded.
const (
	RemoteTimeout = 1500 * time.Millisecond
	LocalTimeout  = 800 * time.Millisecond
	DefaultFloor  = 0.55
)

// Breaker and cache sizes.
const (
	breakerFailures = 3
	breakerRest     = 2 * time.Minute
	cacheSize       = 512
	cacheKept       = 10 * time.Minute
	cacheText       = 1 << 10
	// harnesses send their side requests in bursts beside the turn's own
	maxDeciding = 4
)

// deciding is the router's decider with its breaker, cache and slots.
type deciding struct {
	mu       sync.Mutex
	d        Decider
	opts     DeciderOptions
	failures int
	openTill time.Time
	cache    *verdicts
	slots    chan struct{}
}

// SetDecider sets the decider the router asks, or none when d is nil. The
// breaker and cache start afresh.
func (r *Router) SetDecider(d Decider, opts DeciderOptions) {
	if opts.Floor <= 0 {
		opts.Floor = DefaultFloor
	}
	if opts.Timeout <= 0 {
		opts.Timeout = RemoteTimeout
	}
	if opts.Mode == "" {
		opts.Mode = DecideAmbiguous
	}
	r.deciding.mu.Lock()
	r.deciding.d, r.deciding.opts = d, opts
	r.deciding.failures, r.deciding.openTill = 0, time.Time{}
	r.deciding.cache = newVerdicts()
	r.deciding.slots = make(chan struct{}, maxDeciding)
	r.deciding.mu.Unlock()
}

// Decided says the router has a decider to ask.
func (r *Router) Decided() bool {
	r.deciding.mu.Lock()
	defer r.deciding.mu.Unlock()
	return r.deciding.d != nil
}

// decide is the class a request needs: the rules' answer, refined by the
// decider when one is set, its mode asks, the request may leave the
// computer or the decider is local, its breaker is closed and a slot is
// free. A verdict is kept for ten minutes by client and text, so every step
// of an agent loop with the same last message costs no decision.
func (r *Router) decide(ctx context.Context, f Features, localOnly bool) Need {
	need := rules(f)
	dc := &r.deciding
	dc.mu.Lock()
	d, opts, cache, slots := dc.d, dc.opts, dc.cache, dc.slots
	open := r.now().Before(dc.openTill)
	dc.mu.Unlock()
	switch {
	case d == nil, opts.Mode == DecideOff, f.Text == "":
		return need
	case opts.Mode == DecideAmbiguous && need.Conf >= Sure:
		return need
	case localOnly && d.Remote():
		return need
	case open:
		return withNote(need, "the decider is resting after failures")
	}
	key := verdictKey(f.Client, f.Text)
	if got, ok := cache.get(key, r.now()); ok {
		return got
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		return withNote(need, "the decider was busy")
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	got, err := d.Decide(ctx, f)
	if err == nil && !slices.Contains(catalog.Classes, got.Tier) {
		err = fmt.Errorf("it answered the class %q", got.Tier)
	}
	dc.mu.Lock()
	if err != nil {
		dc.failures++
		if dc.failures >= breakerFailures {
			dc.failures, dc.openTill = 0, r.now().Add(breakerRest)
		}
	} else {
		dc.failures = 0
	}
	dc.mu.Unlock()
	if err != nil {
		return withNote(need, "the decider failed")
	}
	if got.Conf < opts.Floor {
		return withNote(need, fmt.Sprintf("the decider was unsure (%.2f)", got.Conf))
	}
	got.By = "decider:" + d.Name()
	cache.put(key, got, r.now())
	return got
}

func withNote(n Need, note string) Need {
	n.Reason += "; " + note
	return n
}

func verdictKey(client, text string) [32]byte {
	if len(text) > cacheText {
		text = text[:cacheText]
	}
	return sha256.Sum256([]byte(client + "\x00" + text))
}

// verdicts is a small LRU of decisions.
type verdicts struct {
	mu    sync.Mutex
	order [][32]byte
	m     map[[32]byte]verdict
}

type verdict struct {
	need Need
	at   time.Time
}

func newVerdicts() *verdicts { return &verdicts{m: make(map[[32]byte]verdict)} }

func (v *verdicts) get(key [32]byte, now time.Time) (Need, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	got, ok := v.m[key]
	if !ok || now.Sub(got.at) >= cacheKept {
		return Need{}, false
	}
	v.touch(key)
	return got.need, true
}

func (v *verdicts) put(key [32]byte, n Need, now time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.m[key]; !ok && len(v.order) >= cacheSize {
		oldest := v.order[0]
		v.order = v.order[1:]
		delete(v.m, oldest)
	}
	v.m[key] = verdict{need: n, at: now}
	v.touch(key)
}

func (v *verdicts) touch(key [32]byte) {
	if i := slices.Index(v.order, key); i >= 0 {
		v.order = slices.Delete(v.order, i, i+1)
	}
	v.order = append(v.order, key)
}

// Signs the rules read, after Ember's: code and system work, and asks that
// need weighing.
var (
	codeSigns   = regexp.MustCompile("(?i)```|\\b(go|golang|rust|python|typescript|javascript|java|c\\+\\+|sql|bash|zsh|systemctl|journalctl|pacman|dnf|apt|xbps|make|cmake|npm|bun|deno|git|docker|kubectl|segfault|traceback|compile|compiler|build|refactor|function|stack trace|undefined:|cannot find|failed to)\\b|error\\[|error:|\\.(go|rs|py|ts|js|c|cpp|h|java|toml|yaml|yml|json|qml|sh)\\b|\\bbug\\b")
	systemSigns = regexp.MustCompile(`(?i)\b(disk|partition|bootloader|kernel|driver|systemd|runit|service|network|wi-?fi|bluetooth|package|mount|fstab|ram|cpu|gpu|battery|suspend|hibernate)\b`)
	reasonSigns = regexp.MustCompile(`(?i)\b(compare|weigh|pros and cons|trade-?offs?|plan|strategy|decide|choose between|which is better|analy[sz]e|prove|derive|architecture|design)\b`)
	chores      = regexp.MustCompile(`(?i)\b(title|summari[sz]e|summary|name this|one line|commit message|short description)\b`)
)

// rules is the always-on router: the first rule that matches decides.
func rules(f Features) Need {
	code := codeSigns.MatchString(f.Text) || systemSigns.MatchString(f.Text)
	reason := reasonSigns.MatchString(f.Text)
	runes := utf8.RuneCountInString(f.Text)
	switch {
	case f.Requested != "" && catalog.ClassOfName(f.Requested) != "":
		return Need{Tier: catalog.ClassOfName(f.Requested), Conf: Sure, By: "rules", Reason: "the harness asked for " + f.Requested}
	case f.Tools == 0 && (f.MaxTokens > 0 && f.MaxTokens <= 256 || f.MaxTokens == 0 && f.Turns == 1 && runes <= 500) &&
		(chores.MatchString(f.System) || chores.MatchString(f.Text)):
		return Need{Tier: Light, Conf: Sure, By: "rules", Reason: "housekeeping such as a title or summary"}
	case f.Reasoning == llm.EffortHigh:
		return Need{Tier: Strong, Conf: Sure, By: "rules", Reason: "high reasoning effort asked for"}
	case (f.Reasoning == llm.EffortOff || f.Reasoning == llm.EffortLow) && !code && !reason:
		if runes <= 200 && f.Tools == 0 {
			return Need{Tier: Light, Conf: Likely, By: "rules", Reason: "low reasoning effort, short message"}
		}
		return Need{Tier: Standard, Conf: Likely, By: "rules", Reason: "low reasoning effort"}
	case f.Largest > 0 && f.Estimate*10 > f.Largest*6:
		return Need{Tier: Strong, Conf: Likely, By: "rules", Reason: "a long request"}
	case reason || runes > 1500 && strings.Contains(f.Text, "?"):
		return Need{Tier: Strong, Conf: Likely, By: "rules", Reason: "weighing, planning or a long question"}
	case code || f.Tools > 0:
		return Need{Tier: Standard, Conf: Likely, By: "rules", Reason: "code, system or tool work"}
	case runes <= 200 && f.Turns <= 1 && f.Tools == 0:
		return Need{Tier: Light, Conf: Unsure, By: "rules", Reason: "a short chat"}
	}
	return Need{Tier: Standard, Conf: Unsure, By: "rules", Reason: "nothing says otherwise"}
}

// Judge is what the rules say of a request with no route, client or
// candidates, and the features they read: for a test of the decider.
func Judge(req llm.Request) (Need, Features) {
	f := features(req, Plan{})
	return rules(f), f
}

// features reads a request. Largest is filled in by the caller once the
// candidates are known.
func features(req llm.Request, plan Plan) Features {
	f := Features{
		Client: plan.Client, Requested: plan.Requested, Tools: len(req.Tools),
		Reasoning: req.Reasoning, MaxTokens: req.MaxTokens, Estimate: llm.EstimateRequest(req),
	}
	for i, m := range req.Messages {
		switch m.Role {
		case llm.RoleSystem:
			if f.System == "" {
				f.System = cut(m.Content, StateMax)
			}
		case llm.RoleUser:
			f.Turns++
			f.Images = f.Images || len(m.Images) > 0
			if strings.TrimSpace(m.Content) != "" {
				f.Text = cut(m.Content, StateMax)
			}
		}
		if i == len(req.Messages)-1 {
			f.ToolResult = m.Role == llm.RoleTool
		}
	}
	return f
}

// cut is the first n runes of s.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n])
}

// tierDistance is how far a model of class has from the class a request
// needs: the same class first, then standard, then the other end.
func tierDistance(need, class string) int {
	if need == class {
		return 0
	}
	switch need {
	case Standard:
		if class == Strong {
			return 1
		}
		return 2
	default:
		if class == Standard {
			return 1
		}
		return 2
	}
}
