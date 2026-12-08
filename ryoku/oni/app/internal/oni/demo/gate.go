package demo

import (
	"fmt"
	"maps"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// gateState is the Gate: its switch, what it knows and what it counted.
type gateState struct {
	on            bool
	port          int
	savers        string
	stickyMinutes int
	providers     []wire.Provider
	models        []wire.Model
	routes        []wire.Route
	clients       []wire.Client
	usage         usage
	// rows is the recent-request ring, newest first.
	rows []wire.RequestRow
	// stopped names the local servers nothing is listening at.
	stopped map[string]bool
	// refused is why Oni will not reach a local server, by its id.
	refused map[string]string
	// rests is why a provider waits, by its id; its CoolUntil says how long.
	rests map[string]string
	// tested holds the tools tests that still stand, by provider/model.
	tested map[string]wire.GateToolsTestResult
	// decider is the decision model and the local runtime.
	decider deciderState
	// failing holds the sentence an op answers with instead of running.
	failing map[string]string
	// signedIn holds the harness sign-ins made ready since the demo started.
	signedIn map[string]bool
}

const (
	rowRing = 1000
	// the Gate's own bounds, as the daemon keeps them
	maxSticky  = 240
	maxTargets = 32
	maxMapping = 64
	modelPage  = 100
	modelPages = 1000
)

// maxModelIDs bounds one lookup of models by id.
const maxModelIDs = 64

var (
	routeIDRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
	firstRoutes = []string{"auto", "fast", "smart", "local"}
)

// hostPort is the host an address names, with its port: what a person
// recognises and what consent is given for.
func hostPort(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

func (d *Daemon) seedGate() {
	now := d.now()
	d.gate = gateState{
		on: true, port: 4102, savers: wire.SaversSafe, stickyMinutes: 30,
		stopped:  map[string]bool{localDesk: true},
		rests:    map[string]string{groqID: "rate limit"},
		failing:  map[string]string{},
		refused:  map[string]string{},
		signedIn: map[string]bool{},
		tested: map[string]wire.GateToolsTestResult{
			openRouter + "/moonshotai/kimi-k2": {ID: openRouter + "/moonshotai/kimi-k2", Tested: true, Tools: true, Ms: 1180, At: ms(now.Add(-2 * time.Hour))},
		},
	}
	d.gate.decider = seedDecider()
	d.gate.providers = seedProviders(now)
	d.gate.models = seedModels(d.gate.providers)
	// Codex's sign-in was added as a provider; Claude's waits to be signed in
	if _, err := d.addLogin(wire.LoginCodex); err != nil {
		panic(err)
	}
	d.gate.routes = []wire.Route{
		{ID: "auto", Name: "Auto", Builtin: true, Targets: []string{}},
		{ID: "fast", Name: "Fast", Builtin: true, Targets: []string{cerebrasID + "/llama3.1-8b", groqID + "/llama-3.1-8b-instant", localMain + "/gemma-3-4b-it-q4_0"}},
		{ID: "smart", Name: "Smart", Builtin: true, Targets: []string{openRouter + "/anthropic/claude-sonnet-4.5", cerebrasID + "/gpt-oss-120b", groqID + "/llama-3.3-70b-versatile", openRouter + "/qwen/qwen3-coder"}},
		{ID: "local", Name: "Local", Builtin: true, LocalOnly: true, Targets: []string{}},
		{ID: "review", Name: "Review", Targets: []string{openRouter + "/deepseek/deepseek-r1", openRouter + "/anthropic/claude-sonnet-4.5"}},
	}
	day := 24 * time.Hour
	d.gate.clients = []wire.Client{
		{ID: "omp", Name: "Oh My Pi", Harness: "omp", Created: ms(now.Add(-21 * day)), LastUsed: ms(now.Add(-2 * time.Minute)), Durable: true,
			Mapping: map[string]string{"*": "route:smart", "small": "route:fast"}},
		{ID: "claude", Name: "Claude Code", Harness: "claude", Created: ms(now.Add(-21 * day)), LastUsed: ms(now.Add(-40 * time.Second)), Durable: true, Passthrough: true,
			Mapping: map[string]string{"opus": "native", "sonnet": "native", "haiku": "route:fast", "*": "route:auto", "fallback": "route:smart"}},
		{ID: "zed", Name: "Zed editor", Created: ms(now.Add(-9 * day)), LastUsed: ms(now.Add(-3 * time.Hour)), Durable: true,
			Mapping: map[string]string{"*": "route:auto"}},
	}
	d.gate.usage = seedUsage(now)
	d.gate.rows = d.seedRows(now)
	if d.options.Fresh {
		d.firstRunGate()
	}
}

// firstRunGate is the Gate as a new install has it: the two default
// llama.cpp addresses listed and off, one of them answering, no endpoint
// added, no decider, the built-in routes in automatic order, no client and
// nothing sent yet.
func (d *Daemon) firstRunGate() {
	g := &d.gate
	kept := make([]wire.Provider, 0, 2)
	for _, p := range g.providers {
		if p.ID != localMain && p.ID != localNew {
			continue
		}
		// nothing is on until it is chosen, a server on this machine included
		p.Enabled = false
		kept = append(kept, p)
	}
	g.providers, g.models = kept, seedModels(kept)
	g.stopped = map[string]bool{localNew: true}
	g.rests, g.tested = map[string]string{}, map[string]wire.GateToolsTestResult{}
	g.decider = deciderState{settings: wire.GateDeciderSettings{Mode: "ambiguous"}}
	for i := range g.models {
		g.models[i].Favourite = false
	}
	g.routes = []wire.Route{
		{ID: "auto", Name: "Auto", Builtin: true, Targets: []string{}},
		{ID: "fast", Name: "Fast", Builtin: true, Targets: []string{}},
		{ID: "smart", Name: "Smart", Builtin: true, Targets: []string{}},
		{ID: "local", Name: "Local", Builtin: true, LocalOnly: true, Targets: []string{}},
	}
	g.clients = []wire.Client{}
	for f := range g.usage.hours {
		clear(g.usage.hours[f])
	}
	g.rows = nil
}

// RefuseLocal makes Oni distrust what listens at a local server's address,
// with the sentence it says why; an empty sentence trusts it again.
func (d *Daemon) RefuseLocal(id, sentence string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sentence == "" {
		delete(d.gate.refused, id)
	} else {
		d.gate.refused[id] = sentence
	}
	d.publish(wire.TopicGate)
}

// privateHost reports an address on this computer or a private network.
func privateHost(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(address)
}

// FailGate makes one gate op answer with a refusal, so a caller's failure
// path can be driven; an empty sentence lets the op run again.
func (d *Daemon) FailGate(op, sentence string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sentence == "" {
		delete(d.gate.failing, op)
		return
	}
	d.gate.failing[op] = sentence
}

// gateOp registers a quick gate handler that FailGate can stand in front of.
func gateOp(op string, run func(c *call) (any, error)) {
	quick(op, func(c *call) (any, error) {
		if sentence := c.d.gate.failing[op]; sentence != "" {
			return nil, wire.NewError(wire.CodeInternal, sentence)
		}
		return run(c)
	})
}

// gateStatus is the Gate in full. Call it with the lock held.
func (d *Daemon) gateStatus() wire.GateStatus {
	g := &d.gate
	st := wire.GateStatus{
		On: g.on, Listening: g.on, Port: g.port, Savers: g.savers, StickyMinutes: g.stickyMinutes,
		Models: len(g.models), Clients: len(g.clients), Wired: []string{},
		KuraLocked: d.kura.exists && d.kura.locked,
	}
	if g.on {
		st.Endpoint = fmt.Sprintf("http://127.0.0.1:%d", g.port)
	}
	for _, p := range g.providers {
		if p.Enabled {
			st.Providers++
		}
	}
	for _, h := range d.harnesses {
		if h.Wired {
			st.Wired = append(st.Wired, h.ID)
		}
	}
	return st
}

// defaultKeyItem is the Kura item a provider's key is kept under unless the
// user named another: its id in capitals followed by _API_KEY.
func defaultKeyItem(id string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(id)) + "_API_KEY"
}

// keyState is what Kura holds for a provider right now.
func (d *Daemon) keyState(p *wire.Provider) string {
	if p.Keyless {
		return "none"
	}
	return d.kura.gateKeyState(p.Key, p.BaseURL)
}

// gateKeyState is what the Gate hears of item for a request to address, as
// the daemon says it: missing, locked, unbound when the key or variable is
// not bound to the address's host, or stored.
func (k *kuraState) gateKeyState(item, address string) string {
	it := k.item(item)
	switch {
	case it == nil || it.Kind == "login" || it.Kind == "variable" && it.Set != "":
		return "missing"
	case k.locked:
		return "locked"
	case !boundAt(it.Bindings, address):
		return "unbound"
	}
	return "stored"
}

// boundAt reports a host binding that takes address's host.
func boundAt(bindings []wire.Binding, address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Host)
	if p := u.Port(); u.Scheme == "https" && p == "443" || u.Scheme == "http" && p == "80" {
		host = strings.ToLower(u.Hostname())
	}
	for _, b := range bindings {
		if b.Kind != "host" {
			continue
		}
		suffix, wildcard := strings.CutPrefix(b.Host, "*")
		if b.Host == host || wildcard && strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return true
		}
	}
	return false
}

// resting reports whether a provider still waits out a refusal.
func (d *Daemon) resting(p *wire.Provider) bool {
	return p.CoolUntil > ms(d.now())
}

// block is why a provider cannot answer, as a phrase, empty when it can.
func (d *Daemon) block(p *wire.Provider) string {
	switch {
	case p == nil:
		return "its provider is gone"
	case !p.Enabled:
		return "its provider is turned off"
	case p.Kind == "local" && d.gate.stopped[p.ID]:
		return "its server is not running"
	case d.resting(p):
		return fmt.Sprintf("it is resting until %s UTC (%s)", time.UnixMilli(p.CoolUntil).UTC().Format("15:04"), d.gate.rests[p.ID])
	}
	switch d.keyState(p) {
	case "missing":
		return "it needs a key in Kura"
	case "unbound":
		return "its key in Kura is not bound to its host"
	case "locked":
		return "Kura is locked"
	}
	return ""
}

// reasonSentence makes a block phrase a sentence for a list that already
// names the model: "it needs a key" reads "Needs a key.".
func reasonSentence(phrase string) string {
	if phrase == "" {
		return ""
	}
	phrase = strings.TrimPrefix(strings.TrimPrefix(phrase, "it is "), "it ")
	return strings.ToUpper(phrase[:1]) + phrase[1:] + "."
}

// providerView is a provider as a reply shows it: its key and health as
// they stand now, and what Oni sent it today and this month.
func (d *Daemon) providerView(p wire.Provider) wire.Provider {
	p.KeyState = d.keyState(&p)
	switch {
	case !p.Enabled && p.Kind == "local" && !d.gate.stopped[p.ID]:
		// a server answers on the port, and waits for the user to choose it
		p.Health = "found"
	case !p.Enabled:
		p.Health = "off"
	case p.Kind == "local" && d.gate.stopped[p.ID]:
		p.Health = "stopped"
	case p.KeyState == "locked":
		p.Health = "locked"
	case p.KeyState == "missing":
		p.Health = "no key"
	case p.KeyState == "unbound":
		p.Health = "unbound"
	case d.resting(&p):
		p.Health = "resting"
	default:
		p.Health = "ok"
	}
	if !d.resting(&p) {
		p.CoolUntil = 0
	}
	p.Models = 0
	for _, m := range d.gate.models {
		if m.Provider == p.ID {
			p.Models++
		}
	}
	p.ExtraHeaders = maps.Clone(p.ExtraHeaders)
	p.Settings = maps.Clone(p.Settings)
	p.Refused = d.gate.refused[p.ID]
	p.Limits = slices.Clone(p.Limits)
	now := d.now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	p.Today = d.gate.usage.sent(p.ID, today, now)
	p.Month = d.gate.usage.sent(p.ID, month, now)
	return p
}

// modelView is a model with whether a request could reach it now, its
// class and what decided it, and whether it calls tools and who said so:
// the person's setting, a tools test that still stands, or the listing.
func (d *Daemon) modelView(m wire.Model) wire.Model {
	p := d.provider(m.Provider)
	why := d.block(p)
	m.Available, m.Reason = why == "", reasonSentence(why)
	var setting wire.ModelSetting
	if p != nil {
		setting = p.Settings[strings.TrimPrefix(m.ID, m.Provider+"/")]
	}
	m.Class, m.ClassBy = classOf(m, setting.Class)
	m.Vision, m.VisionBy = visionOf(m, m.Vision, setting.Vision, m.Local)
	m.DisplayName = m.Name
	if m.DisplayName == "" {
		m.DisplayName = prettyName(strings.TrimPrefix(m.ID, m.Provider+"/"))
	}
	if p != nil {
		m.ProviderName = p.Name
	}
	if test, ok := d.gate.tested[m.ID]; ok && test.Tested {
		// a test is read for a model whose listing says nothing
		m.ToolsTested = test.At
		if !m.ToolsKnown {
			m.Tools, m.ToolsKnown, m.ToolsBy = test.Tools, true, "test"
		}
	}
	switch setting.Tools {
	case "yes":
		m.Tools, m.ToolsKnown, m.ToolsBy = true, true, "setting"
	case "no":
		m.Tools, m.ToolsKnown, m.ToolsBy = false, true, "setting"
	}
	return m
}

func (d *Daemon) provider(id string) *wire.Provider {
	for i := range d.gate.providers {
		if d.gate.providers[i].ID == id {
			return &d.gate.providers[i]
		}
	}
	return nil
}

func (d *Daemon) route(id string) *wire.Route {
	for i := range d.gate.routes {
		if d.gate.routes[i].ID == id {
			return &d.gate.routes[i]
		}
	}
	return nil
}

// exactModel says name is provider/model for a provider the Gate knows.
func (d *Daemon) exactModel(name string) bool {
	provider, model, ok := strings.Cut(name, "/")
	return ok && provider != "" && model != "" && d.provider(provider) != nil
}

// checkMapping refuses a client mapping a request could not follow.
func (d *Daemon) checkMapping(mapping map[string]string) error {
	if len(mapping) > maxMapping {
		return invalid("A client can map at most %d names.", maxMapping)
	}
	for key, value := range mapping {
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "" {
			return invalid("A mapping entry needs the name it maps.")
		}
		switch {
		case value == "native":
			if key == "fallback" {
				return invalid("The fallback must be a route or a model, not the harness's own host.")
			}
		case strings.HasPrefix(value, "route:") || strings.HasPrefix(value, "oni/"):
			id := strings.TrimPrefix(strings.TrimPrefix(value, "route:"), "oni/")
			if d.route(id) == nil {
				return invalid("The mapping of %s names the route %s, which does not exist.", key, id)
			}
		case !d.exactModel(value):
			return invalid("The mapping of %s must be native, route:<id> or a provider/model Oni knows, not %q.", key, value)
		}
	}
	return nil
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func slug(name string) string {
	return strings.Trim(slugRE.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// freeProviderID is an id made from a name that no provider has yet.
func (d *Daemon) freeProviderID(name string) string {
	base := slug(name)
	if base == "" {
		base = "custom"
	}
	if len(base) > 40 {
		base = base[:40]
	}
	id := base
	for n := 2; d.provider(id) != nil; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

// customFields takes what the user may set on a custom provider from in.
func customFields(p *wire.Provider, in wire.Provider) error {
	name := strings.TrimSpace(in.Name)
	address := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if name == "" {
		return invalid("A provider needs a name.")
	}
	if address == "" {
		return invalid("The provider %s needs the address of its API.", name)
	}
	if u, err := url.Parse(address); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
		return invalid("The address of %s must be an http or https address with a host.", name)
	}
	if u, _ := url.Parse(address); privateHost(u) && !in.AllowPrivate {
		return invalid("The address of %s is on this computer or a private network; save it with allowPrivate set to reach it there.", name)
	}
	protocol, auth, tier := strings.TrimSpace(in.Protocol), strings.TrimSpace(in.Auth), strings.TrimSpace(in.Tier)
	if protocol == "" {
		protocol = "chat"
	}
	if !oneOf(protocol, "chat", "anthropic", "responses") {
		return invalid("Oni cannot speak the protocol %q: use chat, responses or anthropic.", protocol)
	}
	if auth == "" {
		auth = "bearer"
	}
	if header, named := strings.CutPrefix(auth, "header:"); named && strings.TrimSpace(header) == "" || !named && !oneOf(auth, "none", "bearer", "cloudflare") {
		return invalid("%q is not a way to send a key: use bearer, header:<name>, cloudflare or none.", auth)
	}
	if u, _ := url.Parse(address); tier == "" && privateHost(u) {
		// an address on this computer or a private network costs nothing to ask
		tier = "free"
	}
	if tier == "" {
		// a provider nobody said is free is never spent on without being named
		tier = "paid"
	}
	if !oneOf(tier, "free", "credits", "paid") {
		return invalid("%q is not a tier: use free, credits or paid.", tier)
	}
	p.Name, p.BaseURL, p.Protocol, p.Auth, p.Tier = name, address, protocol, auth, tier
	p.Keyless, p.ExtraHeaders, p.AllowPrivate = auth == "none", maps.Clone(in.ExtraHeaders), in.AllowPrivate
	return nil
}

// addedListing is what an endpoint the person adds lists in the demo: two
// open models whose listing says nothing of tools.
var addedListing = []listing{
	{"llama-3.3-70b-instruct", "Llama 3.3 70B Instruct", "", 131072, "", false, false, false},
	{"qwen2.5-coder-32b-instruct", "Qwen2.5 Coder 32B Instruct", "", 32768, "", false, false, false},
}

// list adds the models a provider serves to the Gate's list.
func (d *Daemon) list(p wire.Provider, from []listing) {
	for _, l := range from {
		d.gate.models = append(d.gate.models, wire.Model{
			ID: p.ID + "/" + l.id, Provider: p.ID, Name: l.name, Tier: p.Tier, Params: l.params, Context: l.context,
			Tools: l.tools == "yes", ToolsKnown: l.tools != "", ToolsBy: toolsSource(p, l.tools),
			Vision: l.vision, Reasoning: l.think, Local: p.Kind == wire.ProviderLocal,
		})
	}
}

func init() {
	gateOp(wire.OpGateStatus, func(c *call) (any, error) { return c.d.gateStatus(), nil })

	gateOp(wire.OpGateSet, func(c *call) (any, error) {
		a, err := args[wire.GateSetArgs](c)
		if err != nil {
			return nil, err
		}
		d, g := c.d, &c.d.gate
		if a.Port != nil && (*a.Port < 1024 || *a.Port > 65535) {
			return nil, invalid("The port %d is not one the Gate can use: choose one from 1024 to 65535.", *a.Port)
		}
		if a.Savers != nil && !oneOf(*a.Savers, wire.SaversOff, wire.SaversSafe, wire.SaversStrong) {
			return nil, invalid("%q is not a level for the token savers: use off, safe or strong.", *a.Savers)
		}
		if a.StickyMinutes != nil && (*a.StickyMinutes < 0 || *a.StickyMinutes > maxSticky) {
			return nil, invalid("A conversation can keep its model for 0 to %d minutes.", maxSticky)
		}
		if a.Port != nil {
			g.port = *a.Port
		}
		if a.Savers != nil {
			g.savers = *a.Savers
		}
		if a.StickyMinutes != nil {
			g.stickyMinutes = *a.StickyMinutes
		}
		if a.On != nil && *a.On != g.on {
			g.on = *a.On
			d.rewire()
			word := "off"
			if g.on {
				word = "on"
			}
			d.record(wire.Entry{Kind: "gate", Title: "Gate switched " + word, Outcome: "ok"})
			d.publish(wire.TopicHarness)
		}
		d.publish(wire.TopicGate, wire.TopicStatus)
		return d.gateStatus(), nil
	})

	gateOp(wire.OpGateProviders, func(c *call) (any, error) {
		out := make([]wire.Provider, 0, len(c.d.gate.providers))
		for _, p := range c.d.gate.providers {
			out = append(out, c.d.providerView(p))
		}
		return wire.GateProvidersResult{Providers: out}, nil
	})

	gateOp(wire.OpGateProviderPut, func(c *call) (any, error) {
		a, err := args[wire.GateProviderPutArgs](c)
		if err != nil {
			return nil, err
		}
		d, in := c.d, a.Provider
		key := strings.TrimSpace(in.Key)
		if key != "" && !itemNameRE.MatchString(key) {
			return nil, invalid("%q cannot name a Kura key: use capitals, digits and underscores, starting with a capital.", key)
		}
		id := strings.ToLower(strings.TrimSpace(in.ID))
		p := d.provider(id)
		// a key named anew turns its provider on: naming the key is choosing it
		newKey := false
		switch {
		case id == "" && in.Kind == wire.ProviderLogin:
			added, err := d.addLogin(in.Login)
			if err != nil {
				return nil, err
			}
			d.publish(wire.TopicGate, wire.TopicStatus)
			return d.providerView(*added), nil
		case id == "":
			made := wire.Provider{Kind: wire.ProviderCustom}
			if err := customFields(&made, in); err != nil {
				return nil, err
			}
			made.ID = d.freeProviderID(made.Name)
			d.gate.providers = append(d.gate.providers, made)
			d.list(made, addedListing)
			p = &d.gate.providers[len(d.gate.providers)-1]
		case p == nil:
			return nil, notFound("Oni has no provider %s.", id)
		case p.Kind == wire.ProviderCustom:
			newKey = key != "" && key != p.Key
			if err := customFields(p, in); err != nil {
				return nil, err
			}
		case p.Kind == wire.ProviderLocal:
			if address := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"); address != "" {
				if u, err := url.Parse(address); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil {
					return nil, invalid("The address of %s must be an http address with a host.", p.ID)
				}
				p.BaseURL, p.Name = address, localName(address)
			}
		}
		p.Enabled = in.Enabled || newKey || id == ""
		if p.Kind == wire.ProviderCustom && !p.Keyless {
			if p.Key == "" {
				p.Key = defaultKeyItem(p.ID)
			}
			if key != "" {
				p.Key = key
			}
		}
		if p.Keyless {
			p.Key = ""
		}
		if newKey {
			// a key put or replaced belongs to an account whose rests are not the old key's
			p.CoolUntil = 0
			delete(d.gate.rests, p.ID)
		}
		d.publish(wire.TopicGate, wire.TopicStatus)
		return d.providerView(*p), nil
	})

	gateOp(wire.OpGateProviderRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		id := strings.ToLower(strings.TrimSpace(a.ID))
		p := d.provider(id)
		if p == nil {
			return nil, notFound("Oni has no provider %s.", id)
		}
		if p.Kind == wire.ProviderLocal {
			// a local server only forgets its switch, and stays listed
			p.Enabled = false
			d.publish(wire.TopicGate, wire.TopicStatus)
			return nil, nil
		}
		d.gate.providers = slices.DeleteFunc(d.gate.providers, func(other wire.Provider) bool { return other.ID == id })
		d.gate.models = slices.DeleteFunc(d.gate.models, func(m wire.Model) bool { return m.Provider == id })
		d.publish(wire.TopicGate, wire.TopicStatus)
		return nil, nil
	})

	gateOp(wire.OpGateModels, func(c *call) (any, error) {
		a, err := args[wire.GateModelsArgs](c)
		if err != nil {
			return nil, err
		}
		if a.IDs != nil {
			// exactly the models named, in the order named; the search filters do not apply
			if len(a.IDs) > maxModelIDs {
				return nil, invalid("Ask for at most %d models by id at once.", maxModelIDs)
			}
			named := wire.GateModelsResult{Models: []wire.Model{}}
			for _, id := range a.IDs {
				for _, stored := range c.d.gate.models {
					if stored.ID == id {
						named.Models = append(named.Models, c.d.modelView(stored))
						break
					}
				}
			}
			named.Total = len(named.Models)
			return named, nil
		}
		for _, ability := range a.Abilities {
			if !oneOf(ability, "tools", "vision", "reasoning", "local", "available", "favourite", "free", wire.ClassLight, wire.ClassStandard, wire.ClassStrong) {
				return nil, invalid("%q is not an ability a model search knows: use tools, vision, reasoning, local, available, favourite, free, light, standard or strong.", ability)
			}
		}
		limit := a.Limit
		if limit <= 0 {
			limit = modelPage
		}
		limit, offset := min(limit, modelPages), max(a.Offset, 0)
		query := strings.ToLower(strings.TrimSpace(a.Query))
		page := make([]wire.Model, 0, min(limit, 128))
		total := 0
		for _, stored := range c.d.gate.models {
			if a.Provider != "" && stored.Provider != a.Provider {
				continue
			}
			m := c.d.modelView(stored)
			if query != "" && !slices.ContainsFunc([]string{m.ID, m.Name, m.DisplayName, m.ProviderName}, func(field string) bool {
				return strings.Contains(strings.ToLower(field), query)
			}) {
				continue
			}
			if !hasAbilities(m, a.Abilities) {
				continue
			}
			if total >= offset && len(page) < limit {
				page = append(page, m)
			}
			total++
		}
		return wire.GateModelsResult{Models: page, Total: total}, nil
	})

	gateOp(wire.OpGateModelFavourite, func(c *call) (any, error) {
		a, err := args[wire.GateModelFavouriteArgs](c)
		if err != nil {
			return nil, err
		}
		id := strings.TrimSpace(a.ID)
		if a.On && !c.d.exactModel(id) {
			return nil, invalid("%q is not a provider/model Oni knows.", id)
		}
		for i := range c.d.gate.models {
			if c.d.gate.models[i].ID == id {
				c.d.gate.models[i].Favourite = a.On
			}
		}
		return nil, nil
	})

	gateOp(wire.OpGateRoutes, func(c *call) (any, error) {
		routes := make([]wire.Route, len(c.d.gate.routes))
		for i, r := range c.d.gate.routes {
			r.Targets = append([]string{}, r.Targets...)
			routes[i] = r
		}
		return wire.GateRoutesResult{Routes: routes}, nil
	})

	gateOp(wire.OpGateRoutePut, func(c *call) (any, error) {
		a, err := args[wire.GateRoutePutArgs](c)
		if err != nil {
			return nil, err
		}
		d, in := c.d, a.Route
		in.ID, in.Name = strings.ToLower(strings.TrimSpace(in.ID)), strings.TrimSpace(in.Name)
		if !routeIDRE.MatchString(in.ID) {
			return nil, invalid("%q cannot be a route id: use lower-case letters, digits, dots, dashes and underscores, up to 32.", in.ID)
		}
		if len(in.Targets) > maxTargets {
			return nil, invalid("A route can name at most %d models.", maxTargets)
		}
		targets := make([]string, 0, len(in.Targets))
		for _, target := range in.Targets {
			target = strings.TrimSpace(target)
			if !d.exactModel(target) {
				return nil, invalid("%q is not a provider/model Oni knows.", target)
			}
			if !slices.Contains(targets, target) {
				targets = append(targets, target)
			}
		}
		saved := wire.Route{ID: in.ID, Name: in.Name, LocalOnly: in.LocalOnly, Targets: targets}
		if had := d.route(in.ID); had != nil {
			if had.Builtin {
				saved.Builtin, saved.LocalOnly = true, had.LocalOnly
				if saved.Name == "" {
					saved.Name = had.Name
				}
			}
			if saved.Name == "" {
				saved.Name = saved.ID
			}
			*had = saved
		} else {
			if saved.Name == "" {
				saved.Name = saved.ID
			}
			d.gate.routes = append(d.gate.routes, saved)
		}
		d.publish(wire.TopicGate)
		saved.Targets = append([]string{}, saved.Targets...)
		return saved, nil
	})

	gateOp(wire.OpGateRouteRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if slices.Contains(firstRoutes, a.ID) {
			return nil, invalid("The route %s is built in and cannot be removed; clear its models instead.", a.ID)
		}
		if d.route(a.ID) == nil {
			return nil, notFound("Oni has no route %s.", a.ID)
		}
		d.gate.routes = slices.DeleteFunc(d.gate.routes, func(r wire.Route) bool { return r.ID == a.ID })
		d.publish(wire.TopicGate)
		return nil, nil
	})

	gateOp(wire.OpGateClients, func(c *call) (any, error) {
		clients := make([]wire.Client, len(c.d.gate.clients))
		for i, client := range c.d.gate.clients {
			client.Mapping = maps.Clone(client.Mapping)
			clients[i] = client
		}
		return wire.GateClientsResult{Clients: clients}, nil
	})

	gateOp(wire.OpGateClientCreate, func(c *call) (any, error) {
		a, err := args[wire.GateClientCreateArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = strings.TrimSpace(a.Harness)
		}
		if name == "" {
			return nil, invalid("A Gate client needs a name.")
		}
		mapping := a.Mapping
		if mapping == nil {
			mapping = map[string]string{"*": "route:auto"}
		}
		if err := d.checkMapping(mapping); err != nil {
			return nil, err
		}
		const alphabet = "abcdefghijklmnopqrstuvwxyz234567"
		token := make([]byte, 32)
		for i := range token {
			token[i] = alphabet[d.rng.IntN(len(alphabet))]
		}
		client := wire.Client{
			ID: d.id("c"), Name: name, Harness: strings.TrimSpace(a.Harness), Created: ms(d.now()),
			Passthrough: a.Passthrough, Durable: true, Mapping: maps.Clone(mapping),
		}
		d.gate.clients = append(d.gate.clients, client)
		d.publish(wire.TopicGate, wire.TopicStatus)
		client.Mapping = maps.Clone(mapping)
		return wire.GateClientCreateResult{Client: client, Token: "oni-" + string(token)}, nil
	})

	gateOp(wire.OpGateClientPut, func(c *call) (any, error) {
		a, err := args[wire.GateClientPutArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := d.checkMapping(a.Client.Mapping); err != nil {
			return nil, err
		}
		for i := range d.gate.clients {
			client := &d.gate.clients[i]
			if client.ID != a.Client.ID || !client.Durable {
				continue
			}
			if name := strings.TrimSpace(a.Client.Name); name != "" {
				client.Name = name
			}
			client.Passthrough, client.Mapping = a.Client.Passthrough, maps.Clone(a.Client.Mapping)
			saved := *client
			saved.Mapping = maps.Clone(client.Mapping)
			return saved, nil
		}
		return nil, notFound("Oni has no durable Gate client %s.", a.Client.ID)
	})

	gateOp(wire.OpGateClientRevoke, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if !slices.ContainsFunc(d.gate.clients, func(client wire.Client) bool { return client.ID == a.ID }) {
			return nil, notFound("Oni has no Gate client %s.", a.ID)
		}
		d.gate.clients = slices.DeleteFunc(d.gate.clients, func(client wire.Client) bool { return client.ID == a.ID })
		d.publish(wire.TopicGate, wire.TopicStatus)
		return nil, nil
	})

	gateOp(wire.OpGateUsage, func(c *call) (any, error) {
		a, err := args[wire.GateUsageArgs](c)
		if err != nil {
			return nil, err
		}
		return c.d.gate.usage.query(a, c.d.now())
	})

	gateOp(wire.OpGateRequests, func(c *call) (any, error) {
		a, err := args[wire.GateRequestsArgs](c)
		if err != nil {
			return nil, err
		}
		if a.Limit <= 0 {
			a.Limit = 100
		}
		rows := make([]wire.RequestRow, 0, min(a.Limit, len(c.d.gate.rows)))
		for _, row := range c.d.gate.rows {
			if a.Before > 0 && row.Time >= a.Before {
				continue
			}
			if len(rows) == a.Limit {
				break
			}
			rows = append(rows, row)
		}
		return wire.GateRequestsResult{Rows: rows}, nil
	})

	slow(wire.OpGateTest, func(c *call) (any, error) {
		a, err := args[wire.GateTestArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		var on bool
		var target, refusal string
		d.locked(func() { on, target, refusal = d.gate.on, d.resolve(a.Model), d.gate.failing[wire.OpGateTest] })
		if refusal != "" {
			return nil, wire.NewError(wire.CodeInternal, refusal)
		}
		if !on {
			return nil, wire.NewError(wire.CodeUnavailable, "The Gate is switched off.")
		}
		if target == "" {
			return wire.GateTestResult{OK: false, Error: "No model answers to that name."}, nil
		}
		provider, model, _ := strings.Cut(target, "/")
		for _, part := range []string{"The Gate ", "is open ", "and this model answers."} {
			c.event(wire.EventDelta, wire.Text{Text: part})
			if !c.wait(1) {
				return nil, wire.NewError(wire.CodeCancelled, "The test was cancelled.")
			}
		}
		return wire.GateTestResult{
			OK: true, Text: "The Gate is open and this model answers.", Provider: provider, Model: model,
			Ms: 640, Input: 12, Output: 9,
		}, nil
	})
}

// resolve turns a name a client may send into the provider and model that
// would answer, or "" when nothing does. Call it with the lock held.
func (d *Daemon) resolve(name string) string {
	if id, ok := strings.CutPrefix(name, "oni/"); ok {
		r := d.route(id)
		if r == nil {
			return ""
		}
		for _, target := range r.Targets {
			if d.available(target) {
				return target
			}
		}
		if len(r.Targets) == 0 {
			for _, m := range d.gate.models {
				if d.modelView(m).Available {
					return m.ID
				}
			}
		}
		return ""
	}
	if d.available(name) {
		return name
	}
	return ""
}

func (d *Daemon) available(id string) bool {
	for _, m := range d.gate.models {
		if m.ID == id {
			return d.modelView(m).Available
		}
	}
	return false
}

func hasAbilities(m wire.Model, abilities []string) bool {
	for _, ability := range abilities {
		var has bool
		switch ability {
		case "tools":
			has = m.Tools
		case "vision":
			has = m.Vision
		case "reasoning":
			has = m.Reasoning
		case "local":
			has = m.Local
		case "favourite":
			has = m.Favourite
		case "available":
			has = m.Available
		case "free":
			has = m.Tier != "paid"
		case wire.ClassLight, wire.ClassStandard, wire.ClassStrong:
			has = m.Class == ability
		}
		if !has {
			return false
		}
	}
	return true
}
