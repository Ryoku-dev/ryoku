package models

import (
	"fmt"
	"image"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// deciderRow is the Routing list's first row: how Oni decides the class a
// request needs. No route id can be it.
const deciderRow = "\x00decider"

// The decider kinds in the order the form offers them; empty is the rules
// alone.
var deciderKinds = []string{"", wire.DeciderSystemOne, wire.DeciderLocal, wire.DeciderOpenAI}

// The decider modes in the order the form offers them.
var deciderModes = []string{"off", "ambiguous", "always"}

// deciderPane is the decider's settings, its local runtime and a test of
// what it and the rules say of a text.
type deciderPane struct {
	scroll scroller

	value   wire.GateDecider
	loaded  bool
	loading bool
	err     string
	seen    string
	// filled is the settings the form fields were last filled from
	filled *wire.GateDeciderSettings

	mode     kit.Segmented
	kind     kit.Segmented
	url      kit.TextField
	model    kit.TextField
	key      kit.TextField
	server   kit.TextField
	file     kit.TextField
	typesafe kit.Plaque
	kura     kit.Plaque
	// bindAct lets the Gate send the decider's key to its host
	bindAct   widgets.Opener
	bind      gateBind
	rebind    recheck
	save      widgets.Opener
	saving    bool
	saveErr   string
	need      need
	start     kit.Plaque
	stop      kit.Plaque
	starting  bool
	runErr    string
	presets   map[string]*kit.Plaque
	stopFetch kit.Plaque

	downloading string
	progress    wire.GateDownload
	motion      kit.BladeMotion
	cancel      func()

	text    kit.TextField
	test    kit.Plaque
	testing bool
	result  *wire.GateDeciderTestResult
	testErr string
}

// want reads the decider when it was never read, when the daemon's state
// moved, and each second while the runtime is starting or a model is on
// its way.
func (p *deciderPane) want(gtx layout.Context, env *pages.Env, d *data) {
	busy := p.loaded && (p.value.Runtime.Starting || p.downloading != "")
	if busy && !p.loading {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	if p.rebind.due(gtx) {
		p.seen = ""
	}
	if p.loading || p.loaded && p.seen == d.seen && !busy {
		return
	}
	p.loading, p.seen = true, d.seen
	conn.Call(env.Conn, wire.OpGateDecider, wire.Empty{}, func(got wire.GateDecider, err error) {
		p.loading = false
		if err != nil {
			p.err = sentence(err)
			return
		}
		p.take(got)
	})
}

// take keeps what the daemon answered and fills the form from it the first
// time, and whenever the saved settings changed under it.
func (p *deciderPane) take(got wire.GateDecider) {
	p.value, p.loaded, p.err = got, true, ""
	if p.filled != nil && *p.filled == got.Settings {
		return
	}
	s := got.Settings
	p.filled = &s
	p.mode.Selected = max(0, slices.Index(deciderModes, s.Mode))
	p.kind.Selected = max(0, slices.Index(deciderKinds, s.Kind))
	p.url.SetText(s.URL)
	p.model.SetText(s.Model)
	p.key.SetText(s.Key)
	p.server.SetText(s.Server)
	p.file.SetText(s.ModelFile)
}

// loopback reports a host on this computer itself.
func loopback(host string) bool {
	host = strings.ToLower(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "::1" || strings.HasPrefix(host, "127.")
}

// form is the settings the fields say now.
func (p *deciderPane) form() wire.GateDeciderSettings {
	s := p.value.Settings
	s.Kind = deciderKinds[p.kind.Selected]
	s.URL = strings.TrimRight(strings.TrimSpace(p.url.Text()), "/")
	s.Model, s.Key = strings.TrimSpace(p.model.Text()), strings.TrimSpace(p.key.Text())
	s.Server, s.ModelFile = strings.TrimSpace(p.server.Text()), strings.TrimSpace(p.file.Text())
	if s.Kind == wire.DeciderLocal || s.Kind == "" {
		s.URL, s.Model, s.Key = "", "", ""
	}
	return s
}

// remoteHost is the host a decider with these settings sends the last
// message to, when that is off this computer; empty otherwise.
func remoteHost(s wire.GateDeciderSettings) string {
	if s.Kind != wire.DeciderSystemOne && s.Kind != wire.DeciderOpenAI {
		return ""
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" || loopback(u.Hostname()) {
		return ""
	}
	return strings.ToLower(u.Host)
}

// waiting is what the form still needs before it can be saved, and the
// field that takes it.
func (p *deciderPane) waiting() (string, func(layout.Context)) {
	s := p.form()
	switch s.Kind {
	case wire.DeciderSystemOne, wire.DeciderOpenAI:
		u, err := url.Parse(s.URL)
		switch {
		case s.URL == "":
			return i18n.T("Type the decider's address, such as https://api.typesafe.ai."), p.url.Focus
		case !webAddress(s.URL):
			return i18n.T("The address must start with http:// or https:// and name a host."), p.url.Focus
		case err == nil && u.Scheme == "http" && !privateAddress(s.URL):
			return i18n.T("Use https for a decider off this computer and its network."), p.url.Focus
		case s.Kind == wire.DeciderOpenAI && s.Model == "":
			return i18n.T("Name the model the classifier asks."), p.model.Focus
		case s.Key != "" && !keyItemRE.MatchString(s.Key):
			return i18n.T("Name the Kura item that holds the key: capitals, digits and underscores, such as TYPESAFE_API_KEY."), p.key.Focus
		}
	case wire.DeciderLocal:
		switch {
		case s.Server != "" && !filepath.IsAbs(s.Server):
			return i18n.T("Give llama-server by its full path, or leave it empty to use the one on your PATH."), p.server.Focus
		case s.ModelFile != "" && (!filepath.IsAbs(s.ModelFile) || !strings.HasSuffix(strings.ToLower(s.ModelFile), ".gguf")):
			return i18n.T("Give the decision model by the full path of its .gguf file."), p.file.Focus
		}
	}
	return "", nil
}

// put saves settings whole, and with them whether the person confirmed the
// decider's host.
func (p *deciderPane) put(env *pages.Env, s wire.GateDeciderSettings) {
	p.saving, p.saveErr = true, ""
	conn.Call(env.Conn, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: s}, func(got wire.GateDecider, err error) {
		p.saving = false
		if err != nil {
			p.saveErr = sentence(err)
			return
		}
		p.filled = nil
		p.take(got)
	})
}

// submit saves the form. A decider off this computer is saved only once the
// person confirms, naming its host, that it may be sent the last message;
// a consent already given stays while the host is the same.
func (p *deciderPane) submit(env *pages.Env) {
	s := p.form()
	host := remoteHost(s)
	s.RemoteConsent = host != "" && p.value.Settings.RemoteConsent && p.value.Host == host
	if host == "" || s.RemoteConsent {
		p.put(env, s)
		return
	}
	env.Confirm(pages.Confirm{
		From:   p.save.Anchor(),
		Title:  i18n.Tf("Send messages to %s?", host),
		Body:   i18n.Tf("To judge a request, the decider at %s is sent the request's last message, up to 4,000 characters. Nothing else is sent, and nothing at all until you confirm.", host),
		Action: i18n.Tf("Send to %s", host),
		Do: func() {
			s.RemoteConsent = true
			p.put(env, s)
		},
	})
}

func (p *deciderPane) download(env *pages.Env, preset string) {
	p.downloading, p.progress, p.runErr = preset, wire.GateDownload{}, ""
	p.cancel = env.Conn.GateLocalDeciderDownload(preset, func(done wire.GateDownload) { p.progress = done }, func(got wire.GateDecider, err error) {
		p.downloading, p.cancel = "", nil
		if err != nil {
			p.runErr = sentence(err)
			return
		}
		p.filled = nil
		p.take(got)
	})
}

func (p *deciderPane) Layout(gtx layout.Context, env *pages.Env, d *data) layout.Dimensions {
	th := env.Th
	p.want(gtx, env, d)
	if !p.loaded {
		return loadingPane(gtx, th, p.err, &p.start, func() { p.err, p.seen = "", "" })
	}
	p.update(gtx, env)
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return p.header(gtx, th) },
		section(th, i18n.T("When to ask"), 1, 4, func(gtx layout.Context) layout.Dimensions { return p.modeSection(gtx, th) }),
		section(th, i18n.T("Decision model"), 2, 4, func(gtx layout.Context) layout.Dimensions { return p.kindSection(gtx, env) }),
	}
	if p.value.Settings.Kind == wire.DeciderLocal {
		parts = append(parts, section(th, i18n.T("On this computer"), 3, 4, func(gtx layout.Context) layout.Dimensions { return p.runtime(gtx, env) }))
	}
	parts = append(parts, section(th, i18n.T("Try it"), 4, 4, func(gtx layout.Context) layout.Dimensions { return p.tryIt(gtx, th) }))
	return p.scroll.Layout(gtx, th, th.Sp.S4, parts...)
}

// update acts on what the reader pressed.
func (p *deciderPane) update(gtx layout.Context, env *pages.Env) {
	if mode, ok := p.mode.Changed(); ok {
		s := p.value.Settings
		s.Mode = deciderModes[mode]
		p.put(env, s)
	}
	if p.typesafe.Clicked(gtx) {
		for _, e := range p.value.Endpoints {
			if e.Kind == wire.DeciderSystemOne {
				p.kind.Selected = slices.Index(deciderKinds, e.Kind)
				p.url.SetText(e.URL)
				p.model.SetText(e.Model)
			}
		}
	}
	if p.kura.Clicked(gtx) {
		env.Navigate(pages.Kura, "")
	}
	p.bindAct.Busy = p.bind.busy
	if p.bindAct.Clicked(gtx) && p.value.KeyState == keyUnbound {
		s := p.value.Settings
		p.bind.press(gtx, env, s.Key, gateBinding(s.URL, "bearer", false), &p.bindAct.Clickable, p.bindAct.Anchor(), func() {
			p.seen = ""
			p.rebind.after(env.Now())
		})
	}
	p.bind.Layout(gtx, env)
	missing, focus := p.waiting()
	if p.save.Clicked(gtx) && !p.saving && !p.need.holds(gtx, missing, focus) {
		p.submit(env)
	}
	if p.start.Clicked(gtx) && !p.starting {
		p.starting, p.runErr = true, ""
		env.Conn.GateLocalDeciderStart(func(got wire.GateDecider, err error) {
			p.starting = false
			if err != nil {
				p.runErr = sentence(err)
				return
			}
			p.take(got)
		})
	}
	if p.stop.Clicked(gtx) {
		conn.Call(env.Conn, wire.OpGateLocalDeciderStop, wire.Empty{}, func(got wire.GateDecider, err error) {
			if err != nil {
				p.runErr = sentence(err)
				return
			}
			p.take(got)
		})
	}
	for _, preset := range p.value.Presets {
		button := p.presets[preset.ID]
		if button == nil || !button.Clicked(gtx) || p.downloading != "" {
			continue
		}
		if preset.Path == "" {
			p.download(env, preset.ID)
			continue
		}
		s := p.value.Settings
		s.ModelFile = preset.Path
		p.put(env, s)
	}
	if p.stopFetch.Clicked(gtx) && p.cancel != nil {
		p.cancel()
	}
	if (p.test.Clicked(gtx) || submitted(gtx, &p.text.Editor)) && !p.testing {
		p.testing, p.result, p.testErr = true, nil, ""
		env.Conn.GateDeciderTest(strings.TrimSpace(p.text.Text()), func(got wire.GateDeciderTestResult, err error) {
			p.testing = false
			if err != nil {
				p.testErr = sentence(err)
				return
			}
			p.result = &got
		})
	}
}

func (p *deciderPane) header(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	state := i18n.T("Routing asks the decider when the rules are not sure.")
	switch {
	case !p.value.Active:
		state = p.value.Why
	case p.value.Settings.Mode == "always":
		state = i18n.T("Routing asks the decider about every request; the rules answer when it does not.")
	}
	return column(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			return line(gtx, th, th.T.Sentence, th.R.Fg, i18n.T("How Oni decides"))
		},
		func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Body, th.R.Fg2, i18n.T("Oni sorts every request light, standard or strong by its rules, which always answer. A decision model can refine that, and never holds an answer up."))
		},
		func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Detail, th.R.Fg, state) },
	)
}

func (p *deciderPane) modeSection(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	p.mode.Labels = []string{i18n.T("Off"), i18n.T("When unsure"), i18n.T("Always")}
	return column(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return p.mode.Layout(gtx, th)
		},
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, p.saveErr) },
	)
}

func (p *deciderPane) kindSection(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	p.kind.Labels = []string{i18n.T("Rules only"), i18n.T("System One"), i18n.T("llama.cpp here"), i18n.T("Classifier")}
	p.url.Label, p.url.Mono, p.url.Placeholder = i18n.T("Address"), true, "https://api.typesafe.ai"
	p.model.Label, p.model.Mono, p.model.Placeholder = i18n.T("Model"), true, "jev-latest"
	p.key.Label, p.key.Mono, p.key.Placeholder = i18n.T("Kura item with the key (optional)"), true, "TYPESAFE_API_KEY"
	p.server.Label, p.server.Mono, p.server.Placeholder = i18n.T("llama-server (empty uses your PATH)"), true, "/usr/bin/llama-server"
	p.file.Label, p.file.Mono, p.file.Placeholder = i18n.T("Decision model file"), true, "/home/you/models/Julia-1-Q8_0.gguf"
	p.typesafe.Kind, p.typesafe.Small, p.typesafe.Label = kit.PlaqueQuiet, true, i18n.T("Use TypeSafe Jev")
	p.kura.Kind, p.kura.Small, p.kura.Icon, p.kura.Label = kit.PlaqueQuiet, true, iconLock, i18n.T("Open Kura")
	missing, _ := p.waiting()
	p.save.Kind, p.save.Small, p.save.Label, p.save.Busy = widgets.Primary(missing == ""), true, i18n.T("Save decider"), p.saving
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return p.kind.Layout(gtx, th)
	}}
	field := func(f *kit.TextField) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th) }
	}
	say := func(words string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Detail, th.R.Fg2, words) }
	}
	switch deciderKinds[p.kind.Selected] {
	case "":
		parts = append(parts, say(i18n.T("The rules route alone. Nothing leaves this computer to decide.")))
	case wire.DeciderSystemOne:
		parts = append(parts,
			say(i18n.T("A System One endpoint judges how hard a request is: TypeSafe's hosted Jev, or a llama-server you run with a decision model.")),
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return p.typesafe.Layout(gtx, th)
			},
			field(&p.url), field(&p.model), field(&p.key),
		)
	case wire.DeciderOpenAI:
		parts = append(parts,
			say(i18n.T("Experimental: an OpenAI-compatible model asked to classify each request. How well it does varies from model to model.")),
			field(&p.url), field(&p.model), field(&p.key),
		)
	case wire.DeciderLocal:
		parts = append(parts,
			say(i18n.T("Oni starts llama-server on this computer with a decision model, only while the Gate is on, and lets it sleep when idle.")),
			field(&p.server), field(&p.file),
		)
	}
	if host := remoteHost(p.form()); host != "" {
		consent := i18n.Tf("Saving asks you to confirm that %s may be sent each request's last message, up to 4,000 characters.", host)
		if p.value.Settings.RemoteConsent && p.value.Host == host {
			consent = i18n.Tf("You confirmed that %s may be sent each request's last message, up to 4,000 characters.", host)
		}
		parts = append(parts, say(consent))
	}
	if k := p.form().Key; k != "" && k == p.value.Settings.Key && p.value.KeyState == keyMissing {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return spread(gtx, th, say(i18n.Tf("Kura holds no item called %s yet.", k)), func(gtx layout.Context) layout.Dimensions { return p.kura.Layout(gtx, th) })
		})
	}
	if s := p.value.Settings; s.Key != "" && p.form().Key == s.Key && p.form().URL == s.URL && p.value.KeyState == keyUnbound {
		p.bindAct.Kind, p.bindAct.Small, p.bindAct.Icon, p.bindAct.Label = kit.PlaqueGold, true, iconKey, bindOffer(s.Key, s.URL)
		parts = append(parts,
			say(i18n.Tf("Kura holds %s, but it is not bound to %s, so the Gate may not send it to the decider.", s.Key, hostOf(s.URL))),
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return p.bindAct.Layout(gtx, th)
			},
			func(gtx layout.Context) layout.Dimensions {
				if p.bind.dialog.Open {
					return layout.Dimensions{}
				}
				return problem(gtx, th, p.bind.err)
			},
		)
	}
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions { return wanted(gtx, th, p.need.said(missing)) },
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return p.save.Layout(gtx, th)
		},
	)
	return column(gtx, th.Sp.S3, parts...)
}

func megabytes(n int64) string { return fmt.Sprintf("%d MB", (n+(1<<19))>>20) }

func (p *deciderPane) runtime(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th := env.Th
	r := p.value.Runtime
	state := i18n.T("Not running. It starts when routing first asks it, or now.")
	switch {
	case r.Running:
		state = i18n.Tf("Running as process %d, using %s of memory.", r.PID, megabytes(r.RSS))
	case r.Starting || p.starting:
		state = i18n.T("Starting: the model is loading.")
	case r.Error != "":
		state = r.Error
	}
	p.start.Kind, p.start.Small, p.start.Label, p.start.Busy = kit.PlaqueTonal, true, i18n.T("Start"), p.starting
	p.stop.Kind, p.stop.Small, p.stop.Label = kit.PlaqueQuiet, true, i18n.T("Stop")
	p.stopFetch.Kind, p.stopFetch.Small, p.stopFetch.Label = kit.PlaqueQuiet, true, i18n.T("Stop download")
	if p.presets == nil {
		p.presets = map[string]*kit.Plaque{}
	}
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Body, th.R.Fg, state) },
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					if r.Running {
						return p.stop.Layout(gtx, th)
					}
					return p.start.Layout(gtx, th)
				},
			)
		},
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, p.runErr) },
		func(gtx layout.Context) layout.Dimensions {
			return wrap(gtx, th, th.T.Caption, th.R.Fg2, i18n.T("A decision model must be a GGUF file of 600 MB or less: Oni refuses a larger one, so no chat model runs here. It runs with a 1,024-token context and one slot, and stays under 1 GB of memory."))
		},
	}
	for _, preset := range p.value.Presets {
		button := p.presets[preset.ID]
		if button == nil {
			button = &kit.Plaque{}
			p.presets[preset.ID] = button
		}
		inUse := preset.Path != "" && preset.Path == p.value.Settings.ModelFile
		button.Kind, button.Small, button.Label, button.Busy = kit.PlaqueTonal, true, i18n.T("Download"), p.downloading == preset.ID
		switch {
		case inUse:
			button.Kind, button.Label = kit.PlaqueQuiet, i18n.T("In use")
		case preset.Path != "":
			button.Label = i18n.T("Use")
		}
		facts := i18n.Tf("%s download, %s in use, %s", megabytes(preset.Size), preset.Memory, preset.License)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			dims := spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions {
					return column(gtx, 2,
						func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, th.R.Fg, preset.Name) },
						func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Caption, th.R.Fg2, facts) },
					)
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					if inUse {
						gtx = gtx.Disabled()
					}
					return button.Layout(gtx, th)
				},
			)
			named(gtx, image.Rectangle{Max: dims.Size}, preset.Name, facts)
			return dims
		})
		if p.downloading == preset.ID {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				fraction := 0.0
				if p.progress.Total > 0 {
					fraction = float64(p.progress.Done) / float64(p.progress.Total)
				}
				said := i18n.Tf("%s of %s", megabytes(p.progress.Done), megabytes(max(p.progress.Total, preset.Size)))
				return column(gtx, th.Sp.S2,
					func(gtx layout.Context) layout.Dimensions {
						dims := kit.BladeProgress{Fraction: fraction, Motion: &p.motion}.Layout(gtx, th)
						semantic.DescriptionOp(said).Add(gtx.Ops)
						return dims
					},
					func(gtx layout.Context) layout.Dimensions {
						return spread(gtx, th,
							func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Mono, th.R.Fg2, said) },
							func(gtx layout.Context) layout.Dimensions { return p.stopFetch.Layout(gtx, th) },
						)
					},
				)
			})
		}
	}
	return column(gtx, th.Sp.S3, parts...)
}

// needWords says one judgement: the class, how sure, and why.
func needWords(n wire.GateNeed) string {
	return i18n.Tf("%s, %.2f sure: %s", strings.ToLower(classWord(n.Tier)), n.Conf, n.Reason)
}

func (p *deciderPane) tryIt(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	p.text.Label, p.text.Placeholder = i18n.T("A request to judge"), i18n.T("Compare two ways to store this service's settings.")
	p.test.Kind, p.test.Small, p.test.Label, p.test.Busy = kit.PlaqueTonal, true, i18n.T("Judge"), p.testing
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return spread(gtx, th,
				func(gtx layout.Context) layout.Dimensions { return p.text.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return p.test.Layout(gtx, th)
				},
			)
		},
		func(gtx layout.Context) layout.Dimensions { return problem(gtx, th, p.testErr) },
	}
	if r := p.result; r != nil {
		facts := []widgets.Fact{{Label: i18n.T("The rules"), Value: needWords(r.Rules)}}
		if r.Decider != nil {
			facts = append(facts, widgets.Fact{Label: i18n.T("The decider"), Value: needWords(*r.Decider) + " " + i18n.Tf("(%d ms)", r.Ms)})
		}
		won := i18n.T("The rules")
		if r.Used.By != r.Rules.By {
			won = i18n.T("The decider")
		}
		facts = append(facts, widgets.Fact{Label: i18n.T("Routing follows"), Value: won + ": " + strings.ToLower(classWord(r.Used.Tier))})
		parts = append(parts, widgets.Facts(th, facts))
		if r.Error != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return wrap(gtx, th, th.T.Detail, th.R.Fg2, r.Error) })
		}
	}
	return column(gtx, th.Sp.S3, parts...)
}

// deciderEntry is the Routing list's first row: how Oni decides, and
// whether the decider is asked now.
func deciderEntry(gtx layout.Context, th *theme.Theme, d *data, chosen bool) layout.Dimensions {
	size := gtx.Constraints.Max
	title := i18n.T("How Oni decides")
	semantic.LabelOp(title).Add(gtx.Ops)
	titleInk, quietInk := rowInks(th, chosen)
	pad := gtx.Dp(th.Sp.S3)
	text := gtx
	text.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), size.Y)}
	titleCall, titleDims := rec(text, func(gtx layout.Context) layout.Dimensions { return line(gtx, th, th.T.Label, titleInk, title) })
	factsCall, factsDims := rec(text, func(gtx layout.Context) layout.Dimensions {
		return line(gtx, th, th.T.Mono, quietInk, i18n.T("rules, then a decision model if set"))
	})
	top := (size.Y - titleDims.Size.Y - gtx.Dp(2) - factsDims.Size.Y) / 2
	at(gtx, image.Pt(pad, top), titleCall)
	at(gtx, image.Pt(pad, top+titleDims.Size.Y+gtx.Dp(2)), factsCall)
	return layout.Dimensions{Size: size}
}
