package demo

import (
	"slices"
	"strings"

	"ryoku/oni/wire"
)

// A harness's own sign-in, added as a provider: Oni runs the harness over
// ACP and it answers with the person's plan. The demo has Codex signed in
// and added, and Claude Code installed but signed out, so the page shows a
// login provider at work and a preset that says what to do first.
type demoLogin struct {
	id, name, hint, note string
	ready                bool
	why                  string
	models               []listing
}

var demoLogins = []demoLogin{
	{
		id: wire.LoginCodex, name: "Codex (ChatGPT login)",
		hint:  "Uses the ChatGPT plan Codex is signed in with. No key goes to Kura.",
		note:  "Uses Codex's own ChatGPT sign-in through codex-acp; Oni keeps no key for it. It answers text and pictures, not a request's own tools.",
		ready: true,
		models: []listing{
			{"gpt-5.1-codex", "GPT-5.1 Codex", "", 400000, "no", true, true, true},
			{"gpt-5.1-codex-mini", "GPT-5.1 Codex mini", "", 400000, "no", true, true, false},
			{"gpt-5.1", "GPT-5.1", "", 400000, "no", true, true, false},
		},
	},
	{
		id: wire.LoginClaude, name: "Claude (Claude login)",
		hint: "Uses the Claude plan Claude Code is signed in with. No key goes to Kura.",
		note: "Uses Claude Code's own Claude sign-in through claude-agent-acp; Oni keeps no key for it. It answers text and pictures, not a request's own tools.",
		why:  "Claude Code is installed but signed out. Run claude in a terminal, sign in with /login, then add it here.",
		models: []listing{
			{"default", "Claude Sonnet 4.5", "", 200000, "no", true, true, false},
			{"opus", "Claude Opus 4.1", "", 200000, "no", true, true, false},
			{"haiku", "Claude Haiku 4.5", "", 200000, "no", true, false, false},
		},
	},
}

func loginOf(id string) (demoLogin, bool) {
	at := slices.IndexFunc(demoLogins, func(l demoLogin) bool { return l.id == id })
	if at < 0 {
		return demoLogin{}, false
	}
	return demoLogins[at], true
}

// SignIn makes a harness's sign-in ready, as signing in to it would.
func (d *Daemon) SignIn(id string) {
	d.locked(func() { d.gate.signedIn[id] = true })
	d.publish(wire.TopicGate)
}

func (d *Daemon) loginReady(l demoLogin) bool { return l.ready || d.gate.signedIn[l.id] }

// loginProvider is a sign-in as the provider it becomes once added.
func loginProvider(l demoLogin) wire.Provider {
	return wire.Provider{
		ID: l.id, Name: l.name, Kind: wire.ProviderLogin, Login: l.id, Tier: "credits", Protocol: "acp", Auth: "none", Keyless: true, Enabled: true,
		Note: l.note,
	}
}

// addLogin adds a sign-in as a provider with its harness's models.
func (d *Daemon) addLogin(id string) (*wire.Provider, error) {
	l, ok := loginOf(id)
	if !ok {
		return nil, invalid("%q is not a sign-in Oni can use: use codex or claude.", id)
	}
	if p := d.provider(id); p != nil {
		p.Enabled = true
		return p, nil
	}
	if !d.loginReady(l) {
		return nil, invalid("%s", l.why)
	}
	p := loginProvider(l)
	d.gate.providers = append(d.gate.providers, p)
	d.list(p, l.models)
	return &d.gate.providers[len(d.gate.providers)-1], nil
}

// visionFamilies are the families of models known to read pictures, for a
// model whose listing says nothing of it.
var visionFamilies = []string{"gemma-3", "gemma3", "llava", "-vl", "vision", "pixtral", "gpt-4o", "gpt-4.1", "gpt-5", "claude-", "gemini", "qwen2.5-omni", "omni", "minicpm-v", "moondream"}

// visionOf says whether a model reads pictures and what said so: the
// person's setting, its listing or server, or a family known for it.
func visionOf(m wire.Model, listed bool, setting string, local bool) (bool, string) {
	switch setting {
	case "yes":
		return true, "setting"
	case "no":
		return false, "setting"
	}
	if listed {
		if local {
			return true, "server"
		}
		return true, "listing"
	}
	id := strings.ToLower(m.ID)
	for _, family := range visionFamilies {
		if strings.Contains(id, family) {
			return true, "name"
		}
	}
	return false, ""
}

func init() {
	gateOp(wire.OpGateLogins, func(c *call) (any, error) {
		out := wire.GateLoginsResult{Logins: []wire.GateLogin{}}
		for _, l := range demoLogins {
			ready := c.d.loginReady(l)
			login := wire.GateLogin{ID: l.id, Name: l.name, Hint: l.hint, Ready: ready, Added: c.d.provider(l.id) != nil}
			if !ready {
				login.Why = l.why
			}
			out.Logins = append(out.Logins, login)
		}
		return out, nil
	})
}
