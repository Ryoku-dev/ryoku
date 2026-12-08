package demo

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// deciderState is the decision model's settings and the local runtime, as
// the Gate keeps them.
type deciderState struct {
	settings wire.GateDeciderSettings
	// consentHost is the host the person confirmed may be sent the last
	// message; consent holds only while the address names it
	consentHost string
	running     bool
	pid         int
	rss         int64
	// downloaded holds the paths of preset files on this computer, by preset id
	downloaded map[string]string
}

// decidersDir is where the demo keeps downloaded decision models.
const decidersDir = "/home/ana/.local/share/oni/deciders"

// deciderPresets are the decision models the local decider downloads, as
// the daemon pins them.
var deciderPresets = []wire.GateDeciderModelFile{
	{ID: "julia-1-q8", Name: "Julia-1 Q8_0", Size: 168166400, License: "Apache-2.0", Memory: "about 320 MB",
		URL:    "https://huggingface.co/ggml-org/Julia-1-GGUF/resolve/28ada03933a77bd332c197dc86fc2cb24e43b8f9/Julia-1-Q8_0.gguf",
		SHA256: "ff6cbbe856f1810a8b171528ea908d3b43b5742e73f0698689467559078f347d"},
	{ID: "laya-q8", Name: "Laya Q8_0", Size: 449397728, License: "Apache-2.0", Memory: "about 490 MB",
		URL:    "https://huggingface.co/ggml-org/Laya-GGUF/resolve/83d83a173ecc9a04c5360f3a051e82d498c19b69/Laya-Q8_0.gguf",
		SHA256: "ac6a51fd7a7907bc9dd61e85f7e6b989f57a635e2232a8f0345f5c51ca6cb3ea"},
}

// deciderEndpoints are the ready-made choices of the decider form.
var deciderEndpoints = []wire.GateDeciderEndpoint{
	{ID: "typesafe", Name: "TypeSafe (System One, hosted)", Kind: wire.DeciderSystemOne, URL: "https://api.typesafe.ai", Model: "jev-latest"},
	{ID: "llama-server", Name: "llama-server on this computer", Kind: wire.DeciderLocal},
}

// presetFile is the file name a preset is kept under.
func presetFile(p wire.GateDeciderModelFile) string { return filepath.Base(p.URL) }

// seedDecider is a local decider that runs Julia-1, downloaded earlier.
func seedDecider() deciderState {
	julia := filepath.Join(decidersDir, presetFile(deciderPresets[0]))
	return deciderState{
		settings: wire.GateDeciderSettings{Kind: wire.DeciderLocal, Mode: "ambiguous", ModelFile: julia},
		running:  true, pid: 48213, rss: 318 << 20,
		downloaded: map[string]string{deciderPresets[0].ID: julia},
	}
}

var keyNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// host is where a decider sends the last message, empty for a local one.
func (s *deciderState) host() string {
	if s.settings.Kind == wire.DeciderLocal {
		return ""
	}
	return hostPort(s.settings.URL)
}

// remote says the decider sends the last message off this computer.
func (s *deciderState) remote() bool {
	switch s.settings.Kind {
	case "", wire.DeciderLocal:
		return false
	}
	u, err := url.Parse(s.settings.URL)
	if err != nil {
		return true
	}
	host := strings.ToLower(u.Hostname())
	return host != "localhost" && host != "127.0.0.1" && host != "::1"
}

func (s *deciderState) consented() bool {
	return !s.remote() || s.consentHost != "" && s.consentHost == s.host()
}

func (s *deciderState) mode() string {
	if s.settings.Mode == "" {
		return "ambiguous"
	}
	return s.settings.Mode
}

// why is why the router does not ask the decider now, empty when it does.
// Call it with the lock held.
func (d *Daemon) deciderWhy() string {
	s := &d.gate.decider
	switch {
	case s.settings.Kind == "":
		return "No decider is set: the rules route alone."
	case s.mode() == "off":
		return "The decider is switched off: the rules route alone."
	case !s.consented():
		return fmt.Sprintf("Waiting for your confirmation that the last message, up to 4,000 characters, may go to %s.", s.host())
	case s.settings.Kind == wire.DeciderLocal && s.settings.ModelFile == "":
		return "The local decider has no decision model: choose a file or download one."
	case s.settings.Kind == wire.DeciderLocal && !d.gate.on:
		return "The local decider runs only while the Gate is on."
	}
	return ""
}

// wantRuntime says the local decider should run. Call it with the lock held.
func (d *Daemon) wantRuntime() bool {
	s := &d.gate.decider
	return d.gate.on && s.settings.Kind == wire.DeciderLocal && s.mode() != "off" && s.settings.ModelFile != ""
}

// syncRuntime starts or stops the local decider to match its settings.
func (d *Daemon) syncRuntime() {
	s := &d.gate.decider
	if !d.wantRuntime() {
		s.running, s.pid, s.rss = false, 0, 0
		return
	}
	if !s.running {
		s.running, s.pid, s.rss = true, 48213+len(s.downloaded), 318<<20
	}
}

// deciderView is the decider as the app shows it. Call it with the lock held.
func (d *Daemon) deciderView() wire.GateDecider {
	s := &d.gate.decider
	settings := s.settings
	settings.Mode = s.mode()
	settings.RemoteConsent = s.remote() && s.consented()
	if settings.Floor == 0 {
		settings.Floor = 0.55
	}
	why := d.deciderWhy()
	out := wire.GateDecider{
		Settings: settings, Active: why == "", Why: why, Host: s.host(), Remote: s.remote(),
		Endpoints: slices.Clone(deciderEndpoints), Presets: []wire.GateDeciderModelFile{},
	}
	if key := settings.Key; key != "" {
		out.KeyState = d.kura.gateKeyState(key, settings.URL)
	}
	if s.running {
		out.Runtime = wire.GateDeciderRuntime{Running: true, PID: s.pid, RSS: s.rss, Server: "/usr/bin/llama-server", Model: settings.ModelFile}
		if settings.Server != "" {
			out.Runtime.Server = settings.Server
		}
	}
	for _, p := range deciderPresets {
		p.Path = s.downloaded[p.ID]
		out.Presets = append(out.Presets, p)
	}
	return out
}

// checkDecider refuses settings the Gate would refuse, in its words.
func checkDecider(c wire.GateDeciderSettings) error {
	switch c.Kind {
	case "", wire.DeciderSystemOne, wire.DeciderOpenAI, wire.DeciderLocal:
	default:
		return invalid("%q is not a kind of decider: use systemone, openai or local.", c.Kind)
	}
	if !oneOf(c.Mode, "", "off", "ambiguous", "always") {
		return invalid("%q is not a decider mode: use off, ambiguous or always.", c.Mode)
	}
	if c.TimeoutMs < 0 || c.TimeoutMs > 5000 {
		return invalid("A decider may take 0 to 5000 ms, not %d.", c.TimeoutMs)
	}
	if c.Floor < 0 || c.Floor > 1 {
		return invalid("The decider's confidence floor must be from 0 to 1, not %g.", c.Floor)
	}
	if c.Key != "" && !keyNameRE.MatchString(c.Key) {
		return invalid("%q cannot name a Kura key: use capitals, digits and underscores, starting with a capital.", c.Key)
	}
	if c.URL != "" {
		u, err := url.Parse(c.URL)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
			return invalid("The decider's address must be an http or https address with a host.")
		}
		if u.Scheme == "http" && !privateHost(u) {
			return invalid("The decider's address must use https unless it is on this computer or a private network.")
		}
	}
	if (c.Kind == wire.DeciderSystemOne || c.Kind == wire.DeciderOpenAI) && c.URL == "" {
		return invalid("A %s decider needs the address it is reached at.", c.Kind)
	}
	if c.Kind == wire.DeciderOpenAI && c.Model == "" {
		return invalid("A classifier decider needs the model to ask.")
	}
	if c.Server != "" && !filepath.IsAbs(c.Server) {
		return invalid("llama-server must be given by its full path, not %q.", c.Server)
	}
	if c.ModelFile != "" && !filepath.IsAbs(c.ModelFile) {
		return invalid("The decision model must be given by its full path, not %q.", c.ModelFile)
	}
	if c.ModelFile != "" && !strings.HasSuffix(strings.ToLower(c.ModelFile), ".gguf") {
		return invalid("%s is not a GGUF file.", c.ModelFile)
	}
	return nil
}

// The rules the Gate always routes by, as far as a text alone shows them.
var (
	codeSigns   = regexp.MustCompile("(?i)```|\\b(go|rust|python|typescript|javascript|sql|bash|systemctl|journalctl|pacman|git|docker|segfault|traceback|compile|build|refactor|function|stack trace|bug)\\b|error:|\\.(go|rs|py|ts|js|qml|sh)\\b")
	systemSigns = regexp.MustCompile(`(?i)\b(disk|partition|bootloader|kernel|driver|systemd|runit|service|network|wi-?fi|bluetooth|package|mount|gpu|battery|suspend)\b`)
	reasonSigns = regexp.MustCompile(`(?i)\b(compare|weigh|pros and cons|trade-?offs?|plan|strategy|decide|choose between|which is better|analy[sz]e|prove|derive|architecture|design)\b`)
	choreSigns  = regexp.MustCompile(`(?i)\b(title|summari[sz]e|summary|name this|one line|commit message|short description)\b`)
)

// sampleText is what a decider test judges when it is given nothing.
const sampleText = "Compare two ways to store this service's settings and say which you would choose."

func rulesNeed(text string) wire.GateNeed {
	runes := utf8.RuneCountInString(text)
	code := codeSigns.MatchString(text) || systemSigns.MatchString(text)
	switch {
	case runes <= 500 && choreSigns.MatchString(text):
		return wire.GateNeed{Tier: wire.ClassLight, Conf: 0.9, By: "rules", Reason: "housekeeping such as a title or summary"}
	case reasonSigns.MatchString(text) || runes > 1500 && strings.Contains(text, "?"):
		return wire.GateNeed{Tier: wire.ClassStrong, Conf: 0.6, By: "rules", Reason: "weighing, planning or a long question"}
	case code:
		return wire.GateNeed{Tier: wire.ClassStandard, Conf: 0.6, By: "rules", Reason: "code, system or tool work"}
	case runes <= 200:
		return wire.GateNeed{Tier: wire.ClassLight, Conf: 0.3, By: "rules", Reason: "a short chat"}
	}
	return wire.GateNeed{Tier: wire.ClassStandard, Conf: 0.3, By: "rules", Reason: "nothing says otherwise"}
}

// deciderNeed is what the demo's decider says of a text: a difficulty that
// grows with the text's length and its signs of weighing.
func (d *Daemon) deciderNeed(text string) wire.GateNeed {
	s := &d.gate.decider
	score := 0.8 + float64(min(utf8.RuneCountInString(text), 800))/400
	if reasonSigns.MatchString(text) {
		score += 1.2
	}
	if codeSigns.MatchString(text) {
		score += 0.5
	}
	score = min(score, 4)
	tier := wire.ClassStandard
	switch {
	case score < 1.5:
		tier = wire.ClassLight
	case score >= 2.6:
		tier = wire.ClassStrong
	}
	conf := 0.62 + float64(hashOf(text)%30)/100
	name := s.host()
	if s.settings.Kind == wire.DeciderLocal {
		name = "local " + strings.TrimSuffix(filepath.Base(s.settings.ModelFile), ".gguf")
	} else if s.settings.Model != "" {
		name = s.settings.Model + " at " + s.host()
	}
	reason := fmt.Sprintf("difficulty %.1f of 4", score)
	if s.settings.Kind == wire.DeciderOpenAI {
		name, reason = "classifier "+s.settings.Model, "classified "+tier
	}
	return wire.GateNeed{Tier: tier, Conf: conf, By: "decider:" + name, Reason: reason}
}

func init() {
	gateOp(wire.OpGateModelSet, func(c *call) (any, error) {
		a, err := args[wire.GateModelSetArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		id := strings.TrimSpace(a.ID)
		provider, model, ok := strings.Cut(id, "/")
		if !ok || provider == "" || model == "" {
			return nil, invalid("%q is not a provider/model.", id)
		}
		class, tools, vision := strings.TrimSpace(a.Class), strings.TrimSpace(a.Tools), strings.TrimSpace(a.Vision)
		if !oneOf(class, "", wire.ClassLight, wire.ClassStandard, wire.ClassStrong) {
			return nil, invalid("%q is not a class: use light, standard or strong.", class)
		}
		if !oneOf(tools, "", "yes", "no") {
			return nil, invalid("%q is not a tools setting: use yes or no.", tools)
		}
		if !oneOf(vision, "", "yes", "no") {
			return nil, invalid("%q is not a pictures setting: use yes or no.", vision)
		}
		p := d.provider(provider)
		if p == nil {
			return nil, notFound("Oni has no provider %s.", provider)
		}
		settings := map[string]wire.ModelSetting{}
		for k, v := range p.Settings {
			settings[k] = v
		}
		if class == "" && tools == "" && vision == "" {
			delete(settings, model)
		} else {
			settings[model] = wire.ModelSetting{Class: class, Tools: tools, Vision: vision}
		}
		p.Settings = settings
		listed := slices.ContainsFunc(d.gate.models, func(m wire.Model) bool { return m.ID == id })
		if !listed && p.Kind == wire.ProviderCustom && (class != "" || tools != "" || vision != "") {
			// a model the endpoint does not list is served by its setting
			d.list(*p, []listing{{id: model, name: model}})
			listed = true
		}
		d.publish(wire.TopicGate)
		if !listed {
			m := wire.Model{ID: id, Provider: provider, Name: model, Class: class}
			if class != "" {
				m.ClassBy = "setting"
			}
			return m, nil
		}
		for _, m := range d.gate.models {
			if m.ID == id {
				return d.modelView(m), nil
			}
		}
		return nil, notFound("Oni knows no model %s.", id)
	})

	slow(wire.OpGateModelTestTools, func(c *call) (any, error) {
		a, err := args[wire.GateModelTestToolsArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		id := strings.TrimSpace(a.ID)
		var model wire.Model
		var why, refusal string
		known := false
		d.locked(func() {
			refusal = d.gate.failing[wire.OpGateModelTestTools]
			for _, m := range d.gate.models {
				if m.ID == id {
					model, known = d.modelView(m), true
				}
			}
			why = d.block(d.provider(model.Provider))
		})
		if refusal != "" {
			return nil, wire.NewError(wire.CodeInternal, refusal)
		}
		if !known {
			return nil, invalid("%q is not a provider/model Oni knows.", id)
		}
		if !c.wait(2) {
			return nil, wire.NewError(wire.CodeCancelled, "The tools test was cancelled.")
		}
		h := hashOf(id)
		result := wire.GateToolsTestResult{ID: id, Ms: 520 + int(h%1400)}
		if why != "" {
			result.Error = "The model could not be reached: " + why + "."
			return result, nil
		}
		result.Tested, result.Tools = true, model.Tools || !model.ToolsKnown && h%3 != 0
		if !result.Tools {
			result.Reason = "it answered in text instead of calling the tool"
		}
		d.locked(func() {
			result.At = ms(d.now())
			d.gate.tested[id] = result
			d.publish(wire.TopicGate)
		})
		return result, nil
	})

	gateOp(wire.OpGateDecider, func(c *call) (any, error) { return c.d.deciderView(), nil })

	gateOp(wire.OpGateDeciderSet, func(c *call) (any, error) {
		a, err := args[wire.GateDeciderSetArgs](c)
		if err != nil {
			return nil, err
		}
		d, in := c.d, a.Settings
		in.Kind, in.Mode = strings.TrimSpace(in.Kind), strings.TrimSpace(in.Mode)
		in.URL, in.Key, in.Model = strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.Key), strings.TrimSpace(in.Model)
		in.Server, in.ModelFile = strings.TrimSpace(in.Server), strings.TrimSpace(in.ModelFile)
		if in.Kind == wire.DeciderLocal {
			in.URL, in.Key, in.Model = "", "", ""
		}
		if err := checkDecider(in); err != nil {
			return nil, err
		}
		s := &d.gate.decider
		consent := in.RemoteConsent
		in.RemoteConsent = false
		s.settings = in
		if consent && s.remote() {
			s.consentHost = s.host()
		}
		d.syncRuntime()
		d.publish(wire.TopicGate)
		return d.deciderView(), nil
	})

	slow(wire.OpGateDeciderTest, func(c *call) (any, error) {
		a, err := args[wire.GateDeciderTestArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		text := strings.TrimSpace(a.Text)
		if text == "" {
			text = sampleText
		}
		rules := rulesNeed(text)
		out := wire.GateDeciderTestResult{Rules: rules, Used: rules}
		var why, mode string
		var floor float64
		var local bool
		d.locked(func() {
			why, mode, floor = d.deciderWhy(), d.gate.decider.mode(), d.gate.decider.settings.Floor
			local = d.gate.decider.settings.Kind == wire.DeciderLocal
		})
		if why != "" {
			out.Error = why
			return out, nil
		}
		if !c.wait(1) {
			return nil, wire.NewError(wire.CodeCancelled, "The test was cancelled.")
		}
		var got wire.GateNeed
		d.locked(func() {
			d.syncRuntime()
			got = d.deciderNeed(text)
		})
		out.Decider, out.Ms = &got, 410+int(hashOf(text)%300)
		if local {
			out.Ms = 90 + int(hashOf(text)%120)
		}
		if floor <= 0 {
			floor = 0.55
		}
		if mode == "ambiguous" && rules.Conf >= 0.9 {
			out.Error = "The rules are sure of this one, so routing would not ask the decider."
			return out, nil
		}
		if got.Conf >= floor {
			out.Used = got
		}
		return out, nil
	})

	gateOp(wire.OpGateLocalPut, func(c *call) (any, error) {
		a, err := args[wire.GateLocalPutArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		id := strings.ToLower(strings.TrimSpace(a.Server.ID))
		address := strings.TrimRight(strings.TrimSpace(a.Server.Address), "/")
		if address == "" {
			return nil, invalid("A local server needs its address, such as http://127.0.0.1:9931/v1.")
		}
		check := func(name string) error {
			if u, err := url.Parse(address); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil {
				return invalid("The address of %s must be an http address with a host.", name)
			}
			return nil
		}
		if id == "" {
			servers := 0
			for _, p := range d.gate.providers {
				if p.Kind == wire.ProviderLocal {
					servers++
				}
			}
			if servers >= 16 {
				return nil, invalid("Oni lists at most 16 local servers.")
			}
			base := "llamacpp"
			if u, err := url.Parse(address); err == nil && u.Port() != "" {
				base += "-" + u.Port()
			}
			id = base
			for n := 2; d.provider(id) != nil; n++ {
				id = fmt.Sprintf("%s-%d", base, n)
			}
			if err := check(id); err != nil {
				return nil, err
			}
			made := wire.Provider{ID: id, Name: localName(address), Kind: wire.ProviderLocal, Tier: "local", BaseURL: address, Protocol: "chat", Auth: "none", Keyless: true}
			// the demo finds nothing listening at an address the person adds
			d.gate.stopped[id] = true
			// the local servers stand before the endpoints, in the order listed
			at := slices.IndexFunc(d.gate.providers, func(p wire.Provider) bool { return p.Kind != wire.ProviderLocal })
			if at < 0 {
				at = len(d.gate.providers)
			}
			d.gate.providers = slices.Insert(d.gate.providers, at, made)
			d.publish(wire.TopicGate, wire.TopicStatus)
			return d.providerView(made), nil
		}
		p := d.provider(id)
		if p == nil || p.Kind != wire.ProviderLocal {
			return nil, notFound("Oni lists no local server %s.", id)
		}
		if err := check(id); err != nil {
			return nil, err
		}
		p.BaseURL, p.Name = address, localName(address)
		d.publish(wire.TopicGate, wire.TopicStatus)
		return d.providerView(*p), nil
	})

	gateOp(wire.OpGateLocalRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		id := strings.ToLower(strings.TrimSpace(a.ID))
		if p := d.provider(id); p == nil || p.Kind != wire.ProviderLocal {
			return nil, notFound("Oni lists no local server %s.", id)
		}
		d.gate.providers = slices.DeleteFunc(d.gate.providers, func(p wire.Provider) bool { return p.ID == id })
		d.gate.models = slices.DeleteFunc(d.gate.models, func(m wire.Model) bool { return m.Provider == id })
		delete(d.gate.stopped, id)
		d.publish(wire.TopicGate, wire.TopicStatus)
		return nil, nil
	})

	slow(wire.OpGateLocalDeciderStart, func(c *call) (any, error) {
		d := c.d
		var why string
		var want bool
		d.locked(func() { why, want = d.deciderWhy(), d.wantRuntime() })
		if !want {
			if why == "" {
				why = "The local decider is not the decider."
			}
			return nil, wire.NewError(wire.CodeUnavailable, why)
		}
		if !c.wait(2) {
			return nil, wire.NewError(wire.CodeCancelled, "The start was cancelled.")
		}
		var out wire.GateDecider
		d.locked(func() {
			d.syncRuntime()
			d.publish(wire.TopicGate)
			out = d.deciderView()
		})
		return out, nil
	})

	gateOp(wire.OpGateLocalDeciderStop, func(c *call) (any, error) {
		s := &c.d.gate.decider
		s.running, s.pid, s.rss = false, 0, 0
		c.d.publish(wire.TopicGate)
		return c.d.deciderView(), nil
	})

	slow(wire.OpGateLocalDeciderDownload, func(c *call) (any, error) {
		a, err := args[wire.GateLocalDownloadArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		at := slices.IndexFunc(deciderPresets, func(p wire.GateDeciderModelFile) bool { return p.ID == a.Preset })
		if at < 0 {
			return nil, notFound("Oni offers no decision model %s.", a.Preset)
		}
		preset := deciderPresets[at]
		const steps = 20
		for step := 1; step <= steps; step++ {
			if !c.wait(1) {
				return nil, wire.NewError(wire.CodeCancelled, "The download was cancelled.")
			}
			c.event(wire.EventDownload, wire.GateDownload{Done: preset.Size * int64(step) / steps, Total: preset.Size})
		}
		var out wire.GateDecider
		d.locked(func() {
			s := &d.gate.decider
			if s.downloaded == nil {
				s.downloaded = map[string]string{}
			}
			path := filepath.Join(decidersDir, presetFile(preset))
			s.downloaded[preset.ID] = path
			s.settings.ModelFile = path
			s.running = false
			d.syncRuntime()
			d.publish(wire.TopicGate)
			out = d.deciderView()
		})
		return out, nil
	})
}
