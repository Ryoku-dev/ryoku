package gate

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/llm"
	"ryoku/oni/internal/paths"
	"ryoku/oni/wire"
)

// deciderConfig is the decider block of gate.json; see
// wire.GateDeciderSettings for each field.
type deciderConfig struct {
	Kind      string  `json:"kind,omitempty"`
	Mode      string  `json:"mode,omitempty"`
	URL       string  `json:"url,omitempty"`
	Key       string  `json:"key,omitempty"`
	Model     string  `json:"model,omitempty"`
	TimeoutMs int     `json:"timeoutMs,omitempty"`
	Floor     float64 `json:"floor,omitempty"`
	// ConsentHost is the host:port the person confirmed may be sent the
	// last message; consent holds only while the URL names it.
	ConsentHost string `json:"consentHost,omitempty"`
	Server      string `json:"server,omitempty"`
	ModelFile   string `json:"modelFile,omitempty"`
}

// deciderProviderID is the provider a decider request is sent as: Kura
// attaches the decider's key, and the dial checks apply, as for a model.
const deciderProviderID = "oni-decider"

// Decider endpoints offered in the form. The hosted one is named for the
// protocol it speaks, not the model it serves.
var deciderEndpoints = []wire.GateDeciderEndpoint{
	{ID: "typesafe", Name: "TypeSafe (System One, hosted)", Kind: wire.DeciderSystemOne, URL: "https://api.typesafe.ai", Model: "jev-latest"},
	{ID: "llama-server", Name: "llama-server on this computer", Kind: wire.DeciderLocal},
}

// sampleText is what a decider test judges when it is given nothing.
const sampleText = "Compare two ways to store this service's settings and say which you would choose."

func (c *deciderConfig) check() error {
	switch c.Kind {
	case "", wire.DeciderSystemOne, wire.DeciderOpenAI, wire.DeciderLocal:
	default:
		return fmt.Errorf("%q is not a kind of decider: use systemone, openai or local.", c.Kind)
	}
	switch c.Mode {
	case "", route.DecideOff, route.DecideAmbiguous, route.DecideAlways:
	default:
		return fmt.Errorf("%q is not a decider mode: use off, ambiguous or always.", c.Mode)
	}
	if c.TimeoutMs < 0 || c.TimeoutMs > 5000 {
		return fmt.Errorf("A decider may take 0 to 5000 ms, not %d.", c.TimeoutMs)
	}
	if c.Floor < 0 || c.Floor > 1 {
		return fmt.Errorf("The decider's confidence floor must be from 0 to 1, not %g.", c.Floor)
	}
	if c.Key != "" && !keyName.MatchString(c.Key) {
		return fmt.Errorf("%q cannot name a Kura key: use capitals, digits and underscores, starting with a capital.", c.Key)
	}
	if c.URL != "" {
		u, err := url.Parse(c.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
			return fmt.Errorf("The decider's address must be an http or https address with a host.")
		}
		if u.Scheme == "http" && !catalog.PrivateHost(u.Hostname()) {
			return fmt.Errorf("The decider's address must use https unless it is on this computer or a private network.")
		}
	}
	if (c.Kind == wire.DeciderSystemOne || c.Kind == wire.DeciderOpenAI) && c.URL == "" {
		return fmt.Errorf("A %s decider needs the address it is reached at.", c.Kind)
	}
	if c.Kind == wire.DeciderOpenAI && c.Model == "" {
		return fmt.Errorf("A classifier decider needs the model to ask.")
	}
	if c.Server != "" && !filepath.IsAbs(c.Server) {
		return fmt.Errorf("llama-server must be given by its full path, not %q.", c.Server)
	}
	if c.ModelFile != "" && !filepath.IsAbs(c.ModelFile) {
		return fmt.Errorf("The decision model must be given by its full path, not %q.", c.ModelFile)
	}
	return nil
}

// host is the host:port the decider sends to, empty for a local one.
func (c *deciderConfig) host() string {
	if c.Kind == wire.DeciderLocal {
		return ""
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// remote says the decider sends the last message off this computer.
func (c *deciderConfig) remote() bool {
	if c.Kind == wire.DeciderLocal || c.Kind == "" {
		return false
	}
	u, err := url.Parse(c.URL)
	return err != nil || !catalog.LoopbackHost(u.Hostname())
}

// consented says the person confirmed the decider's host.
func (c *deciderConfig) consented() bool {
	return !c.remote() || c.ConsentHost != "" && c.ConsentHost == c.host()
}

func (c *deciderConfig) mode() string {
	if c.Mode == "" {
		return route.DecideAmbiguous
	}
	return c.Mode
}

// deciderLocked is the decider the router should ask under cfg, or nil and
// why not. The caller holds g.mu.
func (g *Gate) deciderLocked() (route.Decider, route.DeciderOptions, string) {
	c := g.cfg.Decider
	opts := route.DeciderOptions{Mode: c.mode(), Floor: c.Floor, Timeout: time.Duration(c.TimeoutMs) * time.Millisecond}
	switch {
	case c.Kind == "":
		return nil, opts, "No decider is set: the rules route alone."
	case c.mode() == route.DecideOff:
		return nil, opts, "The decider is switched off: the rules route alone."
	case !c.consented():
		return nil, opts, fmt.Sprintf("Waiting for your confirmation that the last message, up to 4,000 characters, may go to %s.", c.host())
	}
	end := route.DeciderEndpoint{Doer: deciderDoer{g: g}, Model: c.Model, OnThisComputer: !c.remote()}
	end.Provider = catalog.Provider{ID: deciderProviderID, Name: "the decision endpoint", Custom: true, Auth: catalog.AuthBearer, BaseURL: c.URL}
	if c.Key == "" {
		end.Provider.Auth, end.Provider.Keyless = catalog.AuthNone, true
	}
	if opts.Timeout <= 0 {
		opts.Timeout = route.RemoteTimeout
		if end.OnThisComputer {
			opts.Timeout = route.LocalTimeout
		}
	}
	switch c.Kind {
	case wire.DeciderLocal:
		if c.ModelFile == "" {
			return nil, opts, "The local decider has no decision model: choose a file or download one."
		}
		if !g.on {
			return nil, opts, "The local decider runs only while the Gate is on."
		}
		end.Provider.Auth, end.Provider.Keyless = catalog.AuthNone, true
		end.Provider.AllowPrivate = true
		end.Provider.BaseURL = ""
		end.Base = g.localDeciderBase
		end.Model, end.Label = local.DeciderAlias, "local "+strings.TrimSuffix(filepath.Base(c.ModelFile), ".gguf")
		return route.SystemOne{DeciderEndpoint: end}, opts, ""
	case wire.DeciderOpenAI:
		u, _ := url.Parse(c.URL)
		end.Provider.AllowPrivate = catalog.PrivateHost(u.Hostname())
		end.Label = "classifier " + c.Model
		return route.Classifier{DeciderEndpoint: end}, opts, ""
	}
	u, _ := url.Parse(c.URL)
	end.Provider.AllowPrivate = catalog.PrivateHost(u.Hostname())
	end.Label = u.Host
	if c.Model != "" {
		end.Label = c.Model + " at " + u.Host
	}
	return route.SystemOne{DeciderEndpoint: end}, opts, ""
}

// applyDecider hands the router the decider gate.json asks for, and starts
// or stops the local runtime to match.
func (g *Gate) applyDecider() {
	g.mu.Lock()
	d, opts, _ := g.deciderLocked()
	g.mu.Unlock()
	g.router.SetDecider(d, opts)
	g.syncRuntime()
}

// wantRuntimeLocked says the local decider should run: it is the decider, it is
// not off, it has a model file and the Gate is on. The caller holds g.mu.
func (g *Gate) wantRuntimeLocked() bool {
	c := g.cfg.Decider
	return g.on && c.Kind == wire.DeciderLocal && c.mode() != route.DecideOff && c.ModelFile != ""
}

// syncRuntime starts the local decider in the background when it should
// run and does not, and stops it when it should not.
func (g *Gate) syncRuntime() {
	g.mu.Lock()
	want, cfg := g.wantRuntimeLocked(), g.runtimeConfigLocked()
	g.mu.Unlock()
	if !want {
		g.runtime.Stop()
		return
	}
	st := g.runtime.Status()
	if (st.Running || st.Starting) && st.Model == cfg.Model {
		return
	}
	g.background(func(ctx context.Context) {
		if _, err := g.runtime.Start(ctx, cfg); err == nil {
			g.notifyStatus()
		}
	})
}

func (g *Gate) runtimeConfigLocked() local.DeciderConfig {
	return local.DeciderConfig{Binary: g.cfg.Decider.Server, Model: g.cfg.Decider.ModelFile}
}

// localDeciderBase is where the local decider answers; when it should run
// and does not (it ended), a start is begun and this decision goes to the
// rules.
func (g *Gate) localDeciderBase() string {
	if base := g.runtime.URL(); base != "" {
		return base
	}
	g.syncRuntime()
	return ""
}

// Decider is the decider as the app shows it.
func (g *Gate) Decider() wire.GateDecider {
	g.mu.Lock()
	c := g.cfg.Decider
	d, _, why := g.deciderLocked()
	dir := g.decidersDir()
	g.mu.Unlock()
	out := wire.GateDecider{
		Settings: wire.GateDeciderSettings{
			Kind: c.Kind, Mode: c.mode(), URL: c.URL, Key: c.Key, Model: c.Model, TimeoutMs: c.TimeoutMs, Floor: c.Floor,
			RemoteConsent: c.remote() && c.consented(), Server: c.Server, ModelFile: c.ModelFile,
		},
		Active: d != nil, Why: why, Host: c.host(), Remote: c.remote(),
		Endpoints: slices.Clone(deciderEndpoints), Presets: []wire.GateDeciderModelFile{},
	}
	if out.Settings.Floor == 0 {
		out.Settings.Floor = route.DefaultFloor
	}
	if c.Key != "" && g.opts.Kura != nil {
		out.KeyState = g.opts.Kura.KeyState(c.Key, c.URL)
	}
	st := g.runtime.Status()
	out.Runtime = wire.GateDeciderRuntime{Running: st.Running, Starting: st.Starting, PID: st.PID, RSS: st.RSS, Server: st.Binary, Model: st.Model, Error: st.Error}
	for _, p := range local.DeciderPresets {
		file := wire.GateDeciderModelFile{ID: p.ID, Name: p.Name, URL: p.URL, SHA256: p.SHA256, Size: p.Size, License: p.License, Memory: p.Memory}
		if info, err := os.Stat(filepath.Join(dir, p.File)); err == nil && info.Size() == p.Size {
			file.Path = filepath.Join(dir, p.File)
		}
		out.Presets = append(out.Presets, file)
	}
	return out
}

// SetDecider saves the decider settings whole and applies them.
func (g *Gate) SetDecider(in wire.GateDeciderSettings) (wire.GateDecider, error) {
	c := deciderConfig{
		Kind: strings.TrimSpace(in.Kind), Mode: strings.TrimSpace(in.Mode), URL: strings.TrimRight(strings.TrimSpace(in.URL), "/"),
		Key: strings.TrimSpace(in.Key), Model: strings.TrimSpace(in.Model), TimeoutMs: in.TimeoutMs, Floor: in.Floor,
		Server: strings.TrimSpace(in.Server), ModelFile: strings.TrimSpace(in.ModelFile),
	}
	if c.Kind == wire.DeciderLocal {
		c.URL, c.Key, c.Model = "", "", ""
	}
	if err := c.check(); err != nil {
		return wire.GateDecider{}, invalid(err.Error())
	}
	if c.Kind == wire.DeciderLocal && c.ModelFile != "" {
		if err := local.CheckModel(c.ModelFile); err != nil {
			return wire.GateDecider{}, invalid(err.Error())
		}
	}
	if in.RemoteConsent && c.remote() {
		c.ConsentHost = c.host()
	}
	g.mu.Lock()
	g.cfg.Decider = c
	err := g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.GateDecider{}, err
	}
	g.applyDecider()
	return g.Decider(), nil
}

// TestDecider judges text with the rules and, when one is set and may be
// asked, the decider, the way routing would but without its cache.
func (g *Gate) TestDecider(ctx context.Context, text string) (wire.GateDeciderTestResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		text = sampleText
	}
	req := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Content: text}}}
	rules, f := route.Judge(req)
	out := wire.GateDeciderTestResult{Rules: wireNeed(rules), Used: wireNeed(rules)}
	g.mu.Lock()
	d, opts, why := g.deciderLocked()
	isLocal, cfg := g.cfg.Decider.Kind == wire.DeciderLocal, g.runtimeConfigLocked()
	g.mu.Unlock()
	if d == nil {
		out.Error = why
		return out, nil
	}
	if isLocal && g.runtime.URL() == "" {
		// a test is worth the wait for the model to load
		if _, err := g.runtime.Start(ctx, cfg); err != nil {
			out.Error = err.Error()
			return out, nil
		}
	}
	started := g.now()
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	got, err := d.Decide(ctx, f)
	out.Ms = int(g.now().Sub(started).Milliseconds())
	if err != nil {
		out.Error = "The decider gave no answer: " + strings.TrimRight(err.Error(), ".") + "."
		return out, nil
	}
	got.By = "decider:" + d.Name()
	n := wireNeed(got)
	out.Decider = &n
	floor := opts.Floor
	if floor <= 0 {
		floor = route.DefaultFloor
	}
	if opts.Mode == route.DecideAmbiguous && rules.Conf >= route.Sure {
		out.Error = "The rules are sure of this one, so routing would not ask the decider."
		return out, nil
	}
	if got.Conf >= floor {
		out.Used = n
	}
	return out, nil
}

func wireNeed(n route.Need) wire.GateNeed {
	return wire.GateNeed{Tier: n.Tier, Conf: n.Conf, By: n.By, Reason: n.Reason}
}

// decidersDir is where downloaded decision models are kept. The caller
// holds g.mu.
func (g *Gate) decidersDir() string {
	if g.opts.DecidersDir != "" {
		return g.opts.DecidersDir
	}
	return filepath.Join(paths.Data(), "deciders")
}

// DownloadDecider downloads a preset decision model, checks its pinned
// SHA-256 and makes it the local decider's model file.
func (g *Gate) DownloadDecider(ctx context.Context, preset string, progress func(done, total int64)) (wire.GateDecider, error) {
	p, ok := local.FindPreset(preset)
	if !ok {
		return wire.GateDecider{}, notFound(fmt.Sprintf("Oni offers no decision model %s.", preset))
	}
	g.mu.Lock()
	dir := g.decidersDir()
	g.mu.Unlock()
	path, err := g.download(ctx, p, dir, progress)
	if err != nil {
		if ctx.Err() != nil {
			return wire.GateDecider{}, wire.NewError(wire.CodeCancelled, "The download was cancelled.")
		}
		return wire.GateDecider{}, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	g.mu.Lock()
	g.cfg.Decider.ModelFile = path
	err = g.saveLocked()
	g.mu.Unlock()
	if err != nil {
		return wire.GateDecider{}, err
	}
	g.applyDecider()
	return g.Decider(), nil
}

// StartLocalDecider starts the local decider now and waits until it
// answers.
func (g *Gate) StartLocalDecider(ctx context.Context) (wire.GateDecider, error) {
	g.mu.Lock()
	want, cfg := g.wantRuntimeLocked(), g.runtimeConfigLocked()
	_, _, why := g.deciderLocked()
	g.mu.Unlock()
	if !want {
		if why == "" {
			why = "The local decider is not the decider."
		}
		return wire.GateDecider{}, wire.NewError(wire.CodeUnavailable, why)
	}
	if _, err := g.runtime.Start(ctx, cfg); err != nil {
		return wire.GateDecider{}, wire.NewError(wire.CodeUnavailable, err.Error())
	}
	g.notifyStatus()
	return g.Decider(), nil
}

// StopLocalDecider stops the local decider; the next decision that needs it
// starts it again.
func (g *Gate) StopLocalDecider() wire.GateDecider {
	g.runtime.Stop()
	return g.Decider()
}
