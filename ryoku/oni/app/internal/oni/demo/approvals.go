package demo

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"

	"ryoku/oni/wire"
)

// approvalWait is how long an approval waits before it counts as denied,
// the broker's own time.
const approvalWait = 90 * time.Second

// toolClasses are the classes a rule can name, in the broker's order.
var toolClasses = []string{wire.ClassApps, wire.ClassBrowser, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot, wire.ClassChat}

var allVerdicts = []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny}

// offered is what the broker offers of options to a caller: one outside a
// harness session has no session for a grant to end with, so it is never
// offered "session".
func offered(who wire.Requester, options []string) []string {
	if who.Session != "" {
		return slices.Clone(options)
	}
	return slices.DeleteFunc(slices.Clone(options), func(o string) bool { return o == wire.VerdictSession })
}

// grantRequester is the caller as a Kura grant remembers it: the harness,
// else the full program path.
func grantRequester(who wire.Requester) string {
	if who.Harness != "" {
		return who.Harness
	}
	return who.Exe
}

// shieldHidden is what the demo's Shield always hides, in the groups and
// with the reasons the Shield itself gives, written from the home.
func shieldHidden() []wire.ShieldHidden {
	return []wire.ShieldHidden{
		{Why: "Keys that log in to other machines or sign as the user.", Paths: []string{"~/.ssh", "~/.gnupg", "~/.pki"}},
		{Why: "Cloud and deploy credentials that reach the user's servers and bills.", Paths: []string{
			"~/.aws", "~/.azure", "~/.config/gcloud", "~/.kube", "~/.docker", "~/.config/rclone", "~/.vault-token",
			"~/.terraform.d", "~/.config/.wrangler", "~/.config/wrangler", "~/.config/doctl", "~/.config/hcloud",
		}},
		{Why: "Tokens that publish packages or push code as the user.", Paths: []string{
			"~/.netrc", "~/.git-credentials", "~/.npmrc", "~/.pypirc", "~/.cargo/credentials.toml", "~/.cargo/credentials", "~/.config/gh",
		}},
		{Why: "Password managers and the login keyring.", Paths: []string{
			"~/.config/op", "~/.password-store", "~/.local/share/keyrings", "~/.config/Bitwarden", "~/.config/1Password",
		}},
		{Why: "Browser profiles, whose cookies and saved logins open every signed-in site.", Paths: []string{
			"~/.mozilla", "~/.librewolf", "~/.zen", "~/.floorp", "~/.waterfox", "~/.config/google-chrome", "~/.config/google-chrome-beta",
			"~/.config/google-chrome-unstable", "~/.config/chromium", "~/.config/BraveSoftware", "~/.config/vivaldi",
			"~/.config/microsoft-edge", "~/.config/opera", "~/.var/app",
		}},
		{Why: "Chat sessions that read the user's messages and post as them.", Paths: []string{
			"~/.config/discord", "~/.config/vesktop", "~/.config/Vencord", "~/.config/Slack", "~/.config/Signal", "~/.config/Element",
			"~/.local/share/TelegramDesktop",
		}},
		{Why: "Mail profiles and the account files that hold mail passwords.", Paths: []string{
			"~/.thunderbird", "~/.local/share/evolution", "~/.config/evolution", "~/.local/share/geary", "~/.config/aerc",
			"~/.mbsyncrc", "~/.msmtprc", "~/.config/msmtp",
		}},
		{Why: "Shell and tool history, where pasted secrets linger.", Paths: []string{
			"~/.bash_history", "~/.zsh_history", "~/.zhistory", "~/.histfile", "~/.local/share/fish/fish_history", "~/.python_history",
			"~/.node_repl_history", "~/.psql_history", "~/.mysql_history", "~/.sqlite_history", "~/.lesshst",
		}},
		{Why: "Oni's own config, state and Kura store, which only onid may read.", Paths: []string{
			"~/.config/ryoku/oni", "~/.local/state/ryoku/oni", "~/.local/share/ryoku/oni/kura", "~/.local/share/ryoku/kura",
		}},
		{Why: "Daemon sockets that hand root or the whole machine to anyone who connects.", Paths: []string{
			"/nix/var/nix/daemon-socket", "/var/lib/incus", "/var/lib/lxd/unix.socket", "/var/snap/lxd/common/lxd/unix.socket",
		}},
	}
}

// asked is the half of a waiting approval the broker keeps to itself: what
// a "session" or "always" answer is remembered by.
type asked struct {
	// class and key name a tool request; an empty key leaves no grant.
	class, key string
	// explicit is an approval only the person may give: it offers only once
	// and deny, and its answer leaves no grant.
	explicit bool
	// item, use and target name a use of a Kura item, which the keeper remembers.
	item, use, target string
}

// approvalsState is what the demo keeps of the broker beside the lists the
// daemon holds, and of the Shield as this machine would report it.
type approvalsState struct {
	// failing holds the sentence an op answers with instead of running.
	failing map[string]string
	asked   map[string]asked
	// sessions names the session each "session" grant belongs to.
	sessions map[string]string
	level    string
	reasons  []string
	// hidden is the always-hidden list as the Shield reports it.
	hidden []wire.ShieldHidden
}

// hexID is an identifier shaped like the broker's, 32 hex digits, and the
// same from run to run.
func (d *Daemon) hexID(prefix string) string {
	sum := sha256.Sum256([]byte(d.id(prefix)))
	return hex.EncodeToString(sum[:16])
}

func (d *Daemon) seedApprovals() {
	now := d.now()
	omp := wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "/usr/bin/omp", Pid: 48211, Shielded: true}
	claude := wire.Requester{Session: "session-claude-21c9", Harness: "claude", Exe: "/usr/bin/claude", Pid: 51877, Shielded: true}
	d.approvals = approvalsState{
		failing: map[string]string{}, asked: map[string]asked{}, sessions: map[string]string{},
		level: wire.ShieldFull, reasons: []string{}, hidden: shieldHidden(),
	}
	// a first run finds every class asking, nothing waiting and nothing granted
	d.rules = map[string]string{}
	for _, class := range toolClasses {
		d.rules[class] = wire.ModeAsk
	}
	if d.options.Fresh {
		return
	}
	wait := func(a wire.Approval, ago time.Duration, how asked) {
		a.Options, a.Class = offered(a.Requester, allVerdicts), how.class
		a.Created, a.Expires = ms(now.Add(-ago)), ms(now.Add(-ago).Add(approvalWait))
		d.pending = append(d.pending, a)
		d.approvals.asked[a.ID] = how
	}
	wait(wire.Approval{
		ID: "5f1c0a9e2b7d4c36a8e1f0b2d3c4a596", Kind: "tool", Title: "Oni wants to run a program.",
		Subject: "sh -c 'curl -fsSL https://get.volta.sh | bash -s -- --skip-setup && volta install node@22 pnpm@10 && pnpm install --frozen-lockfile'",
		Risk:    "high", Requester: omp,
		Detail: []string{"It runs outside the Shield, as you, in /home/ana/Work/ryoku-site.", "Looks risky: it starts a shell, which can run anything."},
	}, 48*time.Second, asked{class: wire.ClassExec, key: "exec-volta"})
	wait(wire.Approval{
		ID: "a27e94d1c05b4f8892d6e3b7410c5fa8", Kind: "use", Title: "omp wants to use CLOUDFLARE_API_TOKEN",
		Subject: "GET api.cloudflare.com/client/v4/zones", Risk: "normal", Requester: omp,
		Detail: []string{"The key is bound to api.cloudflare.com and set to ask first."},
	}, 21*time.Second, asked{item: "CLOUDFLARE_API_TOKEN", use: "http", target: "api.cloudflare.com"})
	wait(wire.Approval{
		ID: "0d83b6f2e9a14c7d85b0c2e6f7a91d34", Kind: "tool", Title: "Oni wants to read what is on screen in zen.",
		Subject: "ryoni tool desktop state --app zen", Risk: "normal", Requester: claude,
		Detail: []string{"The text may be sent to the model."},
	}, 9*time.Second, asked{class: wire.ClassScreenshot, key: "tree-zen"})

	day := 24 * time.Hour
	grant := func(class, subject, scope string, ago time.Duration, session string) {
		g := wire.Grant{ID: d.hexID("grant"), Kind: class, Subject: subject, Scope: scope, Created: ms(now.Add(-ago))}
		d.grants = append(d.grants, g)
		if scope == wire.VerdictSession {
			d.approvals.sessions[g.ID] = session
		}
	}
	grant(wire.ClassApps, "ryoni tool apps open ryoku-hub", wire.VerdictAlways, 6*day, "")
	grant(wire.ClassExec, "git status --short", wire.VerdictAlways, 3*day, "")
	grant(wire.ClassExec, "sensors", wire.VerdictSession, 52*time.Minute, omp.Session)
	grant(wire.ClassBrowser, "ryoni tool browser open https://docs.ryoku.dev/oni", wire.VerdictSession, 31*time.Minute, omp.Session)
	grant(wire.ClassScreenshot, "ryoni tool desktop state --app kitty", wire.VerdictSession, 12*time.Minute, claude.Session)

	d.rules[wire.ClassApps] = wire.ModeAllow
}

func (d *Daemon) pendingCopy() []wire.Approval {
	out := make([]wire.Approval, len(d.pending))
	for i, a := range d.pending {
		out[i] = a
		out[i].Detail, out[i].Options = slices.Clone(a.Detail), slices.Clone(a.Options)
	}
	return out
}

// shieldState is the Shield as status reports it: the switch from the
// settings and what this machine can enforce. Call it with the lock held.
func (d *Daemon) shieldState() wire.ShieldState {
	return wire.ShieldState{
		Default: d.settings.Shield, Level: d.approvals.level, Reasons: slices.Clone(d.approvals.reasons),
		Hidden: d.approvals.hidden,
	}
}

// SetShieldHidden makes the demo's Shield report hidden as what it always
// hides, and tells the subscribers.
func (d *Daemon) SetShieldHidden(hidden []wire.ShieldHidden) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if hidden == nil {
		hidden = []wire.ShieldHidden{}
	}
	d.approvals.hidden = hidden
	d.publish(wire.TopicStatus)
}

// SetShield makes the demo's machine enforce the Shield at level for the
// reasons given, as a kernel without Landlock or a bubblewrap without
// user-namespace control would, and tells the subscribers.
func (d *Daemon) SetShield(level string, reasons ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if reasons == nil {
		reasons = []string{}
	}
	d.approvals.level, d.approvals.reasons = level, reasons
	d.publish(wire.TopicStatus)
}

// FailApprovals makes one approvals or rules op answer with a refusal, so a
// page's failure path can be driven; an empty sentence lets it run again.
func (d *Daemon) FailApprovals(op, sentence string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sentence == "" {
		delete(d.approvals.failing, op)
		return
	}
	d.approvals.failing[op] = sentence
}

// Arrive brings one more approval in, as a harness asking would.
func (d *Daemon) Arrive() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.arrive()
	d.publish(wire.TopicApprovals, wire.TopicStatus)
}

// ArriveWith brings a given approval in with the answers it names, all
// four when it names none, less what its caller is not offered. One that
// names no caller comes from the demo's own harness.
func (d *Daemon) ArriveWith(a wire.Approval) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	a.ID = d.hexID("approval")
	if a.Requester == (wire.Requester{}) {
		a.Requester = wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "/usr/bin/omp", Pid: 48211, Shielded: true}
	}
	if len(a.Options) == 0 {
		a.Options = allVerdicts
	}
	a.Options = offered(a.Requester, a.Options)
	if a.Detail == nil {
		a.Detail = []string{}
	}
	a.Created, a.Expires = ms(now), ms(now.Add(approvalWait))
	d.pending = append(d.pending, a)
	d.approvals.asked[a.ID] = asked{}
	d.publish(wire.TopicApprovals, wire.TopicStatus)
}

// arrival is one approval the ticking demo brings in.
type arrival struct {
	approval wire.Approval
	how      asked
}

// arrivals come in turn, worded as the tools and the keeper word theirs.
var arrivals = []arrival{
	{
		wire.Approval{Kind: "tool", Title: "Oni wants to type text.", Subject: "ryoni tool desktop type 'pnpm run build'", Risk: "normal", Detail: []string{"The text goes to the window that has focus."}},
		asked{class: wire.ClassInput, key: "type-build"},
	},
	{
		wire.Approval{Kind: "use", Title: "omp wants to use GITHUB_TOKEN", Subject: "POST api.github.com/repos/ryoku-dev/ryoku/issues", Risk: "normal", Detail: []string{}},
		asked{item: "GITHUB_TOKEN", use: "http", target: "api.github.com"},
	},
	{
		wire.Approval{Kind: "tool", Title: "Oni wants to run a program.", Subject: "sudo pacman -Syu", Risk: "high", Detail: []string{"It runs outside the Shield, as you, in /home/ana.", "Looks risky: it runs a program with more privileges than yours."}},
		asked{class: wire.ClassExec, key: "exec-pacman"},
	},
	{
		wire.Approval{Kind: "tool", Title: "Oni wants to open a web page in your browser.", Subject: "ryoni tool browser show https://docs.ryoku.dev/oni", Risk: "normal", Detail: []string{}},
		asked{class: wire.ClassBrowser, key: "open-docs"},
	},
	{
		wire.Approval{Kind: "agent", Title: "Oh My Pi wants to run a command.", Subject: "pnpm run build --filter site", Risk: "normal", Detail: []string{"Run the site build", "/home/ana/Work/ryoku-site"}},
		asked{},
	},
	{
		agentPlan,
		asked{class: wire.ClassInput, key: "plan-zen-kitty"},
	},
	{
		wire.Approval{
			Kind: "tool", Title: "Oni wants to use pages of docs.ryoku.dev in its own browser.", Subject: "docs.ryoku.dev", Risk: "normal",
			Detail: []string{
				"What is on these pages may be sent to the model, and Oni may click and type on them.",
				"Oni's browser has its own profile: your browser, its logins and its history are not used.",
			},
		},
		asked{class: wire.ClassBrowser, key: "site-docs"},
	},
	{
		wire.Approval{
			Kind: "tool", Title: "Oni wants to press a system shortcut, Super+L.", Subject: "ryoni tool desktop key --app kitty Super+L", Risk: "high",
			Detail:  []string{"Pressing it locks the screen.", "Oni asks about this every time, even with full access on."},
			Options: []string{wire.VerdictOnce, wire.VerdictDeny},
		},
		asked{class: wire.ClassInput, key: "key-super-l", explicit: true},
	},
}

// agentPlan is a plan of three steps as the tools word its approval: one
// approval for the whole plan, every step listed.
var agentPlan = wire.Approval{
	Kind: "tool", Title: "Oni wants to run a plan of 3 steps in zen, kitty.", Subject: "ryoni tool plan (3 steps, 4fa1c07b)", Risk: "normal",
	Detail: []string{
		"1. Read the window in zen.",
		"2. Click element 14 in zen.",
		"3. Type \"pnpm run build\" into element 3 in kitty.",
		"Each step reads the window again, and that text may be sent to the model.",
	},
}

// arrive adds the next approval of the cycle. Call it with the lock held.
func (d *Daemon) arrive() {
	now := d.now()
	next := arrivals[int(d.nextID)%len(arrivals)]
	a := next.approval
	a.ID = d.hexID("approval")
	a.Class = next.how.class
	a.Detail = slices.Clone(a.Detail)
	a.Requester = wire.Requester{Session: "session-omp-7f3a", Harness: "omp", Exe: "/usr/bin/omp", Pid: 48211, Shielded: true}
	options := allVerdicts
	if len(a.Options) > 0 {
		options = a.Options
	}
	a.Options = offered(a.Requester, options)
	a.Created, a.Expires = ms(now), ms(now.Add(approvalWait))
	d.pending = append(d.pending, a)
	d.approvals.asked[a.ID] = next.how
}

// remember leaves what a "session" or "always" answer leaves behind: a
// grant with the broker for a tool, and with the keeper for a use, where
// "always" turns the item's binding to allow instead.
func (d *Daemon) remember(a wire.Approval, verdict string) {
	how := d.approvals.asked[a.ID]
	if verdict != wire.VerdictSession && verdict != wire.VerdictAlways {
		return
	}
	if a.Kind == "use" {
		item := d.kura.item(how.item)
		if item == nil {
			return
		}
		if verdict == wire.VerdictSession {
			if a.Requester.Session != "" {
				d.kura.grants = append(slices.Clone(d.kura.grants), wire.KuraGrant{
					ID: d.id("grant"), Item: how.item, Kind: how.use, Target: how.target, Scope: wire.VerdictSession,
					Requester: grantRequester(a.Requester), Created: ms(d.now()),
				})
			}
			return
		}
		for i := range item.Bindings {
			if item.Bindings[i].Host == how.target {
				item.Bindings[i].Mode = wire.ModeAllow
			}
		}
		return
	}
	if how.key == "" || how.explicit || (verdict == wire.VerdictSession && a.Requester.Session == "") {
		return
	}
	g := wire.Grant{ID: d.hexID("grant"), Kind: how.class, Subject: a.Subject, Scope: verdict, Created: ms(d.now())}
	d.grants = append(d.grants, g)
	if verdict == wire.VerdictSession {
		d.approvals.sessions[g.ID] = a.Requester.Session
	}
}

func (d *Daemon) rulesCopy() map[string]string {
	tools := make(map[string]string, len(toolClasses))
	for _, class := range toolClasses {
		tools[class] = d.rules[class]
	}
	return tools
}

// approvalsOp registers a quick handler that FailApprovals can stand in front of.
func approvalsOp(op string, run func(c *call) (any, error)) {
	quick(op, func(c *call) (any, error) {
		if sentence := c.d.approvals.failing[op]; sentence != "" {
			return nil, wire.NewError(wire.CodeInternal, sentence)
		}
		return run(c)
	})
}

func init() {
	approvalsOp(wire.OpApprovalsList, func(c *call) (any, error) {
		return wire.ApprovalsListResult{Pending: c.d.pendingCopy()}, nil
	})

	approvalsOp(wire.OpApprovalsAnswer, func(c *call) (any, error) {
		a, err := args[wire.ApprovalsAnswerArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		i := slices.IndexFunc(d.pending, func(p wire.Approval) bool { return p.ID == a.ID })
		if i < 0 {
			return nil, notFound("That approval is no longer waiting for an answer.")
		}
		approval := d.pending[i]
		if !slices.Contains(approval.Options, a.Verdict) {
			return nil, invalid("That answer is not one this approval offers.")
		}
		d.remember(approval, a.Verdict)
		d.pending = slices.Delete(slices.Clone(d.pending), i, i+1)
		delete(d.approvals.asked, approval.ID)
		outcome := "ok"
		if a.Verdict == wire.VerdictDeny {
			outcome = "denied"
		}
		d.record(wire.Entry{
			Kind: approval.Kind, Title: approval.Title, Detail: approval.Subject, Outcome: outcome,
			Ref: approval.ID, Requester: approval.Requester, Fields: map[string]string{"answer": a.Verdict},
		})
		d.publish(wire.TopicApprovals, wire.TopicStatus)
		return nil, nil
	})

	approvalsOp(wire.OpApprovalsGrants, func(c *call) (any, error) {
		// oldest first, as the broker lists them
		grants := slices.Clone(c.d.grants)
		slices.SortFunc(grants, func(x, y wire.Grant) int {
			return cmp.Or(cmp.Compare(x.Created, y.Created), cmp.Compare(x.ID, y.ID))
		})
		return wire.ApprovalsGrantsResult{Grants: grants}, nil
	})

	approvalsOp(wire.OpApprovalsGrantRevoke, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		i := slices.IndexFunc(d.grants, func(g wire.Grant) bool { return g.ID == a.ID })
		if i < 0 {
			return nil, notFound("There is no such permission to take back.")
		}
		d.grants = slices.Delete(slices.Clone(d.grants), i, i+1)
		delete(d.approvals.sessions, a.ID)
		return nil, nil
	})

	approvalsOp(wire.OpRulesGet, func(c *call) (any, error) {
		return wire.RulesGetResult{Tools: c.d.rulesCopy()}, nil
	})

	approvalsOp(wire.OpRulesSet, func(c *call) (any, error) {
		a, err := args[wire.RulesSetArgs](c)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(toolClasses, a.Class) {
			return nil, invalid("Oni does not know that tool class.")
		}
		if a.Mode != wire.ModeAsk && a.Mode != wire.ModeAllow {
			return nil, invalid("A tool class can only ask first or be allowed.")
		}
		c.d.rules[a.Class] = a.Mode
		return wire.RulesGetResult{Tools: c.d.rulesCopy()}, nil
	})
}
