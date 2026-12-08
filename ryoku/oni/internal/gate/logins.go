package gate

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/logins"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// A harness sign-in as a provider: Oni runs Codex or Claude Code over ACP,
// and the harness answers with the login it already has. The Gate never
// reads, holds or forwards that login; nothing for it goes to Kura.

// LoginRunner runs the harness sign-ins; package logins has the real one.
type LoginRunner interface {
	// State says whether the harness can answer: logins.Ready,
	// logins.SignedOut or logins.Missing, and what to do when it cannot.
	State(id string) (state, why string)
	// Models are the models the harness offers, as its ACP session names
	// them, and whether its prompts take pictures.
	Models(ctx context.Context, id string) ([]catalog.Model, error)
	// Ask streams one answer from the harness's model.
	Ask(ctx context.Context, id, model string, req llm.Request, text func(string)) (llm.Usage, error)
}

// loginKind is one harness sign-in Oni knows.
type loginKind struct {
	id, name, hint, note string
}

// loginKinds are the harness sign-ins a person may add, in the order shown.
var loginKinds = []loginKind{
	{
		id: wire.LoginCodex, name: "Codex (ChatGPT login)",
		hint: "Answers with the ChatGPT sign-in Codex already has on this computer.",
		note: "Uses Codex's own ChatGPT sign-in through codex-acp; Oni keeps no key for it. It answers text and pictures, not a request's own tools.",
	},
	{
		id: wire.LoginClaude, name: "Claude (Claude login)",
		hint: "Answers with the Claude sign-in Claude Code already has on this computer.",
		note: "Uses Claude Code's own Claude sign-in through claude-agent-acp; Oni keeps no key for it. It answers text and pictures, not a request's own tools.",
	},
}

func findLoginKind(id string) (loginKind, bool) {
	i := slices.IndexFunc(loginKinds, func(k loginKind) bool { return k.id == id })
	if i < 0 {
		return loginKind{}, false
	}
	return loginKinds[i], true
}

// loginRecord is a sign-in the person added, with their model settings.
type loginRecord struct {
	ID       string                          `json:"id"`
	Settings map[string]catalog.ModelSetting `json:"settings,omitempty"`
}

// How long what a harness said of itself stands: its state, and its
// models, which take starting the harness to read.
const (
	loginStateTTL  = 15 * time.Second
	loginModelsTTL = 10 * time.Minute
	loginListLimit = 30 * time.Second
)

// loginBook keeps what each harness last said.
type loginBook struct {
	mu     sync.Mutex
	states map[string]loginState
	models map[string]loginModels
}

type loginState struct {
	state, why string
	at         time.Time
}

type loginModels struct {
	models  []catalog.Model
	at      time.Time
	reading bool
}

// loginState is what the harness of a sign-in says now, at most
// loginStateTTL old.
func (g *Gate) loginState(id string) (state, why string) {
	now := g.now()
	b := &g.logins
	b.mu.Lock()
	if s, ok := b.states[id]; ok && now.Sub(s.at) < loginStateTTL {
		b.mu.Unlock()
		return s.state, s.why
	}
	b.mu.Unlock()
	state, why = g.loginRunner.State(id)
	b.mu.Lock()
	if b.states == nil {
		b.states = map[string]loginState{}
	}
	b.states[id] = loginState{state, why, now}
	b.mu.Unlock()
	return state, why
}

// loginModelList is the models last read from a sign-in's harness, and
// starts reading them again in the background when they are stale. A
// harness that cannot answer is not started.
func (g *Gate) loginModelList(id string, ready bool) []catalog.Model {
	now := g.now()
	b := &g.logins
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.models == nil {
		b.models = map[string]loginModels{}
	}
	m := b.models[id]
	if ready && !m.reading && (m.at.IsZero() || now.Sub(m.at) >= loginModelsTTL) {
		m.reading = true
		b.models[id] = m
		g.background(func(ctx context.Context) { g.readLoginModels(ctx, id) })
	}
	return m.models
}

// readLoginModels asks a sign-in's harness for its models and keeps them;
// a harness that does not answer keeps what was read before.
func (g *Gate) readLoginModels(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(ctx, loginListLimit)
	defer cancel()
	models, err := g.loginRunner.Models(ctx, id)
	b := &g.logins
	b.mu.Lock()
	m := b.models[id]
	m.reading, m.at = false, g.now()
	if err == nil {
		m.models = models
	}
	b.models[id] = m
	b.mu.Unlock()
	if err == nil {
		g.notifyStatus()
	}
}

// forgetLogin drops what a removed sign-in's harness said.
func (g *Gate) forgetLogin(id string) {
	g.logins.mu.Lock()
	delete(g.logins.states, id)
	delete(g.logins.models, id)
	g.logins.mu.Unlock()
}

// loginProviders are the sign-ins the person added, as providers with
// the models last read and the person's settings applied.
func (g *Gate) loginProviders() []catalog.Provider {
	g.mu.Lock()
	records := make([]loginRecord, len(g.cfg.Logins))
	for i, r := range g.cfg.Logins {
		records[i] = loginRecord{ID: r.ID, Settings: maps.Clone(r.Settings)}
	}
	g.mu.Unlock()
	out := make([]catalog.Provider, 0, len(records))
	for _, r := range records {
		kind, ok := findLoginKind(r.ID)
		if !ok {
			continue
		}
		state, _ := g.loginState(r.ID)
		p := catalog.Provider{
			ID: kind.id, Name: kind.name, Tier: catalog.TierCredits, Protocol: catalog.ProtocolACP,
			Auth: catalog.AuthNone, Keyless: true, Note: kind.note, Settings: r.Settings,
			Models: slices.Clone(g.loginModelList(r.ID, state == logins.Ready && !g.disabled(r.ID))),
		}
		out = append(out, catalog.Settle(p))
	}
	return out
}

// loginSource is the Gate's sign-ins as the router asks for them.
type loginSource struct{ g *Gate }

func (s loginSource) Logins() []route.Login {
	var out []route.Login
	for _, p := range s.g.loginProviders() {
		state, why := s.g.loginState(p.ID)
		out = append(out, route.Login{Provider: p, Ready: state == logins.Ready, Why: why})
	}
	return out
}

func (s loginSource) Ask(ctx context.Context, login, model string, req llm.Request, text func(string)) (llm.Usage, error) {
	usage, err := s.g.loginRunner.Ask(ctx, login, model, req, text)
	if err != nil {
		if auth, ok := err.(*logins.AuthError); ok {
			// the sign-in is gone: say so at once, not after the state ages
			s.g.logins.mu.Lock()
			delete(s.g.logins.states, login)
			s.g.logins.mu.Unlock()
			return usage, &route.AuthError{Message: auth.Message}
		}
	}
	return usage, err
}

// Logins are the harness sign-ins a person may add, whether each can
// answer now and whether it is added.
func (g *Gate) Logins() wire.GateLoginsResult {
	g.mu.Lock()
	added := make(map[string]bool, len(g.cfg.Logins))
	for _, r := range g.cfg.Logins {
		added[r.ID] = true
	}
	g.mu.Unlock()
	out := wire.GateLoginsResult{Logins: make([]wire.GateLogin, 0, len(loginKinds))}
	for _, k := range loginKinds {
		state, why := g.loginState(k.id)
		out.Logins = append(out.Logins, wire.GateLogin{ID: k.id, Name: k.name, Hint: k.hint, Ready: state == logins.Ready, Why: why, Added: added[k.id]})
	}
	return out
}

// putLoginLocked adds a sign-in as a provider, or keeps the one added. The
// caller holds g.mu.
func (g *Gate) putLoginLocked(in wire.Provider) (string, error) {
	id := strings.ToLower(strings.TrimSpace(in.Login))
	if id == "" {
		id = strings.ToLower(strings.TrimSpace(in.ID))
	}
	if _, ok := findLoginKind(id); !ok {
		return "", invalid(fmt.Sprintf("%q is not a sign-in Oni can use: use %s or %s.", id, wire.LoginCodex, wire.LoginClaude))
	}
	if slices.ContainsFunc(g.cfg.Custom, func(p catalog.Provider) bool { return p.ID == id }) {
		return "", invalid(fmt.Sprintf("A provider you added already has the id %s; rename or remove it first.", id))
	}
	if !slices.ContainsFunc(g.cfg.Logins, func(r loginRecord) bool { return r.ID == id }) {
		g.cfg.Logins = append(g.cfg.Logins, loginRecord{ID: id})
	}
	return id, nil
}

// loginIndexLocked is the place of an added sign-in, -1 for none. The
// caller holds g.mu.
func (g *Gate) loginIndexLocked(id string) int {
	return slices.IndexFunc(g.cfg.Logins, func(r loginRecord) bool { return r.ID == id })
}

// loginHealth is the one word for a sign-in that is on.
func (g *Gate) loginHealth(id string) string {
	switch state, _ := g.loginState(id); state {
	case logins.SignedOut:
		return "signed out"
	case logins.Missing:
		return "not installed"
	}
	return ""
}
